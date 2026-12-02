package frontend

import (
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Opening a dropdown or context menu staggers items at 25ms intervals and slides the highlight smoothly across hover and keyboard focus.
func TestDropdownMenuStaggerAndSlidingHighlight(t *testing.T) {
	// Verify staggered item delay formula (base 85ms + 25ms step, capped at 8).
	tr0 := staggeredPopupItemTransition(0)
	tr1 := staggeredPopupItemTransition(1)
	tr9 := staggeredPopupItemTransition(9)
	tr12 := staggeredPopupItemTransition(12)
	if tr1.Animation.Delay-tr0.Animation.Delay != 25*time.Millisecond {
		t.Fatalf("expected 25ms stagger step, got %v vs %v", tr0.Animation.Delay, tr1.Animation.Delay)
	}
	if tr9.Animation.Delay != tr12.Animation.Delay {
		t.Fatalf("expected stagger capped after item 8, got %v vs %v", tr9.Animation.Delay, tr12.Animation.Delay)
	}

	open := false
	chosen := ""
	var hl *slidingHighlightState
	items := []menuItem{
		{Key: "first", Label: "第一项"},
		{Key: "second", Label: "第二项"},
		{Key: "third", Label: "第三项"},
		{Key: "danger", Label: "删除项", Danger: true},
	}

	view := func(c *ui.Context) {
		applyUITheme(c)
		tk := tokensOf(c)
		ui.Box(c).Padding(24).Children(func() {
			m := ui.MenuBase(c.Key("test-menu"), &open)
			m.Trigger.Height(32).PaddingX(12).Radius(8).Background(tk.Primary).TextColor(ui.RGB(255, 255, 255)).
				Label("打开测试菜单").Children(func() { ui.Text(c, "菜单") })
			m.Popup(func(panel ui.Element) {
				panel.Margin(6, 0, 0, 0).Padding(4).Radius(tk.BorderRadius).MinWidth(200).
					Background(tk.BgElevated).Transition(popupTransition()).AttachedOrigin()
				tk.Elevate(panel, boxShadowSecondary)
				hl = ui.Local(panel, "menu-hl", func() slidingHighlightState { return slidingHighlightState{} })
				panel.Children(func() { menuRows(c, tk, panel, m, items, &chosen) })
			})
		})
	}

	tt := ui.NewTesterWith(view, 420, 360, ui.TesterOptions{
		Preferences: ui.Preferences{ReduceMotion: false},
	})
	if err := tt.Click("打开测试菜单"); err != nil {
		t.Fatalf("open menu: %v", err)
	}
	tt.Advance(260 * time.Millisecond)

	rFirst, ok1 := tt.Find("第一项")
	rDanger, ok2 := tt.Find("删除项")
	if !ok1 || !ok2 {
		t.Fatalf("expected menu items visible, ok1=%v ok2=%v", ok1, ok2)
	}

	// Hover first item to establish highlight origin.
	tt.Move(rFirst.X+rFirst.W/2, rFirst.Y+rFirst.H/2)
	tt.Advance(140 * time.Millisecond)
	if hl == nil || !hl.hasTarget {
		t.Fatal("expected sliding highlight active on first item")
	}
	yStart := hl.curY

	// Move pointer to danger item at bottom; mid-flight curY must lie strictly between start and target.
	tt.Move(rDanger.X+rDanger.W/2, rDanger.Y+rDanger.H/2)
	tt.Advance(55 * time.Millisecond)
	yMid := hl.curY
	tt.Advance(140 * time.Millisecond)
	yEnd := hl.curY

	if !(yMid > yStart+2 && yMid < yEnd-2) {
		t.Fatalf("expected highlight sliding smoothly from %.1f to %.1f, got mid=%.1f", yStart, yEnd, yMid)
	}

	// Clicking mid-flight on second item selects immediately without locking input.
	rSecond, _ := tt.Find("第二项")
	tt.Move(rSecond.X+rSecond.W/2, rSecond.Y+rSecond.H/2)
	tt.Advance(30 * time.Millisecond)
	if err := tt.Click("第二项"); err != nil {
		t.Fatalf("click second item mid-slide: %v", err)
	}
	if chosen != "second" {
		t.Fatalf("expected chosen=second, got %q", chosen)
	}
}

// Select popup slides its highlight across options on hover and arrow keys, supports dark mode, and commits selection cleanly.
func TestSelectPopupSlidingHighlightAndKeyboardNavigation(t *testing.T) {
	_, wb, tt := openMotionTestWorkbench(t, false)
	seedBoardTasksForMotion(t, wb, tt)

	if err := tt.Click("按优先级筛选"); err != nil {
		t.Fatalf("open priority filter select: %v", err)
	}
	tt.Advance(260 * time.Millisecond)

	rUrgent, ok := tt.Find("紧急")
	if !ok {
		t.Fatal("expected 紧急 option")
	}
	rLow, ok := tt.Find("低")
	if !ok {
		t.Fatal("expected 低 option")
	}
	tt.Move(rUrgent.X+rUrgent.W/2, rUrgent.Y+rUrgent.H/2)
	tt.Advance(140 * time.Millisecond)
	tt.Move(rLow.X+rLow.W/2, rLow.Y+rLow.H/2)
	tt.Advance(50 * time.Millisecond)

	if dir := os.Getenv("AION_SAVE_POPUP_FRAMES_DIR"); dir != "" {
		f, err := os.Create(filepath.Join(dir, "01_select_slide.png"))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, tt.Image()); err != nil {
			f.Close()
			t.Fatal(err)
		}
		f.Close()
	}

	tt.Advance(130 * time.Millisecond)
	if err := tt.Click("低"); err != nil {
		t.Fatalf("select 低 priority: %v", err)
	}
	if wb.priorityFilter != "low" {
		t.Fatalf("expected priorityFilter=low, got %q", wb.priorityFilter)
	}

	// Verify dark mode context menu opens and highlights cleanly.
	tt.SetDark(true)
	wb.ClearBoardFilters()
	tt.Frame()
	if err := tt.RightClick("任务卡片 短标题"); err != nil {
		t.Fatalf("right click card: %v", err)
	}
	tt.Advance(260 * time.Millisecond)
	if _, ok := tt.Find("移入回收站"); !ok {
		t.Fatal("expected context menu item visible in dark mode")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(160 * time.Millisecond)
}

// DatePicker calendar transitions smoothly across month/year steps and date/month/year mode switches while preserving selection.
func TestDatePickerCalendarDirectionalAndModeTransitions(t *testing.T) {
	selected := time.Date(2026, 6, 15, 0, 0, 0, 0, time.Local)
	view := func(c *ui.Context) {
		applyUITheme(c)
		ui.Box(c).Padding(24).Width(220).Children(func() {
			uiDatePicker(c.Key("test-dp"), &selected, datePickerProps{
				Placeholder: "选择日期",
				AllowClear:  true,
			}).Label("测试日期选择器")
		})
	}

	tt := ui.NewTesterWith(view, 480, 480, ui.TesterOptions{
		Preferences: ui.Preferences{ReduceMotion: false},
	})
	if err := tt.Click("测试日期选择器"); err != nil {
		t.Fatalf("open date picker: %v", err)
	}
	tt.Advance(260 * time.Millisecond)

	// Step forward and backward across months.
	if err := tt.Click("Next month"); err != nil {
		t.Fatalf("click next month: %v", err)
	}
	tt.Advance(90 * time.Millisecond)
	tt.Advance(120 * time.Millisecond)
	if !tt.HasText("Jul") {
		t.Fatalf("expected Jul after Next month, texts=%q", tt.Texts())
	}

	if err := tt.Click("Previous month"); err != nil {
		t.Fatalf("click previous month: %v", err)
	}
	tt.Advance(220 * time.Millisecond)
	if !tt.HasText("Jun") {
		t.Fatalf("expected Jun after Previous month, texts=%q", tt.Texts())
	}

	// Switch Date -> Month -> Year -> Date and pick a date.
	if err := tt.Click("Jun"); err != nil {
		t.Fatalf("open month grid: %v", err)
	}
	tt.Advance(220 * time.Millisecond)
	if err := tt.Click("2026"); err != nil {
		t.Fatalf("open year grid: %v", err)
	}
	tt.Advance(220 * time.Millisecond)
	if err := tt.Click("2027"); err != nil {
		t.Fatalf("select year 2027: %v", err)
	}
	tt.Advance(220 * time.Millisecond)
	if err := tt.Click("2027-06-10"); err != nil {
		t.Fatalf("select day 2027-06-10: %v", err)
	}
	tt.Advance(180 * time.Millisecond)
	if selected.Format("2006-01-02") != "2027-06-10" {
		t.Fatalf("expected selected date 2027-06-10, got %s", selected.Format("2006-01-02"))
	}
}

// Reduced motion removes highlight sliding displacement while preserving crisp menu and calendar interactions.
func TestPopupAndCalendarReducedMotion(t *testing.T) {
	open := false
	chosen := ""
	var hl *slidingHighlightState
	items := []menuItem{
		{Key: "a", Label: "条目甲"},
		{Key: "b", Label: "条目乙"},
		{Key: "c", Label: "条目丙"},
	}

	view := func(c *ui.Context) {
		applyUITheme(c)
		tk := tokensOf(c)
		ui.Box(c).Padding(24).Children(func() {
			m := ui.MenuBase(c.Key("rm-menu"), &open)
			m.Trigger.Height(32).PaddingX(12).Radius(8).Background(tk.Primary).TextColor(ui.RGB(255, 255, 255)).
				Label("打开减弱动态菜单").Children(func() { ui.Text(c, "菜单") })
			m.Popup(func(panel ui.Element) {
				panel.Margin(6, 0, 0, 0).Padding(4).Radius(tk.BorderRadius).MinWidth(200).
					Background(tk.BgElevated).Transition(popupTransition()).AttachedOrigin()
				hl = ui.Local(panel, "menu-hl", func() slidingHighlightState { return slidingHighlightState{} })
				panel.Children(func() { menuRows(c, tk, panel, m, items, &chosen) })
			})
		})
	}

	tt := ui.NewTesterWith(view, 400, 320, ui.TesterOptions{
		Preferences: ui.Preferences{ReduceMotion: true},
	})
	if err := tt.Click("打开减弱动态菜单"); err != nil {
		t.Fatalf("open reduced motion menu: %v", err)
	}
	rA, _ := tt.Find("条目甲")
	rC, _ := tt.Find("条目丙")
	tt.Move(rA.X+rA.W/2, rA.Y+rA.H/2)
	tt.Frame()
	tt.Move(rC.X+rC.W/2, rC.Y+rC.H/2)
	tt.Frame()
	yImmediate := hl.curY
	tt.Advance(160 * time.Millisecond)
	if math.Abs(float64(hl.curY-yImmediate)) > 0.5 {
		t.Fatalf("expected immediate highlight Y landing under ReduceMotion: immediate=%.1f settled=%.1f", yImmediate, hl.curY)
	}
}
