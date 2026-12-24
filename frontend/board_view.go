package frontend

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"aion/backend/model"

	"github.com/egoist/mygo/ui"
)

type boardColumnSpec struct {
	Status model.Status
	Title  string
}

var (
	taskStatusOptions     = []selectOption{{Value: string(model.Planned), Label: "计划"}, {Value: string(model.InProgress), Label: "进行中"}, {Value: string(model.Done), Label: "已完成"}}
	taskPriorityOptions   = []selectOption{{Value: string(model.Urgent), Label: "紧急"}, {Value: string(model.High), Label: "高"}, {Value: string(model.Medium), Label: "中"}, {Value: string(model.Low), Label: "低"}, {Value: string(model.NoPriority), Label: "无优先级"}}
	priorityFilterOptions = append([]selectOption{{Value: "", Label: "全部优先级"}}, taskPriorityOptions...)
	dueDateFilterOptions  = []selectOption{{Value: "", Label: "全部日期"}, {Value: "overdue", Label: "已逾期"}, {Value: "due_soon", Label: "7 天内截止"}, {Value: "none", Label: "无截止日期"}}
)

func (w *Workbench) renderBoardView(c *ui.Context, tk *uiTokens) {
	proj := w.ActiveProject()
	if proj == nil {
		ui.Column(c).Fill().Center().Padding(32).Children(func() {
			uiEmpty(c, emptyProps{
				Icon: iconFolderKanban(), Title: "未选择项目", Description: "请从顶部导航或菜单选择一个项目，或创建一个新项目。",
				Action: func() { uiClickBtn(c, "新建项目", buttonProps{Variant: buttonPrimary}, w.OpenCreateProjectModal) },
			})
		})
		return
	}
	p := *proj
	uiCol(c.Key("board-header-row1"), 0, func() {
		uiRowBetween(c, 16, func() {
			uiRow(c.Key("board-proj-track"), 8, func() {
				uiClickIcon(c.Key("board-all-projects"), iconLayoutGrid(), actionIconProps{Title: "所有项目"}, func() { w.NavigateTo(NavAllProjects) })
				for _, ap := range w.activeProjects {
					active, sum := ap.ID == p.ID, w.projectSummaries[ap.ID]
					pill := ui.ButtonBase(c.Key("board-proj-"+ap.ID)).Height(36).Padding(0, 10, 0, 14).Gap(6).Radius(40).
						Cursor(ui.CursorPointer).Label(ap.Name)
					uiTooltip(c, pill, "双击编辑项目")
					highlighted := active || pill.Hovered()
					if highlighted {
						pill.Background(tk.FillTertiary)
					}
					if active && w.projectsFocusBoard {
						w.projectsFocusBoard = false
						pill.Focus()
					}
					pill.Children(func() {
						// Reserve the other weight's width too, so selection cannot wrap the pill between clicks.
						otherWidth, _ := c.MeasureText(0, ui.Span{Text: ap.Name, Size: 14, Weight: pick(active, 500, 600)})
						ui.Text(c, ap.Name).FontSize(14).MinWidth(otherWidth).SingleLine().
							TextColor(pick(highlighted, tk.Text, tk.TextSecondary)).FontWeight(pick(active, 600, 500))
						ui.Text(c, strconv.Itoa(sum.Done)+"/"+strconv.Itoa(sum.Total)).MinWidth(28).TextAlign(ui.Center).
							Font("monospace").FontSize(13).TextColor(tk.TextSecondary).SingleLine()
					})
					doubleClicked := pill.DoubleClicked()
					if (pill.Clicked() || doubleClicked) && !active {
						w.SelectProject(ap.ID)
					}
					// A pending task draft can block the switch.
					if doubleClicked && w.activeProjectID == ap.ID {
						w.OpenEditProjectModal(ap)
						w.projectModalAnchor = pill.Bounds()
					}
				}
				if p.Archived {
					uiRow(c, 8, func() {
						ui.Text(c.Key("board-proj-title-"+p.ID), p.Name).FontSize(14).FontWeight(600).TextColor(tk.Text).SingleLine()
						ui.Text(c, "已归档").FontSize(14).TextColor(tk.Primary).SingleLine()
					}).Height(36).PaddingX(14).Radius(40).Background(tk.FillTertiary)
				}
				if len(w.archivedProjects) > 0 {
					btn := ui.ButtonBase(c.Key("board-archived-link")).Height(36).PaddingX(12).Radius(40).AlignItems(ui.Center).Cursor(ui.CursorPointer).TextColor(tk.TextSecondary).Label("已归档项目")
					if btn.Hovered() {
						btn.Background(tk.FillTertiary).TextColor(tk.Text)
					}
					btn.Children(func() { ui.Text(c, "已归档 ("+strconv.Itoa(len(w.archivedProjects))+")").FontSize(14).SingleLine() })
					onClick(btn, func() { w.NavigateTo(NavArchivedProjects) })
				}
				uiClickIcon(c.Key("board-new-project"), iconPlus(), actionIconProps{Title: "新建项目"}, w.OpenCreateProjectModal)
			}).Wrap().Grow(1).MinWidth(0)
			uiRow(c, 8, func() {
				uiClickBtn(c, "编辑项目", buttonProps{Variant: buttonText, Size: sizeSmall}, func() { w.OpenEditProjectModal(p) })
				uiClickBtn(c, pick(p.Archived, "恢复归档", "归档项目"), buttonProps{Variant: buttonText, Size: sizeSmall}, func() { w.setProjectArchived(p.ID, !p.Archived) })
				onClick(uiButton(c, "移入回收站", buttonProps{Variant: buttonText, Size: sizeSmall, Danger: true}).Label("将项目移入回收站"), func() { w.SoftDeleteProject(p.ID) })
			}).Shrink(0)
		})
	}).Padding(16, 48, 0, 48)

	uiRowBetween(c.Key("board-filter-row-"+p.ID), 12, func() {
		uiRow(c, 8, func() {
			uiWidthBox(c, 180, func() {
				searchMods, searchKey := w.activePageSearchShortcut()
				onChange(&w.searchQuery, func() {
					uiSearchBar(c, &w.searchQuery, searchBarProps{Placeholder: "筛选", ShortcutMods: searchMods, ShortcutKey: searchKey, Size: sizeSmall}).Label("搜索任务")
				}, w.applyBoardFilters)
			})
			uiWidthBox(c, 116, func() {
				onSelect(c.Key("priority-filter"), &w.priorityFilter, selectProps{Placeholder: "优先级", Size: sizeSmall, Options: priorityFilterOptions}, "按优先级筛选", w.applyBoardFilters)
			})
			uiWidthBox(c, 116, func() {
				onSelect(c.Key("due-filter"), &w.dueDateFilter, selectProps{Placeholder: "截止日期", Size: sizeSmall, Options: dueDateFilterOptions}, "按截止日期筛选", w.applyBoardFilters)
			})
			for _, tag := range w.allBoardTags {
				on := slices.Contains(w.tagFilters, tag)
				pill := ui.ButtonBase(c.Key("filter-tag-" + tag)).Height(28).PaddingX(12).Radius(40).FontSize(14).AlignItems(ui.Center).Cursor(ui.CursorPointer).Label("筛选标签 " + tag).
					Background(pick(on, tk.Primary, tk.FillTertiary)).TextColor(pick(on, ui.RGB(255, 255, 255), tk.TextSecondary)).FontWeight(pick(on, 500, 400))
				pill.Children(func() { ui.Text(c, "#"+tag).SingleLine() })
				onClick(pill, func() { w.ToggleTagFilter(tag) })
			}
			if w.HasBoardFilters() {
				uiClickBtn(c, "清除筛选", buttonProps{Variant: buttonText, Size: sizeSmall}, w.ClearBoardFilters)
			}
		}).Wrap().Grow(1).MinWidth(0)
		uiRow(c, 8, func() {
			autoSort := w.boardAutoSortPriority
			sortBtn := ui.ButtonBase(c.Key("board-sort-priority")).Height(28).PaddingX(11).Gap(5).Radius(40).FontSize(13).AlignItems(ui.Center).Cursor(ui.CursorPointer).
				Label("自动按优先级排序")
			if autoSort {
				sortBtn.Background(tk.PrimaryBg).Border(1, tk.Primary.Alpha(pick(tk.Dark, float32(0.42), 0.30))).TextColor(tk.Primary).FontWeight(500)
			} else {
				sortBtn.Background(pick(sortBtn.Hovered(), tk.FillSecondary, tk.FillTertiary)).Border(1, ui.Transparent).TextColor(pick(sortBtn.Hovered(), tk.Text, tk.TextSecondary)).FontWeight(400)
			}
			sortBtn.Children(func() {
				ui.Icon(c, iconArrowDownWideNarrow()).FontSize(13)
				ui.Text(c, "按优先级排序").SingleLine()
			})
			uiTooltip(c, sortBtn, "开启后每列自动按优先级分组，拖拽排序仅在同优先级内生效")
			onClick(sortBtn, w.ToggleBoardAutoSortPriority)
			uiClickBtn(c, "+ 新建任务", buttonProps{Size: sizeSmall}, func() { w.OpenCreateTaskModal(model.Planned) })
		}).Shrink(0)
	}).Padding(12, 48, 16, 48)

	lanes := ui.Row(c.Key("board-lanes-"+p.ID)).Grow(1).Basis(0).MinWidth(0).Padding(0, 48, 36, 48).Gap(24).AlignItems(ui.Stretch).AlignSelf(ui.Stretch)
	w.recordTourTarget("board-lanes", lanes)
	motion := ui.Local(lanes, "board-motion", func() boardMotion { return boardMotion{} })
	// All three columns read the same snapshot, including the frame in which
	// a quick action changes a later column before it has been built.
	columns := w.filteredByStatus
	highlightCardID := ""
	for _, colTasks := range columns {
		if len(colTasks) > 0 {
			highlightCardID = colTasks[0].ID
			break
		}
	}
	now := c.Now()
	motion.keyboard = *observeMotionInput(c, lanes)
	motion.begin(columns, now)
	lanes.Children(func() {
		for _, col := range []boardColumnSpec{{model.Planned, "计划"}, {model.InProgress, "进行中"}, {model.Done, "已完成"}} {
			w.renderBoardColumn(c.Key(string(col.Status)), tk, col, columns[columnOrder(col.Status)], highlightCardID, motion, now)
		}
	})
	motion.finish(c, now)
	w.renderDragOverlay(c, tk, &motion.drag)
}

