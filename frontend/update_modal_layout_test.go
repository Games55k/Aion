package frontend

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Regression: the update-ready modal previously stacked a generic "软件更新" header above a
// nested alert box with misaligned title/body edges, a vertically high close button, and an
// oversized gap above the footer buttons.
func TestUpdateReadyModalAlignmentAndCompactSpacing(t *testing.T) {
	_, wb, tt := openTestWorkbench(t, t.TempDir(), Host{
		UpdateInfo: UpdateCapability{
			Version:          "0.2.0",
			AvailableVersion: "0.2.1",
			InstalledVersion: "0.2.1",
			Status:           UpdateReady,
			CanSelfUpdate:    true,
			ReleasesURL:      defaultReleasesURL,
		},
		RelaunchToUpdate: func() {},
	})
	wb.OpenUpdateModal()
	tt.Frame()
	tt.Advance(500 * time.Millisecond)

	if tt.HasText("软件更新") {
		t.Fatalf("update-ready modal should merge title and status instead of repeating 软件更新")
	}

	titleRect, ok := tt.Find("更新已准备就绪")
	if !ok {
		t.Fatalf("could not find merged ready title in update modal; texts=%v", tt.Texts())
	}
	bodyRect, ok := tt.Find("Aion v0.2.1 已安装完成，重启应用即可生效。")
	if !ok {
		t.Fatalf("could not find concise ready body text in update modal; texts=%v", tt.Texts())
	}
	closeBtn, ok := tt.AccessByRole(ui.RoleButton, "Close")
	if !ok {
		t.Fatalf("could not find modal Close button")
	}
	relaunchBtn, ok := tt.AccessByRole(ui.RoleButton, "立即重启")
	if !ok {
		t.Fatalf("could not find 立即重启 button")
	}

	// Body text left edge must align with title text left edge.
	if dx := math.Abs(float64(bodyRect.X - titleRect.X)); dx > 1.5 {
		t.Fatalf("body left edge misaligned with title: title=%v body=%v dx=%.2f", titleRect, bodyRect, dx)
	}

	// Close button must be vertically centered with the title line.
	titleCY := titleRect.Y + titleRect.H/2
	closeCY := closeBtn.Bounds.Y + closeBtn.Bounds.H/2
	if dy := math.Abs(float64(closeCY - titleCY)); dy > 1.5 {
		t.Fatalf("close button not vertically centered with title: title=%v close=%v dy=%.2f", titleRect, closeBtn.Bounds, dy)
	}

	// Vertical gap between body text and footer buttons must stay compact (around 24px).
	footerGap := relaunchBtn.Bounds.Y - (bodyRect.Y + bodyRect.H)
	if footerGap < 16 || footerGap > 34 {
		t.Fatalf("unexpected gap between body text and footer buttons: gap=%.2f body=%v btn=%v", footerGap, bodyRect, relaunchBtn.Bounds)
	}
}

// Regression: narrowing the update modal to 460px clipped the 4-button footer in the
// UpdateError + AvailableVersion state; widening that state keeps all footer actions inside panel bounds.
func TestUpdateErrorModalFooterFitsWithinPanel(t *testing.T) {
	_, wb, tt := openTestWorkbench(t, t.TempDir(), Host{
		UpdateInfo: UpdateCapability{
			Version:          "0.2.1",
			AvailableVersion: "0.2.2",
			Status:           UpdateError,
			LastError:        "network timeout",
			CanSelfUpdate:    true,
			ReleasesURL:      defaultReleasesURL,
		},
		CheckForUpdates: func() {},
		InstallUpdate:   func() {},
		OpenURL:         func(string) error { return nil },
	})
	wb.OpenUpdateModal()
	tt.Frame()
	tt.Advance(500 * time.Millisecond)

	dialog, ok := tt.AccessByRole(ui.RoleDialog, "")
	if !ok {
		t.Fatalf("could not find update error RoleDialog")
	}
	labels := []string{"跳过此版本", "前往 Releases 下载", "重新检查", "重试安装"}
	var prevRight float32
	for i, label := range labels {
		btn, ok := tt.AccessByRole(ui.RoleButton, label)
		if !ok {
			t.Fatalf("could not find footer button %q", label)
		}
		if btn.Bounds.X < dialog.Bounds.X || btn.Bounds.X+btn.Bounds.W > dialog.Bounds.X+dialog.Bounds.W {
			t.Fatalf("footer button %q overflows dialog bounds: btn=%v dialog=%v", label, btn.Bounds, dialog.Bounds)
		}
		if i > 0 && btn.Bounds.X < prevRight {
			t.Fatalf("footer button %q overlaps previous button: btn=%v prevRight=%.2f", label, btn.Bounds, prevRight)
		}
		prevRight = btn.Bounds.X + btn.Bounds.W
	}
}
