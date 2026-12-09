package frontend

import (
	"strconv"
	"time"

	"aion/backend/model"

	"github.com/egoist/mygo/ui"
)

// topbarHeight is the height of the topbar, which floats over the page.
func topbarHeight(c *ui.Context) float32 { return max(c.TitleBar().Height+16, float32(64)) }

func (w *Workbench) renderTopbar(c *ui.Context, tk *uiTokens) {
	bar := c.TitleBar()
	leftPad, rightPad, topHeight := pick(bar.Left > 0, max(bar.Left+16, float32(84)), float32(16)), max(bar.Right+16, float32(16)), topbarHeight(c)
	iconBtn := func(key, label, tip string, svg *ui.SVG) ui.Element {
		b := hoverBg(ui.ButtonBase(c.Key(key)).Size(32, 32).Radius(12).Center().Cursor(ui.CursorPointer).Label(label), tk.FillTertiary)
		b.TextColor(pick(b.Hovered(), tk.Text, tk.TextSecondary)).Children(func() { uiIconBox(c, svg, ui.Color{}) })
		return uiTooltip(c, b, tip)
	}

	uiRowBetween(c.Key("aion-topbar"), 8, func() {
		ui.Box(c).Grow(1).Basis(0).MinWidth(0)
		w.renderTopNavCapsule(c, tk)
		uiRow(c, 4, func() {
			if info := w.UpdateCapability(); hasSidebarUpdateIndicator(info) {
				w.renderSidebarUpdateButton(c, tk, info)
			}
			searchBtn := iconBtn("topbar-cmd-palette", "打开全局命令面板", "搜索 ⌘K", iconSearch())
			if !w.cmdPaletteOpen && w.cmdPaletteRestoreFocus {
				searchBtn.Focus(ui.FocusOptions{PreventScroll: true})
				w.cmdPaletteRestoreFocus = false
			}
			onClick(searchBtn, w.OpenCommandPalette)

			trashBtn := ui.ButtonBase(c.Key("topbar-trash")).Height(32).PaddingX(6).Gap(4).Radius(12).Center().Cursor(ui.CursorPointer).Label("回收站")
			if w.navPage == NavTrash || trashBtn.Hovered() {
				trashBtn.Background(tk.FillTertiary)
			}
			trashBtn.TextColor(pick(w.navPage == NavTrash, tk.Primary, pick(trashBtn.Hovered(), tk.Text, tk.TextSecondary))).Children(func() {
				uiIconBox(c, iconTrash2(), ui.Color{})
				if len(w.trashItems) > 0 {
					ui.Text(c, strconv.Itoa(len(w.trashItems))).Font("monospace").FontSize(14).SingleLine()
				}
			})
			uiTooltip(c, trashBtn, "回收站")
			onClick(trashBtn, func() { w.NavigateTo(NavTrash) })
			onClick(iconBtn("topbar-feedback", "问题反馈", "问题反馈 (GitHub Issues)", iconMessageSquare()), w.OpenFeedbackPage)
			onClick(iconBtn("topbar-theme", "切换深浅外观", "切换外观", pick(tk.Dark, iconSun(), iconMoon())), func() { w.ApplyThemeSetting(pick(tk.Dark, ThemeLight, ThemeDark)) })

			chosen := uiDropdownMenu(c.Key("topbar-create-menu"), &w.topMenuOpen, dropdownMenuProps{ItemsFunc: w.buildCreateMenuItems}, func(t ui.Element) {
				bg := pick(t.Pressed() || w.topMenuOpen, tk.PrimaryActive, pick(t.Hovered(), tk.PrimaryHover, tk.Primary))
				t.Height(32).Padding(0, 12, 0, 8).Gap(4).Radius(40).Center().Shrink(0).Cursor(ui.CursorPointer).Label("快速新建").Background(bg).TextColor(ui.RGB(255, 255, 255)).Children(func() {
					uiIconBox(c, iconPlus(), ui.RGB(255, 255, 255))
					ui.Text(c, "新建").FontSize(14).FontWeight(500).SingleLine()
				})
			})
			w.handleCreateMenuChoice(chosen)
		}).Justify(ui.End).Grow(1).Basis(0).MinWidth(256)
	}).Absolute().Top(0).Left(0).Right(0).Height(topHeight).Padding(0, rightPad, 0, leftPad).DragWindow()
}

