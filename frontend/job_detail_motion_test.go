package frontend

import (
	"context"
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

func seedJobsForMotion(t *testing.T, wb *Workbench, tt *ui.Tester) (model.JobApplication, model.JobApplication) {
	t.Helper()
	ctx := context.Background()
	a1, err := wb.app.JobApplications.Create(ctx, jobapplications.CreateInput{
		CompanyName:  "星辰科技",
		PositionName: "Go 后端工程师",
		AppliedDate:  "2026-11-20",
		Stage:        model.JobStageInterview1,
		Channel:      "官网直投",
	})
	if err != nil {
		t.Fatal(err)
	}
	a2, err := wb.app.JobApplications.Create(ctx, jobapplications.CreateInput{
		CompanyName:  "超长名称云计算分布式基础设施实验室有限公司",
		PositionName: "资深系统架构师与存储引擎负责人",
		AppliedDate:  "2026-11-22",
		Stage:        model.JobStageOffer,
		Channel:      "内推",
	})
	if err != nil {
		t.Fatal(err)
	}
	wb.ReloadJobApplications()
	wb.SwitchModule("job_applications")
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	return a1, a2
}

// Clicking a job table row expands it continuously into the job detail modal and retracts smoothly on close in light and dark themes.
func TestJobDetailRowToModalTransitionLifecycle(t *testing.T) {
	_, wb, tt := openMotionTestWorkbench(t, false)
	a1, a2 := seedJobsForMotion(t, wb, tt)

	rowBtnLabel := "查看详情 " + a1.CompanyName + " " + a1.PositionName
	rowBtnRect, ok := tt.Find(rowBtnLabel)
	if !ok {
		t.Fatalf("missing job row button %q", rowBtnLabel)
	}

	if err := tt.Click(rowBtnLabel); err != nil {
		t.Fatalf("click job row: %v", err)
	}
	if !wb.jobDetailModalOpen() {
		t.Fatal("expected job detail modal open after clicking row")
	}
	if wb.jobDetailMorphingID != a1.ID {
		t.Fatalf("expected active row morph for %q, got %q", a1.ID, wb.jobDetailMorphingID)
	}

	startPanel, ok := tt.Find("投递详情弹窗")
	if !ok {
		t.Fatal("expected 投递详情弹窗 present at start of open transition")
	}
	if math.Abs(float64(startPanel.Y-rowBtnRect.Y)) > 24 || startPanel.H > 120 {
		t.Fatalf("expected opening first frame near row rect Y=%.1f with compact row height, got %+v", rowBtnRect.Y, startPanel)
	}

	tt.Advance(80 * time.Millisecond)
	midPanel, ok := tt.Find("投递详情弹窗")
	if !ok {
		t.Fatal("expected 投递详情弹窗 mid-open")
	}
	if midPanel.H <= startPanel.H {
		t.Fatalf("expected modal expanding vertically mid-open: start=%+v mid=%+v", startPanel, midPanel)
	}

	tt.Advance(260 * time.Millisecond)
	restPanel, ok := tt.Find("投递详情弹窗")
	if !ok {
		t.Fatal("expected 投递详情弹窗 settled")
	}
	if wb.jobDetailMorphingID != "" {
		t.Fatalf("expected jobDetailMorphingID cleared when settled, got %q", wb.jobDetailMorphingID)
	}
	if restPanel.W < 950 || restPanel.H <= midPanel.H {
		t.Fatalf("expected settled job modal at full resting size, mid=%+v rest=%+v", midPanel, restPanel)
	}

	// Escape closes logical/accessibility state immediately while smoothly retracting.
	tt.Key(0, ui.KeyEscape)
	if wb.jobDetailModalOpen() {
		t.Fatal("expected job detail logically closed on Escape")
	}
	if _, ok := tt.Find("投递详情弹窗"); ok {
		t.Fatal("expected closing overlay hidden from accessibility and hit-testing")
	}
	tt.Advance(70 * time.Millisecond)
	if wb.jobDetailMorphingID != a1.ID {
		t.Fatalf("expected closing retract morph for %q mid-close, got %q", a1.ID, wb.jobDetailMorphingID)
	}
	tt.Advance(220 * time.Millisecond)
	if wb.jobDetailMorphingID != "" {
		t.Fatalf("expected closing retract settled, got morphing=%q", wb.jobDetailMorphingID)
	}

	// Verify long-name row and dark mode complete cleanly.
	tt.SetDark(true)
	a2Label := "查看详情 " + a2.CompanyName + " " + a2.PositionName
	if err := tt.Click(a2Label); err != nil {
		t.Fatalf("click long-name row in dark mode: %v", err)
	}
	tt.Advance(350 * time.Millisecond)
	if wb.jobDetailMorphingID != "" {
		t.Fatalf("expected dark-mode open settled, got morphing=%q", wb.jobDetailMorphingID)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(280 * time.Millisecond)
	if wb.jobDetailMorphingID != "" {
		t.Fatalf("expected dark-mode close settled, got morphing=%q", wb.jobDetailMorphingID)
	}
}

// Interrupting job detail open or close mid-flight never locks input, and deleting an open application closes gracefully.
func TestJobDetailTransitionInterruptionsAndNonBlockingInput(t *testing.T) {
	_, wb, tt := openMotionTestWorkbench(t, false)
	a1, a2 := seedJobsForMotion(t, wb, tt)

	l1 := "查看详情 " + a1.CompanyName + " " + a1.PositionName
	l2 := "查看详情 " + a2.CompanyName + " " + a2.PositionName

	// 1. Interrupt open mid-flight with Escape.
	if err := tt.Click(l1); err != nil {
		t.Fatalf("click a1: %v", err)
	}
	tt.Advance(70 * time.Millisecond)
	tt.Key(0, ui.KeyEscape)
	if wb.jobDetailModalOpen() {
		t.Fatal("expected Escape mid-open to close immediately")
	}

	// 2. Click a2 mid-close without waiting.
	tt.Advance(50 * time.Millisecond)
	if err := tt.Click(l2); err != nil {
		t.Fatalf("click a2 during a1 retract: %v", err)
	}
	if !wb.jobDetailModalOpen() || wb.selectedJobID != a2.ID {
		t.Fatalf("expected a2 opened immediately mid-close, open=%v selected=%q", wb.jobDetailModalOpen(), wb.selectedJobID)
	}
	tt.Advance(350 * time.Millisecond)

	// 3. Re-click a2 mid-close to reverse back open.
	tt.Key(0, ui.KeyEscape)
	tt.Advance(60 * time.Millisecond)
	if err := tt.Click(l2); err != nil {
		t.Fatalf("re-click a2 mid-close: %v", err)
	}
	if !wb.jobDetailModalOpen() || wb.selectedJobID != a2.ID {
		t.Fatal("expected a2 reopened mid-close")
	}
	tt.Advance(350 * time.Millisecond)

	// 4. Soft-deleting open application closes cleanly even though row disappears.
	if err := tt.Click("移入回收站"); err != nil {
		t.Fatalf("click delete job: %v", err)
	}
	if wb.jobDetailModalOpen() {
		t.Fatal("expected modal closed after deleting job application")
	}
	tt.Advance(280 * time.Millisecond)
	if wb.jobDetailMorphingID != "" {
		t.Fatalf("expected morph cleared after delete retract, got %q", wb.jobDetailMorphingID)
	}
}

// Reduced motion removes job detail displacement and scaling while keeping a 150ms opacity fade.
func TestJobDetailReducedMotionFadesWithoutDisplacement(t *testing.T) {
	_, wb, tt := openMotionTestWorkbench(t, true)
	a1, _ := seedJobsForMotion(t, wb, tt)

	if err := tt.Click("查看详情 " + a1.CompanyName + " " + a1.PositionName); err != nil {
		t.Fatalf("click job row: %v", err)
	}
	if wb.jobDetailMorphingID != "" {
		t.Fatalf("expected no row morph under ReduceMotion, got %q", wb.jobDetailMorphingID)
	}
	startPanel, ok := tt.Find("投递详情弹窗")
	if !ok {
		t.Fatal("expected 投递详情弹窗 present under ReduceMotion")
	}
	tt.Advance(75 * time.Millisecond)
	midPanel, _ := tt.Find("投递详情弹窗")
	tt.Advance(100 * time.Millisecond)
	endPanel, _ := tt.Find("投递详情弹窗")
	if startPanel != midPanel || midPanel != endPanel {
		t.Fatalf("expected zero displacement/scaling under ReduceMotion: start=%+v mid=%+v end=%+v", startPanel, midPanel, endPanel)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(180 * time.Millisecond)
	if wb.jobDetailMorphingID != "" {
		t.Fatalf("expected no morphing during ReduceMotion close, got %q", wb.jobDetailMorphingID)
	}
}

// Opening job detail focuses the company field, closing returns focus to the row trigger, and Enter reopens via keyboard timing.
func TestJobDetailFocusTransferAndRestoration(t *testing.T) {
	_, wb, tt := openMotionTestWorkbench(t, false)
	a1, _ := seedJobsForMotion(t, wb, tt)

	if err := tt.Click("查看详情 " + a1.CompanyName + " " + a1.PositionName); err != nil {
		t.Fatalf("click job row: %v", err)
	}
	tt.Advance(350 * time.Millisecond)

	tt.Type("X")
	tt.Frame()
	if wb.editJobCompany != a1.CompanyName+"X" {
		t.Fatalf("expected company input focused on open, got %q", wb.editJobCompany)
	}

	tt.Key(0, ui.KeyEscape)
	tt.Advance(280 * time.Millisecond)
	if wb.jobDetailModalOpen() {
		t.Fatal("expected job detail closed")
	}

	tt.Key(0, ui.KeyEnter)
	if !wb.jobDetailModalOpen() || wb.selectedJobID != a1.ID {
		t.Fatalf("expected Enter on restored row focus to reopen %q, open=%v selected=%q", a1.ID, wb.jobDetailModalOpen(), wb.selectedJobID)
	}
	tt.Advance(240 * time.Millisecond)
	if wb.jobDetailMorphingID != "" {
		t.Fatalf("expected keyboard-triggered open settled within 240ms, got morphing=%q", wb.jobDetailMorphingID)
	}
}

// Opening a job application from Focus view or Cmd+K command palette falls back safely and settles cleanly.
func TestJobDetailCrossPageFocusAndPaletteFallback(t *testing.T) {
	_, wb, tt := openMotionTestWorkbench(t, false)
	a1, _ := seedJobsForMotion(t, wb, tt)

	// 1. Open from Focus overview job row.
	wb.NavigateTo(NavFocus)
	tt.Frame()
	tt.Advance(260 * time.Millisecond)
	if err := tt.Click("打开聚焦投递 " + a1.CompanyName + " · " + a1.PositionName); err != nil {
		t.Fatalf("click focus job row: %v", err)
	}
	if !wb.jobDetailModalOpen() || wb.selectedJobID != a1.ID {
		t.Fatalf("expected job detail opened from focus row, open=%v selected=%q", wb.jobDetailModalOpen(), wb.selectedJobID)
	}
	tt.Advance(350 * time.Millisecond)
	tt.Key(0, ui.KeyEscape)
	tt.Advance(280 * time.Millisecond)

	// 2. Open via Cmd+K command palette.
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	tt.Type(a1.CompanyName)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Advance(260 * time.Millisecond)
	if !wb.jobDetailModalOpen() || wb.selectedJobID != a1.ID {
		t.Fatalf("expected job detail opened from palette, open=%v selected=%q", wb.jobDetailModalOpen(), wb.selectedJobID)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(280 * time.Millisecond)

	// 3. Optional visual inspection frames.
	if dir := os.Getenv("AION_SAVE_JOB_MOTION_FRAMES_DIR"); dir != "" {
		save := func(name string) {
			f, err := os.Create(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if err := png.Encode(f, tt.Image()); err != nil {
				t.Fatal(err)
			}
		}
		_ = tt.Click("查看详情 " + a1.CompanyName + " " + a1.PositionName)
		tt.Advance(55 * time.Millisecond)
		save("01_job_open_mid.png")
		tt.Advance(90 * time.Millisecond)
		save("02_job_open_late.png")
		tt.Advance(200 * time.Millisecond)
		save("03_job_open_rest.png")
	}
}