func (w *Workbench) renderBoardColumn(c *ui.Context, tk *uiTokens, col boardColumnSpec, tasks []model.Task, highlightCardID string, motion *boardMotion, now time.Time) {
	colIdx := columnOrder(col.Status)
	colAccent := boardColumnAccent(tk, col.Status)
	colBox := ui.Column(c).Grow(1).Basis(0).MinWidth(200).AlignSelf(ui.Stretch).Radius(24).Background(tk.FillTertiary).Padding(16, 12).Label("看板列 " + col.Title)
	colOverPayload, colOver := ui.DragOver[DragTaskPayload](colBox)
	if payload, dropped := ui.Drop[DragTaskPayload](colBox); dropped && payload.FromStatus != col.Status {
		w.MoveOrReorderTaskToSlot(payload.TaskID, col.Status, 0)
		motion.drag.recordDrop(col.Status, true)
	}
	colBox.Draw(func(p *ui.Painter, r ui.Rect) {
		glow := float32(motion.drag.colGlow[colIdx].val)
		paintColumnAuraFill(p, tk, r, colAccent, glow, motion.drag.hoverPointerY)
	})
	colBox.DrawOver(func(p *ui.Painter, r ui.Rect) {
		glow := float32(motion.drag.colGlow[colIdx].val)
		paintColumnAuraBorder(p, tk, r, colAccent, glow)
	})
	colBox.Children(func() {
		uiRowBetween(c, 12, func() {
			uiRow(c, 12, func() {
				uiH2(c, tk, col.Title)
				ui.Text(c, strconv.Itoa(len(tasks))).Font("monospace").FontSize(14).FontWeight(500).TextColor(tk.TextSecondary).SingleLine()
			})
			uiClickIcon(c, iconPlus(), actionIconProps{Title: "在" + col.Title + "中新建任务"}, func() { w.OpenCreateTaskModal(col.Status) })
		}).Padding(0, 8, 8, 8)

		scrollBox := ui.Scroll(c.Key("col-scroll-" + w.activeProjectID + "-" + string(col.Status))).Grow(1).Basis(0).AlignSelf(ui.Stretch)
		cardEls := make([]ui.Element, len(tasks))
		visEls := make([]ui.Element, len(tasks))
		cardSlots := make([]boardCardSlotMeta, len(tasks))
		scrollBox.Children(func() {
			ui.Grid(c.Key("col-cards-"+w.activeProjectID+"-"+string(col.Status))).Columns(1).Gap(16).AlignSelf(ui.Stretch).Children(func() {
				for idx, task := range tasks {
					canUp := idx > 0 && (!w.boardAutoSortPriority || tasks[idx-1].Priority == task.Priority)
					canDown := idx < len(tasks)-1 && (!w.boardAutoSortPriority || tasks[idx+1].Priority == task.Priority)
					card := w.renderTaskCard(c.Key(task.ID), tk, task, canUp, canDown).ColumnStart(1).RowStart(idx + 1)
					if task.ID == highlightCardID {
						w.recordTourTarget("board-highlight-card", card)
					}
					cardEls[idx] = card
					launching := w.taskFlight.sourceID == task.ID && w.detailModalOpen() && !w.taskFlight.open
					hide := w.taskFlight.captureCard(card, task.ID, launching)
					visEls[idx], cardSlots[idx] = motion.prepareCard(c, card, task, idx, tk, w.selectedTaskID == task.ID, hide, now)
					if launching && cardSlots[idx].visual.W > 0 {
						f := &w.taskFlight
						f.sourceTitle.X += cardSlots[idx].visual.X - f.source.X
						f.sourceTitle.Y += cardSlots[idx].visual.Y - f.source.Y
						f.source = cardSlots[idx].visual
					}
				}
			}).Padding(8, 0)
			if len(w.boardTasks) == 0 && !w.HasBoardFilters() && col.Status == model.Planned {
				ui.Column(c.Key("board-empty-hint")).Padding(12, 8).AlignSelf(ui.Stretch).Children(func() {
					ui.Text(c, "在下方输入标题回车快速添加，创建后可拖拽到其他列或点击卡片编辑详情").FontSize(12).LineHeight(1.6).TextColor(tk.TextTertiary)
				})
			} else if len(w.boardTasks) == 1 && !w.HasBoardFilters() && len(tasks) == 1 {
				ui.Column(c.Key("board-first-card-hint")).Padding(4, 8, 8, 8).AlignSelf(ui.Stretch).Children(func() {
					ui.Text(c, "提示：拖动卡片、悬停快捷按钮或右键菜单均可更改状态").FontSize(12).LineHeight(1.5).TextColor(tk.TextTertiary)
				})
			}
		})
		overPayload, isOver := ui.DragOver[DragTaskPayload](scrollBox)
		dropPayload, isDropped := ui.Drop[DragTaskPayload](scrollBox)
		if colOver && colOverPayload.FromStatus != col.Status {
			_, py, _ := colBox.PointerPosition()
			slot := 0
			if w.boardAutoSortPriority {
				bandStart, _ := priorityBand(tasks, w.taskPriorityByID(colOverPayload.TaskID))
				slot = bandStart
			}
			motion.drag.hoverStatus = col.Status
			motion.drag.hoverSlot = slot
			motion.drag.hoverCrossCol = true
			motion.drag.hoverPointerY = colBox.Bounds().Y + py
			motion.drag.hoverColHas[colIdx] = true
			motion.drag.hoverSlotShow[colIdx] = true
			motion.drag.hoverSlotY[colIdx] = boardInsertionLineY(scrollBox.Bounds(), cardEls, slot)
		}
		if isOver || isDropped {
			_, py, _ := scrollBox.PointerPosition()
			pointerWinY := scrollBox.Bounds().Y + py
			slot := boardInsertionSlot(cardEls, pointerWinY)
			payload := overPayload
			if isDropped {
				payload = dropPayload
			}
			if w.boardAutoSortPriority {
				bandStart, bandEnd := priorityBand(tasks, w.taskPriorityByID(payload.TaskID))
				slot = min(max(slot, bandStart), bandEnd)
			}
			if isDropped {
				moved := dropPayload.FromStatus != col.Status
				if !moved {
					if di := slices.IndexFunc(tasks, func(t model.Task) bool { return t.ID == dropPayload.TaskID }); di >= 0 && slot != di && slot != di+1 {
						moved = true
					}
				}
				w.MoveOrReorderTaskToSlot(dropPayload.TaskID, col.Status, slot)
				motion.drag.recordDrop(col.Status, moved)
			} else {
				show := true
				hoverHome := false
				if overPayload.FromStatus == col.Status {
					if di := slices.IndexFunc(tasks, func(t model.Task) bool { return t.ID == overPayload.TaskID }); di >= 0 && (slot == di || slot == di+1) {
						show = false
						hoverHome = true
					}
				} else {
					motion.drag.hoverCrossCol = true
					motion.drag.hoverColHas[colIdx] = true
				}
				motion.drag.hoverStatus = col.Status
				motion.drag.hoverSlot = slot
				motion.drag.hoverOwnHome = hoverHome
				motion.drag.hoverPointerY = pointerWinY
				if show {
					motion.drag.hoverSlotShow[colIdx] = true
					motion.drag.hoverSlotY[colIdx] = boardInsertionLineY(scrollBox.Bounds(), cardEls, slot)
				}
			}
		}
		for idx, slotInfo := range cardSlots {
			motion.finalizeCard(c, cardEls[idx], visEls[idx], slotInfo, col.Status, idx, tasks, tk)
		}
		scrollBox.DrawOver(func(p *ui.Painter, r ui.Rect) {
			vis := float32(motion.drag.slotVis[colIdx].val)
			if vis <= 0.005 {
				return
			}
			lineY := float32(motion.drag.slotY[colIdx].val)
			paintBoardInsertionSlot(p, tk, colAccent, r, cardEls, lineY, vis, motion.drag.cardH)
		})

		ui.Row(c).Padding(16, 0, 0, 0).Gap(8).AlignItems(ui.Center).AlignSelf(ui.Stretch).Children(func() {
			qv := w.quickTaskTitles[col.Status]
			var submitted bool
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				submitted = uiInput(c.Key("quick-input-"+string(col.Status)), &qv, inputProps{Placeholder: "+ 添加" + col.Title + "任务", Size: sizeSmall}).Label("快速添加" + col.Title + "任务").Submitted()
			})
			w.quickTaskTitles[col.Status] = qv
			if submitted && strings.TrimSpace(qv) != "" {
				if _, err := w.QuickCreateTask(col.Status, qv); err == nil {
					qv = w.quickTaskTitles[col.Status]
				}
			}
			if strings.TrimSpace(qv) != "" && uiButton(c.Key("quick-btn-"+string(col.Status)), "添加", buttonProps{Variant: buttonPrimary, Size: sizeSmall}).Label("确认添加"+col.Title+"任务").Clicked() {
				_, _ = w.QuickCreateTask(col.Status, qv)
			}
		})
	})
}

