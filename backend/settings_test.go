package backend_test

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"aion/backend"
	"aion/backend/model"
	"aion/backend/projects"
	"aion/backend/store"

	_ "modernc.org/sqlite"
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

// Store.IsFresh and App.IsFreshDB report true only when opening a brand-new or uninitialized database and false on reopen even when empty.
func TestFreshDBSignalOnNewAndReopenedDatabase(t *testing.T) {
	if store.SchemaVersion != 3 {
		t.Fatalf("SchemaVersion = %d, want 3", store.SchemaVersion)
	}
	ctx := context.Background()

	// Store.IsFresh on brand-new directory vs reopen of empty DB.
	storeDir := t.TempDir()
	st, err := store.Open(storeDir)
	if err != nil {
		t.Fatal(err)
	}
	if !st.IsFresh() {
		st.Close()
		t.Fatal("expected IsFresh() == true for brand-new store")
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	stReopened, err := store.Open(storeDir)
	if err != nil {
		t.Fatal(err)
	}
	defer stReopened.Close()
	if stReopened.IsFresh() {
		t.Fatal("expected IsFresh() == false when reopening existing empty store")
	}

	// Pre-existing empty 0-byte database file (user_version == 0) is treated as fresh once.
	zeroDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(zeroDir, "aion.sqlite"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	stZero, err := store.Open(zeroDir)
	if err != nil {
		t.Fatal(err)
	}
	if !stZero.IsFresh() {
		stZero.Close()
		t.Fatal("expected IsFresh() == true when migrating from user_version == 0")
	}
	if err := stZero.Close(); err != nil {
		t.Fatal(err)
	}
	stZeroReopen, err := store.Open(zeroDir)
	if err != nil {
		t.Fatal(err)
	}
	defer stZeroReopen.Close()
	if stZeroReopen.IsFresh() {
		t.Fatal("expected IsFresh() == false after reopening migrated DB")
	}

	// App.IsFreshDB mirrors Store.IsFresh across open and reopen.
	appDir := t.TempDir()
	app, err := backend.Open(ctx, backend.Options{DataDir: appDir, DisableScheduler: true})
	if err != nil {
		t.Fatal(err)
	}
	if !app.IsFreshDB() {
		app.Close()
		t.Fatal("expected App.IsFreshDB() == true for brand-new app")
	}
	if err := app.Close(); err != nil {
		t.Fatal(err)
	}
	appReopened, err := backend.Open(ctx, backend.Options{DataDir: appDir, DisableScheduler: true})
	if err != nil {
		t.Fatal(err)
	}
	defer appReopened.Close()
	if appReopened.IsFreshDB() {
		t.Fatal("expected App.IsFreshDB() == false when reopening existing empty app")
	}
}

// Onboarding settings handle missing keys, round-trips, unknown JSON field preservation, corrupt JSON degradation, and future version degradation consistently across Onboarding and LoadWorkbenchSettings.
func TestSettingsOnboardingRoundTripAndDegradation(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	app, err := backend.Open(ctx, backend.Options{DataDir: dir, DisableScheduler: true})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if app != nil {
			_ = app.Close()
		}
	}()

	// Missing key defaults to Version=OnboardingVersion, Dismissed=false, present=false, err=nil.
	state, present, err := app.Settings.Onboarding(ctx)
	if err != nil || present || state != (backend.OnboardingState{Version: backend.OnboardingVersion, Dismissed: false}) {
		t.Fatalf("missing key mismatch: state=%+v present=%v err=%v", state, present, err)
	}
	ws := app.Settings.LoadWorkbenchSettings(ctx)
	if ws.OnboardingErr != nil || ws.OnboardingPresent || ws.Onboarding != state {
		t.Fatalf("LoadWorkbenchSettings missing key mismatch: %+v", ws)
	}

	// Round-trip (including Version <= 0 normalization on write).
	if err := app.Settings.SetOnboarding(ctx, backend.OnboardingState{Version: 0, Dismissed: true}); err != nil {
		t.Fatal(err)
	}
	state, present, err = app.Settings.Onboarding(ctx)
	want := backend.OnboardingState{Version: backend.OnboardingVersion, Dismissed: true}
	if err != nil || !present || state != want {
		t.Fatalf("round-trip dismissed=true mismatch: state=%+v present=%v err=%v", state, present, err)
	}
	ws = app.Settings.LoadWorkbenchSettings(ctx)
	if ws.OnboardingErr != nil || !ws.OnboardingPresent || ws.Onboarding != want {
		t.Fatalf("LoadWorkbenchSettings round-trip mismatch: %+v", ws)
	}

	// Unknown JSON fields are preserved when SetOnboarding updates version/dismissed.
	if err := app.Settings.Set(ctx, "app.onboarding", map[string]any{
		"version":    1,
		"dismissed":  false,
		"extra_flag": "keep-me",
		"nested":     map[string]any{"step": float64(2)},
	}); err != nil {
		t.Fatal(err)
	}
	if err := app.Settings.SetOnboarding(ctx, backend.OnboardingState{Version: 1, Dismissed: true}); err != nil {
		t.Fatal(err)
	}
	var rawObj map[string]any
	if err := app.Settings.Get(ctx, "app.onboarding", &rawObj); err != nil {
		t.Fatal(err)
	}
	wantObj := map[string]any{
		"version":    float64(1),
		"dismissed":  true,
		"extra_flag": "keep-me",
		"nested":     map[string]any{"step": float64(2)},
	}
	if !reflect.DeepEqual(rawObj, wantObj) {
		t.Fatalf("SetOnboarding lost unknown fields: got %#v, want %#v", rawObj, wantObj)
	}

	// Non-positive version stored in DB normalizes to OnboardingVersion on read.
	if err := app.Settings.Set(ctx, "app.onboarding", map[string]any{"version": 0, "dismissed": false}); err != nil {
		t.Fatal(err)
	}
	state, present, err = app.Settings.Onboarding(ctx)
	if err != nil || !present || state != (backend.OnboardingState{Version: backend.OnboardingVersion, Dismissed: false}) {
		t.Fatalf("non-positive version read mismatch: state=%+v present=%v err=%v", state, present, err)
	}

	// Future version (> OnboardingVersion) degrades safely to Dismissed=true with err=nil.
	if err := app.Settings.Set(ctx, "app.onboarding", map[string]any{"version": backend.OnboardingVersion + 1, "dismissed": false, "future": true}); err != nil {
		t.Fatal(err)
	}
	wantFuture := backend.OnboardingState{Version: backend.OnboardingVersion + 1, Dismissed: true}
	state, present, err = app.Settings.Onboarding(ctx)
	if err != nil || !present || state != wantFuture {
		t.Fatalf("future version mismatch: state=%+v present=%v err=%v", state, present, err)
	}
	ws = app.Settings.LoadWorkbenchSettings(ctx)
	if ws.OnboardingErr != nil || !ws.OnboardingPresent || ws.Onboarding != wantFuture {
		t.Fatalf("LoadWorkbenchSettings future version mismatch: %+v", ws)
	}

	// Non-object JSON values degrade safely to Dismissed=true with non-nil error without breaking sibling settings.
	if err := app.Settings.SetTheme(ctx, "dark"); err != nil {
		t.Fatal(err)
	}
	for _, badVal := range []any{12345, nil, []string{"not", "object"}} {
		if err := app.Settings.Set(ctx, "app.onboarding", badVal); err != nil {
			t.Fatal(err)
		}
		state, present, err = app.Settings.Onboarding(ctx)
		if err == nil || !present || state != want {
			t.Fatalf("corrupt value %#v: got state=%+v present=%v err=%v", badVal, state, present, err)
		}
		ws = app.Settings.LoadWorkbenchSettings(ctx)
		if ws.OnboardingErr == nil || !ws.OnboardingPresent || ws.Onboarding != want || ws.ThemeErr != nil || ws.Theme != "dark" {
			t.Fatalf("LoadWorkbenchSettings corrupt value %#v: %+v", badVal, ws)
		}
	}

	// Raw malformed JSON syntax degrades safely and SetOnboarding cleanly replaces it.
	if err := app.Close(); err != nil {
		t.Fatal(err)
	}
	app = nil
	u := store.SQLiteFileURL(filepath.Join(dir, "aion.sqlite"))
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO settings(key,value) VALUES('app.onboarding','{corrupt') ON CONFLICT(key) DO UPDATE SET value=excluded.value`); err != nil {
		db.Close()
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	app, err = backend.Open(ctx, backend.Options{DataDir: dir, DisableScheduler: true})
	if err != nil {
		t.Fatal(err)
	}
	state, present, err = app.Settings.Onboarding(ctx)
	if err == nil || !present || state != want {
		t.Fatalf("malformed JSON mismatch: state=%+v present=%v err=%v", state, present, err)
	}
	ws = app.Settings.LoadWorkbenchSettings(ctx)
	if ws.OnboardingErr == nil || !ws.OnboardingPresent || ws.Onboarding != want || ws.ThemeErr != nil || ws.Theme != "dark" {
		t.Fatalf("LoadWorkbenchSettings malformed JSON mismatch: %+v", ws)
	}
	if err := app.Settings.SetOnboarding(ctx, backend.OnboardingState{Version: backend.OnboardingVersion, Dismissed: false}); err != nil {
		t.Fatal(err)
	}
	state, present, err = app.Settings.Onboarding(ctx)
	if err != nil || !present || state != (backend.OnboardingState{Version: backend.OnboardingVersion, Dismissed: false}) {
		t.Fatalf("SetOnboarding recovery from corrupt JSON failed: state=%+v present=%v err=%v", state, present, err)
	}
}

// v3 backup export and restore succeed and preserve app.onboarding without schema changes.
func TestBackupExportRestorePreservesOnboardingSetting(t *testing.T) {
	ctx := context.Background()
	srcApp, err := backend.Open(ctx, backend.Options{DataDir: t.TempDir(), DisableScheduler: true})
	if err != nil {
		t.Fatal(err)
	}
	defer srcApp.Close()

	if _, _, err := srcApp.Projects.CreateProjectWithTask(ctx,
		projects.ProjectInput{Name: "Quick Start"},
		projects.TaskInput{Title: "First task"},
	); err != nil {
		t.Fatal(err)
	}
	want := backend.OnboardingState{Version: backend.OnboardingVersion, Dismissed: true}
	if err := srcApp.Settings.SetOnboarding(ctx, want); err != nil {
		t.Fatal(err)
	}

	archivePath := filepath.Join(t.TempDir(), "onboarding-v3.zip")
	if err := srcApp.Backups.Export(ctx, archivePath); err != nil {
		t.Fatalf("Export failed: %v", err)
	}

	dstApp, err := backend.Open(ctx, backend.Options{DataDir: t.TempDir(), DisableScheduler: true})
	if err != nil {
		t.Fatal(err)
	}
	defer dstApp.Close()
	if _, err := dstApp.Backups.Restore(ctx, archivePath); err != nil {
		t.Fatalf("Restore failed: %v", err)
	}

	got, present, err := dstApp.Settings.Onboarding(ctx)
	if err != nil || !present || got != want {
		t.Fatalf("restored onboarding mismatch: got=%+v present=%v err=%v", got, present, err)
	}
	ws := dstApp.Settings.LoadWorkbenchSettings(ctx)
	if ws.OnboardingErr != nil || !ws.OnboardingPresent || ws.Onboarding != want {
		t.Fatalf("restored LoadWorkbenchSettings mismatch: %+v", ws)
	}
}

// NormalizeShortcut canonicalizes valid modifier/key combinations and rejects bare keys, shift-only combos, reserved shortcuts, and malformed inputs.
func TestNormalizeShortcutValidationAndCanonicalization(t *testing.T) {
	// Registry helpers return fresh copies in canonical order.
	order := backend.ShortcutActionOrder()
	wantOrder := []string{
		backend.ShortcutNavFocus,
		backend.ShortcutNavProjects,
		backend.ShortcutNavJobs,
		backend.ShortcutNavSettings,
		backend.ShortcutCommandPalette,
		backend.ShortcutPageSearch,
	}
	if !reflect.DeepEqual(order, wantOrder) {
		t.Fatalf("ShortcutActionOrder() = %v, want %v", order, wantOrder)
	}
	order[0] = "mutated"
	if backend.ShortcutActionOrder()[0] != backend.ShortcutNavFocus {
		t.Fatal("ShortcutActionOrder() did not return a fresh copy")
	}
	defs := backend.DefaultShortcuts()
	defs[backend.ShortcutNavFocus] = "alt+9"
	if backend.DefaultShortcuts()[backend.ShortcutNavFocus] != "mod+1" {
		t.Fatal("DefaultShortcuts() did not return a fresh copy")
	}

	validCases := []struct {
		in   string
		want string
	}{
		{"mod+1", "mod+1"},
		{"MOD+K", "mod+k"},
		{"  Shift + Alt + Ctrl + Super + Mod + K  ", "mod+ctrl+alt+shift+super+k"},
		{"shift+mod+mod+SHIFT+P", "mod+shift+p"},
		{"mod+,", "mod+,"},
		{"mod+.", "mod+."},
		{"mod+/", "mod+/"},
		{"mod+-", "mod+-"},
		{"mod+=", "mod+="},
		{"mod+;", "mod+;"},
		{"mod+'", "mod+'"},
		{"mod+[", "mod+["},
		{"mod+]", "mod+]"},
		{"mod+\\", "mod+\\"},
		{"mod+`", "mod+`"},
		{"alt+Space", "alt+space"},
		{"ctrl+F1", "ctrl+f1"},
		{"super+f12", "super+f12"},
		{"ctrl+c", "ctrl+c"},
		{"alt+q", "alt+q"},
	}
	for _, tc := range validCases {
		got, err := backend.NormalizeShortcut(tc.in)
		if err != nil {
			t.Errorf("NormalizeShortcut(%q) unexpected error: %v", tc.in, err)
			continue
		}
		if got != tc.want {
			t.Errorf("NormalizeShortcut(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	// Bare keys and shift-only combos must be rejected with the missing-modifier message.
	for _, raw := range []string{"a", "1", ",", "f1", "space", "shift+a", "SHIFT+F2", "shift+shift+k"} {
		_, err := backend.NormalizeShortcut(raw)
		if !errors.Is(err, model.ErrInvalid) || !strings.Contains(err.Error(), "快捷键必须包含 Command / Ctrl / Alt 修饰键") {
			t.Errorf("NormalizeShortcut(%q) err=%v, want ErrInvalid with modifier message", raw, err)
		}
	}

	// Reserved system/editing shortcuts must be rejected even with mixed casing or reordered modifiers.
	for _, raw := range []string{
		"mod+c", "mod+v", "mod+x", "mod+a", "mod+z",
		"mod+shift+z", "SHIFT+MOD+Z", "mod+q", "mod+w", "mod+h", "mod+m",
	} {
		_, err := backend.NormalizeShortcut(raw)
		if !errors.Is(err, model.ErrInvalid) || !strings.Contains(err.Error(), "该快捷键为系统保留快捷键，无法占用") {
			t.Errorf("NormalizeShortcut(%q) err=%v, want ErrInvalid with reserved message", raw, err)
		}
	}

	// Malformed or unsupported tokens must fail with ErrInvalid.
	for _, raw := range []string{
		"", "   ", "+", "mod+", "+k", "mod++k", "mod", "mod+shift",
		"mod+a+b", "mod+enter", "mod+esc", "mod+f0", "mod+f13", "cmd+k",
	} {
		if got, err := backend.NormalizeShortcut(raw); !errors.Is(err, model.ErrInvalid) {
			t.Errorf("NormalizeShortcut(%q) = (%q, %v), want ErrInvalid", raw, got, err)
		}
	}
}

// Shortcuts settings handle defaults, custom round-trips, swaps, conflict rejection, reset to defaults, and lenient degradation consistently across Shortcuts and LoadWorkbenchSettings.
func TestSettingsShortcutsRoundTripValidationAndDegradation(t *testing.T) {
	if store.SchemaVersion != 3 {
		t.Fatalf("SchemaVersion = %d, want 3", store.SchemaVersion)
	}
	ctx := context.Background()
	dir := t.TempDir()
	app, err := backend.Open(ctx, backend.Options{DataDir: dir, DisableScheduler: true})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if app != nil {
			_ = app.Close()
		}
	}()

	// Missing key returns defaults with nil error.
	wantDefaults := backend.DefaultShortcuts()
	got, err := app.Settings.Shortcuts(ctx)
	if err != nil || !reflect.DeepEqual(got, wantDefaults) {
		t.Fatalf("missing key mismatch: got=%v err=%v", got, err)
	}
	ws := app.Settings.LoadWorkbenchSettings(ctx)
	if ws.ShortcutsErr != nil || !reflect.DeepEqual(ws.Shortcuts, wantDefaults) {
		t.Fatalf("LoadWorkbenchSettings missing key mismatch: %+v", ws)
	}

	// Saving custom bindings stores only non-default overrides and round-trips full effective map.
	if err := app.Settings.SetShortcuts(ctx, map[string]string{
		backend.ShortcutCommandPalette: "Shift + Mod + P",
		backend.ShortcutPageSearch:     "ALT+/",
		backend.ShortcutNavFocus:       "mod+1", // matches default; should not be stored as override
	}); err != nil {
		t.Fatal(err)
	}
	var stored map[string]string
	if err := app.Settings.Get(ctx, "app.shortcuts", &stored); err != nil {
		t.Fatal(err)
	}
	wantStored := map[string]string{
		backend.ShortcutCommandPalette: "mod+shift+p",
		backend.ShortcutPageSearch:     "alt+/",
	}
	if !reflect.DeepEqual(stored, wantStored) {
		t.Fatalf("stored overrides mismatch: got=%v want=%v", stored, wantStored)
	}
	wantCustom := backend.DefaultShortcuts()
	wantCustom[backend.ShortcutCommandPalette] = "mod+shift+p"
	wantCustom[backend.ShortcutPageSearch] = "alt+/"
	got, err = app.Settings.Shortcuts(ctx)
	if err != nil || !reflect.DeepEqual(got, wantCustom) {
		t.Fatalf("custom round-trip mismatch: got=%v err=%v", got, err)
	}
	ws = app.Settings.LoadWorkbenchSettings(ctx)
	if ws.ShortcutsErr != nil || !reflect.DeepEqual(ws.Shortcuts, wantCustom) {
		t.Fatalf("LoadWorkbenchSettings custom mismatch: %+v", ws)
	}

	// Swapping two actions' bindings in a single call succeeds and round-trips cleanly.
	if err := app.Settings.SetShortcuts(ctx, map[string]string{
		backend.ShortcutNavFocus:    "mod+2",
		backend.ShortcutNavProjects: "mod+1",
	}); err != nil {
		t.Fatalf("swap failed: %v", err)
	}
	wantSwap := backend.DefaultShortcuts()
	wantSwap[backend.ShortcutNavFocus] = "mod+2"
	wantSwap[backend.ShortcutNavProjects] = "mod+1"
	got, err = app.Settings.Shortcuts(ctx)
	if err != nil || !reflect.DeepEqual(got, wantSwap) {
		t.Fatalf("swap round-trip mismatch: got=%v err=%v", got, err)
	}

	// Conflict rejection (both explicit duplicate and collision with another action's default), unknown action, and reserved combo leave persisted value untouched.
	badInputs := []map[string]string{
		{backend.ShortcutNavFocus: "mod+9", backend.ShortcutNavProjects: "MOD+9"},
		{backend.ShortcutNavFocus: "mod+2"}, // collides with nav_projects default
		{"unknown_action": "mod+9"},
		{backend.ShortcutCommandPalette: "mod+c"},
		{backend.ShortcutCommandPalette: "shift+k"},
	}
	for _, in := range badInputs {
		if err := app.Settings.SetShortcuts(ctx, in); !errors.Is(err, model.ErrInvalid) {
			t.Errorf("SetShortcuts(%v) err=%v, want ErrInvalid", in, err)
		}
	}
	got, err = app.Settings.Shortcuts(ctx)
	if err != nil || !reflect.DeepEqual(got, wantSwap) {
		t.Fatalf("failed writes mutated persisted shortcuts: got=%v err=%v", got, err)
	}

	// Resetting to defaults stores {} cleanly and returns full default map on read.
	if err := app.Settings.SetShortcuts(ctx, backend.DefaultShortcuts()); err != nil {
		t.Fatal(err)
	}
	var rawStored map[string]string
	if err := app.Settings.Get(ctx, "app.shortcuts", &rawStored); err != nil {
		t.Fatal(err)
	}
	if len(rawStored) != 0 {
		t.Fatalf("expected empty overrides map {}, got %v", rawStored)
	}
	got, err = app.Settings.Shortcuts(ctx)
	if err != nil || !reflect.DeepEqual(got, wantDefaults) {
		t.Fatalf("reset round-trip mismatch: got=%v err=%v", got, err)
	}

	// Lenient load ignores unknown future action IDs, invalid/reserved entries, and colliding overrides without returning an error.
	if err := app.Settings.Set(ctx, "app.shortcuts", map[string]any{
		"future_action_v9":             "mod+9",
		backend.ShortcutCommandPalette: "MOD+SHIFT+K",
		backend.ShortcutPageSearch:     "mod+c", // reserved -> ignored
		backend.ShortcutNavJobs:        12345,   // non-string -> ignored
		backend.ShortcutNavFocus:       "mod+2", // collides with untouched nav_projects default -> ignored
	}); err != nil {
		t.Fatal(err)
	}
	wantLenient := backend.DefaultShortcuts()
	wantLenient[backend.ShortcutCommandPalette] = "mod+shift+k"
	got, err = app.Settings.Shortcuts(ctx)
	if err != nil || !reflect.DeepEqual(got, wantLenient) {
		t.Fatalf("lenient load mismatch: got=%v err=%v", got, err)
	}
	ws = app.Settings.LoadWorkbenchSettings(ctx)
	if ws.ShortcutsErr != nil || !reflect.DeepEqual(ws.Shortcuts, wantLenient) {
		t.Fatalf("LoadWorkbenchSettings lenient mismatch: %+v", ws)
	}

	// Duplicate overrides with cascading collision still produce 6 unique valid bindings.
	cascading, err := backend.ParseShortcutsJSON(`{"nav_focus":"mod+9","nav_projects":"mod+9","nav_jobs":"mod+2"}`)
	if err != nil {
		t.Fatalf("ParseShortcutsJSON cascading unexpected error: %v", err)
	}
	wantCascading := backend.DefaultShortcuts()
	wantCascading[backend.ShortcutNavFocus] = "mod+9"
	if !reflect.DeepEqual(cascading, wantCascading) {
		t.Fatalf("cascading collision mismatch: got=%v want=%v", cascading, wantCascading)
	}

	// Non-object JSON values degrade to defaults with non-nil error without affecting sibling settings.
	if err := app.Settings.SetTheme(ctx, "dark"); err != nil {
		t.Fatal(err)
	}
	for _, badVal := range []any{12345, nil, []string{"not", "object"}} {
		if err := app.Settings.Set(ctx, "app.shortcuts", badVal); err != nil {
			t.Fatal(err)
		}
		got, err = app.Settings.Shortcuts(ctx)
		if err == nil || !reflect.DeepEqual(got, wantDefaults) {
			t.Fatalf("corrupt value %#v: got=%v err=%v", badVal, got, err)
		}
		ws = app.Settings.LoadWorkbenchSettings(ctx)
		if ws.ShortcutsErr == nil || !reflect.DeepEqual(ws.Shortcuts, wantDefaults) || ws.ThemeErr != nil || ws.Theme != "dark" {
			t.Fatalf("LoadWorkbenchSettings corrupt value %#v: %+v", badVal, ws)
		}
	}

	// Raw malformed JSON degrades cleanly and SetShortcuts recovers cleanly.
	if err := app.Close(); err != nil {
		t.Fatal(err)
	}
	app = nil
	u := store.SQLiteFileURL(filepath.Join(dir, "aion.sqlite"))
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO settings(key,value) VALUES('app.shortcuts','{corrupt') ON CONFLICT(key) DO UPDATE SET value=excluded.value`); err != nil {
		db.Close()
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	app, err = backend.Open(ctx, backend.Options{DataDir: dir, DisableScheduler: true})
	if err != nil {
		t.Fatal(err)
	}
	got, err = app.Settings.Shortcuts(ctx)
	if err == nil || !reflect.DeepEqual(got, wantDefaults) {
		t.Fatalf("malformed JSON mismatch: got=%v err=%v", got, err)
	}
	ws = app.Settings.LoadWorkbenchSettings(ctx)
	if ws.ShortcutsErr == nil || !reflect.DeepEqual(ws.Shortcuts, wantDefaults) || ws.ThemeErr != nil || ws.Theme != "dark" {
		t.Fatalf("LoadWorkbenchSettings malformed JSON mismatch: %+v", ws)
	}
	if err := app.Settings.SetShortcuts(ctx, map[string]string{backend.ShortcutPageSearch: "mod+/"}); err != nil {
		t.Fatalf("SetShortcuts recovery failed: %v", err)
	}
	got, err = app.Settings.Shortcuts(ctx)
	wantRecovered := backend.DefaultShortcuts()
	wantRecovered[backend.ShortcutPageSearch] = "mod+/"
	if err != nil || !reflect.DeepEqual(got, wantRecovered) {
		t.Fatalf("recovered shortcuts mismatch: got=%v err=%v", got, err)
	}
}

// v3 backup export and restore succeed and preserve app.shortcuts without schema changes.
func TestBackupExportRestorePreservesShortcutsSetting(t *testing.T) {
	ctx := context.Background()
	srcApp, err := backend.Open(ctx, backend.Options{DataDir: t.TempDir(), DisableScheduler: true})
	if err != nil {
		t.Fatal(err)
	}
	defer srcApp.Close()

	if err := srcApp.Settings.SetShortcuts(ctx, map[string]string{
		backend.ShortcutCommandPalette: "mod+shift+p",
		backend.ShortcutPageSearch:     "alt+f",
	}); err != nil {
		t.Fatal(err)
	}
	want := backend.DefaultShortcuts()
	want[backend.ShortcutCommandPalette] = "mod+shift+p"
	want[backend.ShortcutPageSearch] = "alt+f"

	archivePath := filepath.Join(t.TempDir(), "shortcuts-v3.zip")
	if err := srcApp.Backups.Export(ctx, archivePath); err != nil {
		t.Fatalf("Export failed: %v", err)
	}

	dstApp, err := backend.Open(ctx, backend.Options{DataDir: t.TempDir(), DisableScheduler: true})
	if err != nil {
		t.Fatal(err)
	}
	defer dstApp.Close()
	if _, err := dstApp.Backups.Restore(ctx, archivePath); err != nil {
		t.Fatalf("Restore failed: %v", err)
	}

	got, err := dstApp.Settings.Shortcuts(ctx)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("restored shortcuts mismatch: got=%v err=%v", got, err)
	}
	ws := dstApp.Settings.LoadWorkbenchSettings(ctx)
	if ws.ShortcutsErr != nil || !reflect.DeepEqual(ws.Shortcuts, want) {
		t.Fatalf("restored LoadWorkbenchSettings mismatch: %+v", ws)
	}
}
