package frontend

import (
	"context"
	"math"
	"strings"
	"testing"
	"time"

	"aion/backend"
	"aion/backend/jobapplications"
	"aion/backend/model"
	"aion/backend/projects"

	"github.com/egoist/mygo/ui"
)

func seedShortcutsTestWorkspace(t *testing.T, app *backend.App) (model.Project, model.Task, model.JobApplication) {
	t.Helper()
	ctx := context.Background()
	proj, err := app.Projects.CreateProject(ctx, projects.ProjectInput{
		Name:        "Aion Desktop",
		Description: "本地优先工作台研发",
		Icon:        "code",
	})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	task, err := app.Projects.CreateTask(ctx, proj.ID, projects.TaskInput{
		Title:    "完善快捷键自定义与提示",
		Status:   model.InProgress,
		Priority: model.High,
		Tags:     []string{"ux"},
	})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	job, err := app.JobApplications.Create(ctx, jobapplications.CreateInput{
		CompanyName:  "Linear",
		PositionName: "Staff Engineer",
		AppliedDate:  "2026-12-20",
		Stage:        model.JobStageInterview1,
	})
	if err != nil {
		t.Fatalf("CreateJob: %v", err)
	}
	return proj, task, job
}

func scrollSettingsToShortcutsCard(t *testing.T, tt *ui.Tester) {
	t.Helper()
	tt.Advance(400 * time.Millisecond)
	for range 12 {
		heading, okHead := tt.Find("快捷键")
		lastBtn, okLast := tt.Find("修改快捷键 页内搜索与筛选")
		if okHead && okLast && heading.Y >= 80 && heading.Y <= 220 && lastBtn.Y+lastBtn.H <= 760 {
			return
		}
		if okHead {
			delta := heading.Y - 120
			if math.Abs(float64(delta)) < 2 {
				return
			}
			tt.Scroll(640, 400, 0, delta)
			tt.Frame()
		} else {
			tt.Scroll(640, 400, 0, 200)
			tt.Frame()
		}
	}
}

// Settings Shortcuts card lists all six configurable shortcuts with default keycaps, hides reset controls at defaults, and displays the common operations reference note.
func TestSettingsShortcutsCardDisplaysAllDefaults(t *testing.T) {
	_, wb, tt := openTestWorkbench(t, t.TempDir(), Host{})
	wb.NavigateTo(NavSettings)
	tt.Frame()
	scrollSettingsToShortcutsCard(t, tt)

	if !tt.HasText("快捷键") {
		t.Fatalf("expected Settings shortcuts section heading, got %v", tt.Texts())
	}
	if !tt.HasText("通用操作：Esc 关闭弹窗与抽屉 · ↑ ↓ 切换列表项 · Enter 确认") {
		t.Fatalf("expected common-ops reference note in Settings shortcuts card, got %v", tt.Texts())
	}
	if tt.HasText("恢复默认") {
		t.Fatal("header 恢复默认 button must not appear when all shortcuts are default")
	}

	for _, id := range backend.ShortcutActionOrder() {
		meta := shortcutMeta(id)
		if !tt.HasText(meta.Title) {
			t.Errorf("missing shortcut title %q for %s", meta.Title, id)
		}
		if !tt.HasText(meta.Description) {
			t.Errorf("missing shortcut description %q for %s", meta.Description, id)
		}
		label := wb.shortcutLabel(id)
		if !tt.HasText(label) {
			t.Errorf("missing default keycap %q for %s", label, id)
		}
		if _, ok := tt.Access("修改快捷键 " + meta.Title); !ok {
			t.Errorf("missing edit button accessibility label for %s", id)
		}
		if _, ok := tt.Access("重置快捷键 " + meta.Title); ok {
			t.Errorf("per-row reset button must not appear for default shortcut %s", id)
		}
	}
}

