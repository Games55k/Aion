package frontend

import (
	"math"
	"strconv"
	"strings"
	"time"

	"aion/backend/model"

	"github.com/egoist/mygo/ui"
)

// dragHideEffect suppresses inline painting of the live card while the
// floating overlay owns its visual presentation (and suppresses MyGo's
// built-in 0.75-opacity drag ghost) while keeping layout, hit-testing,
// focus, accessibility and native Drag/Drop mechanics intact.
type dragHideEffect struct{}

func (dragHideEffect) EffectMargin() ui.Point                                 { return ui.Point{} }
func (dragHideEffect) PaintEffect(*ui.Painter, ui.Rect, *ui.Bitmap, ui.Point) {}

var boardDragHideEffect dragHideEffect

// spring1D is an exact closed-form damped harmonic oscillator so drag physics
// behave identically at 60Hz, 120Hz, and arbitrary test time advances.
type spring1D struct {
	val, vel float64
}

func (s *spring1D) snap(v float64) {
	s.val, s.vel = v, 0
}

func (s *spring1D) atRest(target, omega, eps float64) bool {
	return math.Abs(s.val-target) <= eps && math.Abs(s.vel) <= eps*max(omega, 1)
}

func (s *spring1D) step(target, omega, zeta, dt, eps float64) bool {
	if s.atRest(target, omega, eps) {
		s.val, s.vel = target, 0
		return false
	}
	if dt <= 0 {
		return true
	}
	if dt > 2 {
		s.val, s.vel = target, 0
		return false
	}
	zeta = max(0.05, min(zeta, 1.0))
	x0, v0 := s.val-target, s.vel
	var x, v float64
	if zeta < 0.9999 {
		wd := omega * math.Sqrt(1-zeta*zeta)
		decay := math.Exp(-zeta * omega * dt)
		sinT, cosT := math.Sincos(wd * dt)
		c1 := x0
		c2 := (v0 + zeta*omega*x0) / wd
		x = decay * (c1*cosT + c2*sinT)
		v = decay * ((c2*wd-c1*zeta*omega)*cosT - (c1*wd+c2*zeta*omega)*sinT)
	} else {
		decay := math.Exp(-omega * dt)
		c1 := x0
		c2 := v0 + omega*x0
		x = decay * (c1 + c2*dt)
		v = decay * (v0 - omega*c2*dt)
	}
	if math.Abs(x) <= eps && math.Abs(v) <= eps*omega {
		s.val, s.vel = target, 0
		return false
	}
	s.val, s.vel = target+x, v
	return true
}

func boardColumnAccent(tk *uiTokens, status model.Status) ui.Color {
	switch status {
	case model.Planned:
		return tk.Blue
	case model.InProgress:
		return tk.Orange
	case model.Done:
		return tk.Green
	default:
		return tk.Primary
	}
}

var boardDragNudgeSpring = ui.Animation{Spring: ui.SpringOptions{Duration: 230 * time.Millisecond, Bounce: 0.14}}

type boardDragState struct {
	active, wasActive bool
	landing           bool
	dropFired         bool
	didMove           bool
	landTargetReady   bool
	landTargetSeen    bool

	taskID     string
	task       model.Task
	selected   bool
	fromStatus model.Status
	landStatus model.Status

	// Per-frame hover target (reset each begin, populated during column render).
	hoverStatus   model.Status
	hoverSlot     int
	hoverCrossCol bool
	hoverOwnHome  bool
	hoverPointerY float32
	hoverColRect  [3]ui.Rect
	hoverColHas   [3]bool
	hoverSlotY    [3]float32
	hoverSlotShow [3]bool

	// Grab point in card-local coordinates and card dimensions.
	press          ui.Point
	hasPress       bool
	cardW, cardH   float32
	lastPtr        ui.Point
	hasPtr         bool
	velX, velY     float64
	lastNow        time.Time
	hasNow         bool
	landTarget     ui.Rect
	touchdownStart time.Time
	touchdownOn    bool

	// 6-DOF floating card springs.
	posX, posY, width  spring1D
	lift               spring1D
	rollZ, yawY, pitch spring1D

	// Per-column atmosphere and gliding insertion beam springs.
	colGlow  [3]spring1D
	slotY    [3]spring1D
	slotHasY [3]bool
	slotVis  [3]spring1D

	// Smooth cross-column accent tint on the floating card.
	cardTint      spring1D
	lastAccentCol model.Status
}