// The layout slots survive a drag. While a card is dragged or settling back
// into its destination, the top-level drag overlay owns its visual flight so
// layout/hit-testing stay rock-solid and non-drag quick moves keep their path.
type boardCardMatch struct{ project, task string }
type boardCardKey struct {
	task string
}
type boardMotion struct {
	columns   [3][]model.Task
	locations map[string]model.Status
	previous  map[string]model.Status
	changed   bool
	keyboard  bool
	drag      boardDragState
}

func (m *boardMotion) begin(cols [3][]model.Task, now time.Time) {
	m.drag.beginFrame(now)
	m.previous = m.locations
	changed := m.locations == nil
	for i := range cols {
		changed = changed || len(cols[i]) != len(m.columns[i]) || len(cols[i]) > 0 && &cols[i][0] != &m.columns[i][0]
	}
	m.changed = changed
	if changed {
		m.columns = cols
		m.locations = make(map[string]model.Status)
		for _, tasks := range cols {
			for _, task := range tasks {
				m.locations[task.ID] = task.Status
			}
		}
	}
}

func (m *boardMotion) finish(c *ui.Context, now time.Time) {
	m.drag.finishFrame(c, now)
}

type boardPresentation struct {
	motionLayer
	dark, selected, hovered, focused bool
	width, height                    float32
}

