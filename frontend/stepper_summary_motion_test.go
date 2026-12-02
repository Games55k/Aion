package frontend

import (
	"context"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"aion/backend/jobapplications"
	"aion/backend/model"
	"aion/backend/projects"

	"github.com/egoist/mygo/ui"
)

func saveStepperFrameIfRequested(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	dir := os.Getenv("AION_SAVE_STEPPER_DIR")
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

func parsePercentText(texts []string, suffix string) (float64, bool) {
	for _, s := range texts {
		if strings.HasSuffix(s, suffix) {
			num := strings.TrimSpace(strings.TrimSuffix(s, suffix))
			if v, err := strconv.ParseFloat(num, 64); err == nil {
				return v, true
			}
		}
	}
	return 0, false
}

// Advancing or interrupting job stages slides the shared elastic pill across the stepper smoothly in both light and dark themes.
func TestJobStageStepperElasticPillAndInterrupt(t *testing.T) {
	app, wb, tt := openMotionTestWorkbench(t, false)
	ctx := context.Background()
	created, err := app.JobApplications.Create(ctx, jobapplications.CreateInput{
		CompanyName:  "步骤条连续性科技",
		PositionName: "资深研发工程师",
		Stage:        model.JobStageApplied,
		AppliedDate:  "2026-03-01",
	})
	if err != nil {
		t.Fatal(err)
	}
	wb.ReloadJobApplications()
	wb.SwitchModule("job_applications")
	wb.SelectJobApplication(created.ID)
	tt.Frame()
	tt.Advance(340 * time.Millisecond)

	appliedRect, ok1 := tt.Find("推进阶段至 已投递")
	interview1Rect, ok2 := tt.Find("推进阶段至 一面")
	offerRect, ok3 := tt.Find("推进阶段至 Offer")
	if !ok1 || !ok2 || !ok3 {
		t.Fatalf("expected stepper nodes visible: ok=(%v,%v,%v)", ok1, ok2, ok3)
	}
	if !(appliedRect.X < interview1Rect.X && interview1Rect.X < offerRect.X) {
		t.Fatalf("expected horizontal stepper order: applied=%.1f interview1=%.1f offer=%.1f",
			appliedRect.X, interview1Rect.X, offerRect.X)
	}

	// Capture settled pixel baseline at Applied, then click Interview 1 and inspect mid-flight pill stretch & transition.
	imgBefore := tt.Image()
	if err := tt.Click("推进阶段至 一面"); err != nil {
		t.Fatalf("click stage 一面: %v", err)
	}
	wb.WaitForTasks()
	tt.Frame()
	tt.Advance(75 * time.Millisecond)
	saveStepperFrameIfRequested(t, tt, "01_stepper_to_interview1_mid_light.png")
	imgMid := tt.Image()

	// Span covering applied -> interview1 should show active mid-flight visual change while sliding.
	span := ui.Rect{
		X: appliedRect.X,
		Y: appliedRect.Y,
		W: (interview1Rect.X + interview1Rect.W) - appliedRect.X,
		H: appliedRect.H,
	}
	if diffRegionPixels(imgBefore, imgMid, span) == 0 {
		t.Fatal("expected visible stepper pill motion mid-flight")
	}

	// Mid-flight interrupt: immediately jump to Offer before first slide completes.
	if err := tt.Click("推进阶段至 Offer"); err != nil {
		t.Fatalf("click stage Offer mid-flight: %v", err)
	}
	wb.WaitForTasks()
	tt.Frame()
	tt.Advance(80 * time.Millisecond)
	saveStepperFrameIfRequested(t, tt, "02_stepper_to_offer_mid_light.png")
	tt.Advance(260 * time.Millisecond)
	saveStepperFrameIfRequested(t, tt, "03_stepper_offer_settled_light.png")

	if wb.detailJob == nil || wb.detailJob.Stage != model.JobStageOffer {
		t.Fatalf("expected stage settled at Offer, got %+v", wb.detailJob)
	}

	// Dark mode reverse jump back to Screening.
	tt.SetDark(true)
	tt.Frame()
	if err := tt.Click("推进阶段至 简历筛选中"); err != nil {
		t.Fatalf("click stage 简历筛选中 in dark mode: %v", err)
	}
	wb.WaitForTasks()
	tt.Frame()
	tt.Advance(80 * time.Millisecond)
	saveStepperFrameIfRequested(t, tt, "04_stepper_reverse_mid_dark.png")
	tt.Advance(260 * time.Millisecond)
	if wb.detailJob.Stage != model.JobStageScreening {
		t.Fatalf("expected stage settled at Screening, got %v", wb.detailJob.Stage)
	}
}

// Focus completion rate, job Offer conversion rate, and subtask progress interpolate smoothly in place without jumping.
func TestDataSummaryContinuousNumericUpdates(t *testing.T) {
	app, wb, tt := openMotionTestWorkbench(t, false)
	ctx := context.Background()

	// 1. Focus completion summary (0% -> 50%).
	p, err := app.Projects.CreateProject(ctx, projects.ProjectInput{Name: "数据摘要项目"})
	if err != nil {
		t.Fatal(err)
	}
	t1, err := app.Projects.CreateTask(ctx, p.ID, projects.TaskInput{
		Title:  "摘要任务一",
		Status: model.InProgress,
		Subtasks: []model.Subtask{
			{ID: "sub-a", Title: "子项 A"},
			{ID: "sub-b", Title: "子项 B"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.Projects.CreateTask(ctx, p.ID, projects.TaskInput{Title: "摘要任务二", Status: model.InProgress}); err != nil {
		t.Fatal(err)
	}
	wb.ReloadProjects()
	wb.NavigateTo(NavFocus)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)

	if !tt.HasText("0%") {
		t.Fatalf("expected initial 0%% in focus view, texts=%v", tt.Texts())
	}
	if err := tt.Click("完成任务 摘要任务一"); err != nil {
		t.Fatalf("complete focus task: %v", err)
	}
	wb.WaitForTasks()
	tt.Frame()
	tt.Advance(70 * time.Millisecond)
	midPct, ok := parsePercentText(tt.Texts(), "%")
	if !ok || !(midPct > 0 && midPct < 50) {
		t.Fatalf("expected focus completion pct animating smoothly between 0 and 50, got %.1f (ok=%v)", midPct, ok)
	}
	tt.Advance(240 * time.Millisecond)
	if !tt.HasText("50%") || !tt.HasText("1 / 2") {
		t.Fatalf("expected focus summary settled at 1 / 2 and 50%%, texts=%v", tt.Texts())
	}

	// 2. Subtask progress bar + numeric percentage in lockstep (0% -> 50%).
	wb.SelectProject(p.ID)
	wb.SelectTask(t1.ID)
	tt.Frame()
	tt.Advance(340 * time.Millisecond)

	if err := tt.Click("勾选子任务 子项 A"); err != nil {
		t.Fatalf("check subtask A: %v", err)
	}
	tt.Advance(70 * time.Millisecond)
	subMidPct, ok := parsePercentText(tt.Texts(), "%")
	if !ok || !(subMidPct > 0 && subMidPct < 50) {
		t.Fatalf("expected subtask progress pct animating between 0 and 50, got %.1f (ok=%v)", subMidPct, ok)
	}
	tt.Advance(260 * time.Millisecond)
	if !tt.HasText("50%") {
		t.Fatalf("expected subtask progress settled at 50%%")
	}
	wb.WaitForTasks()
	tt.Key(0, ui.KeyEscape)
	tt.Advance(260 * time.Millisecond)

	// 3. Job Offer conversion rate (0.0% Offer -> 50.0% Offer).
	j1, err := app.JobApplications.Create(ctx, jobapplications.CreateInput{
		CompanyName:  "Offer 统计甲",
		PositionName: "后端",
		Stage:        model.JobStageInterview1,
		AppliedDate:  "2026-03-01",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.JobApplications.Create(ctx, jobapplications.CreateInput{
		CompanyName:  "Offer 统计乙",
		PositionName: "前端",
		Stage:        model.JobStageApplied,
		AppliedDate:  "2026-03-02",
	}); err != nil {
		t.Fatal(err)
	}
	wb.ReloadJobApplications()
	wb.SwitchModule("job_applications")
	tt.Frame()
	tt.Advance(300 * time.Millisecond)

	if !tt.HasText("0.0% Offer") {
		t.Fatalf("expected initial 0.0%% Offer, texts=%v", tt.Texts())
	}
	wb.ChangeJobStage(j1.ID, model.JobStageOffer)
	wb.WaitForTasks()
	tt.Frame()
	tt.Advance(70 * time.Millisecond)
	offerMid, ok := parsePercentText(tt.Texts(), "% Offer")
	if !ok || !(offerMid > 0 && offerMid < 50) {
		t.Fatalf("expected Offer rate animating smoothly between 0.0 and 50.0, got %.1f (ok=%v)", offerMid, ok)
	}
	tt.Advance(240 * time.Millisecond)
	if !tt.HasText("50.0% Offer") {
		t.Fatalf("expected Offer rate settled at 50.0%% Offer, texts=%v", tt.Texts())
	}
}

// Under ReduceMotion, stage stepper removes pill sliding/compression and data summaries switch immediately to exact targets without counting motion.
func TestStepperAndSummariesReducedMotion(t *testing.T) {
	app, wb, tt := openMotionTestWorkbench(t, true)
	ctx := context.Background()

	p, err := app.Projects.CreateProject(ctx, projects.ProjectInput{Name: "减弱动态摘要项目"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.Projects.CreateTask(ctx, p.ID, projects.TaskInput{Title: "任务甲", Status: model.InProgress}); err != nil {
		t.Fatal(err)
	}
	if _, err := app.Projects.CreateTask(ctx, p.ID, projects.TaskInput{Title: "任务乙", Status: model.InProgress}); err != nil {
		t.Fatal(err)
	}
	wb.ReloadProjects()
	wb.NavigateTo(NavFocus)
	tt.Frame()
	tt.Advance(200 * time.Millisecond)

	if err := tt.Click("完成任务 任务甲"); err != nil {
		t.Fatalf("complete task under ReduceMotion: %v", err)
	}
	wb.WaitForTasks()
	tt.Frame()
	// At t=0 under ReduceMotion, summary jumps directly to exact target 50% (no intermediate number counting).
	if !tt.HasText("50%") || !tt.HasText("1 / 2") {
		t.Fatalf("expected immediate target values under ReduceMotion, texts=%v", tt.Texts())
	}

	j1, err := app.JobApplications.Create(ctx, jobapplications.CreateInput{
		CompanyName:  "减弱动态求职",
		PositionName: "工程师",
		Stage:        model.JobStageApplied,
		AppliedDate:  "2026-03-01",
	})
	if err != nil {
		t.Fatal(err)
	}
	wb.ReloadJobApplications()
	wb.SwitchModule("job_applications")
	wb.SelectJobApplication(j1.ID)
	tt.Frame()
	tt.Advance(200 * time.Millisecond)

	if err := tt.Click("推进阶段至 Offer"); err != nil {
		t.Fatalf("click Offer under ReduceMotion: %v", err)
	}
	wb.WaitForTasks()
	tt.Frame()
	if wb.detailJob == nil || wb.detailJob.Stage != model.JobStageOffer {
		t.Fatalf("expected stage updated to Offer under ReduceMotion, got %+v", wb.detailJob)
	}
	tt.Advance(180 * time.Millisecond)
	tt.Key(0, ui.KeyEscape)
	tt.Advance(180 * time.Millisecond)
	if !tt.HasText("100.0% Offer") {
		t.Fatalf("expected immediate 100.0%% Offer under ReduceMotion, texts=%v", tt.Texts())
	}
}