func (d *boardDragState) beginFrame(now time.Time) {
	d.wasActive = d.active
	d.active = false
	d.dropFired = false
	d.landTargetSeen = false
	d.hoverStatus = ""
	d.hoverSlot = -1
	d.hoverCrossCol = false
	d.hoverOwnHome = false
	for i := range 3 {
		d.hoverColHas[i] = false
		d.hoverSlotShow[i] = false
	}
	if !d.hasNow {
		d.lastNow = now
		d.hasNow = true
	}
}

func (d *boardDragState) ownsVisual(taskID string) bool {
	if taskID == "" || d.taskID != taskID {
		return false
	}
	return d.active || d.wasActive || d.landing
}

func (d *boardDragState) cancelLanding() {
	d.landing = false
	d.didMove = false
	d.touchdownOn = false
	d.landTargetReady = false
	if !d.active {
		d.taskID = ""
	}
}

func (d *boardDragState) observeDrag(c *ui.Context, card ui.Element, task model.Task, selected bool, now time.Time) {
	x, y, _ := card.PointerPosition()
	wx, wy := card.LocalToWindow(x, y)
	b := card.Bounds()
	if b.W <= 0 {
		b = card.LayoutBounds()
	}
	if !d.wasActive || d.taskID != task.ID {
		// Fresh pickup: initialize card position, grab point, and spring state.
		if !d.hasPress {
			d.press = ui.Point{
				X: max(0, min(x, max(b.W, 1))),
				Y: max(0, min(y, max(b.H, 1))),
			}
		}
		d.taskID = task.ID
		d.fromStatus = task.Status
		d.landStatus = task.Status
		d.landing = false
		d.didMove = false
		d.touchdownOn = false
		d.landTargetReady = false
		d.velX, d.velY = 0, 0
		d.lastPtr = ui.Point{X: wx, Y: wy}
		d.hasPtr = true
		d.posX.snap(float64(wx - d.press.X))
		d.posY.snap(float64(wy - d.press.Y))
		d.width.snap(float64(b.W))
		d.lift.snap(0)
		d.rollZ.snap(0)
		d.yawY.snap(0)
		d.pitch.snap(0)
		d.cardTint.snap(0)
		d.lastAccentCol = task.Status
		for i := range 3 {
			d.slotHasY[i] = false
		}
	}
	d.active = true
	d.task = task
	d.selected = selected
	if b.W > 0 && b.H > 0 {
		d.cardW, d.cardH = b.W, b.H
	}
	d.landTarget = b
	d.landTargetSeen = true

	dt := now.Sub(d.lastNow).Seconds()
	if d.hasPtr && dt > 1e-4 {
		clampedDT := min(dt, 0.05)
		ivx := clamp64(float64(wx-d.lastPtr.X)/clampedDT, -2800, 2800)
		ivy := clamp64(float64(wy-d.lastPtr.Y)/clampedDT, -2800, 2800)
		blend := 1 - math.Exp(-clampedDT*24)
		d.velX += (ivx - d.velX) * blend
		d.velY += (ivy - d.velY) * blend
	}
	d.lastPtr = ui.Point{X: wx, Y: wy}
	d.hasPtr = true

	// Direct 1:1 tracking with the pointer so manipulation feels razor-crisp.
	d.posX.snap(float64(wx - d.press.X))
	d.posY.snap(float64(wy - d.press.Y))
	if d.cardW > 0 {
		d.width.snap(float64(d.cardW))
	}
}

func (d *boardDragState) recordDrop(targetStatus model.Status, moved bool) {
	d.dropFired = true
	d.didMove = moved
	d.landStatus = targetStatus
	if moved {
		d.lastAccentCol = targetStatus
	}
}

func (d *boardDragState) recordLandingTarget(c *ui.Context, card ui.Element, task model.Task, selected bool) {
	if !d.landing || d.taskID != task.ID {
		return
	}
	d.landTargetSeen = true
	d.task = task
	d.selected = selected
	d.landStatus = task.Status
	b := card.Bounds()
	if b.W <= 0 {
		b = card.LayoutBounds()
	}
	if b.W > 0 && b.H > 0 {
		d.landTarget = b
		d.landTargetReady = true
	} else {
		// Newly inserted card has not completed its first layout pass yet.
		c.Invalidate()
	}
}