type boardCardSlotMeta struct {
	layer    *boardPresentation
	task     model.Task
	visual   ui.Rect
	dragging bool
	owned    bool
	hide     bool
	refresh  bool
	moving   bool
	crossCol bool
}

func (m *boardMotion) prepareCard(c *ui.Context, card ui.Element, task model.Task, index int, tk *uiTokens, selected, hide bool, now time.Time) (ui.Element, boardCardSlotMeta) {
	card.ObserveInput(func(e ui.InputEvent) {
		if e.Kind == ui.InputPointerDown && e.Button == 0 {
			m.drag.press = ui.Point{X: e.X, Y: e.Y}
			m.drag.hasPress = true
		}
	})
	dragging := card.Dragging()
	if dragging {
		m.drag.observeDrag(c, card, task, selected, now)
	}
	owned := m.drag.ownsVisual(task.ID)
	if owned && !dragging {
		if hide {
			m.drag.cancelLanding()
			owned = false
		} else {
			m.drag.recordLandingTarget(c, card, task, selected)
		}
	}

	v := motionDecoration(c.Key(boardCardKey{task.ID})).ColumnStart(1).RowStart(index + 1).AlignSelf(ui.Stretch)
	layer := ui.Local(card, "card-layer", func() boardPresentation { return boardPresentation{} })
	duration := pick(m.keyboard, 165*time.Millisecond, 220*time.Millisecond)
	tr := ui.ElementTransition{Position: true, Duration: duration, Ease: ui.EaseInOut,
		Enter: &ui.Motion{Collapse: true}, Exit: &ui.Motion{Collapse: true}, ExitDuration: duration * 3 / 10}
	prev, existed := m.previous[task.ID]
	if !existed {
		tr.Ease = arrivingEase
	}
	crossCol := existed && prev != task.Status
	if crossCol {
		tr.Duration, tr.Ease, tr.Fly, tr.Enter = pick(m.keyboard, 210*time.Millisecond, 290*time.Millisecond), continuityEase, true, nil
	}
	if c.Preferences().ReduceMotion {
		tr = fadeTransition()
	} else {
		tr.Match, tr.Fly, tr.ScaleContent = boardCardMatch{task.ProjectID, task.ID}, true, true
	}
	if owned {
		// The drag overlay owns the floating/landing presentation; disable
		// MyGo's ElementTransition on this slot so the two never fight.
		tr = ui.ElementTransition{Duration: -1}
	}
	v.Transition(tr)

	b := card.LayoutBounds()
	hovered, focused := card.Hovered(), card.FocusVisible()
	refresh := m.changed || (layer.bitmap == nil && card.InView()) || layer.width != b.W || layer.height != b.H ||
		layer.dark != tk.Dark || layer.selected != selected || layer.hovered != hovered || layer.focused != focused
	layer.width, layer.height, layer.dark, layer.selected, layer.hovered, layer.focused = b.W, b.H, tk.Dark, selected, hovered, focused
	moving := !owned && v.Transitioning()
	if moving {
		v.ZIndex(1)
	}
	return v, boardCardSlotMeta{
		layer:    layer,
		task:     task,
		visual:   v.Bounds(),
		dragging: dragging,
		owned:    owned,
		hide:     hide,
		refresh:  refresh,
		moving:   moving,
		crossCol: crossCol,
	}
}

