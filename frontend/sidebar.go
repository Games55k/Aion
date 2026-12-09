package frontend

import (
	"strconv"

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
			uiGlassSelection(c, sel, pressed)
		}
	})
	liftGlass(capsule.Padding(4).Radius(40).Material(glassBar()).Shrink(0), tk)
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