func (d *boardDragState) cardNudgeTarget(status model.Status, idx int, taskID string, tasks []model.Task) float32 {
	if !d.active || d.hoverStatus != status || d.hoverSlot < 0 || d.hoverOwnHome || taskID == d.taskID {
		return 0
	}
	// Do not nudge if the insertion indicator is suppressed.
	if !d.hoverSlotShow[columnOrder(status)] {
		return 0
	}
	// Gently part neighboring cards around the active insertion slot (pure visual
	// offset, zero layout shift).
	switch {
	case idx == d.hoverSlot-1:
		return -5.5
	case idx == d.hoverSlot-2:
		return -2.0
	case idx == d.hoverSlot:
		return 5.5
	case idx == d.hoverSlot+1:
		return 2.0
	default:
		return 0
	}
}

func (d *boardDragState) finishFrame(c *ui.Context, now time.Time) {
	dt := now.Sub(d.lastNow).Seconds()
	d.lastNow = now
	reduced := c.Preferences().ReduceMotion

	// Detect drag release (drop, cancel, or miss) and begin unified landing flight.
	justReleased := d.wasActive && !d.active
	if justReleased {
		if reduced {
			d.landing = false
			d.didMove = false
			d.touchdownOn = false
			d.landTargetReady = false
			d.taskID = ""
			d.lift.snap(0)
			d.rollZ.snap(0)
			d.yawY.snap(0)
			d.pitch.snap(0)
		} else {
			d.landing = true
			d.touchdownOn = false
			// Inherit a refined fraction of pointer fling velocity for natural momentum.
			d.posX.vel = clamp64(d.velX*0.38, -1300, 1300)
			d.posY.vel = clamp64(d.velY*0.38, -1300, 1300)
			if d.dropFired {
				// Wait for the reloaded post-drop layout before stepping toward the new slot.
				d.landTargetReady = false
				c.Invalidate()
			} else {
				d.landTargetReady = d.landTarget.W > 0 && d.landTarget.H > 0
				d.landStatus = d.fromStatus
			}
		}
		d.hasPress = false
		d.hasPtr = false
		d.velX, d.velY = 0, 0
	}

	animating := false

	// Step per-column aura and gliding insertion beam springs.
	for i := range 3 {
		colActive := d.active && d.hoverColHas[i]
		targetGlow := 0.0
		if colActive {
			targetGlow = 1.0
		}
		if reduced {
			d.colGlow[i].snap(targetGlow)
		} else if d.colGlow[i].step(targetGlow, 20, 0.88, dt, 0.004) {
			animating = true
		}

		slotActive := d.active && d.hoverSlotShow[i]
		targetVis := 0.0
		if slotActive {
			targetVis = 1.0
		}
		if slotActive {
			if !d.slotHasY[i] || reduced {
				d.slotY[i].snap(float64(d.hoverSlotY[i]))
				d.slotHasY[i] = true
			} else if d.slotY[i].step(float64(d.hoverSlotY[i]), 28, 0.82, dt, 0.25) {
				animating = true
			}
		}
		if reduced {
			d.slotVis[i].snap(targetVis)
		} else {
			visOmega := 24.0
			if !slotActive {
				// Dissolve the insertion light beam briskly on drop/leave so it never lingers across cards.
				visOmega = 46.0
			}
			if d.slotVis[i].step(targetVis, visOmega, 0.90, dt, 0.004) {
				animating = true
			}
		}
		if !slotActive && d.slotVis[i].val <= 0.005 {
			d.slotHasY[i] = false
		}
	}

	if d.active {
		if d.hoverCrossCol && d.hoverStatus != "" {
			d.lastAccentCol = d.hoverStatus
		}
		targetTint := 0.0
		if d.hoverCrossCol {
			targetTint = 1.0
		}
		if reduced {
			d.lift.snap(1)
			d.rollZ.snap(0)
			d.yawY.snap(0)
			d.pitch.snap(0)
			d.cardTint.snap(targetTint)
		} else {
			if d.lift.step(1.0, 21, 0.72, dt, 0.002) {
				animating = true
			}
			if d.cardTint.step(targetTint, 18, 0.88, dt, 0.004) {
				animating = true
			}
			// Velocity-driven 2D pendulum roll + subtle 3D perspective tilt.
			grabFracY := 0.5
			if d.cardH > 0 {
				grabFracY = clamp64(float64(d.press.Y/d.cardH), 0, 1)
			}
			leverage := 0.65 + 0.70*(0.5-grabFracY)
			targetRoll := math.Tanh(d.velX/1050.0) * 5.2 * leverage
			targetYaw := math.Tanh(d.velX/1350.0) * -4.6
			targetPitch := math.Tanh(d.velY/1350.0) * 3.8

			if d.rollZ.step(targetRoll, 17, 0.62, dt, 0.015) {
				animating = true
			}
			if d.yawY.step(targetYaw, 16, 0.66, dt, 0.015) {
				animating = true
			}
			if d.pitch.step(targetPitch, 16, 0.66, dt, 0.015) {
				animating = true
			}
			// Keep decaying velocity if pointer holds still while dragging.
			if dt > 0 && (math.Abs(d.velX) > 2 || math.Abs(d.velY) > 2) {
				decay := math.Exp(-min(dt, 0.05) * 18)
				d.velX *= decay
				d.velY *= decay
				animating = true
			}
		}
	} else if d.landing {
		if justReleased {
			// Hold the card right at its release point on the hand-off frame.
			animating = true
		} else if !d.landTargetSeen {
			// Task was filtered out, deleted, or project switched mid-flight.
			d.cancelLanding()
		} else if !d.landTargetReady {
			// Waiting for the newly moved card's first layout bounds.
			animating = true
		} else {
			tx, ty, tw := float64(d.landTarget.X), float64(d.landTarget.Y), float64(d.landTarget.W)
			mX := d.posX.step(tx, 18.5, 0.82, dt, 0.35)
			mY := d.posY.step(ty, 18.5, 0.82, dt, 0.35)
			mW := d.width.step(tw, 20, 0.88, dt, 0.35)
			mL := d.lift.step(0, 19.5, 0.86, dt, 0.004)
			mR := d.rollZ.step(0, 18, 0.70, dt, 0.02)
			mY3 := d.yawY.step(0, 18, 0.72, dt, 0.02)
			mP3 := d.pitch.step(0, 18, 0.72, dt, 0.02)
			mT := d.cardTint.step(0, 16, 0.88, dt, 0.005)

			// Trigger semantic touchdown arrival halo as the card nears home.
			dist := math.Hypot(d.posX.val-tx, d.posY.val-ty)
			if d.didMove && !d.touchdownOn && (dist < 42 || d.lift.val < 0.35) {
				d.touchdownOn = true
				d.touchdownStart = now
			}
			touchMoving := false
			if d.touchdownOn {
				if now.Sub(d.touchdownStart) < 300*time.Millisecond {
					touchMoving = true
				}
			}

			if mX || mY || mW || mL || mR || mY3 || mP3 || mT || touchMoving {
				animating = true
			} else {
				d.cancelLanding()
			}
		}
	}

	if animating {
		c.AnimationFrame()
	}
}

