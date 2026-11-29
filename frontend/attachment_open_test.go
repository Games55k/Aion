package frontend

import (
	"aion/backend/attachments"
	"aion/backend/store"
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"aion/backend/model"
	"aion/backend/projects"
)

// Windows attachment opening exports legacy extensionless storage with an associated extension and keeps copies until shutdown.
func TestAttachmentOpenCopyLifecycleAndFailures(t *testing.T) {
	for _, failure := range []string{"", "launch", "integrity"} {
		t.Run(failure, func(t *testing.T) {
			copyRoot := t.TempDir()
			t.Setenv("TMPDIR", copyRoot)
			t.Setenv("TMP", copyRoot)
			t.Setenv("TEMP", copyRoot)
			queue := make(chan func(), 64)
			var opened string
			calls := 0
			app, wb, tt := openTestWorkbench(t, t.TempDir(), Host{
				AttachmentOpenCopy: true,
				Dispatch:           func(fn func()) { queue <- fn },
				OpenPath: func(path string) error {
					calls++
					opened = path
					data, err := os.ReadFile(path)
					if err != nil || string(data) != "original attachment" {
						t.Errorf("open contents=%q err=%v", data, err)
					}
					if filepath.Ext(path) != ".txt" || filepath.Base(path) == "CON.txt" {
						t.Errorf("open name=%s", path)
					}
					if err := os.WriteFile(path, []byte("external edit"), 0600); err != nil {
						t.Error(err)
					}
					if failure == "launch" {
						return errors.New("launch failed")
					}
					return nil
				},
			})
			s, err := store.Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = s.Close() })
			app.Projects = projects.New(s)
			app.Attachments = attachments.New(s)
			ctx := context.Background()
			project, err := app.Projects.CreateProject(ctx, projects.ProjectInput{Name: "open"})
			if err != nil {
				t.Fatal(err)
			}
			task, err := app.Projects.CreateTask(ctx, project.ID, projects.TaskInput{Title: "open", Status: model.Planned})
			if err != nil {
				t.Fatal(err)
			}
			src := filepath.Join(t.TempDir(), "notes.txt")
			if err := os.WriteFile(src, []byte("original attachment"), 0600); err != nil {
				t.Fatal(err)
			}
			att, err := app.Attachments.Import(ctx, task.ID, src)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.Write(ctx, func(tx *sql.Tx) error {
				_, err := tx.ExecContext(ctx, "UPDATE attachments SET name=? WHERE id=?", "CON.txt", att.ID)
				return err
			}); err != nil {
				t.Fatal(err)
			}
			att.Name = "CON.txt"
			if strings.Contains(att.StorageName, ".") {
				t.Fatal("fixture must cover extensionless legacy storage")
			}
			if err := os.Remove(src); err != nil {
				t.Fatal(err)
			}
			wb.HandleExternalChange(ExternalChange{Scope: "projects", ProjectID: project.ID})
			drainTestWorkbench(wb, queue)
			wb.SelectProject(project.ID)
			drainTestWorkbench(wb, queue)
			wb.SelectTask(task.ID)
			drainTestWorkbench(wb, queue)
			tt.Frame()
			if rect, ok := tt.Find("任务详情弹窗"); ok {
				tt.Scroll(rect.X+rect.W/2, rect.Y+rect.H/2, 0, 320)
			}
			managed := filepath.Join(s.AttachmentsDir(), att.StorageName)
			if failure == "integrity" {
				if err := os.WriteFile(managed, []byte("corrupt"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			unlock := holdTestStore(t, s)
			if err := tt.Click("打开附件 CON.txt"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if !wb.IsBusy() {
				t.Fatal("open did not queue behind Store lock")
			}
			unlock()
			drainTestWorkbench(wb, queue)
			if failure == "integrity" {
				if calls != 0 || wb.attachmentOpenErr == "" {
					t.Fatalf("calls=%d error=%q", calls, wb.attachmentOpenErr)
				}
			} else {
				if calls != 1 {
					t.Fatalf("calls=%d", calls)
				}
				if failure == "launch" {
					if _, err := os.Stat(filepath.Dir(opened)); !os.IsNotExist(err) {
						t.Fatalf("failed launch copy survived: %v", err)
					}
					if wb.attachmentOpenErr == "" {
						t.Fatal("missing launch error")
					}
				} else {
					if _, err := os.Stat(opened); err != nil {
						t.Fatal(err)
					}
					data, err := os.ReadFile(managed)
					if err != nil || string(data) != "original attachment" {
						t.Fatalf("managed changed: %q %v", data, err)
					}
				}
			}
			if failure == "integrity" {
				entries, err := os.ReadDir(copyRoot)
				if err != nil || len(entries) != 0 {
					t.Fatalf("failed export left copies: %v %v", entries, err)
				}
			}
			if err := app.Close(); err != nil {
				t.Fatal(err)
			}
			if opened != "" {
				if _, err := os.Stat(filepath.Dir(opened)); !os.IsNotExist(err) {
					t.Fatalf("copy survived shutdown: %v", err)
				}
			}
		})
	}
}
