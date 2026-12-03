package frontend

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func hoverAccessCenter(t *testing.T, tt *ui.Tester, label string) ui.Cursor {
	t.Helper()
	acc, ok := tt.Access(label)
	if !ok {
		t.Fatalf("could not find accessible element %q", label)
	}
	cx := acc.Bounds.X + acc.Bounds.W/2
	cy := acc.Bounds.Y + acc.Bounds.H/2
	if acc.Bounds.W <= 0 || acc.Bounds.H <= 0 || cy < 0 || cy > 880 {
		t.Fatalf("accessible element %q out of viewport: bounds=%v", label, acc.Bounds)
	}
	tt.Move(cx, cy)
	return tt.Cursor()
}

func scrollIntoView(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	for range 8 {
		acc, ok := tt.Access(label)
		if !ok {
			t.Fatalf("could not find accessible element %q", label)
		}
		cy := acc.Bounds.Y + acc.Bounds.H/2
		if cy >= 80 && cy <= 820 {
			return
		}
		tt.Scroll(500, 300, 0, cy-400)
		tt.Frame()
	}
}

// Regression: disabled controls in Settings (such as the last-module switch, disabled buttons,
// and disabled select triggers) previously kept CursorPointer on hover because Disabled was
// applied after CursorPointer had already been set.
func TestSettingsDisabledControlsKeepDefaultCursor(t *testing.T) {
	_, wb, tt := openTestWorkbench(t, t.TempDir(), Host{})
	wb.NavigateTo(NavSettings)
	// Hide all but the first module so the remaining module switch is locked/disabled.
	wb.SetModuleVisible("job_applications", false)
	// Disable update auto-check so the interval selector is disabled.
	wb.updateCheckEnabled = false
	tt.Frame()

	scrollIntoView(t, tt, "显示模块 项目")
	if got := hoverAccessCenter(t, tt, "显示模块 项目"); got != ui.CursorDefault {
		t.Fatalf("locked last-module switch cursor = %v, want %v", got, ui.CursorDefault)
	}
	if got := hoverAccessCenter(t, tt, "显示模块 求职"); got != ui.CursorPointer {
		t.Fatalf("enabled module switch cursor = %v, want %v", got, ui.CursorPointer)
	}

	// Re-enabling the second module unlocks the first module switch and restores CursorPointer.
	wb.SetModuleVisible("job_applications", true)
	tt.Frame()
	if got := hoverAccessCenter(t, tt, "显示模块 项目"); got != ui.CursorPointer {
		t.Fatalf("unlocked module switch cursor = %v, want %v", got, ui.CursorPointer)
	}

	scrollIntoView(t, tt, "自动检查频率选择")
	if got := hoverAccessCenter(t, tt, "自动检查频率选择"); got != ui.CursorDefault {
		t.Fatalf("disabled update interval select cursor = %v, want %v", got, ui.CursorDefault)
	}
	scrollIntoView(t, tt, "检查更新")
	if got := hoverAccessCenter(t, tt, "检查更新"); got != ui.CursorDefault {
		t.Fatalf("disabled check-updates button cursor = %v, want %v", got, ui.CursorDefault)
	}

	// Re-enabling auto-check restores pointer cursor on the interval selector.
	wb.updateCheckEnabled = true
	tt.Frame()
	scrollIntoView(t, tt, "自动检查频率选择")
	if got := hoverAccessCenter(t, tt, "自动检查频率选择"); got != ui.CursorPointer {
		t.Fatalf("enabled update interval select cursor = %v, want %v", got, ui.CursorPointer)
	}
}