func (d *boardDragState) touchdownProgress(now time.Time) float32 {
	if !d.touchdownOn {
		return -1
	}
	p := float32(now.Sub(d.touchdownStart).Seconds() / 0.30)
	if p < 0 || p >= 1 {
		return -1
	}
	return p
}

// paintSourceRecess draws the calm indented cradle where the dragged card
// lifted out of, replacing the old washed-out 0.55-opacity duplicate.
func paintSourceRecess(p *ui.Painter, tk *uiTokens, r ui.Rect, accent ui.Color, lift float32, hoveringHome bool) {
	if lift <= 0.01 || r.W <= 0 || r.H <= 0 {
		return
	}
	a := clamp32(lift, 0, 1)
	const radius = float32(16)
	baseFill := pick(tk.Dark, ui.RGBA(255, 255, 255, 0.032*a), ui.RGBA(15, 23, 42, 0.032*a))
	if hoveringHome {
		baseFill = accent.Alpha(pick(tk.Dark, 0.09*a, 0.055*a))
	}
	p.Fill(r, baseFill, radius)

	// Soft top inner-shadow gradient so the slot reads as a subtle recessed tray.
	p.Clip(r, radius, func() {
		topShade := ui.Rect{X: r.X, Y: r.Y, W: r.W, H: min(14, r.H*0.35)}
		p.FillGradient(topShade, ui.LinearGradient{
			From:  ui.RGBA(0, 0, 0, pick(tk.Dark, 0.16*a, 0.045*a)),
			To:    ui.Transparent,
			Angle: 180,
		}, 0)
	})

	borderColor := pick(tk.Dark, ui.RGBA(255, 255, 255, 0.14*a), ui.RGBA(15, 23, 42, 0.12*a))
	if hoveringHome {
		borderColor = accent.Alpha(pick(tk.Dark, 0.45*a, 0.38*a))
	}
	p.StrokeDashed(r, borderColor, radius, 1.25)
}

