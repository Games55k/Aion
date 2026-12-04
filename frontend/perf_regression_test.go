package frontend

import (
	"context"
	"math"
	"slices"
	"testing"
	"time"

	"aion/backend/jobapplications"
	"aion/backend/model"
	"aion/backend/projects"
)

// Analytical unitSettle matches the brute-force 0.0005-step horizon scan across underdamped, critical, and overdamped springs.
func TestUnitSettleMatchesBruteForceReference(t *testing.T) {
	bruteForce := func(zeta, threshold float64) float64 {
		const step, horizon = 0.0005, 60.0
		last := 0.0
		for t := 0.0; t < horizon; t += step {
			if math.Abs(stepResponse(zeta, t)-1) > threshold {
				last = t
			}
		}
		return last
	}
	zetas := []float64{0.1, 0.3, 0.5, 0.7, 0.85, 0.99, 1.0, 1.2, 1.5}
	thresholds := []float64{0.05, 0.01, 0.003, 0.001}
	for _, z := range zetas {
		for _, th := range thresholds {
			want := bruteForce(z, th)
			got := unitSettle(z, th)
			if math.Abs(got-want) > 0.00051 {
				t.Errorf("unitSettle(zeta=%v, threshold=%v) = %v, want %v (diff=%v)", z, th, got, want, math.Abs(got-want))
			}
		}
	}
}

