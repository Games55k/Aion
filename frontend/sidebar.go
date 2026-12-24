package frontend

import (
	"strconv"

	"aion/backend"
	"aion/backend/model"

	"github.com/egoist/mygo/ui"
)

// topbarHeight is the height of the topbar, which floats over the page.
func topbarHeight(c *ui.Context) float32 { return max(c.TitleBar().Height+16, float32(64)) }

func (w *Workbench) renderTopbar(c *ui.Context, tk *uiTokens) {
	bar := c.TitleBar()
	leftPad, rightPad, topHeight := pick(bar.Left > 0, max(bar.Left+16, float32(84)), float32(16)), max(bar.Right+16, float32(16)), topbarHeight(c)
	// The icon buttons sit on a capsule of glass, as the nav's tabs do: round,
	// with the nav's selection fill while hovered.
	iconBtn := func(key, label, tip string, svg *ui.SVG) ui.Element {
		b := hoverBg(ui.ButtonBase(c.Key(key)).Size(32, 32).Radius(16).Center().Cursor(ui.CursorPointer).Label(label), tk.GlassSelection())
		b.TextColor(pick(b.Hovered(), tk.Text, tk.TextSecondary)).Children(func() { uiIconBox(c, svg, ui.Color{}) })
		return uiTooltip(c, b, tip)
	}

	uiRowBetween(c.Key("aion-topbar"), 8, func() {
		ui.Box(c).Grow(1).Basis(0).MinWidth(0)
		w.renderTopNavCapsule(c, tk)
		uiRow(c, 10, func() {
			if info := w.UpdateCapability(); hasSidebarUpdateIndicator(info) {
				w.renderSidebarUpdateButton(c, tk, info)
			}
			w.renderTopbarTools(c, tk, iconBtn)
			w.renderTopbarCreate(c)
		}).Justify(ui.End).Grow(1).Basis(0).MinWidth(256)
	}).Absolute().Top(0).Left(0).Right(0).Height(topHeight).Padding(0, rightPad, 0, leftPad).DragWindow()
}

// renderTopbarTools draws the topbar's tools, search, trash, feedback and
// theme, on one capsule of glass as high as the nav's.
func (w *Workbench) renderTopbarTools(c *ui.Context, tk *uiTokens, iconBtn func(key, label, tip string, svg *ui.SVG) ui.Element) {
	liftGlass(uiRow(c.Key("topbar-tools"), 2, func() {
		searchBtn := iconBtn("topbar-cmd-palette", "打开全局命令面板", "搜索 "+w.shortcutLabel(backend.ShortcutCommandPalette), iconSearch())
		w.recordTourTarget("topbar-cmd-palette", searchBtn)
		w.recordTopbarHintTarget("topbar-cmd-palette", searchBtn)
		f := commandPaletteFlight(c)
		if f.open && !w.cmdPaletteOpen && !f.executed && !f.fromKeyboard {
			w.cmdPaletteRestoreFocus = true
		}
		if !w.cmdPaletteOpen && w.cmdPaletteRestoreFocus {
			searchBtn.Focus(ui.FocusOptions{PreventScroll: true})
			w.cmdPaletteRestoreFocus = false
		}
		f.anchor = searchBtn.Bounds()
		onClick(searchBtn, func() {
			w.cmdPaletteFromKeyboard = searchBtn.FocusVisible()
			w.OpenCommandPalette()
		})
		if !f.fromKeyboard && !c.Preferences().ReduceMotion && f.moving() {
			searchBtn.Opacity(ui.EaseInOut(max(0, (f.phase-.7)/.3)))
		}

		trashBtn := ui.ButtonBase(c.Key("topbar-trash")).Height(32).MinWidth(32).PaddingX(4).Gap(2).Radius(16).Center().Cursor(ui.CursorPointer).Label("回收站")
		trashActive := !w.isTourPreviewActive() && w.navPage == NavTrash
		if trashActive || trashBtn.Hovered() {
			trashBtn.Background(tk.GlassSelection())
		}
		trashBtn.TextColor(pick(trashActive, tk.Primary, pick(trashBtn.Hovered(), tk.Text, tk.TextSecondary))).Children(func() {
			uiIconBox(c, iconTrash2(), ui.Color{})
			if len(w.trashItems) > 0 {
				ui.Text(c, strconv.Itoa(len(w.trashItems))).Font("monospace").FontSize(14).Margin(0, 4, 0, 0).SingleLine()
			}
		})
		uiTooltip(c, trashBtn, "回收站")
		onClick(trashBtn, func() { w.NavigateTo(NavTrash) })
		onClick(iconBtn("topbar-feedback", "问题反馈", "问题反馈 (GitHub Issues)", iconMessageSquare()), w.OpenFeedbackPage)
		onClick(iconBtn("topbar-theme", "切换深浅外观", "切换外观", pick(tk.Dark, iconSun(), iconMoon())), func() { w.ApplyThemeSetting(pick(tk.Dark, ThemeLight, ThemeDark)) })
	}).Padding(4).Radius(40).Material(glassBar()).Shrink(0), tk)
}