// paintColumnAuraFill paints a subtle semantic mist + pointer-tracking radial
// spotlight behind the cards inside a hovered target column.
func paintColumnAuraFill(p *ui.Painter, tk *uiTokens, r ui.Rect, accent ui.Color, glow, pointerWinY float32) {
	if glow <= 0.005 || r.W <= 0 || r.H <= 0 {
		return
	}
	g := clamp32(glow, 0, 1)
	const radius = float32(24)
	p.Clip(r, radius, func() {
		topAlpha := pick(tk.Dark, float32(0.12), 0.068) * g
		midAlpha := pick(tk.Dark, float32(0.04), 0.022) * g
		p.FillGradient(r, ui.LinearGradient{
			Angle: 180,
			Oklab: true,
			Stops: []ui.GradientStop{
				{Color: accent.Alpha(topAlpha), At: 0},
				{Color: accent.Alpha(midAlpha), At: 0.50},
				{Color: accent.Alpha(0), At: 0.84},
			},
		}, radius)

		// Soft ambient spotlight gently tracking the dragged card vertically.
		cy := float32(0.35)
		if r.H > 0 && pointerWinY > 0 {
			cy = clamp32((pointerWinY-r.Y)/r.H, 0.08, 0.78)
		}
		spotAlpha := pick(tk.Dark, float32(0.14), 0.08) * g
		p.FillRadialGradient(r, ui.RadialGradient{
			Center: ui.Point{X: 0.5, Y: cy},
			Radius: max(r.W*0.85, 160),
			Oklab:  true,
			Stops: []ui.GradientStop{
				{Color: accent.Alpha(spotAlpha), At: 0},
				{Color: accent.Alpha(spotAlpha * 0.32), At: 0.45},
				{Color: accent.Alpha(0), At: 1},
			},
		}, radius)
	})
}

// paintColumnAuraBorder paints a luminous hairline perimeter around a hovered
// target column.
func paintColumnAuraBorder(p *ui.Painter, tk *uiTokens, r ui.Rect, accent ui.Color, glow float32) {
	if glow <= 0.005 || r.W <= 0 || r.H <= 0 {
		return
	}
	g := clamp32(glow, 0, 1)
	p.Stroke(r, accent.Alpha(pick(tk.Dark, float32(0.40), 0.28)*g), 24, 1.5)
}

// boardInsertionLineY returns the target window Y for the insertion beam.
func boardInsertionLineY(r ui.Rect, cardEls []ui.Element, slot int) float32 {
	if len(cardEls) == 0 {
		return r.Y + 12
	}
	var lineY float32
	switch {
	case slot <= 0:
		lineY = cardEls[0].Bounds().Y - 8
	case slot >= len(cardEls):
		b := cardEls[len(cardEls)-1].Bounds()
		lineY = b.Y + b.H + 8
	default:
		prev, next := cardEls[slot-1].Bounds(), cardEls[slot].Bounds()
		lineY = (prev.Y + prev.H + next.Y) / 2
	}
	return max(r.Y+6, min(r.Y+r.H-6, lineY))
}

