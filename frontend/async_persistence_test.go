package frontend

import (
	"context"
	"database/sql"
	"sync"
	"testing"

	"aion/backend"
	"aion/backend/attachments"
	"aion/backend/backup"
	"aion/backend/jobapplications"
	"aion/backend/model"
	"aion/backend/projects"
	"aion/backend/store"

	"github.com/egoist/mygo/ui"
)

func asyncTestWorkbench(t *testing.T) (*store.Store, *Workbench, *ui.Tester, chan func(), []model.Project, model.Task) {
	t.Helper()
	app, w, tt := openTestWorkbench(t, t.TempDir(), Host{})
	s, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	app.Projects, app.JobApplications, app.Attachments, app.Backups = projects.New(s), jobapplications.New(s), attachments.New(s), backup.New(s)
	var ps []model.Project
	for _, name := range []string{"First project", "Second project", "Last project"} {
		p, err := app.Projects.CreateProject(context.Background(), projects.ProjectInput{Name: name})
		if err != nil {
			t.Fatal(err)
		}
		ps = append(ps, p)
	}
	task, err := app.Projects.CreateTask(context.Background(), ps[0].ID, projects.TaskInput{Title: "Original"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.Projects.CreateTask(context.Background(), ps[2].ID, projects.TaskInput{Title: "Last board task"}); err != nil {
		t.Fatal(err)
	}
	w.ReloadProjects()
	w.SelectProject(ps[0].ID)
	w.SelectTask(task.ID)
	tt.Frame()
	queue := make(chan func(), 64)
	w.host.Dispatch = func(fn func()) { queue <- fn }
	return s, w, tt, queue, ps, task
}

func holdTestStore(t *testing.T, s *store.Store) func() {
	t.Helper()
	entered, release, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		done <- s.Exclusive(context.Background(), func(*sql.DB) error { close(entered); <-release; return nil })
	}()
	<-entered
	var once sync.Once
	unlock := func() {
		once.Do(func() {
			close(release)
			if err := <-done; err != nil {
				t.Error(err)
			}
		})
	}
	t.Cleanup(unlock)
	return unlock
}

func drainTestUI(w *Workbench, queue chan func()) {
	for {
		w.WaitForTasks()
		n := len(queue)
		if n == 0 {
			return
		}
		for range n {
			(<-queue)()
		}
	}
}

func clickWriteControl(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("click %q: %v", label, err)
	}
}

func replaceWriteInput(t *testing.T, tt *ui.Tester, label, value string) {
	t.Helper()
	clickWriteControl(t, tt, label)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type(value)
}

// Invalid job drafts block closing detail, switching modules, and closing the window until fixed or discarded.
func TestInvalidJobDraftBlocksCloseSwitchAndPrepareClose(t *testing.T) {
	app, err := backend.Open(context.Background(), backend.Options{DataDir: t.TempDir(), DisableScheduler: true})
	if err != nil {
		t.Fatalf("open backend: %v", err)
	}
	defer app.Close()

	created, err := app.JobApplications.Create(context.Background(), jobapplications.CreateInput{
		CompanyName: "Acme", PositionName: "Go Engineer", AppliedDate: "2026-11-20",
	})
	if err != nil {
		t.Fatalf("create job: %v", err)
	}
	w := New(app, Host{})
	w.NavigateTo(NavJobAll)
	w.SelectJobApplication(created.ID)

	w.editJobCompany = ""
	w.TouchJobDetailField()
	if w.jobSaveState != "validation_error" {
		t.Fatalf("expected validation_error, got %q", w.jobSaveState)
	}
	w.CloseJobDetail()
	if !w.jobDetailOpen || w.selectedJobID != created.ID {
		t.Fatalf("expected invalid draft to keep job detail open")
	}
	if w.PrepareClose() {
		t.Fatalf("expected PrepareClose to return false while invalid draft exists")
	}
	w.DiscardJobChanges()
	if w.editJobCompany != "Acme" || w.jobDirty {
		t.Fatalf("expected discard to restore committed company and clear dirty")
	}
	if !w.PrepareClose() {
		t.Fatalf("expected PrepareClose to succeed after discard")
	}
}

// Backfilling a stage event refreshes the job list updated_at ordering immediately.
func TestBackfillRefreshesRecentlyUpdatedList(t *testing.T) {
	app, err := backend.Open(context.Background(), backend.Options{DataDir: t.TempDir(), DisableScheduler: true})
	if err != nil {
		t.Fatalf("open backend: %v", err)
	}
	defer app.Close()

	j1, err := app.JobApplications.Create(context.Background(), jobapplications.CreateInput{
		CompanyName: "Alpha", PositionName: "Backend", AppliedDate: "2026-11-01",
	})
	if err != nil {
		t.Fatalf("create j1: %v", err)
	}
	if _, err := app.JobApplications.Create(context.Background(), jobapplications.CreateInput{
		CompanyName: "Beta", PositionName: "Frontend", AppliedDate: "2026-11-02",
	}); err != nil {
		t.Fatalf("create j2: %v", err)
	}
	w := New(app, Host{})
	w.NavigateTo(NavJobAll)
	w.jobSortBy = jobapplications.SortUpdatedDesc
	w.rebuildJobDerived()
	w.SelectJobApplication(j1.ID)
	w.jobBackfillStage = string(model.JobStageScreening)
	w.jobBackfillDate = parseCalendarDateValue("2026-11-03")
	w.jobBackfillNote = "HR call"
	w.BackfillJobStageEvent(j1.ID)

	if len(w.filteredJobApps) < 2 || w.filteredJobApps[0].ID != j1.ID {
		t.Fatalf("expected backfilled job %s to sort first by updated_at, got %+v", j1.ID, w.filteredJobApps)
	}
}
