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
