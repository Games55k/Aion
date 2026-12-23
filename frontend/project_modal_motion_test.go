package frontend

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The project dialog accepts edits during entry, supports reduced motion and releases input as soon as dismissal begins.
func TestProjectDialogMotion(t *testing.T) {
	for _, reduced := range []bool{false, true} {
		t.Run(pick(reduced, "reduced", "normal"), func(t *testing.T) {
			_, w, tt := openTestWorkbench(t, t.TempDir(), Host{})
			w.themeSetting = ThemeLight
			tt.SetPreferences(ui.Preferences{ReduceMotion: reduced})
			w.OpenCreateProjectModal()
			w.projectModalName = "dev"
			if !w.SubmitProjectModal() {
				t.Fatal(w.projectModalErr)
			}
			tt.Frame()
			tt.Advance(time.Second)
			click := func(label string) {
				t.Helper()
				if err := tt.Click(label); err != nil {
					t.Fatal(err)
				}
			}
			click("dev")
			tt.Advance(80 * time.Millisecond)
			click("dev")
			const field = "项目名称输入框"
			start := motionRect(t, tt, field)
			if !tt.Focused(field) {
				t.Fatal("the name field must take focus on the first frame")
			}
			tt.Type("新")
			tt.Advance(50 * time.Millisecond)
			mid := motionRect(t, tt, field)
			tt.Type("项目")
			if w.projectModalName != "新项目" {
				t.Fatalf("input during entry: %q", w.projectModalName)
			}
			tt.Advance(200 * time.Millisecond)
			end := motionRect(t, tt, field)
			if reduced {
				if start != end || mid != end {
					t.Fatalf("reduced motion moved the field: %v -> %v -> %v", start, mid, end)
				}
			} else if !(start.W < mid.W && mid.W < end.W && start.X+start.W/2 < end.X+end.W/2) {
				t.Fatalf("expected the editor to grow from the tab's direction: %v -> %v -> %v", start, mid, end)
			}

			// Track the blue primary button through the exit, after its control is gone.
			save := motionRect(t, tt, "保存修改")
			opaque := darkestInRect(tt.Image(), save)
			tt.Key(0, ui.KeyEscape)
			if w.projectModalOpen || !tt.Focused("dev") {
				t.Fatal("dismissal should immediately release focus to the project tab")
			}
			tt.Advance(70 * time.Millisecond)
			fading := darkestInRect(tt.Image(), save)
			tt.Advance(120 * time.Millisecond)
			if gone := darkestInRect(tt.Image(), save); !(opaque < fading && fading < gone) {
				t.Fatalf("expected a gradual exit: %d -> %d -> %d", opaque, fading, gone)
			}

			click("编辑项目")
			tt.Advance(20 * time.Millisecond)
			tt.ClickAt(2, 2)
			if w.projectModalOpen {
				t.Fatal("a corner click should dismiss the dialog during entry")
			}
			tt.Advance(30 * time.Millisecond)
			click("编辑项目")
			tt.Type("立即保存")
			tt.Key(0, ui.KeyEnter)
			if w.projectModalOpen || w.ActiveProject().Name != "立即保存" {
				t.Fatal("reopening during exit should accept a new name immediately")
			}
		})
	}
}