func (m *boardMotion) finalizeCard(c *ui.Context, card, v ui.Element, s boardCardSlotMeta, status model.Status, index int, tasks []model.Task, tk *uiTokens) {
	if s.hide {
		return
	}
	if s.owned {
		// Suppress both inline painting and MyGo's built-in 0.75 drag ghost.
		card.Effect(&boardDragHideEffect)
		if s.dragging || (m.drag.landing && !m.drag.didMove) {
			accent := boardColumnAccent(tk, status)
			v.Draw(func(p *ui.Painter, r ui.Rect) {
				lift := float32(m.drag.lift.val)
				hoverHome := m.drag.active && m.drag.hoverOwnHome && m.drag.hoverStatus == status
				paintSourceRecess(p, tk, r, accent, lift, hoverHome)
			})
		}
		return
	}

	targetNudge := m.drag.cardNudgeTarget(status, index, s.task.ID, tasks)
	if c.Preferences().ReduceMotion {
		targetNudge = 0
	}
	nudgeY := card.AnimateTo("drag-nudge", targetNudge, boardDragNudgeSpring)
	nudged := abs32(nudgeY) > 0.05

	project := s.refresh || s.moving || nudged
	if project {
		card.Effect(&s.layer.motionLayer)
		c.AnimationFrame()
	}
	v.Draw(func(p *ui.Painter, r ui.Rect) {
		if m.drag.ownsVisual(s.task.ID) {
			return
		}
		// MyGo uses this same drawing for an inert exit or flight source.
		if col, ok := m.locations[s.task.ID]; project || !ok || col != s.task.Status {
			drawRect := r
			if nudged {
				drawRect.Y += nudgeY
			}
			if s.moving && s.crossCol && !c.Preferences().ReduceMotion {
				shadowInk := pick(tk.Dark, ui.RGB(0, 0, 0), ui.RGB(15, 23, 42))
				p.Shadow(drawRect, 16, 0, 10, 24, -2, shadowInk.Alpha(pick(tk.Dark, float32(0.34), 0.09)))
			}
			s.layer.draw(p, drawRect)
		}
	})
}