func (w *Workbench) renderTopNavCapsule(c *ui.Context, tk *uiTokens) {
	type navTabSpec struct {
		key, text, label, count string
		icon                    *ui.SVG
		active                  bool
		onTap                   func()
	}
	countStr := func(n int) string { return pick(n > 0, strconv.Itoa(n), "") }
	tabs := []navTabSpec{{"focus", "今天", "聚焦", countStr(w.focusBadgeCount()), iconTarget(), w.navPage == NavFocus, func() { w.NavigateTo(NavFocus) }}}
	if w.IsModuleVisible("projects") {
		tabs = append(tabs, navTabSpec{"projects", "项目", "切换模块 项目", "", iconFolderKanban(), isProjectNavPage(w.navPage), func() { w.SwitchModule("projects") }})
	}
	if w.IsModuleVisible("job_applications") {
		tabs = append(tabs, navTabSpec{"jobs", "求职", "切换模块 求职", countStr(w.jobStats.Active), iconBriefcase(), isJobNavPage(w.navPage), func() { w.SwitchModule("job_applications") }})
	}
	tabs = append(tabs, navTabSpec{"settings", "设置", "设置", "", iconSettings(), w.navPage == NavSettings, func() { w.NavigateTo(NavSettings) }})

	// The selection is one element of the capsule, which follows the active
	// tab's box of the last frame, relative to the capsule's.
	capsule := ui.Row(c.Key("top-nav-capsule")).Gap(2).AlignItems(ui.Center)
	base := capsule.LayoutBounds()
	var sel ui.Rect
	pressed := false
	capsule.Children(func() {
		for _, tab := range tabs {
			btn := ui.ButtonBase(c.Key("top-tab-" + tab.key)).Height(32).PaddingX(10).Gap(4).Radius(40).Center().Shrink(0).Cursor(ui.CursorPointer).Label(tab.label)
			fg := pick(tab.active || btn.Hovered(), tk.Text, tk.TextSecondary)
			pressed = pressed || btn.Pressed()
			if tab.active {
				if r := btn.LayoutBounds(); r.W > 0 && base.W > 0 {
					sel = ui.Rect{X: r.X - base.X, Y: r.Y - base.Y, W: r.W, H: r.H}
				} else {
					// Laid out for the first time: the pill stays on the tab.
					btn.Background(tk.GlassSelection())
					c.Invalidate()
				}
			}
			btn.TextColor(fg).Children(func() {
				uiIconBox(c, tab.icon, fg)
				ui.Text(c, tab.text).FontSize(14).FontWeight(500).SingleLine()
				if tab.count != "" {
					ui.Text(c, tab.count).Font("monospace").FontSize(14).TextColor(pick(tab.active, tk.Primary, tk.TextSecondary)).SingleLine()
				}
			})
			onClick(btn, tab.onTap)
		}
		if sel.W > 0 {
			w.renderNavIndicator(c, tk, sel, pressed)
		}
	})
	capsule.Padding(4).Radius(40).Material(glassBar()).Shrink(0)
	if !tk.Dark {
		// Glass over the white layout is nearly white: a soft shadow lifts it.
		capsule.Shadow(0, 2, 12, 0, ui.RGBA(0, 0, 0, 0.08))
	}
}

// Springs of the nav selection's edges: the leading edge goes quickly,
// the trailing one follows late and overshoots, so that the selection
// stretches as it travels and wobbles as it lands, as a drop of liquid.
var (
	navLeadSpring  = ui.Animation{Spring: ui.SpringOptions{Duration: 300 * time.Millisecond, Bounce: 0.12}}
	navTrailSpring = ui.Animation{Spring: ui.SpringOptions{Duration: 480 * time.Millisecond, Bounce: 0.3}}
	// The lens rises at once and sinks back with a jelly bounce.
	navLiftUp   = ui.Animation{Spring: ui.SpringOptions{Duration: 180 * time.Millisecond}}
	navLiftDown = ui.Animation{Spring: ui.SpringOptions{Duration: 380 * time.Millisecond, Bounce: 0.35}}
)