// paintBoardInsertionBeam draws a gliding, luminous fiber-optic insertion
// ribbon between cards or a serene glass cradle for an empty column.
func paintBoardInsertionBeam(p *ui.Painter, tk *uiTokens, accent ui.Color, r ui.Rect, cardEls []ui.Element, lineY, vis, dragCardH float32) {
	if vis <= 0.005 || r.W <= 0 || r.H <= 0 {
		return
	}
	v := clamp32(vis, 0, 1)
	p.Clip(r, 0, func() {
		x, w := r.X+4, max(r.W-8, 40)
		if len(cardEls) == 0 {
			cradleH := clamp32(dragCardH, 76, 124)
			scale := 0.94 + 0.06*v
			cw, ch := w*scale, cradleH*scale
			sr := ui.Rect{
				X: x + (w-cw)/2,
				Y: r.Y + 10 + (cradleH-ch)/2,
				W: cw,
				H: ch,
			}
			p.FillRadialGradient(sr, ui.RadialGradient{
				Center: ui.Point{X: 0.5, Y: 0.5},
				Radius: max(cw*0.65, 90),
				Oklab:  true,
				Stops: []ui.GradientStop{
					{Color: accent.Alpha(pick(tk.Dark, float32(0.16), 0.10) * v), At: 0},
					{Color: accent.Alpha(pick(tk.Dark, float32(0.05), 0.03) * v), At: 1},
				},
			}, 16)
			p.StrokeDashed(sr, accent.Alpha(pick(tk.Dark, float32(0.62), 0.48)*v), 16, 1.5)
			return
		}
		if b0 := cardEls[0].Bounds(); b0.W > 0 {
			x, w = b0.X, b0.W
		}
		y := max(r.Y+6, min(r.Y+r.H-6, lineY))

		// Beam blooms gracefully outward from the center as visibility rises.
		bw := w * (0.38 + 0.62*v)
		bx := x + (w-bw)/2

		// Soft diffused halo behind the filament.
		halo := ui.Rect{X: bx, Y: y - 9, W: bw, H: 18}
		p.FillRadialGradient(halo, ui.RadialGradient{
			Center: ui.Point{X: 0.5, Y: 0.5},
			Radius: max(bw*0.55, 60),
			Oklab:  true,
			Stops: []ui.GradientStop{
				{Color: accent.Alpha(pick(tk.Dark, float32(0.30), 0.19) * v), At: 0},
				{Color: accent.Alpha(pick(tk.Dark, float32(0.10), 0.06) * v), At: 0.55},
				{Color: accent.Alpha(0), At: 1},
			},
		}, 9)

		// Feathered luminous filament with a bright pearlescent core.
		core := accent.Mix(ui.RGB(255, 255, 255), pick(tk.Dark, float32(0.36), 0.18))
		beam := ui.Rect{X: bx + 2, Y: y - 1.25, W: max(bw-4, 0), H: 2.5}
		p.FillGradient(beam, ui.LinearGradient{
			Angle: 90,
			Oklab: true,
			Stops: []ui.GradientStop{
				{Color: accent.Alpha(0), At: 0},
				{Color: accent.Alpha(0.72 * v), At: 0.10},
				{Color: core.Alpha(0.96 * v), At: 0.50},
				{Color: accent.Alpha(0.72 * v), At: 0.90},
				{Color: accent.Alpha(0), At: 1},
			},
		}, 1.25)

		// Delicate luminous anchor pips at both ends.
		pipR := float32(2.5) * (0.5 + 0.5*v)
		pipHalo := pipR * 2.2
		for _, cx := range []float32{bx + 6, bx + bw - 6} {
			p.Fill(ui.Rect{X: cx - pipHalo, Y: y - pipHalo, W: pipHalo * 2, H: pipHalo * 2}, accent.Alpha(0.18*v), pipHalo)
			p.Fill(ui.Rect{X: cx - pipR, Y: y - pipR, W: pipR * 2, H: pipR * 2}, core.Alpha(0.92*v), pipR)
		}
	})
}

