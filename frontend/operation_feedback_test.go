package frontend

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"aion/backend"
	"aion/backend/projects"

	"github.com/egoist/mygo/ui"
)

// Export failures used to disappear; asynchronous pickers and backend errors must reach the UI, cancellation stays quiet, and successful retries publish intact files.
func TestExportFailuresAndRetryFeedback(t *testing.T) {
	for _, kind := range []string{"backup", "attachment"} {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			queue := make(chan func(), 64)
			dest := ""
			pickErr := errors.New("picker unavailable")
			app, w, tt := openTestWorkbench(t, t.TempDir(), Host{
				Dispatch:     func(f func()) { queue <- f },
				PickSaveFile: func(_, _ string, _ ...string) (string, error) { return dest, pickErr },
			})
			p, err := app.Projects.CreateProject(ctx, projects.ProjectInput{Name: "Export feedback"})
			if err != nil {
				t.Fatal(err)
			}
			task, err := app.Projects.CreateTask(ctx, p.ID, projects.TaskInput{Title: "Round trip"})
			if err != nil {
				t.Fatal(err)
			}
			filename := "doc.txt"
			source := filepath.Join(t.TempDir(), filename)
			if err := os.WriteFile(source, []byte("intact attachment"), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := app.Attachments.Import(ctx, task.ID, source); err != nil {
				t.Fatal(err)
			}
			control := "导出完整备份 (.zip)"
			feedback := func() string { return w.backupExportErr }
			if kind == "backup" {
				filename = "backup.zip"
				w.NavigateTo(NavSettings)
			} else {
				w.ReloadProjects()
				w.SelectProject(p.ID)
				drainTestUI(w, queue)
				w.SelectTask(task.ID)
				control = "导出附件 doc.txt"
				feedback = func() string { return w.attachmentExportErr }
			}
			drainTestUI(w, queue)
			tt.Frame()
			export := func() {
				t.Helper()
				clickWriteControl(t, tt, control)
				drainTestUI(w, queue)
				tt.Frame()
			}
			export()
			if feedback() != pickErr.Error() || !tt.HasText(feedback()) {
				t.Fatalf("picker failure hidden: %q", feedback())
			}
			pickErr = nil
			dest = filepath.Join(app.DataDir(), "aion.sqlite")
			export()
			if feedback() == "" || !tt.HasText(feedback()) || w.lastExportedZipPath != "" {
				t.Fatalf("backend export failure hidden or reported as success: %q", feedback())
			}
			for _, cancelErr := range []error{nil, context.Canceled} {
				dest, pickErr = "", cancelErr
				export()
				if feedback() != "" || w.lastExportedZipPath != "" {
					t.Fatalf("cancel reported an error or export: %q %q", feedback(), w.lastExportedZipPath)
				}
			}
			dest, pickErr = filepath.Join(t.TempDir(), filename), nil
			export()
			if feedback() != "" {
				t.Fatalf("successful retry kept error: %q", feedback())
			}
			if kind == "attachment" {
				got, err := os.ReadFile(dest)
				if err != nil || string(got) != "intact attachment" {
					t.Fatalf("export bytes: %q %v", got, err)
				}
			} else {
				if w.lastExportedZipPath != dest {
					t.Fatalf("successful backup not acknowledged: %q", w.lastExportedZipPath)
				}
				target, err := backend.Open(ctx, backend.Options{DataDir: t.TempDir(), DisableScheduler: true})
				if err != nil {
					t.Fatal(err)
				}
				defer target.Close()
				if _, err := target.Backups.Restore(ctx, dest); err != nil {
					t.Fatalf("invalid exported backup: %v", err)
				}
				got, err := target.Projects.GetTask(ctx, task.ID)
				if err != nil || got.Title != task.Title {
					t.Fatalf("backup lost task: %+v %v", got, err)
				}
			}
		})
	}
}

