package projects

import (
	"context"
	"fmt"
	"testing"
	"time"

	"aion/backend/model"
	"aion/backend/store"
)

func seedProjectBenchData(b *testing.B, projectCount, tasksPerProject int) (*store.Store, *Service, string, []string) {
	b.Helper()
	s, err := store.Open(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = s.Close() })
	now := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
	svc := New(s, Options{Now: func() time.Time { return now }})
	ctx := context.Background()

	var firstProjectID string
	var firstColIDs []string
	statuses := []model.Status{model.Planned, model.InProgress, model.Done}
	priorities := []model.Priority{model.NoPriority, model.Low, model.Medium, model.High, model.Urgent}
	for p := 0; p < projectCount; p++ {
		proj, err := svc.CreateProject(ctx, ProjectInput{
			Name:        fmt.Sprintf("Project %02d", p),
			Icon:        "folder",
			Description: fmt.Sprintf("Project description %d for benchmark", p),
		})
		if err != nil {
			b.Fatal(err)
		}
		if p == 0 {
			firstProjectID = proj.ID
		}
		for i := 0; i < tasksPerProject; i++ {
			st := statuses[i%len(statuses)]
			var tags []string
			if i%3 == 0 {
				tags = []string{"backend", fmt.Sprintf("sprint-%d", i%5)}
			}
			var subs []model.Subtask
			if i%4 == 0 {
				subs = []model.Subtask{
					{Title: "Design", Done: true},
					{Title: "Implement", Done: false},
				}
			}
			due := ""
			if i%5 == 0 {
				due = fmt.Sprintf("2026-12-%02d", (i%28)+1)
			}
			task, err := svc.CreateTask(ctx, proj.ID, TaskInput{
				Title:       fmt.Sprintf("Task %d-%03d optimize query", p, i),
				Description: fmt.Sprintf("Detailed markdown description for task %d in project %d", i, p),
				Status:      st,
				Priority:    priorities[i%len(priorities)],
				Tags:        tags,
				Subtasks:    subs,
				DueDate:     due,
			})
			if err != nil {
				b.Fatal(err)
			}
			if p == 0 && st == model.Planned {
				firstColIDs = append(firstColIDs, task.ID)
			}
		}
	}
	return s, svc, firstProjectID, firstColIDs
}

// Benchmarks full-project task listing (unfiltered) with realistic JSON tags/subtasks and RFC3339Nano timestamps.
func BenchmarkListTasks(b *testing.B) {
	_, svc, projID, _ := seedProjectBenchData(b, 1, 300)
	ctx := context.Background()
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		tasks, err := svc.ListTasks(ctx, projID, TaskFilter{})
		if err != nil || len(tasks) != 300 {
			b.Fatalf("ListTasks: len=%d err=%v", len(tasks), err)
		}
	}
}

// Benchmarks filtered SearchTasks across multiple projects where most rows do not match query/tags.
func BenchmarkSearchTasksFiltered(b *testing.B) {
	_, svc, _, _ := seedProjectBenchData(b, 5, 100)
	ctx := context.Background()
	filter := SearchTasksFilter{Query: "099", Tags: []string{"backend"}}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		tasks, err := svc.SearchTasks(ctx, filter)
		if err != nil || len(tasks) == 0 {
			b.Fatalf("SearchTasks: len=%d err=%v", len(tasks), err)
		}
	}
}

// Benchmarks adjacent task swap via ReorderTasks in a 200-task column.
func BenchmarkReorderTasksSwap(b *testing.B) {
	_, svc, projID, colIDs := seedProjectBenchData(b, 1, 600)
	ctx := context.Background()
	if len(colIDs) < 2 {
		b.Fatal("insufficient column tasks")
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		colIDs[0], colIDs[1] = colIDs[1], colIDs[0]
		if err := svc.ReorderTasks(ctx, projID, model.Planned, colIDs); err != nil {
			b.Fatal(err)
		}
	}
}

// Benchmarks in-memory TaskFilter matching across 500 board tasks.
func BenchmarkTaskFilterMatches(b *testing.B) {
	_, svc, projID, _ := seedProjectBenchData(b, 1, 500)
	tasks, err := svc.ListTasks(context.Background(), projID, TaskFilter{})
	if err != nil {
		b.Fatal(err)
	}
	filter := TaskFilter{Query: "OPTIMIZE", Tags: []string{"backend", "sprint-0"}}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		matched := 0
		for _, t := range tasks {
			if filter.Matches(t) {
				matched++
			}
		}
		if matched == 0 {
			b.Fatal("expected matches")
		}
	}
}