// renderTopbarCreate draws the create button, a circle of bouncy sky glass
// as high as the capsules beside it, opening the create menu.
func (w *Workbench) renderTopbarCreate(c *ui.Context) {
	chosen := uiDropdownMenu(c.Key("topbar-create-menu"), &w.topMenuOpen, dropdownMenuProps{ItemsFunc: w.buildCreateMenuItems}, func(t ui.Element) {
		t.Size(40, 40).Radius(20).Center().Shrink(0).Cursor(ui.CursorPointer).Label("快速新建").TextColor(ui.RGB(255, 255, 255))
		w.recordTourTarget("topbar-create-menu", t)
		uiTooltip(c, t, "快速新建")
		uiBouncyGlass(c, t, glassTinted(glassSky), t.Hovered(), t.Pressed() || w.topMenuOpen, func() {
			ui.Icon(c, iconPlus()).FontSize(18)
		})
	})
	w.handleCreateMenuChoice(chosen)
}

func (w *Workbench) renderTopNavCapsule(c *ui.Context, tk *uiTokens) {
	type navTabSpec struct {
		key, text, label, count string
		icon                    *ui.SVG
		active                  bool
		onTap                   func()
	}
	countStr := func(n int) string { return pick(n > 0, strconv.Itoa(n), "") }
	tourPreview := w.isTourPreviewActive()
	tabs := []navTabSpec{{"focus", "今天", "聚焦", countStr(w.focusBadgeCount()), iconTarget(), !tourPreview && w.navPage == NavFocus, func() { w.NavigateTo(NavFocus) }}}
	if w.IsModuleVisible("projects") {
		tabs = append(tabs, navTabSpec{"projects", "项目", "切换模块 项目", "", iconFolderKanban(), isProjectNavPage(w.navPage) || tourPreview, func() { w.SwitchModule("projects") }})
	}
	if w.IsModuleVisible("job_applications") {
		tabs = append(tabs, navTabSpec{"jobs", "求职", "切换模块 求职", countStr(w.jobStats.Active), iconBriefcase(), !tourPreview && isJobNavPage(w.navPage), func() { w.SwitchModule("job_applications") }})
	}
	tabs = append(tabs, navTabSpec{"settings", "设置", "设置", "", iconSettings(), !tourPreview && w.navPage == NavSettings, func() { w.NavigateTo(NavSettings) }})

	// The selection is one element of the capsule, which follows the active
	// tab's box of the last frame, relative to the capsule's.
	capsule := ui.Row(c.Key("top-nav-capsule")).Gap(2).AlignItems(ui.Center)
	base := capsule.LayoutBounds()
	var sel ui.Rect
	pressed := false
	capsule.Children(func() {
		for _, tab := range tabs {
			btn := ui.ButtonBase(c.Key("top-tab-" + tab.key)).Height(32).PaddingX(10).Gap(4).Radius(40).Center().Shrink(0).Cursor(ui.CursorPointer).Label(tab.label)
			w.recordTourTarget("top-tab-"+tab.key, btn)
			w.recordTopbarHintTarget("top-tab-"+tab.key, btn)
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
		items = append(items, menuItem{Key: "new-task", Label: "新建任务", Icon: iconSquareCheckBig()})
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