func (w *Workbench) renderTaskCard(c *ui.Context, tk *uiTokens, t model.Task, canStepUp, canStepDown bool) ui.Element {
	selected, dueTrimmed := w.selectedTaskID == t.ID, strings.TrimSpace(t.DueDate)
	card := ui.Column(c).Padding(20).Gap(12).Radius(16).Background(tk.BgElevated).AlignSelf(ui.Stretch).Cursor(ui.CursorPointer).
		Focusable().Label("任务卡片 " + t.Title).Drag(DragTaskPayload{TaskID: t.ID, FromStatus: t.Status})
	if selected {
		card.InsetShadow(0, 0, 0, 2, tk.Primary)
	}
	if !w.detailModalOpen() && w.taskDetailRestoreFocusID == t.ID {
		card.Focus(ui.FocusOptions{PreventScroll: true})
		w.taskDetailRestoreFocusID = ""
	}
	openFromMenu := false
	switch ch := uiContextMenu(c, card, dropdownMenuProps{ItemsFunc: func() []menuItem {
		return []menuItem{
			{Key: "open", Label: "打开任务详情", Icon: iconSquarePen()}, {Divider: true},
			{Key: "move:planned", Label: "移至 计划", Icon: iconCircleDashed(), Disabled: t.Status == model.Planned},
			{Key: "move:in_progress", Label: "移至 进行中", Icon: iconTimer(), Disabled: t.Status == model.InProgress},
			{Key: "move:done", Label: "移至 已完成", Icon: iconCircleCheck(), Disabled: t.Status == model.Done}, {Divider: true},
			{Key: "step:up", Label: "在列内上移", Icon: iconArrowUp(), Disabled: !canStepUp},
			{Key: "step:down", Label: "在列内下移", Icon: iconArrowDown(), Disabled: !canStepDown}, {Divider: true},
			{Key: "delete", Label: "移入回收站", Icon: iconTrash2(), Danger: true},
		}
	}}); ch {
	case "open":
		openFromMenu = true
	case "move:planned", "move:in_progress", "move:done":
		w.MoveTaskToColumn(t.ID, model.Status(strings.TrimPrefix(ch, "move:")), 0)
	case "step:up", "step:down":
		w.StepTaskInColumn(t.ID, t.Status, pick(ch == "step:up", -1, 1))
	case "delete":
		w.SoftDeleteTask(t.ID)
	}

	actionClicked := false
	var title ui.Element
	card.Children(func() {
		title = ui.Text(c, t.Title).FontSize(14).FontWeight(600).TextColor(pick(t.Status == model.Done, tk.TextSecondary, tk.Text))
		if w.taskFlight.sourceID == t.ID {
			if !w.taskFlight.open || !w.taskFlight.moving() {
				w.taskFlight.sourceTitle = title.Bounds()
			}
			if w.taskFlight.moving() && w.taskFlight.phase <= .7 && !w.taskFlight.reduced {
				w.taskFlight.takeTitle(title, t.Title)
			}
		}
		uiRow(c, 6, func() {
			prioOpen := ui.Local(card, "prioOpen", func() bool { return false })
			pLabel, pFg, pBg, pHover := priorityPillSpec(tk, t.Priority)
			if ch := uiDropdownMenu(c.Key("priority-menu"), prioOpen, dropdownMenuProps{Items: priorityQuickMenuItems(t.Priority)}, func(trig ui.Element) {
				trig.Height(24).PaddingX(8).Gap(4).Radius(8).AlignItems(ui.Center).Background(pBg).TextColor(pFg).FontSize(13).FontWeight(500).
					Border(1, pick(trig.Hovered() || *prioOpen, pHover, ui.Transparent)).Cursor(ui.CursorPointer).Label("切换优先级 " + t.Title).Children(func() {
					ui.Text(c, pLabel).SingleLine()
					ui.Icon(c, iconChevronDown()).FontSize(10).TextColor(pFg.Alpha(0.75))
				})
				if trig.Clicked() || trig.Pressed() || *prioOpen {
					actionClicked = true
				}
			}); ch != "" {
				actionClicked = true
				w.SetTaskPriority(t.ID, model.Priority(ch))
			}
			for _, tag := range t.Tags {
				uiTag(c.Key("tag-"+tag), "#"+tag, tagProps{Size: sizeSmall, Variant: tagOutlined})
			}
		}).Wrap().AlignSelf(ui.Stretch)

		atts := w.taskAttachments[t.ID]
		hasMeta := dueTrimmed != "" || len(t.Subtasks) > 0 || len(atts) > 0
		if hasMeta {
			metaItem := func(svg *ui.SVG, text string) {
				uiRow(c, 4, func() {
					ui.Icon(c, svg).FontSize(12).TextColor(tk.TextTertiary)
					ui.Text(c, text).FontSize(11).FontFeatures("tnum").TextColor(tk.TextSecondary).SingleLine()
				})
			}
			uiRow(c, 12, func() {
				if dueTrimmed != "" {
					metaItem(iconCalendar(), dueTrimmed)
				}
				if len(t.Subtasks) > 0 {
					done := 0
					for _, st := range t.Subtasks {
						if st.Done {
							done++
						}
					}
					metaItem(iconSquareCheckBig(), strconv.Itoa(done)+"/"+strconv.Itoa(len(t.Subtasks)))
				}
				if len(atts) > 0 {
					metaItem(iconPaperclip(), strconv.Itoa(len(atts)))
				}
			}).Wrap().AlignSelf(ui.Stretch).Padding(4, 0, 0, 0)
		}

		if !card.Dragging() && (selected || card.Hovered()) {
			bar := tk.Elevate(ui.Row(c.Key("card-quick-actions")).Absolute().Right(14).Bottom(pick(hasMeta, float32(14), 18)).Height(28).Padding(0, 3).Gap(2).Radius(9).
				Background(tk.BgElevated).InsetShadow(0, 0, 0, 1, tk.BorderSecondary).AlignItems(ui.Center).ZIndex(2), boxShadowTertiary)
			bar.Children(func() {
				for _, dst := range []struct {
					st    model.Status
					key   string
					label string
					dot   ui.Color
				}{{model.Planned, "to-planned", "计划", tk.Blue}, {model.InProgress, "to-progress", "进行中", tk.Orange}, {model.Done, "to-done", "已完成", tk.Green}} {
					if t.Status != dst.st && renderQuickMoveButton(c.Key(dst.key), tk, t.Status, dst.st, dst.label, "移至"+dst.label+" "+t.Title, dst.dot) {
						actionClicked = true
						w.MoveTaskToColumn(t.ID, dst.st, 0)
					}
				}
				if canStepUp || canStepDown {
					ui.Box(c).Width(1).Height(12).Margin(0, 2).Background(tk.BorderSecondary)
					if canStepUp && renderStepReorderButton(c.Key("up"), tk, iconChevronUp(), "上移 "+t.Title) {
						actionClicked = true
						w.StepTaskInColumn(t.ID, t.Status, -1)
					}
					if canStepDown && renderStepReorderButton(c.Key("down"), tk, iconChevronDown(), "下移 "+t.Title) {
						actionClicked = true
						w.StepTaskInColumn(t.ID, t.Status, 1)
					}
				}
			})
		}
	})
	keyboard := !w.detailModalOpen() && card.Focused() && (card.Shortcut(0, ui.KeyEnter) || card.Shortcut(0, ui.KeySpace))
	if keyboard || openFromMenu || card.Clicked() && !actionClicked {
		w.SelectTask(t.ID)
		if w.selectedTaskID == t.ID && w.detailModalOpen() && card.InView() {
			f := &w.taskFlight
			if !c.Preferences().ReduceMotion {
				w.taskFlight.takeTitle(title, t.Title)
			}
			f.sourceID, f.source, f.sourceTitle, f.seen, f.keyboard = t.ID, card.Bounds(), title.Bounds(), true, keyboard || openFromMenu && w.navigationKeyboard
		}
	}
	return card
}

