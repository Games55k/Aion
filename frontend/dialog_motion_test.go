package frontend

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"aion/backend/jobapplications"
	"aion/backend/model"

	"github.com/egoist/mygo/ui"
)

func saveDialogFrameIfRequested(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	dir := os.Getenv("AION_SAVE_DIALOG_MOTION_DIR")
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", dir, err)
	}
	f, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		t.Fatalf("create %s: %v", name, err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatalf("encode %s: %v", name, err)
	}
}

// Job create, close, and reopen modals scale in continuously, keep closing overlays non-blocking, and support mid-close reopen interruption.
func TestJobFormModalsContinuityAndInterrupt(t *testing.T) {
	app, wb, tt := openMotionTestWorkbench(t, false)
	wb.SwitchModule("job_applications")
	tt.Frame()

	// 1. Job Create Modal: scale-in, non-blocking close, and mid-close reopen takeover.
	wb.OpenJobCreateModal()
	tt.Frame()
	tt.Advance(40 * time.Millisecond)
	createMid, ok := tt.Find("新增投递弹窗")
	if !ok {
		t.Fatal("expected job create modal visible mid-open")
	}
	saveDialogFrameIfRequested(t, tt, "01_job_create_mid.png")
	tt.Advance(220 * time.Millisecond)
	createSettled, ok := tt.Find("新增投递弹窗")
	if !ok {
		t.Fatal("expected job create modal visible when settled")
	}
	if !(createMid.W < createSettled.W-1 && createMid.H < createSettled.H-1) {
		t.Fatalf("expected job create modal to scale up smoothly: mid=%+v settled=%+v", createMid, createSettled)
	}

	// Dismissing via Escape immediately hides modal from assistive technology and hit-testing while animating exit.
	tt.Key(0, ui.KeyEscape)
	if wb.jobCreateOpen {
		t.Fatal("expected jobCreateOpen false on Escape")
	}
	if _, ok := tt.Access("新增投递弹窗"); ok {
		t.Fatal("expected closing job create modal hidden from accessibility tree")
	}
	tt.Advance(40 * time.Millisecond)

	// Reopening mid-close takes over cleanly and settles back to full resting size.
	wb.OpenJobCreateModal()
	tt.Frame()
	tt.Advance(260 * time.Millisecond)
	createReopened, ok := tt.Find("新增投递弹窗")
	if !ok {
		t.Fatal("expected reopened job create modal visible")
	}
	if math.Abs(float64(createReopened.W-createSettled.W)) > 1 || math.Abs(float64(createReopened.H-createSettled.H)) > 1 {
		t.Fatalf("expected reopened modal to match resting size: got=%+v want=%+v", createReopened, createSettled)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(200 * time.Millisecond)

	// 2. Job Close & Reopen Modals: open, close, and verify continuous transitions.
	created, err := app.JobApplications.Create(context.Background(), jobapplications.CreateInput{
		CompanyName:  "弹窗连续性公司",
		PositionName: "客户端工程师",
		Stage:        model.JobStageInterview1,
		AppliedDate:  "2026-03-01",
	})
	if err != nil {
		t.Fatalf("create job: %v", err)
	}
	wb.ReloadJobApplications()
	tt.Frame()

	wb.OpenJobCloseModal(created.ID)
	tt.Frame()
	tt.Advance(40 * time.Millisecond)
	closeMid, ok := tt.Find("结束流程弹窗")
	if !ok {
		t.Fatal("expected job close modal visible mid-open")
	}
	tt.Advance(220 * time.Millisecond)
	closeSettled, ok := tt.Find("结束流程弹窗")
	if !ok {
		t.Fatal("expected job close modal visible settled")
	}
	if !(closeMid.W < closeSettled.W-1) {
		t.Fatalf("expected job close modal scale-in: mid=%+v settled=%+v", closeMid, closeSettled)
	}
	tt.Key(0, ui.KeyEscape)
	if wb.jobCloseOpen {
		t.Fatal("expected jobCloseOpen false on Escape")
	}
	if _, ok := tt.Access("结束流程弹窗"); ok {
		t.Fatal("expected closing job close modal hidden from accessibility tree")
	}
	// Clicking an underlying button during the closing fade succeeds immediately (non-blocking).
	if err := tt.Click("新增投递"); err != nil {
		t.Fatalf("expected background click not blocked during modal close: %v", err)
	}
	if !wb.jobCreateOpen {
		t.Fatal("expected background click during close to open job create modal")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(200 * time.Millisecond)

	wb.OpenJobReopenModal(created.ID)
	tt.Frame()
	tt.Advance(40 * time.Millisecond)
	reopenMid, ok := tt.Find("重新开启流程弹窗")
	if !ok {
		t.Fatal("expected job reopen modal visible mid-open")
	}
	tt.Advance(220 * time.Millisecond)
	reopenSettled, ok := tt.Find("重新开启流程弹窗")
	if !ok {
		t.Fatal("expected job reopen modal visible settled")
	}
	if !(reopenMid.W < reopenSettled.W-1) {
		t.Fatalf("expected job reopen modal scale-in: mid=%+v settled=%+v", reopenMid, reopenSettled)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(200 * time.Millisecond)
}

// Clicking the topbar update badge expands the update modal from the badge's direction, settles centered, works in dark mode, and restores focus to the badge on close.
func TestUpdateModalBadgeExpansionAndFocusRestore(t *testing.T) {
	_, wb, tt := openMotionTestWorkbench(t, false)
	wb.SetUpdateCapability(UpdateCapability{
		Version:          "0.11.0",
		CanSelfUpdate:    true,
		AvailableVersion: "0.12.0",
		AvailableNotes:   "## 更新内容\n- 优化弹窗连续性动画",
	})
	tt.Frame()

	badgeLabel := sidebarUpdateTooltip(wb.UpdateCapability())
	badgeRect, ok := tt.Find(badgeLabel)
	if !ok || badgeRect.W <= 0 {
		t.Fatalf("expected topbar update badge %q visible, got ok=%v rect=%+v", badgeLabel, ok, badgeRect)
	}

	if err := tt.Click(badgeLabel); err != nil {
		t.Fatalf("click update badge: %v", err)
	}
	if !wb.UpdateModalOpen() || !wb.updateModalFromBadge {
		t.Fatalf("expected update modal opened from badge, open=%v fromBadge=%v", wb.UpdateModalOpen(), wb.updateModalFromBadge)
	}

	tt.Advance(35 * time.Millisecond)
	saveDialogFrameIfRequested(t, tt, "02_update_badge_mid_light.png")
	closeMid, ok := tt.Find("Close")
	if !ok {
		t.Fatal("expected update modal close button visible mid-open")
	}

	tt.Advance(240 * time.Millisecond)
	saveDialogFrameIfRequested(t, tt, "03_update_badge_settled_light.png")
	closeSettled, ok := tt.Find("Close")
	if !ok {
		t.Fatal("expected update modal close button visible when settled")
	}

	// Because the badge sits in the top-right topbar, the modal should start biased to the upper-right of its settled center.
	if !(closeMid.X > closeSettled.X+10 && closeMid.Y < closeSettled.Y-10) {
		t.Fatalf("expected update modal mid-open biased toward top-right badge: mid=%+v settled=%+v badge=%+v", closeMid, closeSettled, badgeRect)
	}

	// Dismissing with Escape closes immediately and restores keyboard focus to the topbar update badge.
	tt.Key(0, ui.KeyEscape)
	if wb.UpdateModalOpen() {
		t.Fatal("expected update modal closed on Escape")
	}
	if !tt.Focused(badgeLabel) {
		t.Fatalf("expected focus restored to update badge %q after Escape", badgeLabel)
	}
	tt.Advance(45 * time.Millisecond)
	saveDialogFrameIfRequested(t, tt, "04_update_badge_close_mid_light.png")
	tt.Advance(160 * time.Millisecond)

	// Re-verify in dark mode via clicking close button ("稍后提醒").
	tt.SetDark(true)
	tt.Frame()
	if err := tt.Click(badgeLabel); err != nil {
		t.Fatalf("click update badge in dark mode: %v", err)
	}
	tt.Advance(40 * time.Millisecond)
	saveDialogFrameIfRequested(t, tt, "05_update_badge_mid_dark.png")
	tt.Advance(220 * time.Millisecond)
	if err := tt.Click("稍后提醒"); err != nil {
		t.Fatalf("click 稍后提醒: %v", err)
	}
	if wb.UpdateModalOpen() {
		t.Fatal("expected update modal closed after clicking 稍后提醒")
	}
	if !tt.Focused(badgeLabel) {
		t.Fatalf("expected focus restored to update badge %q after button close", badgeLabel)
	}
	tt.Advance(180 * time.Millisecond)

	// Opening from Settings (non-badge trigger) should center symmetrically without badge directional bias.
	wb.OpenUpdateModal()
	tt.Frame()
	tt.Advance(35 * time.Millisecond)
	nonBadgeMid, ok := tt.Find("Close")
	if !ok {
		t.Fatal("expected non-badge update modal visible mid-open")
	}
	tt.Advance(240 * time.Millisecond)
	nonBadgeSettled, ok := tt.Find("Close")
	if !ok {
		t.Fatal("expected non-badge update modal visible settled")
	}
	// Pure centered scale (0.97 -> 1.0) shifts the top-right close button slightly inward (<15px), never strongly upper-right toward the badge.
	if nonBadgeMid.X > nonBadgeSettled.X+5 {
		t.Fatalf("expected non-badge open without badge bias: mid=%+v settled=%+v", nonBadgeMid, nonBadgeSettled)
	}
}

func sampleRegionMeanLuma(img *image.RGBA, r ui.Rect) float64 {
	x0 := max(img.Bounds().Min.X, int(r.X))
	y0 := max(img.Bounds().Min.Y, int(r.Y))
	x1 := min(img.Bounds().Max.X, int(r.X+r.W))
	y1 := min(img.Bounds().Max.Y, int(r.Y+r.H))
	if x1 <= x0 || y1 <= y0 {
		return 0
	}
	var sum float64
	var count int
	for y := y0; y < y1; y += 2 {
		for x := x0; x < x1; x += 2 {
			c := img.RGBAAt(x, y)
			sum += 0.299*float64(c.R) + 0.587*float64(c.G) + 0.114*float64(c.B)
			count++
		}
	}
	if count == 0 {
		return 0
	}
	return sum / float64(count)
}

func diffRegionPixels(a, b *image.RGBA, r ui.Rect) int {
	x0 := max(a.Bounds().Min.X, int(r.X))
	y0 := max(a.Bounds().Min.Y, int(r.Y))
	x1 := min(a.Bounds().Max.X, int(r.X+r.W))
	y1 := min(a.Bounds().Max.Y, int(r.Y+r.H))
	changed := 0
	for y := y0; y < y1; y += 2 {
		for x := x0; x < x1; x += 2 {
			if a.RGBAAt(x, y) != b.RGBAAt(x, y) {
				changed++
			}
		}
	}
	return changed
}

// Under ReduceMotion, modals and the image lightbox remove all displacement and scaling while preserving ~150ms NonMotion opacity fades on open and close.
func TestDialogsAndLightboxReducedMotionFades(t *testing.T) {
	// 1. Modals (uiModal + job create modal) under ReduceMotion: zero scale/offset, 150ms NonMotion fade.
	_, wb, tt := openMotionTestWorkbench(t, true)
	wb.SwitchModule("job_applications")
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	baseline := tt.Image()

	wb.OpenJobCreateModal()
	tt.Frame()
	rectT0, ok := tt.Find("新增投递弹窗")
	if !ok {
		t.Fatal("expected job create modal mounted at t=0 under ReduceMotion")
	}
	tt.Advance(75 * time.Millisecond)
	rectMid, ok := tt.Find("新增投递弹窗")
	if !ok {
		t.Fatal("expected job create modal mounted at t=75ms under ReduceMotion")
	}
	imgMid := tt.Image()

	tt.Advance(100 * time.Millisecond)
	rectEnd, ok := tt.Find("新增投递弹窗")
	if !ok {
		t.Fatal("expected job create modal mounted at t=175ms under ReduceMotion")
	}
	imgEnd := tt.Image()

	if math.Abs(float64(rectT0.X-rectEnd.X)) > 0.5 || math.Abs(float64(rectT0.Y-rectEnd.Y)) > 0.5 ||
		math.Abs(float64(rectT0.W-rectEnd.W)) > 0.5 || math.Abs(float64(rectT0.H-rectEnd.H)) > 0.5 ||
		math.Abs(float64(rectMid.W-rectEnd.W)) > 0.5 {
		t.Fatalf("expected zero displacement/scaling under ReduceMotion: t0=%+v mid=%+v end=%+v", rectT0, rectMid, rectEnd)
	}
	if diffRegionPixels(baseline, imgMid, rectEnd) == 0 || diffRegionPixels(imgMid, imgEnd, rectEnd) == 0 {
		t.Fatalf("expected progressive 150ms fade-in under ReduceMotion (baseline->mid=%d mid->end=%d)",
			diffRegionPixels(baseline, imgMid, rectEnd), diffRegionPixels(imgMid, imgEnd, rectEnd))
	}

	// Closing under ReduceMotion fades out over 150ms without displacement and restores baseline afterwards.
	tt.Key(0, ui.KeyEscape)
	tt.Advance(75 * time.Millisecond)
	imgCloseMid := tt.Image()
	if diffRegionPixels(baseline, imgCloseMid, rectEnd) == 0 {
		t.Fatal("expected closing fade still partially visible at 75ms under ReduceMotion")
	}
	tt.Advance(120 * time.Millisecond)
	imgCloseEnd := tt.Image()
	if diffRegionPixels(baseline, imgCloseEnd, rectEnd) != 0 {
		t.Fatalf("expected baseline fully restored after 150ms reduced-motion close fade, diff=%d",
			diffRegionPixels(baseline, imgCloseEnd, rectEnd))
	}

	// 2. Image lightbox under ReduceMotion: fades in/out over 150ms in place with zero scale/fly.
	srcRGBA := image.NewRGBA(image.Rect(0, 0, 120, 80))
	for y := 0; y < 80; y++ {
		for x := 0; x < 120; x++ {
			srcRGBA.SetRGBA(x, y, color.RGBA{R: 32, G: 120, B: 220, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, srcRGBA); err != nil {
		t.Fatalf("encode test png: %v", err)
	}
	src, err := ui.DecodeImage(buf.Bytes())
	if err != nil {
		t.Fatalf("decode test image: %v", err)
	}

	viewerTT := ui.NewTesterWith(func(c *ui.Context) {
		tk := tokensOf(c)
		ui.Column(c).Fill().Padding(24).Background(tk.BgLayout).Children(func() {
			uiImageGroup(c, func(g *imageGallery) {
				uiImage(c, src, imageProps{
					Width:   80,
					Height:  60,
					Gallery: g,
					Alt:     "测试缩略图",
				}).Label("测试缩略图")
			})
		})
	}, 640, 480, ui.TesterOptions{
		Preferences: ui.Preferences{ReduceMotion: true},
	})
	viewerTT.Frame()
	viewerBase := viewerTT.Image()

	if err := viewerTT.Click("测试缩略图"); err != nil {
		t.Fatalf("click thumbnail: %v", err)
	}
	viewerTT.Advance(75 * time.Millisecond)
	previewMid, ok := viewerTT.Find("Image preview")
	if !ok {
		t.Fatal("expected Image preview visible at 75ms under ReduceMotion")
	}
	viewerMidImg := viewerTT.Image()

	viewerTT.Advance(100 * time.Millisecond)
	previewEnd, ok := viewerTT.Find("Image preview")
	if !ok {
		t.Fatal("expected Image preview visible at 175ms under ReduceMotion")
	}
	viewerEndImg := viewerTT.Image()

	if math.Abs(float64(previewMid.X-previewEnd.X)) > 0.5 || math.Abs(float64(previewMid.Y-previewEnd.Y)) > 0.5 ||
		math.Abs(float64(previewMid.W-previewEnd.W)) > 0.5 || math.Abs(float64(previewMid.H-previewEnd.H)) > 0.5 {
		t.Fatalf("expected lightbox image stationary under ReduceMotion: mid=%+v end=%+v", previewMid, previewEnd)
	}
	if math.Abs(sampleRegionMeanLuma(viewerMidImg, previewEnd)-sampleRegionMeanLuma(viewerEndImg, previewEnd)) < 1.0 {
		t.Fatal("expected lightbox opacity to progress between 75ms and 175ms under ReduceMotion")
	}

	// Close lightbox via Escape: stays visible fading out at 75ms without jumping back to thumbnail, and completes by 175ms.
	viewerTT.Key(0, ui.KeyEscape)
	viewerTT.Advance(75 * time.Millisecond)
	viewerCloseMid := viewerTT.Image()
	if diffRegionPixels(viewerBase, viewerCloseMid, previewEnd) == 0 {
		t.Fatal("expected lightbox closing fade still active at 75ms under ReduceMotion")
	}
	viewerTT.Advance(120 * time.Millisecond)
	viewerCloseEnd := viewerTT.Image()
	if diffRegionPixels(viewerBase, viewerCloseEnd, previewEnd) != 0 {
		t.Fatalf("expected lightbox fully faded out after 150ms under ReduceMotion, diff=%d",
			diffRegionPixels(viewerBase, viewerCloseEnd, previewEnd))
	}
}