// renderDragOverlay renders the crisp, tactile, 3D-tilted, shadowed floating
// card in a top-level overlay during drag and velocity-inheriting spring landing.
func (w *Workbench) renderDragOverlay(c *ui.Context, tk *uiTokens, d *boardDragState) {
	if (!d.active && !d.landing) || d.taskID == "" || d.width.val <= 0 {
		return
	}
	now := c.Now()
	lift := clamp32(float32(d.lift.val), 0, 1.35)
	liftClamped := clamp32(lift, 0, 1)
	rollZ := float32(d.rollZ.val)
	yawY := float32(d.yawY.val)
	pitchX := float32(d.pitch.val)
	tint := clamp32(float32(d.cardTint.val), 0, 1)
	reduced := c.Preferences().ReduceMotion

	scale := float32(1)
	liftY := float32(0)
	if !reduced {
		scale = 1 + 0.036*lift
		liftY = -4.0 * lift
	}

	x := float32(d.posX.val)
	y := float32(d.posY.val) + liftY
	cardW := float32(d.width.val)

	// Anchor transform softly near the user's grab point so the card blooms and
	// pivots naturally beneath the fingertips.
	ox, oy := float32(0.5), float32(0.5)
	if d.cardW > 0 && d.cardH > 0 {
		ox = 0.5 + (clamp32(d.press.X/d.cardW, 0.2, 0.8)-0.5)*0.55
		oy = 0.5 + (clamp32(d.press.Y/d.cardH, 0.2, 0.8)-0.5)*0.55
	}

	accentCol := d.lastAccentCol
	if d.landing {
		accentCol = d.landStatus
	}
	accent := boardColumnAccent(tk, accentCol)
	touchProg := d.touchdownProgress(now)

	// Effective display status for title color during landing into Done / non-Done.
	displayStatus := d.task.Status
	if d.landing {
		displayStatus = d.landStatus
	}

	ui.Overlay(c, func() {
		stage := motionDecoration(c.Key("board-drag-overlay")).Absolute().Top(0).Left(0).Right(0).Bottom(0)
		stage.Children(func() {
			cardBg := tk.BgElevated
			if tk.Dark && liftClamped > 0.01 {
				// Gently brighten lifted dark cards so they separate sculpted from the lane.
				cardBg = tk.BgElevated.Mix(ui.RGB(42, 42, 46), liftClamped)
			}
			card := ui.Column(c.Key("board-drag-card")).
				IgnoreInput(true).PassThrough().AccessHidden(true).
				Absolute().Left(x).Top(y).Width(cardW).
				Padding(20).Gap(12).Radius(16).Background(cardBg).
				TransformOrigin(ox, oy)

			if !reduced && (scale != 1 || rollZ != 0 || yawY != 0 || pitchX != 0) {
				tr := ui.Scaling(scale, scale)
				if rollZ != 0 {
					tr = tr.Then(ui.Rotation(rollZ))
				}
				if yawY != 0 {
					tr = tr.Then(ui.RotationY(yawY))
				}
				if pitchX != 0 {
					tr = tr.Then(ui.RotationX(pitchX))
				}
				if yawY != 0 || pitchX != 0 {
					tr = tr.Then(ui.Perspective(1100))
				}
				card.Transform(tr)
			}

			// Multi-layered studio shadow that responds dynamically to elevation and tilt.
			if liftClamped > 0.01 {
				shX := -rollZ * 1.15
				shY := pitchX * 0.75
				ambAlpha := pick(tk.Dark, float32(0.46), 0.11) * liftClamped
				midAlpha := pick(tk.Dark, float32(0.36), 0.10) * liftClamped
				crispAlpha := pick(tk.Dark, float32(0.28), 0.06) * liftClamped
				shadowInk := pick(tk.Dark, ui.RGB(0, 0, 0), ui.RGB(15, 23, 42))

				card.Shadow(shX*1.3, 22*liftClamped+shY, 44*liftClamped, -2*liftClamped, shadowInk.Alpha(ambAlpha)).
					Shadow(shX*0.7, 10*liftClamped+shY*0.5, 18*liftClamped, -1*liftClamped, shadowInk.Alpha(midAlpha)).
					Shadow(0, 2*liftClamped, 6*liftClamped, 0, shadowInk.Alpha(crispAlpha))

				// Whisper-soft colored ambient bounce glow from the hovered target column.
				if tint > 0.02 {
					card.Shadow(0, 12*liftClamped, 28*liftClamped, -4*liftClamped, accent.Alpha(pick(tk.Dark, float32(0.24), 0.13)*liftClamped*tint))
				}
			}

			if d.selected {
				card.InsetShadow(0, 0, 0, 2, tk.Primary)
			}

			card.DrawOver(func(p *ui.Painter, r ui.Rect) {
				if r.W <= 0 || r.H <= 0 {
					return
				}
				const radius = float32(16)

				// 1. Tilt-reactive porcelain/glass specular sheen across the surface.
				if liftClamped > 0.02 {
					p.Clip(r, radius, func() {
						sheenAngle := 128 + rollZ*3.5 - yawY*2.5
						peak := pick(tk.Dark, float32(0.13), 0.42) * liftClamped
						mid := pick(tk.Dark, float32(0.03), 0.12) * liftClamped
						p.FillGradient(r, ui.LinearGradient{
							Angle: sheenAngle,
							Stops: []ui.GradientStop{
								{Color: ui.RGBA(255, 255, 255, peak), At: 0},
								{Color: ui.RGBA(255, 255, 255, mid), At: 0.36},
								{Color: ui.RGBA(255, 255, 255, 0), At: 0.68},
							},
						}, radius)

						// Crisp top-edge catchlight.
						topGlow := ui.Rect{X: r.X + 12, Y: r.Y, W: max(r.W-24, 0), H: 1.5}
						p.FillGradient(topGlow, ui.LinearGradient{
							Angle: 90,
							Stops: []ui.GradientStop{
								{Color: ui.RGBA(255, 255, 255, 0), At: 0},
								{Color: ui.RGBA(255, 255, 255, pick(tk.Dark, float32(0.24), 0.85)*liftClamped), At: 0.5},
								{Color: ui.RGBA(255, 255, 255, 0), At: 1},
							},
						}, 1)
					})

					// 2. Luminous hairline perimeter rim, subtly tinted by hovered column.
					baseRim := pick(tk.Dark, ui.RGBA(255, 255, 255, 0.16*liftClamped), ui.RGBA(15, 23, 42, 0.08*liftClamped))
					if tint > 0.02 {
						accentRim := accent.Alpha(pick(tk.Dark, float32(0.56), 0.38) * liftClamped)
						baseRim = baseRim.Mix(accentRim, tint)
					}
					p.Stroke(r, baseRim, radius, 1)
				}

				// 3. Touchdown arrival pulse when settling into a new column/slot.
				if touchProg >= 0 && touchProg < 1 {
					env := float32(math.Sin(math.Pi*float64(touchProg))) * (1 - 0.35*touchProg)
					expand := 4.5 * ui.EaseOut(touchProg)
					halo := ui.Rect{
						X: r.X - expand,
						Y: r.Y - expand,
						W: r.W + 2*expand,
						H: r.H + 2*expand,
					}
					p.Stroke(halo, accent.Alpha(pick(tk.Dark, float32(0.54), 0.40)*env), radius+expand, 1.5)
					p.Fill(r, accent.Alpha(pick(tk.Dark, float32(0.09), 0.05)*env), radius)
				}
			})

			card.Children(func() {
				w.renderTaskCardVisualBody(c, tk, d.task, displayStatus)
			})
		})
	})
}