func boardInsertionSlot(cardEls []ui.Element, pointerWinY float32) int {
	for i, el := range cardEls {
		if b := el.Bounds(); b.H > 0 && pointerWinY <= b.Y+b.H/2 {
			return i
		}
	}
	return len(cardEls)
}

func quickMoveIsLeft(from, to model.Status) bool { return columnOrder(to) < columnOrder(from) }

func renderQuickMoveButton(c *ui.Context, tk *uiTokens, from, to model.Status, label, a11y string, dot ui.Color) bool {
	btn := hoverBg(ui.ButtonBase(c).Height(22).PaddingX(7).Gap(5).Radius(6).AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(a11y), dot.Alpha(0.12))
	fg, left := pick(btn.Hovered(), dot, tk.TextSecondary), quickMoveIsLeft(from, to)
	btn.Children(func() {
		if left {
			ui.Icon(c, iconArrowLeft()).FontSize(11).TextColor(fg)
		}
		ui.Box(c).Size(5, 5).Radius(2.5).Background(dot)
		ui.Text(c, label).FontSize(11).FontWeight(500).TextColor(fg).SingleLine()
		if !left {
			ui.Icon(c, iconArrowRight()).FontSize(11).TextColor(fg)
		}
	})
	return btn.Clicked()
}

func renderStepReorderButton(c *ui.Context, tk *uiTokens, icon *ui.SVG, a11y string) bool {
	btn := hoverBg(ui.ButtonBase(c).Size(22, 22).Radius(6).Center().Cursor(ui.CursorPointer).Label(a11y), tk.FillTertiary)
	btn.Children(func() { ui.Icon(c, icon).FontSize(12).TextColor(pick(btn.Hovered(), tk.Text, tk.TextTertiary)) })
	return btn.Clicked()
}