// Regression: disabled UI primitives (buttons, action icons, switches, selects, select options,
// and disabled calendar dates) must keep CursorDefault while enabled controls keep CursorPointer.
func TestDisabledControlPrimitivesKeepDefaultCursor(t *testing.T) {
	swOn := true
	swOff := false
	selVal := "a"
	dateVal := time.Date(2026, 6, 15, 0, 0, 0, 0, time.Local)
	cbVal := true
	segIdx := 0

	tt := ui.NewTester(func(c *ui.Context) {
		applyUITheme(c)
		ui.Column(c).Padding(20).Gap(12).AlignItems(ui.Start).Children(func() {
			ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
				uiButton(c.Key("btn-en"), "启用按钮", buttonProps{Variant: buttonPrimary})
				uiButton(c.Key("btn-dis"), "禁用按钮", buttonProps{Variant: buttonPrimary, Disabled: true})
				uiActionIcon(c.Key("icon-en"), iconCopy(), actionIconProps{Title: "启用图标"})
				uiActionIcon(c.Key("icon-dis"), iconCopy(), actionIconProps{Title: "禁用图标", Disabled: true})
				uiSwitch(c.Key("sw-en"), &swOff, switchProps{}).Label("启用开关")
				uiSwitch(c.Key("sw-dis"), &swOn, switchProps{Disabled: true}).Label("禁用开关")
			})

			ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Width(160).Children(func() {
					uiSelect(c.Key("sel-en"), &selVal, selectProps{
						Options: []selectOption{
							{Value: "a", Label: "可用选项"},
							{Value: "b", Label: "禁用选项", Disabled: true},
						},
					}).Label("启用下拉")
				})
				ui.Box(c).Width(160).Children(func() {
					uiSelect(c.Key("sel-dis"), &selVal, selectProps{
						Options:  []selectOption{{Value: "a", Label: "可用选项"}},
						Disabled: true,
					}).Label("禁用下拉")
				})
			})

			ui.Row(c).Gap(12).AlignItems(ui.Center).Disabled(true).Children(func() {
				uiCheckbox(c.Key("cb-dis"), &cbVal, "禁用复选框")
				uiSegmented(c.Key("seg-dis"), &segIdx, []segmentedOption{
					{Label: "禁用分段"},
				}, segmentedProps{})
			})

			uiCalendar(c.Key("cal"), &dateVal, calendarProps{
				DisabledDate: func(d time.Time) bool {
					return d.Day() == 16
				},
			})
		})
	}, 720, 640)
	tt.Frame()

	cases := []struct {
		label string
		want  ui.Cursor
	}{
		{"启用按钮", ui.CursorPointer},
		{"禁用按钮", ui.CursorDefault},
		{"启用图标", ui.CursorPointer},
		{"禁用图标", ui.CursorDefault},
		{"启用开关", ui.CursorPointer},
		{"禁用开关", ui.CursorDefault},
		{"启用下拉", ui.CursorPointer},
		{"禁用下拉", ui.CursorDefault},
		{"禁用复选框", ui.CursorDefault},
		{"禁用分段", ui.CursorDefault},
		{"2026-06-15", ui.CursorPointer},
		{"2026-06-16", ui.CursorDefault},
	}
	for _, tc := range cases {
		if got := hoverAccessCenter(t, tt, tc.label); got != tc.want {
			t.Errorf("cursor over %q = %v, want %v", tc.label, got, tc.want)
		}
	}

	// Open the enabled select and verify disabled vs enabled option cursors.
	if err := tt.Click("启用下拉"); err != nil {
		t.Fatalf("open enabled select: %v", err)
	}
	if opt, ok := tt.AccessByRole(ui.RoleOption, "禁用选项"); !ok {
		t.Fatalf("could not find disabled option")
	} else {
		tt.Move(opt.Bounds.X+opt.Bounds.W/2, opt.Bounds.Y+opt.Bounds.H/2)
		if got := tt.Cursor(); got != ui.CursorDefault {
			t.Errorf("cursor over disabled select option = %v, want %v", got, ui.CursorDefault)
		}
	}
	if opt, ok := tt.AccessByRole(ui.RoleOption, "可用选项"); !ok {
		t.Fatalf("could not find enabled option")
	} else {
		tt.Move(opt.Bounds.X+opt.Bounds.W/2, opt.Bounds.Y+opt.Bounds.H/2)
		if got := tt.Cursor(); got != ui.CursorPointer {
			t.Errorf("cursor over enabled select option = %v, want %v", got, ui.CursorPointer)
		}
	}
}
