package frontend

import (
	"math"
	"math/rand/v2"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// themeSweepDir enumerates the 8 cardinal and diagonal sweep origins.
type themeSweepDir int

const (
	themeSweepFromTop themeSweepDir = iota
	themeSweepFromBottom
	themeSweepFromLeft
	themeSweepFromRight
	themeSweepFromTopLeft
	themeSweepFromTopRight
	themeSweepFromBottomLeft
	themeSweepFromBottomRight
	themeSweepDirCount
)

const (
	themeSweepDuration   = 980 * time.Millisecond
	themeSweepPeek       = float32(0.08)
	themeSweepTight      = float32(28.0)
	themeSweepCurve      = float32(0.12)
	themeSweepSoft       = float32(1.2)
	themeSweepAlpha      = float32(1.1)
	themeSweepBrightness = float32(1.15)
	themeSweepSwell      = float32(0.15)
	themeSweepDusk       = float32(0.09)
	invSqrt2             = float32(math.Sqrt2 / 2)
)

// Cosine iridescent palettes adapted from liquidglass.onemorethink.dev's
// glass-sweep theme transition: warm twilight rose/violet/gold for entering
// dark mode and fresh sky/cyan dawn iridescence for entering light mode.
type themeSweepPalette struct {
	a, b, c, d [3]float32
}

var (
	themeSweepDarkPalette = themeSweepPalette{
		a: [3]float32{0.6845, 0.4668, 0.5485},
		b: [3]float32{0.3523, 0.3275, 0.4449},
		c: [3]float32{0.5, 0.5, 0.5},
		d: [3]float32{0.8777, 0.2144, 0.5250},
	}
	themeSweepLightPalette = themeSweepPalette{
		a: [3]float32{0.2145, 0.5587, 0.8347},
		b: [3]float32{0.2580, 0.2285, 0.1730},
		c: [3]float32{0.5, 0.5, 0.5},
		d: [3]float32{0.3511, 0.9302, 0.6401},
	}
)

// travelVector returns the unit propagation vector (ux, uy) in DIP space
// pointing from the sweep's entry edge/corner toward the opposite side.
func (d themeSweepDir) travelVector() (float32, float32) {
	switch d {
	case themeSweepFromTop:
		return 0, 1
	case themeSweepFromBottom:
		return 0, -1
	case themeSweepFromLeft:
		return 1, 0
	case themeSweepFromRight:
		return -1, 0
	case themeSweepFromTopLeft:
		return invSqrt2, invSqrt2
	case themeSweepFromTopRight:
		return -invSqrt2, invSqrt2
	case themeSweepFromBottomLeft:
		return invSqrt2, -invSqrt2
	case themeSweepFromBottomRight:
		return -invSqrt2, -invSqrt2
	default:
		return 0, 1
	}
}

func themeSweepTravelBounds() (start, end float32) {
	start = -0.20
	tail := float32(math.Sqrt(4.6 / float64(themeSweepTight)))
	if tail < 0.20 {
		tail = 0.20
	}
	end = 1.0 + tail + themeSweepCurve
	return start, end
}

func themeSweepEase(raw float32) float32 {
	c := min(max(raw, 0), 1)
	return themeSweepPeek + (1-themeSweepPeek)*(1-float32(math.Pow(float64(1-c), 2.4)))
}

// themeSweepSignedDist computes the normalized parabolic signed distance d for
// point (x, y) in a (w, h) viewport. d > 0 is ahead of the crest (old theme),
// d < 0 is behind the crest (new theme).
func themeSweepSignedDist(dir themeSweepDir, x, y, w, h, eased float32) (d, axis, cross float32) {
	ux, uy := dir.travelVector()
	vx, vy := -uy, ux
	rx, ry := x-w*0.5, y-h*0.5
	halfAlong := 0.5 * (abs32(ux)*w + abs32(uy)*h)
	halfCross := 0.5 * (abs32(vx)*w + abs32(vy)*h)
	if halfAlong < 1 {
		halfAlong = 1
	}
	if halfCross < 1 {
		halfCross = 1
	}
	axis = (rx*ux + ry*uy + halfAlong) / (2 * halfAlong)
	cross = min(max((rx*vx+ry*vy)/halfCross, -1), 1)

	start, end := themeSweepTravelBounds()
	wavePos := start + eased*(end-start)
	d = axis - wavePos + themeSweepCurve*cross*cross
	aspect := halfAlong / halfCross
	bend := 2 * themeSweepCurve * cross * aspect
	d /= float32(math.Sqrt(float64(1 + bend*bend)))
	return d, axis, cross
}

const themeSweepShaderSource = `package main

var (
	Dir        vec2
	Progress   float
	Raw        float
	Time       float
	Hue        float
	Travel     vec2
	Tight      float
	Curve      float
	Soft       float
	Alpha      float
	Brightness float
	Swell      float
	Dusk       float
	PalA       vec3
	PalB       vec3
	PalC       vec3
	PalD       vec3
)

const pi = 3.14159265359

func pal(t float) vec3 {
	return PalA + PalB*cos(2.0*pi*(PalC*t+PalD))
}

func sampleOld(p vec2, size vec2) vec4 {
	imgSz := image0Size()
	uv := clamp(p/size, vec2(0.0), vec2(1.0))
	px := clamp(uv*imgSz, vec2(0.5), max(imgSz-vec2(0.5), vec2(0.5)))
	return image0Sample(px)
}

func sampleNew(p vec2, size vec2) vec4 {
	pad := 0.5 / max(pixelScale(), 1.0)
	clamped := clamp(p, vec2(pad), max(size-vec2(pad), vec2(pad)))
	return backdropSample(clamped)
}

func Fragment(dst vec4, pos vec2) vec4 {
	size := max(rectSize(), vec2(1.0))
	u := Dir
	v := vec2(-u.y, u.x)
	rel := pos - size*0.5
	halfAlong := max(0.5*(abs(u.x)*size.x+abs(u.y)*size.y), 1.0)
	halfCross := max(0.5*(abs(v.x)*size.x+abs(v.y)*size.y), 1.0)

	axis := (dot(rel, u) + halfAlong) / (2.0 * halfAlong)
	cross := clamp(dot(rel, v)/halfCross, -1.0, 1.0)

	wavePos := Travel.x + Progress*(Travel.y-Travel.x)
	d := axis - wavePos + Curve*cross*cross
	aspect := halfAlong / halfCross
	bend := 2.0 * Curve * cross * aspect
	d /= sqrt(1.0 + bend*bend)

	feather := 0.5 * Soft / sqrt(max(Tight, 1.0))
	reveal := 1.0 - smoothstep(-feather, feather, d)

	band := exp(-d * d * Tight)
	slope := -2.0 * d * Tight * band
	behind := max(-d, 0.0)
	trail := smoothstep(0.0, 0.08, behind) * (1.0 - smoothstep(0.12, 0.65, behind)) * 0.10
	halo := exp(-d*d*2.5) * 0.05 * 4.0 * Progress * (1.0 - Progress)
	intensity := clamp(max(band, trail)+halo*(1.0-band), 0.0, 1.0)

	envelope := pow(clamp(1.0-Raw, 0.0, 1.0), 1.2)
	entry := mix(0.2, 1.0, clamp(4.0*Progress*(1.0-Progress), 0.0, 1.0))
	effAlpha := Alpha * envelope * entry

	// Outside the old region and outside the visible liquid-glass band, leave
	// the live new-theme window untouched.
	if reveal >= 0.999 && intensity*effAlpha <= 0.001 {
		return vec4(0.0)
	}

	// Well ahead of the wave crest, show the captured old theme directly with
	// only the subtle dusk tint, skipping backdrop/refraction/prism lighting.
	if reveal <= 0.001 && intensity*effAlpha <= 0.001 {
		oldCol := sampleOld(pos, size)
		duskAmt := Dusk * entry * envelope
		if duskAmt > 0.001 {
			return vec4(oldCol.rgb*(1.0-duskAmt), oldCol.a)
		}
		return oldCol
	}

	// Subtle normal refraction and micro-chromatic dispersion across the crest.
	refractAmt := clamp(slope*0.24, -1.2, 1.2) * entry * envelope
	refractOff := u * (refractAmt * 4.0)
	splitOff := u * (1.35 * band * entry * envelope)

	oldG := sampleOld(pos+refractOff, size)
	newG := sampleNew(pos+refractOff, size)
	base := mix(oldG, newG, reveal)

	if band*entry*envelope > 0.01 {
		oldR := sampleOld(pos+refractOff+splitOff, size)
		newR := sampleNew(pos+refractOff+splitOff, size)
		oldB := sampleOld(pos+refractOff-splitOff, size)
		newB := sampleNew(pos+refractOff-splitOff, size)
		r := mix(oldR.r, newR.r, reveal)
		b := mix(oldB.b, newB.b, reveal)
		base = vec4(r, base.g, b, base.a)
	}

	// Subtle dusk dimming just ahead of the approaching glass wave.
	duskAmt := Dusk * (1.0 - reveal) * entry * envelope
	if duskAmt > 0.001 {
		base = vec4(base.rgb*(1.0-duskAmt), base.a)
	}

	// Iridescent prism band with 3D crest normal, Fresnel rim, and specular sheen.
	N := normalize(vec3(0.0, -slope*0.18, 1.0))
	ripple := sin(cross*12.0+axis*3.0+Time*0.40) * 0.015
	t := N.y*0.08 + axis*0.90 + cross*0.16 + ripple + Hue + Time*0.04
	near := 0.18
	col := (pal(t)*0.50 + pal(t-near)*0.25 + pal(t+near)*0.25) * Brightness

	H := normalize(normalize(vec3(0.35, 0.55, 0.9)) + vec3(0.0, 0.0, 1.0))
	fresnel := pow(1.0-clamp(N.z, 0.0, 1.0), 3.0)
	spec := pow(clamp(dot(N, H), 0.0, 1.0), 80.0)

	bodyA := clamp(intensity*effAlpha, 0.0, 1.0)
	high := band * effAlpha * Swell
	emit := (col*fresnel*0.55 + vec3(spec)*1.1) * high
	bandA := clamp(bodyA+(fresnel*0.4+spec*0.9)*high, 0.0, 1.0)
	bandRGB := clamp(col*bodyA+emit, vec3(0.0), vec3(1.0))

	outRGB := bandRGB + base.rgb*(1.0-bandA)
	outA := clamp(bandA+base.a*(1.0-bandA), 0.0, 1.0)
	return vec4(clamp(outRGB, vec3(0.0), vec3(outA)), outA)
}
`

type compiledThemeSweepShader struct {
	sh          *shader.Shader
	uDir        shader.Uniform
	uProgress   shader.Uniform
	uRaw        shader.Uniform
	uTime       shader.Uniform
	uHue        shader.Uniform
	uTravel     shader.Uniform
	uTight      shader.Uniform
	uCurve      shader.Uniform
	uSoft       shader.Uniform
	uAlpha      shader.Uniform
	uBrightness shader.Uniform
	uSwell      shader.Uniform
	uDusk       shader.Uniform
	uPalA       shader.Uniform
	uPalB       shader.Uniform
	uPalC       shader.Uniform
	uPalD       shader.Uniform
}

var themeSweepShaderOnce = sync.OnceValue(func() *compiledThemeSweepShader {
	s := shader.MustCompile(themeSweepShaderSource)
	return &compiledThemeSweepShader{
		sh:          s,
		uDir:        s.Uniform("Dir"),
		uProgress:   s.Uniform("Progress"),
		uRaw:        s.Uniform("Raw"),
		uTime:       s.Uniform("Time"),
		uHue:        s.Uniform("Hue"),
		uTravel:     s.Uniform("Travel"),
		uTight:      s.Uniform("Tight"),
		uCurve:      s.Uniform("Curve"),
		uSoft:       s.Uniform("Soft"),
		uAlpha:      s.Uniform("Alpha"),
		uBrightness: s.Uniform("Brightness"),
		uSwell:      s.Uniform("Swell"),
		uDusk:       s.Uniform("Dusk"),
		uPalA:       s.Uniform("PalA"),
		uPalB:       s.Uniform("PalB"),
		uPalC:       s.Uniform("PalC"),
		uPalD:       s.Uniform("PalD"),
	}
})

type themeSweepPhase uint8

const (
	themeSweepIdle themeSweepPhase = iota
	themeSweepCapture
	themeSweepRunning
)

// themeSweepState orchestrates a 1-frame GPU capture of the departing theme
// followed by an 8-direction liquid-glass shader sweep over the live new theme.
type themeSweepState struct {
	initialized bool
	lastDark    bool

	phase          themeSweepPhase
	fromDark       bool
	toDark         bool
	dir            themeSweepDir
	hasLastDir     bool
	lastDir        themeSweepDir
	hue            float32
	startTime      time.Time
	frozenProgress float32
	frozenRaw      float32
	frozenTime     float32
	frozenDir      themeSweepDir
	frozenHue      float32
	frozenToDark   bool
	hasFrozenSweep bool

	// Double-buffered canvases allow capturing an interrupted sweep cleanly
	// without reading and writing the same GPU canvas in a single frame.
	activeSnap  *ui.Canvas
	scratchSnap *ui.Canvas
	snapW       float32
	snapH       float32
	snapScale   float32

	values *shader.Values

	// Optional test hooks (nil/zero uses production defaults).
	duration  time.Duration
	randIntN  func(n int) int
	randFloat func() float32
}

func (s *themeSweepState) sweepDuration() time.Duration {
	if s.duration > 0 {
		return s.duration
	}
	return themeSweepDuration
}

func (s *themeSweepState) pickDirection() themeSweepDir {
	intN := s.randIntN
	if intN == nil {
		intN = rand.IntN
	}
	var chosen themeSweepDir
	if !s.hasLastDir {
		chosen = themeSweepDir(intN(int(themeSweepDirCount)))
	} else {
		n := intN(int(themeSweepDirCount) - 1)
		chosen = themeSweepDir(n)
		if chosen >= s.lastDir {
			chosen++
		}
	}
	s.lastDir = chosen
	s.hasLastDir = true
	return chosen
}

func (s *themeSweepState) pickHue() float32 {
	if s.randFloat != nil {
		return s.randFloat() * 0.4
	}
	return rand.Float32() * 0.4
}

func (s *themeSweepState) reset() {
	s.phase = themeSweepIdle
	s.hasFrozenSweep = false
	s.snapW, s.snapH, s.snapScale = 0, 0, 0
}

// prepare resolves which visual dark mode should be built on this frame.
// During the 1-frame capture phase it keeps the departing theme active so the
// GPU snapshot matches what was just on screen; on all subsequent frames the
// live UI renders in the new theme underneath the liquid-glass sweep overlay.
func (s *themeSweepState) prepare(c *ui.Context, targetDark bool) (visualDark bool) {
	if !s.initialized {
		s.initialized = true
		s.lastDark = targetDark
		return targetDark
	}
	if c.Preferences().ReduceMotion {
		s.lastDark = targetDark
		s.reset()
		return targetDark
	}

	switch s.phase {
	case themeSweepIdle:
		if targetDark != s.lastDark {
			s.fromDark = s.lastDark
			s.toDark = targetDark
			s.hasFrozenSweep = false
			s.phase = themeSweepCapture
			// Request a full view rebuild on the next VSync (not merely a
			// painter-only repaint, which would skip View and re-run capture).
			c.AnimationFrame()
			return s.fromDark
		}
		return targetDark

	case themeSweepCapture:
		// If the target reverted before capture ran, cancel cleanly.
		if targetDark == s.fromDark && !s.hasFrozenSweep {
			s.lastDark = targetDark
			s.reset()
			return targetDark
		}
		s.toDark = targetDark
		c.AnimationFrame()
		return s.fromDark

	case themeSweepRunning:
		if targetDark != s.toDark {
			// Mid-sweep interruption: freeze the current composite for 1
			// capture frame so the reverse sweep starts smoothly from what is
			// currently on screen without flashing.
			now := c.Now()
			raw := float32(now.Sub(s.startTime)) / float32(s.sweepDuration())
			s.frozenRaw = min(max(raw, 0), 1)
			s.frozenProgress = themeSweepEase(s.frozenRaw)
			s.frozenTime = float32(max(now.Sub(s.startTime), 0).Seconds())
			s.frozenDir = s.dir
			s.frozenHue = s.hue
			s.frozenToDark = s.toDark
			s.hasFrozenSweep = s.activeSnap != nil
			s.fromDark = s.toDark
			s.toDark = targetDark
			s.phase = themeSweepCapture
			c.AnimationFrame()
			return s.fromDark
		}
		return s.toDark
	}
	return targetDark
}

// attachCapture attaches the 1-frame GPU capture effect onto root during the
// capture phase.
func (s *themeSweepState) attachCapture(root ui.Element) {
	if s.phase != themeSweepCapture {
		return
	}
	root.Effect(&themeSweepCaptureEffect{state: s})
}

// renderOverlay draws the sweeping liquid-glass overlay (or frozen interrupted
// composite during an interruption capture frame) as a non-interactive top
// layer inside root.
func (s *themeSweepState) renderOverlay(c *ui.Context) {
	switch s.phase {
	case themeSweepRunning:
		if s.activeSnap == nil {
			s.lastDark = s.toDark
			s.reset()
			return
		}
		now := c.Now()
		elapsed := now.Sub(s.startTime)
		if elapsed < 0 {
			elapsed = 0
		}
		raw := float32(elapsed) / float32(s.sweepDuration())
		if raw >= 1 {
			s.lastDark = s.toDark
			s.reset()
			return
		}
		c.AnimationFrame()
		eased := themeSweepEase(raw)
		tSec := float32(elapsed.Seconds())
		s.drawSweepBox(c, s.dir, s.hue, s.toDark, raw, eased, tSec, true)

	case themeSweepCapture:
		// When interrupting a running sweep, keep painting the frozen previous
		// sweep inside root during this 1 capture frame so root's Effect
		// captures the exact blended pixels currently visible.
		if s.hasFrozenSweep && s.activeSnap != nil {
			s.drawSweepBox(c, s.frozenDir, s.frozenHue, s.frozenToDark, s.frozenRaw, s.frozenProgress, s.frozenTime, false)
		}
	}
}

func (s *themeSweepState) drawSweepBox(c *ui.Context, dir themeSweepDir, hue float32, toDark bool, raw, eased, tSec float32, checkResize bool) {
	motionDecoration(c.Key("theme-sweep-overlay")).Absolute().Fill().ZIndex(1000).Draw(func(p *ui.Painter, r ui.Rect) {
		if s.activeSnap == nil || r.W <= 0 || r.H <= 0 {
			return
		}
		if checkResize && (abs32(r.W-s.snapW) > 1 || abs32(r.H-s.snapH) > 1 || abs32(p.Scale()-s.snapScale) > 0.01) {
			// Window resize is a static exemption: stop sweeping immediately so
			// the frozen snapshot is never stretched.
			s.lastDark = s.toDark
			s.reset()
			return
		}
		s.paintSweep(p, r, dir, hue, toDark, raw, eased, tSec)
	})
}

func (s *themeSweepState) paintSweep(p *ui.Painter, r ui.Rect, dir themeSweepDir, hue float32, toDark bool, raw, eased, tSec float32) {
	cs := themeSweepShaderOnce()
	if s.values == nil {
		s.values = cs.sh.NewValues()
	}
	ux, uy := dir.travelVector()
	start, end := themeSweepTravelBounds()
	pal := themeSweepLightPalette
	if toDark {
		pal = themeSweepDarkPalette
	}

	v := s.values
	v.Floats(cs.uDir, ux, uy)
	v.Float(cs.uProgress, eased)
	v.Float(cs.uRaw, raw)
	v.Float(cs.uTime, tSec)
	v.Float(cs.uHue, hue)
	v.Floats(cs.uTravel, start, end)
	v.Float(cs.uTight, themeSweepTight)
	v.Float(cs.uCurve, themeSweepCurve)
	v.Float(cs.uSoft, themeSweepSoft)
	v.Float(cs.uAlpha, themeSweepAlpha)
	v.Float(cs.uBrightness, themeSweepBrightness)
	v.Float(cs.uSwell, themeSweepSwell)
	v.Float(cs.uDusk, themeSweepDusk)
	v.Floats(cs.uPalA, pal.a[0], pal.a[1], pal.a[2])
	v.Floats(cs.uPalB, pal.b[0], pal.b[1], pal.b[2])
	v.Floats(cs.uPalC, pal.c[0], pal.c[1], pal.c[2])
	v.Floats(cs.uPalD, pal.d[0], pal.d[1], pal.d[2])

	cs.sh.Draw(p, r, shader.Options{
		Values: v,
		Images: [4]*ui.Bitmap{s.activeSnap.Bitmap()},
	})
}

type themeSweepCaptureEffect struct {
	state *themeSweepState
}

func (*themeSweepCaptureEffect) EffectMargin() ui.Point { return ui.Point{} }

func (fx *themeSweepCaptureEffect) PaintEffect(p *ui.Painter, box ui.Rect, content *ui.Bitmap, inset ui.Point) {
	s := fx.state
	scale := p.Scale()
	if scale <= 0 {
		scale = 1
	}
	src := ui.Rect{X: inset.X, Y: inset.Y, W: box.W * scale, H: box.H * scale}
	// Paint the departing frame intact on the capture frame so there is zero
	// visual flash before the sweep begins on the next frame.
	p.ImageRegion(content, src, box, ui.ImageOptions{})
	if s.phase != themeSweepCapture {
		return
	}

	pw := max(int(math.Ceil(float64(box.W*scale))), 1)
	ph := max(int(math.Ceil(float64(box.H*scale))), 1)

	// Blit into scratchSnap (never overwriting activeSnap in the same frame if
	// an interrupted sweep is still reading activeSnap), then swap.
	dst := s.scratchSnap
	if dst == nil {
		dst = ui.NewCanvas(pw, ph)
	} else if cw, ch := dst.Size(); cw != pw || ch != ph {
		dst = ui.NewCanvas(pw, ph)
	}
	dst.Draw(p, func(cp *ui.Painter) {
		cp.ImageRegion(content, src, ui.Rect{W: float32(pw), H: float32(ph)}, ui.ImageOptions{})
	})

	s.scratchSnap = s.activeSnap
	s.activeSnap = dst
	s.snapW, s.snapH, s.snapScale = box.W, box.H, scale
	s.dir = s.pickDirection()
	s.hue = s.pickHue()
	s.startTime = p.Now()
	s.hasFrozenSweep = false
	s.phase = themeSweepRunning
}