func priorityPillSpec(tk *uiTokens, p model.Priority) (string, ui.Color, ui.Color, ui.Color) {
	if s, ok := map[model.Priority]struct {
		l  string
		fg ui.Color
		la float32
		da float32
	}{
		model.Urgent: {"紧急", tk.Error, 0.10, 0.16}, model.High: {"高", tk.Orange, 0.12, 0.18},
		model.Medium: {"中", tk.Blue, 0.10, 0.16}, model.Low: {"低", tk.Cyan, 0.11, 0.18},
	}[p]; ok {
		return s.l, s.fg, tk.Tint(s.fg, s.la, s.da), s.fg.Alpha(0.5)
	}
	return "无优先级", tk.TextSecondary, tk.FillTertiary, tk.Border
}

func priorityQuickMenuItems(cur model.Priority) []menuItem {
	mark := func(p model.Priority) string { return pick(cur == p, "✓", "") }
	return []menuItem{
		{Key: string(model.Urgent), Label: "紧急", Extra: mark(model.Urgent)},
		{Key: string(model.High), Label: "高", Extra: mark(model.High)},
		{Key: string(model.Medium), Label: "中", Extra: mark(model.Medium)},
		{Key: string(model.Low), Label: "低", Extra: mark(model.Low)},
		{Divider: true},
		{Key: string(model.NoPriority), Label: "无优先级", Extra: mark(model.NoPriority)},
	}
}

func (w *Workbench) renderTaskCreateModal(c *ui.Context, tk *uiTokens) {
	uiModal(c, &w.taskModalOpen, modalProps{Title: "新建任务", Width: 520, OkText: "创建任务", CancelText: "取消"}, func() {
		uiCol(c, 12, func() {
			uiAlertIf(w.taskModalErr != "", c.Key("task-modal-err"), w.taskModalErr, alertProps{Type: alertError})
			if len(w.activeProjects) == 0 {
				uiField(c.Key("task-modal-project-sec"), tk, "所属项目 *", func() {
					onChange(&w.taskModalProjectName, func() {
						onSubmit(uiInput(c, &w.taskModalProjectName, inputProps{
							Placeholder: "输入项目名称（例如：我的第一个项目）",
							Invalid:     w.taskModalErr != "" && strings.TrimSpace(w.taskModalProjectName) == "",
						}).Label("新建任务所属项目输入框"), func() { w.SubmitTaskModal() })
					}, func() { w.taskModalErr = "" })
				})
			}
			uiField(c.Key("task-modal-title-sec"), tk, "任务标题 *", func() {
				onChange(&w.taskModalTitle, func() {
					onSubmit(uiInput(c, &w.taskModalTitle, inputProps{Placeholder: "输入任务标题（必填）", Invalid: w.taskModalErr != "" && strings.TrimSpace(w.taskModalTitle) == ""}).Label("新建任务标题输入框"), func() { w.SubmitTaskModal() })
				}, func() { w.taskModalErr = "" })
			})
			uiFieldCols(c.Key("task-modal-meta-row"), tk, 12,
				uiFieldSpec{"所属列 / 状态", func() {
					uiSelect(c.Key("modal-task-status"), &w.taskModalStatus, selectProps{Options: taskStatusOptions}).Label("新建任务状态")
				}},
				uiFieldSpec{"优先级", func() {
					uiSelect(c.Key("modal-task-priority"), &w.taskModalPriority, selectProps{Options: taskPriorityOptions}).Label("新建任务优先级")
				}},
			)
			uiFieldCols(c.Key("task-modal-due-tags-row"), tk, 12,
				uiFieldSpec{"截止日期", func() {
					uiDatePicker(c.Key("modal-task-duedate"), &w.taskModalDueDate, datePickerProps{Placeholder: "选择日期（可选）", AllowClear: true}).Label("新建任务截止日期")
				}},
				uiFieldSpec{"分类标签（逗号分隔）", func() {
					uiInput(c, &w.taskModalTags, inputProps{Placeholder: "例如：前端, UI, MVP"}).Label("新建任务标签输入框")
				}},
			)
			uiFieldTextArea(c.Key("task-modal-desc-sec"), tk, "Markdown 描述", &w.taskModalDesc, textAreaProps{Placeholder: "支持标题、列表、代码块、引用等 Markdown 语法（可选）", MinRows: 3, MaxRows: 6}, "新建任务描述输入框")
		})
	}, func() { w.SubmitTaskModal() })
}