// Setting writes previously swallowed storage errors; each control now reports failure and clears it only after its own successful retry.
func TestSettingStorageFailureFeedbackAndRetry(t *testing.T) {
	for _, tc := range []struct{ key, control string }{
		{themePreference, "浅色"},
		{backupPreference, "保存策略"},
		{updateCheckPreference, "自动检查更新开关"},
		{modulesPreference, "显示模块 求职"},
	} {
		t.Run(tc.key, func(t *testing.T) {
			queue := make(chan func(), 64)
			app, w, tt := openTestWorkbench(t, t.TempDir(), Host{Dispatch: func(f func()) { queue <- f }})
			w.NavigateTo(NavSettings)
			drainTestUI(w, queue)
			tt.Frame()
			if tc.key == updateCheckPreference || tc.key == modulesPreference {
				tt.Scroll(500, 300, 0, 800)
				tt.Frame()
			}
			if err := app.Close(); err != nil {
				t.Fatal(err)
			}
			clickWriteControl(t, tt, tc.control)
			drainTestUI(w, queue)
			tt.Frame()
			message := w.settingErrors[tc.key]
			if message == "" || !tt.HasText(message) {
				t.Fatalf("setting failure hidden: %q", message)
			}
			reopened, err := backend.Open(context.Background(), backend.Options{DataDir: app.DataDir(), DisableScheduler: true})
			if err != nil {
				t.Fatal(err)
			}
			defer reopened.Close()
			w.app = reopened
			clickWriteControl(t, tt, tc.control)
			drainTestUI(w, queue)
			tt.Frame()
			if w.settingErrors[tc.key] != "" {
				t.Fatalf("retry did not clear own error: %q", w.settingErrors[tc.key])
			}
			switch tc.key {
			case themePreference:
				if got, err := reopened.Settings.Theme(context.Background()); err != nil || got != ThemeLight {
					t.Fatalf("theme retry: %q %v", got, err)
				}
			case backupPreference:
				if got, err := reopened.Backups.GetPolicy(context.Background()); err != nil || got.Directory != w.backupDirInput {
					t.Fatalf("backup retry: %+v %v", got, err)
				}
			case updateCheckPreference:
				if got, err := reopened.Settings.UpdateCheckPolicy(context.Background()); err != nil || got.Enabled != w.updateCheckEnabled {
					t.Fatalf("update retry: %+v %v", got, err)
				}
			case modulesPreference:
				if got, err := reopened.Settings.HiddenModules(context.Background()); err != nil || len(got) != len(w.hiddenModulesList()) {
					t.Fatalf("module retry: %+v %v", got, err)
				}
			}
		})
	}
}

// A rejected latest backup setting must report its error without overwriting newer unsubmitted input, and a later successful save must clear the error.
func TestBackupSettingFailureKeepsNewerInput(t *testing.T) {
	app, w, tt, queue, hold := openWriteTestWorkbench(t)
	p, err := app.Projects.CreateProject(context.Background(), projects.ProjectInput{Name: "Hold settings"})
	if err != nil {
		t.Fatal(err)
	}
	w.NavigateTo(NavSettings)
	drainTestUI(w, queue)
	tt.Frame()
	first, latestDraft := t.TempDir(), t.TempDir()
	unlock := hold(p.ID)
	for _, dir := range []string{first, app.DataDir()} {
		replaceWriteInput(t, tt, "自动备份目录输入框", dir)
		tt.Key(0, ui.KeyEnter)
	}
	replaceWriteInput(t, tt, "自动备份目录输入框", latestDraft)
	unlock()
	drainTestUI(w, queue)
	tt.Frame()
	if w.settingErrors[backupPreference] == "" || strings.TrimSpace(w.backupDirInput) != latestDraft {
		t.Fatalf("failure lost error or newer input: %q %q", w.settingErrors[backupPreference], w.backupDirInput)
	}
	if got, err := app.Backups.GetPolicy(context.Background()); err != nil || got.Directory != first {
		t.Fatalf("failed setting changed committed policy: %+v %v", got, err)
	}
	clickWriteControl(t, tt, "保存策略")
	drainTestUI(w, queue)
	if got, err := app.Backups.GetPolicy(context.Background()); err != nil || got.Directory != latestDraft || w.settingErrors[backupPreference] != "" {
		t.Fatalf("retry failed: %+v %v %q", got, err, w.settingErrors[backupPreference])
	}
}
