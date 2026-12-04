package jobapplications

import (
	"context"
	"fmt"
	"testing"
	"time"

	"aion/backend/model"
	"aion/backend/store"
)

func seedJobBenchData(b *testing.B, count int) (*Service, []model.JobApplication) {
	b.Helper()
	s, err := store.Open(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = s.Close() })
	now := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
	svc := New(s, Options{Now: func() time.Time { return now }})
	ctx := context.Background()

	stages := model.AllJobStages()
	for i := 0; i < count; i++ {
		now = now.Add(time.Minute)
		_, err := svc.Create(ctx, CreateInput{
			CompanyName:    fmt.Sprintf("Company %03d Tech", i),
			PositionName:   fmt.Sprintf("Senior Go Engineer %d", i%10),
			AppliedDate:    fmt.Sprintf("2026-11-%02d", (i%28)+1),
			Stage:          stages[i%len(stages)],
			ApplicationURL: fmt.Sprintf("https://jobs-%d.example.com/role/%d", i%30, i),
			Channel:        "官网",
			Notes:          "Interview notes line 1\nInterview notes line 2",
		})
		if err != nil {
			b.Fatal(err)
		}
	}
	apps, err := svc.List(ctx)
	if err != nil {
		b.Fatal(err)
	}
	return svc, apps
}

// Benchmarks listing and sorting 300 job applications from SQLite.
func BenchmarkJobApplicationsList(b *testing.B) {
	svc, _ := seedJobBenchData(b, 300)
	ctx := context.Background()
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		apps, err := svc.List(ctx)
		if err != nil || len(apps) != 300 {
			b.Fatalf("List: len=%d err=%v", len(apps), err)
		}
	}
}

// Benchmarks in-memory filtering and sorting of 500 job applications.
func BenchmarkFilterApplications(b *testing.B) {
	_, apps := seedJobBenchData(b, 500)
	filter := Filter{View: ViewActive, Query: "Engineer 5"}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		out := FilterApplications(apps, filter, SortUpdatedDesc)
		if len(out) == 0 {
			b.Fatal("expected matches")
		}
	}
}