// renderNavIndicator draws the top nav's selection over sel, the active
// tab's box in the capsule. At rest it is a translucent pill under the
// labels. Pressed, or travelling to another tab, it lifts into a lens of
// clear Liquid Glass, enlarged; travelling, it passes over the labels,
// bending them, and its edges spring apart so that it stretches along its
// way and flattens as it does; then it lands under the labels with a
// wobble and sinks back into the pill. With Reduce Motion the selection
// jumps.
func (w *Workbench) renderNavIndicator(c *ui.Context, tk *uiTokens, sel ui.Rect, pressed bool) {
	ind := ui.Box(c.Key("top-nav-indicator")).Absolute().PassThrough()
	if sel.X != w.navIndicatorX {
		// The edge the selection moves towards leads.
		if w.navIndicatorX != 0 {
			w.navIndicatorRight = sel.X > w.navIndicatorX
		}
		w.navIndicatorX = sel.X
		w.navIndicatorLanded = false
	}
	right := w.navIndicatorRight
	l := ind.AnimateTo("l", sel.X, pick(right, navTrailSpring, navLeadSpring))
	r := ind.AnimateTo("r", sel.X+sel.W, pick(right, navLeadSpring, navTrailSpring))
	if r-l < 8 {
		l, r = (l+r)/2-4, (l+r)/2+4
	}
	// Once it first reaches the tab it has landed, though its wobble may
	// carry it past again, until it leaves for another.
	if abs32(l-sel.X) <= 1.5 && abs32(r-sel.X-sel.W) <= 1.5 {
		w.navIndicatorLanded = true
	}
	traveling := !w.navIndicatorLanded
	lifted := traveling || pressed
	lift := ind.AnimateTo("lift", pick(lifted, float32(1), 0), pick(lifted, navLiftUp, navLiftDown))
	// Stretched, the drop flattens, keeping about its volume.
	stretch := min(max((r-l)/sel.W-1, 0), 1)
	sx := 1 + 0.08*lift
	sy := (1 + 0.24*lift) * (1 - 0.22*stretch)
	shown := min(max(lift*3, 0), 1)

	// Travelling, the lens passes over the labels, bending them; landed, it
	// wobbles and sinks under them, which stay sharp.
	ind.Left(l).Width(r - l).Top(sel.Y).Height(sel.H).ZIndex(pick(traveling && shown > 0.05, 2, -1))
	ind.Children(func() {
		ui.Box(c).Absolute().Fill().Radius(40).TransformOrigin(0.5, 0.5).Scale(1, max(sy, 0.6)/(1+0.24*lift)).
			Background(tk.GlassSelection()).Opacity(1 - shown)
		if shown > 0.01 {
			lens := ui.Box(c).Absolute().Fill().Radius(40).TransformOrigin(0.5, 0.5).Scale(sx, max(sy, 0.6)).
				Opacity(shown).Material(glassLens())
			if !tk.Dark {
				// Clear glass over the white capsule: a shadow shows the lens lifted.
				lens.Shadow(0, 3, 12, 0, ui.RGBA(0, 0, 0, 0.14*shown))
			}
		}
	})
}

func abs32(v float32) float32 { return pick(v < 0, -v, v) }

func (w *Workbench) buildCreateMenuItems() []menuItem {
	items := make([]menuItem, 0, 3)
	if w.IsModuleVisible("projects") {
		if w.ActiveProject() != nil || len(w.activeProjects) > 0 {
			items = append(items, menuItem{Key: "new-task", Label: "新建任务", Icon: iconSquareCheckBig()})
		}
		items = append(items, menuItem{Key: "new-project", Label: "新建项目", Icon: iconFolderPlus()})
	}
	if w.IsModuleVisible("job_applications") {
		items = append(items, menuItem{Key: "new-job", Label: "新增投递", Icon: iconBriefcase()})
	}
	return items
}

func (w *Workbench) handleCreateMenuChoice(chosen string) {
	if chosen == "" {
		return
	}
	w.topMenuOpen = false
	switch chosen {
	case "new-task":
		if w.ActiveProject() == nil && len(w.activeProjects) > 0 {
			w.activeProjectID = w.activeProjects[0].ID
		}
		w.OpenCreateTaskModal(model.Planned)
	case "new-project":
		w.OpenCreateProjectModal()
	case "new-job":
		w.OpenJobCreateModal()
	}
}