// Focus derived cache refreshes when tasks or jobs change and when the local calendar date rolls over.
func TestFocusCacheInvalidatesOnMutationAndDayRollover(t *testing.T) {
	now := time.Date(2026, 6, 10, 10, 0, 0, 0, time.Local)
	app, wb, _ := openTestWorkbench(t, t.TempDir(), Host{
		Now: func() time.Time { return now },
	})
	ctx := context.Background()

	p, err := app.Projects.CreateProject(ctx, projects.ProjectInput{Name: "Focus Project"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.Projects.CreateTask(ctx, p.ID, projects.TaskInput{
		Title:   "Due Tomorrow",
		Status:  model.Planned,
		DueDate: "2026-06-11",
	}); err != nil {
		t.Fatal(err)
	}
	wb.ReloadAll()

	d1 := wb.ensureFocusDerived()
	if d1.summary.OverdueCount != 0 || d1.summary.DueSoonCount != 1 {
		t.Fatalf("day 1 expected 0 overdue / 1 due soon, got overdue=%d soon=%d", d1.summary.OverdueCount, d1.summary.DueSoonCount)
	}

	// Advancing the clock past the due date must invalidate the cache automatically.
	now = time.Date(2026, 6, 12, 9, 0, 0, 0, time.Local)
	d2 := wb.ensureFocusDerived()
	if d2.summary.OverdueCount != 1 || d2.summary.DueSoonCount != 0 {
		t.Fatalf("after rollover expected 1 overdue / 0 due soon, got overdue=%d soon=%d", d2.summary.OverdueCount, d2.summary.DueSoonCount)
	}

	// Adding an active job application and reloading must refresh activeJobs in the cache.
	if _, err := app.JobApplications.Create(ctx, jobapplications.CreateInput{
		CompanyName:  "Acme Corp",
		PositionName: "Systems Engineer",
		AppliedDate:  "2026-06-12",
		Stage:        model.JobStageInterview1,
	}); err != nil {
		t.Fatal(err)
	}
	wb.ReloadJobApplications()
	d3 := wb.ensureFocusDerived()
	if len(d3.activeJobs) != 1 || d3.activeJobs[0].CompanyName != "Acme Corp" {
		t.Fatalf("expected active job Acme Corp after reload, got %+v", d3.activeJobs)
	}
}

// Command palette cache refreshes when query, project/task/job data, or module visibility changes.
func TestCommandPaletteCacheInvalidatesOnStateChanges(t *testing.T) {
	app, wb, _ := openTestWorkbench(t, t.TempDir(), Host{})
	ctx := context.Background()

	p, err := app.Projects.CreateProject(ctx, projects.ProjectInput{Name: "Alpha Core"})
	if err != nil {
		t.Fatal(err)
	}
	wb.ReloadAll()

	hasTitle := func(items []paletteItem, title string) bool {
		return slices.ContainsFunc(items, func(it paletteItem) bool { return it.Title == title })
	}

	items1 := wb.buildCommandPaletteItems("alpha")
	if !hasTitle(items1, "Alpha Core") {
		t.Fatalf("expected Alpha Core in palette items")
	}

	// Adding a new matching task must appear after reload even for the same query string.
	if _, err := app.Projects.CreateTask(ctx, p.ID, projects.TaskInput{
		Title:  "Alpha Benchmark Task",
		Status: model.InProgress,
	}); err != nil {
		t.Fatal(err)
	}
	wb.ReloadFocusTasks()
	items2 := wb.buildCommandPaletteItems("alpha")
	if !hasTitle(items2, "Alpha Benchmark Task") {
		t.Fatalf("expected newly created task to invalidate palette cache")
	}

	// Hiding the projects module must remove project and task results for the same query.
	wb.applyHiddenModules([]string{"projects"})
	items3 := wb.buildCommandPaletteItems("alpha")
	if hasTitle(items3, "Alpha Core") || hasTitle(items3, "Alpha Benchmark Task") {
		t.Fatalf("expected hidden projects module to invalidate palette cache")
	}
}

// Regression: renaming a project rebuilds projectNames without changing trashItems, so Trash search filtering must invalidate on projectsVer.
func TestTrashCacheInvalidatesOnProjectRename(t *testing.T) {
	app, wb, _ := openTestWorkbench(t, t.TempDir(), Host{})
	ctx := context.Background()

	p, err := app.Projects.CreateProject(ctx, projects.ProjectInput{Name: "OldProjName"})
	if err != nil {
		t.Fatal(err)
	}
	task, err := app.Projects.CreateTask(ctx, p.ID, projects.TaskInput{
		Title:  "Recycled Item",
		Status: model.Planned,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Projects.DeleteTask(ctx, task.ID); err != nil {
		t.Fatal(err)
	}
	wb.ReloadAll()

	wb.trashSearch = "RenamedProj"
	if got := wb.ensureTrashDerived().filtered; len(got) != 0 {
		t.Fatalf("expected 0 trash matches before rename, got %d", len(got))
	}

	if _, err := app.Projects.UpdateProject(ctx, p.ID, projects.ProjectInput{Name: "RenamedProj", Icon: p.Icon}); err != nil {
		t.Fatal(err)
	}
	// Reload only projects (as external IPC projects.update does) without touching trashItems.
	wb.ReloadProjects()
	if got := wb.ensureTrashDerived().filtered; len(got) != 1 || got[0].ID != task.ID {
		t.Fatalf("expected renamed project to invalidate trash filter cache, got %+v", got)
	}
}

// TasksInColumn returns nil for invalid statuses and unitSettle handles extreme near-zero damping without signed overflow.
func TestTasksInColumnInvalidStatusAndExtremeDamping(t *testing.T) {
	app, wb, _ := openTestWorkbench(t, t.TempDir(), Host{})
	ctx := context.Background()

	p, err := app.Projects.CreateProject(ctx, projects.ProjectInput{Name: "Board"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.Projects.CreateTask(ctx, p.ID, projects.TaskInput{Title: "Planned Task", Status: model.Planned}); err != nil {
		t.Fatal(err)
	}
	wb.ReloadAll()
	wb.SelectProject(p.ID)

	if got := wb.TasksInColumn(""); len(got) != 0 {
		t.Fatalf("expected empty slice for empty status, got %d tasks", len(got))
	}
	if got := wb.TasksInColumn(model.Status("invalid")); len(got) != 0 {
		t.Fatalf("expected empty slice for invalid status, got %d tasks", len(got))
	}
	if settled := unitSettle(1e-20, 0.01); settled <= 59.0 {
		t.Fatalf("expected extreme near-zero damping to scan near horizon, got %v", settled)
	}
}
