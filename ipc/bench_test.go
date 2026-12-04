package ipc

import (
	"context"
	"testing"
	"time"

	"aion/backend"
	"aion/backend/projects"
)

// Benchmarks live IPC socket round-trip for workspace.summary.
func BenchmarkIPCSocketWorkspaceSummary(b *testing.B) {
	ctx := context.Background()
	dir := b.TempDir()
	now := func() time.Time { return time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC) }
	app, err := backend.Open(ctx, backend.Options{DataDir: dir, DisableScheduler: true, Now: now})
	if err != nil {
		b.Fatal(err)
	}
	defer app.Close()
	p, err := app.Projects.CreateProject(ctx, projects.ProjectInput{Name: "IPC Bench"})
	if err != nil {
		b.Fatal(err)
	}
	for i := 0; i < 50; i++ {
		if _, err := app.Projects.CreateTask(ctx, p.ID, projects.TaskInput{Title: "Task"}); err != nil {
			b.Fatal(err)
		}
	}
	srv, err := StartServer(dir, NewHandler(app, nil))
	if err != nil {
		b.Fatal(err)
	}
	defer srv.Close()
	router, err := NewRouter(RouterOptions{DataDir: dir, Now: now})
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if _, err := router.Call(ctx, MethodWorkspaceSummary, nil); err != nil {
			b.Fatal(err)
		}
	}
}

// Benchmarks offline fallback Router.Call when GUI is not running.
func BenchmarkIPCOfflineProjectsList(b *testing.B) {
	ctx := context.Background()
	dir := b.TempDir()
	now := func() time.Time { return time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC) }
	app, err := backend.Open(ctx, backend.Options{DataDir: dir, DisableScheduler: true, Now: now})
	if err != nil {
		b.Fatal(err)
	}
	if _, err := app.Projects.CreateProject(ctx, projects.ProjectInput{Name: "Offline Bench"}); err != nil {
		b.Fatal(err)
	}
	_ = app.Close()
	router, err := NewRouter(RouterOptions{DataDir: dir, Now: now})
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if _, err := router.Call(ctx, MethodProjectsList, nil); err != nil {
			b.Fatal(err)
		}
	}
}