// renderTaskCardVisualBody renders the pure visual interior of a task card
// (matching renderTaskCard pixel-for-pixel without interactive handlers).
func (w *Workbench) renderTaskCardVisualBody(c *ui.Context, tk *uiTokens, t model.Task, displayStatus model.Status) {
	ui.Text(c, t.Title).FontSize(14).FontWeight(600).TextColor(pick(displayStatus == model.Done, tk.TextSecondary, tk.Text))
	uiRow(c, 6, func() {
		pLabel, pFg, pBg, _ := priorityPillSpec(tk, t.Priority)
		ui.Row(c).Height(24).PaddingX(8).Gap(4).Radius(8).AlignItems(ui.Center).Background(pBg).TextColor(pFg).FontSize(13).FontWeight(500).
			Border(1, ui.Transparent).Children(func() {
			ui.Text(c, pLabel).SingleLine()
			ui.Icon(c, iconChevronDown()).FontSize(10).TextColor(pFg.Alpha(0.75))
		})
		for _, tag := range t.Tags {
			uiTag(c.Key("drag-tag-"+tag), "#"+tag, tagProps{Size: sizeSmall, Variant: tagOutlined})
		}
	}).Wrap().AlignSelf(ui.Stretch)

	dueTrimmed := strings.TrimSpace(t.DueDate)
	atts := w.taskAttachments[t.ID]
	if dueTrimmed != "" || len(t.Subtasks) > 0 || len(atts) > 0 {
		metaItem := func(svg *ui.SVG, text string) {
			uiRow(c, 4, func() {
				ui.Icon(c, svg).FontSize(12).TextColor(tk.TextTertiary)
				ui.Text(c, text).FontSize(11).FontFeatures("tnum").TextColor(tk.TextSecondary).SingleLine()
			})
		}
		uiRow(c, 12, func() {
			if dueTrimmed != "" {
				metaItem(iconCalendar(), dueTrimmed)
			}
			if len(t.Subtasks) > 0 {
				done := 0
				for _, st := range t.Subtasks {
					if st.Done {
						done++
					}
				}
				metaItem(iconSquareCheckBig(), strconv.Itoa(done)+"/"+strconv.Itoa(len(t.Subtasks)))
			}
			if len(atts) > 0 {
				metaItem(iconPaperclip(), strconv.Itoa(len(atts)))
			}
		}).Wrap().AlignSelf(ui.Stretch).Padding(4, 0, 0, 0)
	}
}

func clamp32(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clamp64(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