// Recording a shortcut supports Escape cancel, saves and persists custom bindings to SQLite, displays reset controls, and live-rebinds navigation, Command Palette, and Page Search while unbinding old defaults.
func TestShortcutsRecordingCancelSavePersistAndLiveRebind(t *testing.T) {
	dataDir := t.TempDir()
	app, wb, tt := openTestWorkbench(t, dataDir, Host{})
	proj, _, _ := seedShortcutsTestWorkspace(t, app)
	wb.ReloadAll()
	wb.SelectProject(proj.ID)
	wb.NavigateTo(NavSettings)
	tt.Frame()
	scrollSettingsToShortcutsCard(t, tt)

	// Start recording nav_projects and cancel cleanly with Escape.
	projBtn := "修改快捷键 " + shortcutMeta(backend.ShortcutNavProjects).Title
	if err := tt.Click(projBtn); err != nil {
		t.Fatalf("click %s: %v", projBtn, err)
	}
	tt.Frame()
	if wb.recordingShortcutID != backend.ShortcutNavProjects || !tt.HasText("请按下快捷键…") {
		t.Fatalf("expected recording state for nav_projects, id=%q texts=%v", wb.recordingShortcutID, tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if wb.recordingShortcutID != "" || tt.HasText("请按下快捷键…") {
		t.Fatalf("expected Escape to cancel recording cleanly, id=%q", wb.recordingShortcutID)
	}
	if wb.shortcutCombo(backend.ShortcutNavProjects) != "mod+2" {
		t.Fatalf("cancelled recording mutated combo: got %q", wb.shortcutCombo(backend.ShortcutNavProjects))
	}

	// Record custom combos interactively for all 6 actions.
	rebinds := []struct {
		id    string
		mods  ui.Modifiers
		key   ui.Key
		combo string
	}{
		{backend.ShortcutNavProjects, ui.Cmd | ui.Shift, ui.KeyP, "mod+shift+p"},
		{backend.ShortcutNavFocus, ui.Cmd | ui.Shift, ui.Key1, "mod+shift+1"},
		{backend.ShortcutNavJobs, ui.Cmd | ui.Shift, ui.Key3, "mod+shift+3"},
		{backend.ShortcutNavSettings, ui.Cmd | ui.Shift, ui.KeyComma, "mod+shift+,"},
		{backend.ShortcutCommandPalette, ui.Cmd | ui.Shift, ui.KeyK, "mod+shift+k"},
		{backend.ShortcutPageSearch, ui.Cmd | ui.Shift, ui.KeyF, "mod+shift+f"},
	}

	for _, rb := range rebinds {
		meta := shortcutMeta(rb.id)
		btnLabel := "修改快捷键 " + meta.Title
		if err := tt.Click(btnLabel); err != nil {
			t.Fatalf("click %s: %v", btnLabel, err)
		}
		tt.Frame()
		if wb.recordingShortcutID != rb.id || !tt.HasText("请按下快捷键…") {
			t.Fatalf("expected recording state for %s, got id=%q", rb.id, wb.recordingShortcutID)
		}
		tt.Key(rb.mods, rb.key)
		tt.Frame()
		if wb.recordingShortcutID != "" || wb.shortcutEditErr != "" {
			t.Fatalf("recording %s failed: id=%q err=%q", rb.id, wb.recordingShortcutID, wb.shortcutEditErr)
		}
		if got := wb.shortcutCombo(rb.id); got != rb.combo {
			t.Fatalf("shortcut %s combo = %q, want %q", rb.id, got, rb.combo)
		}
		if _, ok := tt.Access("重置快捷键 " + meta.Title); !ok {
			t.Fatalf("expected per-row reset button for customized shortcut %s", rb.id)
		}
	}
	if !tt.HasText("恢复默认") {
		t.Fatal("expected header 恢复默认 button when shortcuts are customized")
	}

	// Verify live rebinding for navigation: old defaults must NOT trigger, new combos MUST trigger.
	tt.Key(ui.Cmd, ui.Key1)
	tt.Frame()
	if wb.navPage != NavSettings {
		t.Fatalf("old default Cmd+1 should no longer navigate away from settings, got %q", wb.navPage)
	}
	tt.Key(ui.Cmd|ui.Shift, ui.Key1)
	tt.Frame()
	if wb.navPage != NavFocus {
		t.Fatalf("new nav_focus combo Cmd+Shift+1 did not navigate to NavFocus, got %q", wb.navPage)
	}

	tt.Key(ui.Cmd, ui.Key2)
	tt.Frame()
	if wb.navPage != NavFocus {
		t.Fatalf("old default Cmd+2 should no longer switch to projects, got %q", wb.navPage)
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyP)
	tt.Frame()
	if !isProjectNavPage(wb.navPage) {
		t.Fatalf("new nav_projects combo Cmd+Shift+P did not switch to projects, got %q", wb.navPage)
	}

	// Verify Page Search live rebinding on Project Board: old Cmd+F must not focus, new Cmd+Shift+F must focus.
	if wb.navPage != NavProjectBoard {
		wb.SelectProject(proj.ID)
		tt.Frame()
	}
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	if tt.Focused("搜索任务") {
		t.Fatal("old default Cmd+F should no longer focus board search input")
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyF)
	tt.Frame()
	if !tt.Focused("搜索任务") {
		t.Fatal("new page_search combo Cmd+Shift+F did not focus board search input")
	}

	// Verify nav_jobs old vs new and Page Search on Jobs view.
	tt.Key(ui.Cmd, ui.Key3)
	tt.Frame()
	if isJobNavPage(wb.navPage) {
		t.Fatalf("old default Cmd+3 should no longer switch to jobs, got %q", wb.navPage)
	}
	tt.Key(ui.Cmd|ui.Shift, ui.Key3)
	tt.Frame()
	if !isJobNavPage(wb.navPage) {
		t.Fatalf("new nav_jobs combo Cmd+Shift+3 did not switch to jobs, got %q", wb.navPage)
	}
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	if tt.Focused("搜索投递记录") {
		t.Fatal("old default Cmd+F should no longer focus jobs search input")
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyF)
	tt.Frame()
	if !tt.Focused("搜索投递记录") {
		t.Fatal("new page_search combo Cmd+Shift+F did not focus jobs search input")
	}

	// Verify nav_settings old vs new.
	tt.Key(ui.Cmd, ui.KeyComma)
	tt.Frame()
	if wb.navPage == NavSettings {
		t.Fatal("old default Cmd+, should no longer open settings")
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyComma)
	tt.Frame()
	if wb.navPage != NavSettings {
		t.Fatalf("new nav_settings combo Cmd+Shift+, did not open settings, got %q", wb.navPage)
	}

	// Verify Command Palette old vs new (open, displayed badges, AND close toggle).
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	if wb.CommandPaletteOpen() {
		t.Fatal("old default Cmd+K should no longer open command palette")
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyK)
	tt.Frame()
	if !wb.CommandPaletteOpen() {
		t.Fatal("new command_palette combo Cmd+Shift+K did not open command palette")
	}
	for _, actionID := range []string{
		backend.ShortcutNavFocus,
		backend.ShortcutNavProjects,
		backend.ShortcutNavJobs,
		backend.ShortcutNavSettings,
	} {
		wantBadge := wb.shortcutLabel(actionID)
		if !tt.HasText(wantBadge) {
			t.Errorf("command palette missing updated shortcut badge %q for %s (texts=%v)", wantBadge, actionID, tt.Texts())
		}
	}
	// Pressing old Cmd+K while open must NOT close it; pressing new Cmd+Shift+K MUST toggle close it.
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	if !wb.CommandPaletteOpen() {
		t.Fatal("old default Cmd+K should not close command palette")
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyK)
	tt.Frame()
	if wb.CommandPaletteOpen() {
		t.Fatal("new command_palette combo Cmd+Shift+K did not toggle close command palette")
	}

	// Persist across reopening a fresh Workbench on the same SQLite database.
	if err := app.Close(); err != nil {
		t.Fatalf("close first app: %v", err)
	}
	_, wb2, tt2 := openTestWorkbench(t, dataDir, Host{})
	tt2.Frame()
	for _, rb := range rebinds {
		if got := wb2.shortcutCombo(rb.id); got != rb.combo {
			t.Fatalf("reopened workbench shortcut %s = %q, want %q", rb.id, got, rb.combo)
		}
	}
	tt2.Key(ui.Cmd|ui.Shift, ui.Key1)
	tt2.Frame()
	if wb2.navPage != NavFocus {
		t.Fatalf("persisted nav_focus shortcut failed after reopen, got %q", wb2.navPage)
	}
}

// Invalid, reserved, and duplicate shortcut attempts show clear Chinese error banners without mutating saved shortcuts, and per-row reset plus reset-all enforce conflict rules and persist across reopen.
func TestShortcutsValidationConflictAndResetPersistence(t *testing.T) {
	dataDir := t.TempDir()
	app, wb, tt := openTestWorkbench(t, dataDir, Host{})
	wb.NavigateTo(NavSettings)
	tt.Frame()
	scrollSettingsToShortcutsCard(t, tt)

	focusBtn := "修改快捷键 " + shortcutMeta(backend.ShortcutNavFocus).Title
	projBtn := "修改快捷键 " + shortcutMeta(backend.ShortcutNavProjects).Title
	paletteBtn := "修改快捷键 " + shortcutMeta(backend.ShortcutCommandPalette).Title

	// 1. Bare key without modifier -> clear Chinese error banner, saved shortcuts untouched.
	if err := tt.Click(focusBtn); err != nil {
		t.Fatalf("click %s: %v", focusBtn, err)
	}
	tt.Frame()
	tt.Key(0, ui.KeyP)
	tt.Frame()
	if !tt.HasText("快捷键设置失败") || !strings.Contains(wb.shortcutEditErr, "修饰键") {
		t.Fatalf("expected modifier validation error banner, got err=%q texts=%v", wb.shortcutEditErr, tt.Texts())
	}
	if wb.shortcutCombo(backend.ShortcutNavFocus) != "mod+1" {
		t.Fatalf("bare key mutated saved shortcut: %q", wb.shortcutCombo(backend.ShortcutNavFocus))
	}

	// 2. Reserved combo (Cmd+C) -> clear Chinese error banner, saved shortcuts untouched.
	tt.Key(ui.Cmd, ui.KeyC)
	tt.Frame()
	if !tt.HasText("快捷键设置失败") || !strings.Contains(wb.shortcutEditErr, "系统保留快捷键") {
		t.Fatalf("expected reserved shortcut error banner, got err=%q", wb.shortcutEditErr)
	}
	if wb.shortcutCombo(backend.ShortcutNavFocus) != "mod+1" {
		t.Fatalf("reserved combo mutated saved shortcut: %q", wb.shortcutCombo(backend.ShortcutNavFocus))
	}

	// 3. Duplicate combo conflicting with nav_projects (Cmd+2) -> clear Chinese error banner, untouched.
	tt.Key(ui.Cmd, ui.Key2)
	tt.Frame()
	if !tt.HasText("快捷键设置失败") || !strings.Contains(wb.shortcutEditErr, shortcutMeta(backend.ShortcutNavProjects).Title) {
		t.Fatalf("expected duplicate conflict error naming nav_projects, got err=%q", wb.shortcutEditErr)
	}
	if wb.shortcutCombo(backend.ShortcutNavFocus) != "mod+1" {
		t.Fatalf("duplicate combo mutated saved shortcut: %q", wb.shortcutCombo(backend.ShortcutNavFocus))
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	// 4. Per-row Reset conflict check:
	// Move nav_projects to Cmd+4, then move nav_focus to Cmd+2 (nav_projects's default).
	if err := tt.Click(projBtn); err != nil {
		t.Fatalf("click %s: %v", projBtn, err)
	}
	tt.Frame()
	tt.Key(ui.Cmd, ui.Key4)
	tt.Frame()
	if wb.shortcutCombo(backend.ShortcutNavProjects) != "mod+4" {
		t.Fatalf("expected nav_projects = mod+4, got %q", wb.shortcutCombo(backend.ShortcutNavProjects))
	}

	if err := tt.Click(focusBtn); err != nil {
		t.Fatalf("click %s: %v", focusBtn, err)
	}
	tt.Frame()
	tt.Key(ui.Cmd, ui.Key2)
	tt.Frame()
	if wb.shortcutCombo(backend.ShortcutNavFocus) != "mod+2" {
		t.Fatalf("expected nav_focus = mod+2, got %q", wb.shortcutCombo(backend.ShortcutNavFocus))
	}

	// Attempting to reset nav_projects back to mod+2 must fail with conflict error!
	if err := tt.Click("重置快捷键 " + shortcutMeta(backend.ShortcutNavProjects).Title); err != nil {
		t.Fatalf("click per-row reset for nav_projects: %v", err)
	}
	tt.Frame()
	if !tt.HasText("快捷键设置失败") || !strings.Contains(wb.shortcutEditErr, shortcutMeta(backend.ShortcutNavFocus).Title) {
		t.Fatalf("expected reset conflict error naming nav_focus, got err=%q", wb.shortcutEditErr)
	}
	if wb.shortcutCombo(backend.ShortcutNavProjects) != "mod+4" {
		t.Fatalf("conflicting per-row reset mutated nav_projects: %q", wb.shortcutCombo(backend.ShortcutNavProjects))
	}

	// Reset nav_focus first -> frees mod+2, then reset nav_projects -> succeeds!
	if err := tt.Click("重置快捷键 " + shortcutMeta(backend.ShortcutNavFocus).Title); err != nil {
		t.Fatalf("click per-row reset for nav_focus: %v", err)
	}
	tt.Frame()
	if wb.shortcutCombo(backend.ShortcutNavFocus) != "mod+1" || wb.shortcutEditErr != "" {
		t.Fatalf("nav_focus reset failed: combo=%q err=%q", wb.shortcutCombo(backend.ShortcutNavFocus), wb.shortcutEditErr)
	}
	if err := tt.Click("重置快捷键 " + shortcutMeta(backend.ShortcutNavProjects).Title); err != nil {
		t.Fatalf("click per-row reset for nav_projects after freeing mod+2: %v", err)
	}
	tt.Frame()
	if wb.shortcutCombo(backend.ShortcutNavProjects) != "mod+2" || wb.hasCustomShortcuts() {
		t.Fatalf("expected all shortcuts back to default after per-row resets, got %+v", wb.shortcuts)
	}
	if tt.HasText("恢复默认") {
		t.Fatal("恢复默认 should hide once all shortcuts return to defaults")
	}

	// 5. Rebind two shortcuts and use header 恢复默认, then verify persistence across reopen.
	if err := tt.Click(projBtn); err != nil {
		t.Fatalf("click %s: %v", projBtn, err)
	}
	tt.Frame()
	tt.Key(ui.Cmd|ui.Shift, ui.KeyP)
	tt.Frame()
	if err := tt.Click(paletteBtn); err != nil {
		t.Fatalf("click %s: %v", paletteBtn, err)
	}
	tt.Frame()
	tt.Key(ui.Cmd|ui.Shift, ui.KeyK)
	tt.Frame()
	if !wb.hasCustomShortcuts() || !tt.HasText("恢复默认") {
		t.Fatal("expected custom shortcuts and 恢复默认 button before reset-all")
	}

	if err := tt.Click("恢复默认"); err != nil {
		t.Fatalf("click 恢复默认: %v", err)
	}
	tt.Frame()
	if wb.hasCustomShortcuts() || tt.HasText("恢复默认") {
		t.Fatalf("恢复默认 did not restore defaults: %+v", wb.shortcuts)
	}

	if err := app.Close(); err != nil {
		t.Fatalf("close app before reopen: %v", err)
	}
	_, wb2, _ := openTestWorkbench(t, dataDir, Host{})
	defaults := backend.DefaultShortcuts()
	for _, id := range backend.ShortcutActionOrder() {
		if got := wb2.shortcutCombo(id); got != defaults[id] {
			t.Fatalf("reopened workbench shortcut %s = %q, want default %q", id, got, defaults[id])
		}
	}
}

// Held-Command floating topbar hints appear immediately under ReduceMotion centered beneath each topbar item, respect the 120ms grace period and fade animation under normal motion, and clear cleanly on release.
func TestCmdHoldTopbarHintsReduceMotionAndNormalMotion(t *testing.T) {
	_, wb, tt := openTestWorkbench(t, t.TempDir(), Host{})
	wb.NavigateTo(NavFocus)
	tt.Frame()
	tt.Frame()

	// ReduceMotion: true -> immediate appear and centered alignment under each topbar target.
	tt.HoldModifiers(ui.Cmd)
	tt.Frame()

	expected := []struct {
		targetID string
		actionID string
	}{
		{"top-tab-focus", backend.ShortcutNavFocus},
		{"top-tab-projects", backend.ShortcutNavProjects},
		{"top-tab-jobs", backend.ShortcutNavJobs},
		{"top-tab-settings", backend.ShortcutNavSettings},
		{"topbar-cmd-palette", backend.ShortcutCommandPalette},
	}

	for _, exp := range expected {
		pillLabel := "快捷键提示 " + wb.shortcutLabel(exp.actionID)
		pillRect, ok := tt.Find(pillLabel)
		if !ok {
			t.Fatalf("expected floating hint pill %q under ReduceMotion", pillLabel)
		}
		targetRect, ok := wb.topbarHintTargets[exp.targetID]
		if !ok || targetRect.W <= 0 {
			t.Fatalf("missing recorded topbar target bounds for %s", exp.targetID)
		}
		targetCenter := targetRect.X + targetRect.W/2
		pillCenter := pillRect.X + pillRect.W/2
		if math.Abs(float64(targetCenter-pillCenter)) > 1.5 {
			t.Errorf("hint pill %q not centered under %s: targetCenter=%.1f pillCenter=%.1f (target=%+v pill=%+v)",
				pillLabel, exp.targetID, targetCenter, pillCenter, targetRect, pillRect)
		}
		if pillRect.Y < targetRect.Y+targetRect.H {
			t.Errorf("hint pill %q overlaps topbar target %s vertically: pillY=%.1f targetBottom=%.1f",
				pillLabel, exp.targetID, pillRect.Y, targetRect.Y+targetRect.H)
		}
	}

	// Release Cmd -> disappears cleanly.
	tt.HoldModifiers(0)
	tt.Frame()
	for _, exp := range expected {
		pillLabel := "快捷键提示 " + wb.shortcutLabel(exp.actionID)
		if _, ok := tt.Find(pillLabel); ok {
			t.Fatalf("expected hint pill %q to disappear after releasing Cmd", pillLabel)
		}
	}

	// Normal motion (ReduceMotion: false): must NOT flash before 120ms grace period, appears by 280ms, fades out after release + 150ms.
	tt.SetPreferences(ui.Preferences{ReduceMotion: false})
	tt.Frame()

	focusPill := "快捷键提示 " + wb.shortcutLabel(backend.ShortcutNavFocus)
	tt.HoldModifiers(ui.Cmd)
	tt.Advance(60 * time.Millisecond)
	if _, ok := tt.Find(focusPill); ok {
		t.Fatal("hint pill flashed before 120ms grace period")
	}

	tt.Advance(280 * time.Millisecond)
	if _, ok := tt.Find(focusPill); !ok {
		t.Fatal("hint pill did not appear after grace period + fade-in (280ms)")
	}

	tt.HoldModifiers(0)
	tt.Advance(150 * time.Millisecond)
	if _, ok := tt.Find(focusPill); ok {
		t.Fatal("hint pill did not fade out after releasing Cmd + 150ms")
	}
}

// Held-Command topbar hints reflect custom rebound shortcuts, adapt when job_applications is hidden, and are suppressed while modals, onboarding tour, or shortcut recording are active.
func TestCmdHoldTopbarHintsDynamicBindingsModulesAndSuppression(t *testing.T) {
	_, wb, tt := openTestWorkbench(t, t.TempDir(), Host{})
	wb.NavigateTo(NavFocus)
	tt.Frame()
	tt.Frame()

	// Rebind nav_projects to Cmd+Shift+P and verify hint pill reflects the custom label.
	if !wb.SaveShortcut(backend.ShortcutNavProjects, "mod+shift+p") {
		t.Fatalf("SaveShortcut nav_projects failed: %q", wb.shortcutEditErr)
	}
	tt.Frame()

	tt.HoldModifiers(ui.Cmd)
	tt.Frame()
	customProjPill := "快捷键提示 " + wb.shortcutLabel(backend.ShortcutNavProjects)
	oldProjPill := "快捷键提示 " + formatShortcutLabel("mod+2")
	if _, ok := tt.Find(customProjPill); !ok {
		t.Fatalf("expected rebound hint pill %q", customProjPill)
	}
	if _, ok := tt.Find(oldProjPill); ok {
		t.Fatalf("stale default hint pill %q should not appear after rebind", oldProjPill)
	}

	// Hide job_applications module -> only visible tabs show hints.
	jobsPill := "快捷键提示 " + wb.shortcutLabel(backend.ShortcutNavJobs)
	if _, ok := tt.Find(jobsPill); !ok {
		t.Fatalf("expected jobs hint pill %q before hiding module", jobsPill)
	}
	wb.SetModuleVisible("job_applications", false)
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Find(jobsPill); ok {
		t.Fatalf("hidden job_applications module must not render hint pill %q", jobsPill)
	}
	focusPill := "快捷键提示 " + wb.shortcutLabel(backend.ShortcutNavFocus)
	if _, ok := tt.Find(focusPill); !ok {
		t.Fatalf("visible tab hint pill %q should remain rendered", focusPill)
	}

	// Suppress while Command Palette modal is open.
	wb.OpenCommandPalette()
	tt.Frame()
	if _, ok := tt.Find(focusPill); ok {
		t.Fatal("held-Cmd hints must be suppressed while Command Palette is open")
	}
	wb.CloseCommandPalette()
	tt.Frame()
	if _, ok := tt.Find(focusPill); !ok {
		t.Fatal("held-Cmd hints should return after closing Command Palette")
	}

	// Suppress while Onboarding Tour is active.
	wb.StartTour()
	tt.Frame()
	if !wb.isTourActive() {
		t.Fatal("expected onboarding tour to be active")
	}
	if _, ok := tt.Find(focusPill); ok {
		t.Fatal("held-Cmd hints must be suppressed while onboarding tour is active")
	}
	wb.FinishTour()
	tt.Frame()
	if _, ok := tt.Find(focusPill); !ok {
		t.Fatal("held-Cmd hints should return after finishing tour")
	}

	// Suppress while recording a shortcut.
	wb.NavigateTo(NavSettings)
	tt.Frame()
	wb.StartRecordingShortcut(backend.ShortcutNavFocus)
	tt.Frame()
	if _, ok := tt.Find(focusPill); ok {
		t.Fatal("held-Cmd hints must be suppressed while recording a shortcut")
	}
	wb.CancelRecordingShortcut()
	tt.Frame()
	if _, ok := tt.Find(focusPill); !ok {
		t.Fatal("held-Cmd hints should return after cancelling shortcut recording")
	}

	tt.HoldModifiers(0)
	tt.Frame()
}
