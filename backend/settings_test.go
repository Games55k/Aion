package backend_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"aion/backend"
	"aion/backend/model"
)

// UpdateCheckPolicy persists enabled state and check interval while rejecting out-of-range durations.
func TestSettingsUpdateCheckPolicyRoundTripAndValidation(t *testing.T) {
	ctx := context.Background()
	app, err := backend.Open(ctx, backend.Options{
		DataDir:          t.TempDir(),
		DisableScheduler: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()

	got, err := app.Settings.UpdateCheckPolicy(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Enabled || got.Interval != 24*time.Hour {
		t.Fatalf("unexpected initial policy: %+v", got)
	}

	want := backend.UpdateCheckPolicy{Enabled: false, Interval: 12 * time.Hour}
	if err := app.Settings.SetUpdateCheckPolicy(ctx, want); err != nil {
		t.Fatal(err)
	}
	got, err = app.Settings.UpdateCheckPolicy(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("round-trip mismatch: got %+v, want %+v", got, want)
	}

	for _, bad := range []time.Duration{0, -time.Hour, 30 * time.Second, 366 * 24 * time.Hour} {
		err := app.Settings.SetUpdateCheckPolicy(ctx, backend.UpdateCheckPolicy{Enabled: true, Interval: bad})
		if !errors.Is(err, model.ErrInvalid) {
			t.Fatalf("expected ErrInvalid for interval %v, got %v", bad, err)
		}
	}
}

// HiddenModules defaults to empty, deduplicates and sorts persisted module IDs, and rejects invalid IDs.
func TestSettingsHiddenModulesRoundTripAndValidation(t *testing.T) {
	ctx := context.Background()
	app, err := backend.Open(ctx, backend.Options{
		DataDir:          t.TempDir(),
		DisableScheduler: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()

	got, err := app.Settings.HiddenModules(ctx)
	if err != nil || len(got) != 0 {
		t.Fatalf("expected empty default hidden modules, got %v err=%v", got, err)
	}

	if err := app.Settings.SetHiddenModules(ctx, []string{"job_applications", "projects", "job_applications"}); err != nil {
		t.Fatal(err)
	}
	got, err = app.Settings.HiddenModules(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != "job_applications" || got[1] != "projects" {
		t.Fatalf("expected sorted deduplicated modules, got %v", got)
	}

	if err := app.Settings.SetHiddenModules(ctx, []string{"Bad Module!"}); !errors.Is(err, model.ErrInvalid) {
		t.Fatalf("expected ErrInvalid for bad module id, got %v", err)
	}
}

// LoadWorkbenchSettings returns the same values and per-key decode errors as reading theme, update-check, and hidden modules individually.
func TestLoadWorkbenchSettingsMatchesIndividualGetters(t *testing.T) {
	ctx := context.Background()
	app, err := backend.Open(ctx, backend.Options{
		DataDir:          t.TempDir(),
		DisableScheduler: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()

	// Defaults when no rows exist yet.
	ws := app.Settings.LoadWorkbenchSettings(ctx)
	if ws.ThemeErr != nil || ws.Theme != "system" {
		t.Fatalf("default theme mismatch: %+v", ws)
	}
	if ws.UpdateCheckErr != nil || ws.UpdateCheckPolicy != backend.DefaultUpdateCheckPolicy() {
		t.Fatalf("default update policy mismatch: %+v", ws)
	}
	if ws.HiddenModulesErr != nil || len(ws.HiddenModules) != 0 {
		t.Fatalf("default hidden modules mismatch: %+v", ws)
	}
	if ws.BoardAutoSortPriorityErr != nil || ws.BoardAutoSortPriority {
		t.Fatalf("default board auto-sort priority mismatch: %+v", ws)
	}

	// Configured values.
	if err := app.Settings.SetTheme(ctx, "dark"); err != nil {
		t.Fatal(err)
	}
	wantUp := backend.UpdateCheckPolicy{Enabled: false, Interval: 6 * time.Hour}
	if err := app.Settings.SetUpdateCheckPolicy(ctx, wantUp); err != nil {
		t.Fatal(err)
	}
	if err := app.Settings.SetHiddenModules(ctx, []string{"job_applications"}); err != nil {
		t.Fatal(err)
	}
	if err := app.Settings.SetBoardAutoSortPriority(ctx, true); err != nil {
		t.Fatal(err)
	}

	ws = app.Settings.LoadWorkbenchSettings(ctx)
	if ws.ThemeErr != nil || ws.Theme != "dark" {
		t.Fatalf("theme mismatch: %+v", ws)
	}
	if ws.UpdateCheckErr != nil || ws.UpdateCheckPolicy != wantUp {
		t.Fatalf("update policy mismatch: %+v", ws)
	}
	if ws.HiddenModulesErr != nil || len(ws.HiddenModules) != 1 || ws.HiddenModules[0] != "job_applications" {
		t.Fatalf("hidden modules mismatch: %+v", ws)
	}
	if ws.BoardAutoSortPriorityErr != nil || !ws.BoardAutoSortPriority {
		t.Fatalf("board auto-sort priority mismatch: %+v", ws)
	}
	if got, err := app.Settings.BoardAutoSortPriority(ctx); err != nil || !got {
		t.Fatalf("BoardAutoSortPriority getter mismatch: got=%v err=%v", got, err)
	}

	// Corrupting one setting key must isolate the error to that key without breaking sibling settings.
	if err := app.Settings.Set(ctx, "app.hidden_modules", 12345); err != nil {
		t.Fatal(err)
	}
	ws = app.Settings.LoadWorkbenchSettings(ctx)
	if ws.ThemeErr != nil || ws.Theme != "dark" || ws.UpdateCheckErr != nil || ws.UpdateCheckPolicy != wantUp || ws.BoardAutoSortPriorityErr != nil || !ws.BoardAutoSortPriority {
		t.Fatalf("sibling settings affected by corrupt hidden_modules: %+v", ws)
	}
	if ws.HiddenModulesErr == nil {
		t.Fatalf("expected decode error for corrupt app.hidden_modules")
	}
}
