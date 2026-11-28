package ipc

import (
	"context"
	"encoding/json"
	"sync/atomic"
	"testing"
	"time"

	"aion/backend"
	"aion/backend/jobapplications"
	"aion/backend/model"
	"aion/backend/projects"
)

// Concurrent partial updates from distinct handlers must merge independent fields in the Store transaction, including explicit clears.
func TestConcurrentPartialUpdatesPreserveIndependentFields(t *testing.T) {
	for _, kind := range []string{"project", "task", "job"} {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			entered, release := make(chan struct{}), make(chan struct{})
			var pause atomic.Bool
			fixed := time.Date(2026, 11, 28, 10, 0, 0, 0, time.FixedZone("UTC+8", 8*3600))
			app, err := backend.Open(ctx, backend.Options{DataDir: t.TempDir(), DisableScheduler: true, Now: func() time.Time {
				if pause.CompareAndSwap(true, false) {
					close(entered)
					<-release
				}
				return fixed
			}})
			if err != nil {
				t.Fatal(err)
			}
			defer app.Close()
			var method string
			var first, second any
			var verify func()
			switch kind {
			case "project":
				p, err := app.Projects.CreateProject(ctx, projects.ProjectInput{Name: "Before", Icon: "rocket", Description: "Clear me"})
				if err != nil {
					t.Fatal(err)
				}
				method = MethodProjectsUpdate
				first = UpdateProjectParams{ID: p.ID, Name: strPtr("After")}
				second = UpdateProjectParams{ID: p.ID, Description: strPtr("")}
				verify = func() {
					rows, err := app.Projects.ListProjects(ctx, projects.ProjectFilter{})
					if err != nil || len(rows) != 1 {
						t.Fatalf("projects: %+v %v", rows, err)
					}
					got := rows[0]
					if got.Name != "After" || got.Description != "" || got.Icon != "rocket" || !got.UpdatedAt.Equal(fixed) || got.UpdatedAt.Location() != time.UTC {
						t.Fatalf("project patch lost fields: %+v", got)
					}
				}
			case "task":
				p, err := app.Projects.CreateProject(ctx, projects.ProjectInput{Name: "Board"})
				if err != nil {
					t.Fatal(err)
				}
				task, err := app.Projects.CreateTask(ctx, p.ID, projects.TaskInput{Title: "Keep title", Description: "Clear me", Tags: []string{"clear"}, Subtasks: []model.Subtask{{ID: "sub", Title: "Keep subtask"}}, DueDate: "2026-12-01"})
				if err != nil {
					t.Fatal(err)
				}
				sibling, err := app.Projects.CreateTask(ctx, p.ID, projects.TaskInput{Title: "Sibling"})
				if err != nil {
					t.Fatal(err)
				}
				status, emptyTags := model.Done, []string{}
				method = MethodTasksUpdate
				first = UpdateTaskParams{ID: task.ID, Status: &status}
				second = UpdateTaskParams{ID: task.ID, Description: strPtr(""), Tags: &emptyTags}
				verify = func() {
					got, err := app.Projects.GetTask(ctx, task.ID)
					if err != nil || got.Title != "Keep title" || got.Description != "" || len(got.Tags) != 0 || len(got.Subtasks) != 1 || got.Subtasks[0].ID != "sub" || got.DueDate != "2026-12-01" || got.Status != model.Done || got.CompletedAt == nil || !got.CompletedAt.Equal(fixed) {
						t.Fatalf("task patch lost fields or status semantics: %+v %v", got, err)
					}
					other, err := app.Projects.GetTask(ctx, sibling.ID)
					if err != nil || other.Position != 0 || !other.UpdatedAt.Equal(got.UpdatedAt) || got.UpdatedAt.Location() != time.UTC {
						t.Fatalf("column not reindexed with shared UTC time: %+v %v", other, err)
					}
				}
			case "job":
				job, err := app.JobApplications.Create(ctx, jobapplications.CreateInput{CompanyName: "Before", PositionName: "Keep role", AppliedDate: "2026-11-28", Stage: model.JobStageOffer, Notes: "Clear me", Channel: "Referral"})
				if err != nil {
					t.Fatal(err)
				}
				if _, err := app.JobApplications.Close(ctx, jobapplications.CloseInput{ID: job.ID, Outcome: model.JobOutcomeOfferAccepted, Reason: "Clear reason"}); err != nil {
					t.Fatal(err)
				}
				method = MethodJobsUpdate
				first = UpdateJobParams{ID: job.ID, CompanyName: strPtr("After")}
				second = UpdateJobParams{ID: job.ID, Notes: strPtr(""), ClosureReason: strPtr("")}
				verify = func() {
					got, err := app.JobApplications.Get(ctx, job.ID)
					if err != nil || got.CompanyName != "After" || got.PositionName != "Keep role" || got.Notes != "" || got.Channel != "Referral" || got.ClosureReason != "" || got.Lifecycle != model.JobLifecycleClosed || got.Outcome != model.JobOutcomeOfferAccepted || got.Stage != model.JobStageOffer {
						t.Fatalf("job patch lost fields or workflow: %+v %v", got, err)
					}
					events, err := app.JobApplications.ListEvents(ctx, job.ID)
					if err != nil || len(events) != 2 {
						t.Fatalf("metadata patch changed timeline: %+v %v", events, err)
					}
				}
			}
			a, err := json.Marshal(first)
			if err != nil {
				t.Fatal(err)
			}
			b, err := json.Marshal(second)
			if err != nil {
				t.Fatal(err)
			}
			pause.Store(true)
			done := make(chan error, 2)
			go func() { _, err := NewHandler(app, nil).Call(ctx, method, a); done <- err }()
			<-entered
			started := make(chan struct{})
			go func() { close(started); _, err := NewHandler(app, nil).Call(ctx, method, b); done <- err }()
			<-started
			close(release)
			for range 2 {
				if err := <-done; err != nil {
					t.Fatal(err)
				}
			}
			verify()
		})
	}
}
