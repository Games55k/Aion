package frontend

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"aion/backend/model"

	"github.com/egoist/mygo/ui"
)

const (
	demoProjectID   = "demo-project"
	demoProjectName = "欢迎使用 Aion（示例）"
)

// demoDragPayload isolates demo sandbox drag-and-drop from real board DragTaskPayload.
type demoDragPayload struct {
	TaskID     string
	FromStatus model.Status
}

// demoBoardState holds the entire in-memory state of the Quick Start Mock Kanban sandbox.
// It never reads or writes SQLite, backend services, attachments, or Trash.
type demoBoardState struct {
	tasks            []model.Task
	allTags          []string
	filteredByStatus [3][]model.Task

	searchQuery      string
	priorityFilter   string
	tagFilters       []string
	autoSortPriority bool

	selectedTaskID string
	mdMode         int // 0: 预览, 1: 源码
	seedNow        time.Time
}

func newDemoBoardState(now time.Time) *demoBoardState {
	d := &demoBoardState{}
	d.reset(now)
	return d
}

func (d *demoBoardState) reset(now time.Time) {
	if d == nil {
		return
	}
	if now.IsZero() {
		now = time.Now()
	}
	localNow := now.Local()
	due3 := localNow.AddDate(0, 0, 3).Format("2006-01-02")
	due1 := localNow.AddDate(0, 0, 1).Format("2006-01-02")
	doneAt := now

	d.seedNow = now
	d.searchQuery = ""
	d.priorityFilter = ""
	d.tagFilters = nil
	d.autoSortPriority = false
	d.selectedTaskID = ""
	d.mdMode = 0
	d.tasks = []model.Task{
		{
			ID:        "demo-task-drag",
			ProjectID: demoProjectID,
			Title:     "试试把我拖到「进行中」",
			Description: strings.TrimSpace(`
## 拖拽与快捷移动

在 Aion 的三列看板中，你可以用多种顺手的方式流转任务：

- **直接拖拽**：按住卡片拖到「进行中」或「已完成」列，也可以在同一列内上下调整顺序。
- **悬停快捷移动**：鼠标悬停到卡片上，右下角会出现快捷按钮，一键跨列移动或微调排序。
- **快速改优先级**：点击卡片上的优先级胶囊，直接在菜单里切换 ` + "`紧急 / 高 / 中 / 低`" + `。
- **按优先级排序**：点击上方工具栏的 ` + "`按优先级排序`" + `，同列卡片会自动按优先级从高到低排列。
`),
			Status:    model.Planned,
			Priority:  model.High,
			Tags:      []string{"引导", "看板"},
			DueDate:   due3,
			Position:  0,
			CreatedAt: now,
			UpdatedAt: now,
		},
		{
			ID:        "demo-task-shortcuts",
			ProjectID: demoProjectID,
			Title:     "按 ⌘K 快速跳转，或双击项目标签改名",
			Description: strings.TrimSpace(`
## 高效键盘操作

记住几个高频快捷键，就能在不离开键盘的情况下掌控全局：

- ` + "`⌘K`" + `：打开命令面板，快速跳转项目、检索任务或触发常用操作。
- ` + "`⌘1 / ⌘2 / ⌘3 / ⌘,`" + `：在「今日聚焦」「项目看板」「回收站」与「设置」间一键切换。
- ` + "`⌘F`" + `：聚焦当前看板的筛选输入框，按关键词实时过滤卡片。
- **双击项目标签**：在正式看板顶部双击任意项目胶囊，即可就地编辑名称、图标和描述。
`),
			Status:    model.Planned,
			Priority:  model.Medium,
			Tags:      []string{"快捷键"},
			Position:  1,
			CreatedAt: now,
			UpdatedAt: now,
		},
		{
			ID:        "demo-task-detail",
			ProjectID: demoProjectID,
			Title:     "点开我：体验 Markdown 与子任务",
			Description: strings.TrimSpace(`
## 任务详情支持完整 Markdown

你可以用结构化笔记整理上下文、清单与代码片段：

- 支持多级标题、列表、引用块与行内代码高亮。
- 勾选下方子任务会实时更新进度条和卡片上的完成计数。
- 点击右上角「预览 / 源码」可随时对比渲染效果与原始文本。

` + "```go" + `
// 示例：拆分清晰的子任务，让每一步推进都可见
task.Status = model.InProgress
` + "```" + `

> 小提示：在正式项目中，任务详情还支持实时自动保存与拖拽导入本地附件。
`),
			Status:   model.InProgress,
			Priority: model.Urgent,
			Tags:     []string{"详情", "Markdown"},
			DueDate:  due1,
			Subtasks: []model.Subtask{
				{ID: "demo-sub-open", Title: "点击卡片打开右侧详情", Done: true},
				{ID: "demo-sub-check", Title: "勾选这条子任务看看进度条变化", Done: false},
				{ID: "demo-sub-md", Title: "切换「预览 / 源码」查看 Markdown 渲染", Done: false},
			},
			Position:  0,
			CreatedAt: now,
			UpdatedAt: now,
		},
		{
			ID:        "demo-task-safe",
			ProjectID: demoProjectID,
			Title:     "退出示例后不会留下任何残留数据",
			Description: strings.TrimSpace(`
## 100% 纯内存沙盒

放心在这里随意拖拽卡片、调整优先级、勾选子任务或尝试筛选：

- 所有操作仅保存在当前内存状态中，**不会写入本地数据库**。
- 不会污染你的真实项目统计、今日聚焦视图或回收站记录。
- 随时点击顶部「重置示例」恢复初始卡片，或点击「创建我的项目」开始真实工作。
`),
			Status:      model.Done,
			Priority:    model.Low,
			Tags:        []string{"说明"},
			Position:    0,
			CreatedAt:   now,
			UpdatedAt:   now,
			CompletedAt: &doneAt,
		},
	}
	d.rebuildDerived()
}

func (d *demoBoardState) detailOpen() bool {
	return d != nil && d.selectedTaskID != "" && d.findTaskIndex(d.selectedTaskID) >= 0
}

func (d *demoBoardState) closeDetail() {
	if d == nil {
		return
	}
	d.selectedTaskID = ""
}

func (d *demoBoardState) findTaskIndex(taskID string) int {
	if d == nil || taskID == "" {
		return -1
	}
	return slices.IndexFunc(d.tasks, func(t model.Task) bool { return t.ID == taskID })
}

func (d *demoBoardState) taskPriorityByID(taskID string) model.Priority {
	if idx := d.findTaskIndex(taskID); idx >= 0 {
		return d.tasks[idx].Priority
	}
	return model.NoPriority
}

func (d *demoBoardState) moveTask(taskID string, target model.Status, targetIdx int) {
	if d == nil || taskID == "" || !target.Valid() {
		return
	}
	idx := d.findTaskIndex(taskID)
	if idx < 0 {
		return
	}
	moved := d.tasks[idx]
	moved.Status = target
	if target == model.Done {
		if moved.CompletedAt == nil {
			ts := d.seedNow
			if ts.IsZero() {
				ts = time.Now()
			}
			moved.CompletedAt = &ts
		}
	} else {
		moved.CompletedAt = nil
	}

	var cols [3][]model.Task
	for _, t := range d.tasks {
		if t.ID == taskID {
			continue
		}
		if t.Status.Valid() {
			cols[columnOrder(t.Status)] = append(cols[columnOrder(t.Status)], t)
		}
	}
	colIdx := columnOrder(target)
	dest := cols[colIdx]
	clamped := min(max(targetIdx, 0), len(dest))
	cols[colIdx] = slices.Insert(dest, clamped, moved)

	rebuilt := make([]model.Task, 0, len(d.tasks))
	for i := range cols {
		for pos := range cols[i] {
			cols[i][pos].Position = pos
			rebuilt = append(rebuilt, cols[i][pos])
		}
	}
	d.tasks = rebuilt
	d.rebuildDerived()
}

func (d *demoBoardState) stepTask(taskID string, delta int) {
	if d == nil || taskID == "" || delta == 0 {
		return
	}
	idx := d.findTaskIndex(taskID)
	if idx < 0 {
		return
	}
	status := d.tasks[idx].Status
	visible := d.filteredByStatus[columnOrder(status)]
	visIdx := slices.IndexFunc(visible, func(t model.Task) bool { return t.ID == taskID })
	if visIdx < 0 {
		// Fall back to unfiltered order in the task's column if currently hidden by filters.
		visible = d.unfilteredInColumn(status)
		visIdx = slices.IndexFunc(visible, func(t model.Task) bool { return t.ID == taskID })
	}
	nextIdx := visIdx + delta
	if visIdx < 0 || nextIdx < 0 || nextIdx >= len(visible) {
		return
	}
	if d.autoSortPriority && visible[visIdx].Priority != visible[nextIdx].Priority {
		return
	}
	anchorID := visible[nextIdx].ID
	dest := d.unfilteredInColumnExcluding(status, taskID)
	anchorPos := slices.IndexFunc(dest, func(t model.Task) bool { return t.ID == anchorID })
	if anchorPos < 0 {
		return
	}
	targetIdx := anchorPos
	if delta > 0 {
		targetIdx = anchorPos + 1
	}
	d.moveTask(taskID, status, targetIdx)
}

func (d *demoBoardState) setPriority(taskID string, p model.Priority) {
	if d == nil || taskID == "" || !p.Valid() {
		return
	}
	idx := d.findTaskIndex(taskID)
	if idx < 0 {
		return
	}
	d.tasks[idx].Priority = p
	d.rebuildDerived()
}

func (d *demoBoardState) toggleSubtask(taskID, subID string) {
	if d == nil || taskID == "" || subID == "" {
		return
	}
	idx := d.findTaskIndex(taskID)
	if idx < 0 {
		return
	}
	for i := range d.tasks[idx].Subtasks {
		if d.tasks[idx].Subtasks[i].ID == subID {
			d.tasks[idx].Subtasks[i].Done = !d.tasks[idx].Subtasks[i].Done
			d.rebuildDerived()
			return
		}
	}
}

func (d *demoBoardState) unfilteredInColumn(status model.Status) []model.Task {
	out := make([]model.Task, 0, len(d.tasks))
	for _, t := range d.tasks {
		if t.Status == status {
			out = append(out, t)
		}
	}
	return out
}

func (d *demoBoardState) unfilteredInColumnExcluding(status model.Status, excludeID string) []model.Task {
	out := make([]model.Task, 0, len(d.tasks))
	for _, t := range d.tasks {
		if t.Status == status && t.ID != excludeID {
			out = append(out, t)
		}
	}
	return out
}

func (d *demoBoardState) moveToVisibleSlot(taskID string, target model.Status, visibleSlot int) {
	if d == nil || taskID == "" || !target.Valid() {
		return
	}
	visible := d.filteredByStatus[columnOrder(target)]
	visibleSlot = min(max(visibleSlot, 0), len(visible))
	if d.autoSortPriority {
		bandStart, bandEnd := priorityBand(visible, d.taskPriorityByID(taskID))
		visibleSlot = min(max(visibleSlot, bandStart), bandEnd)
	}
	idx := d.findTaskIndex(taskID)
	if idx < 0 {
		return
	}
	if d.tasks[idx].Status == target {
		draggedIdx := slices.IndexFunc(visible, func(t model.Task) bool { return t.ID == taskID })
		if draggedIdx < 0 || visibleSlot == draggedIdx || visibleSlot == draggedIdx+1 {
			return
		}
	}
	dest := d.unfilteredInColumnExcluding(target, taskID)
	if visibleSlot >= len(visible) {
		d.moveTask(taskID, target, len(dest))
		return
	}
	// Find the first visible task at or after visibleSlot that is not taskID.
	anchorID := ""
	for i := visibleSlot; i < len(visible); i++ {
		if visible[i].ID != taskID {
			anchorID = visible[i].ID
			break
		}
	}
	if anchorID == "" {
		d.moveTask(taskID, target, len(dest))
		return
	}
	anchorPos := slices.IndexFunc(dest, func(t model.Task) bool { return t.ID == anchorID })
	if anchorPos < 0 {
		d.moveTask(taskID, target, len(dest))
		return
	}
	d.moveTask(taskID, target, anchorPos)
}

func (d *demoBoardState) hasFilters() bool {
	if d == nil {
		return false
	}
	return strings.TrimSpace(d.searchQuery) != "" || d.priorityFilter != "" || len(d.tagFilters) > 0
}

func (d *demoBoardState) clearFilters() {
	if d == nil {
		return
	}
	d.searchQuery = ""
	d.priorityFilter = ""
	d.tagFilters = nil
	d.rebuildDerived()
}

func (d *demoBoardState) toggleTagFilter(tag string) {
	if d == nil {
		return
	}
	if i := slices.Index(d.tagFilters, tag); i >= 0 {
		d.tagFilters = slices.Delete(d.tagFilters, i, i+1)
	} else {
		d.tagFilters = append(d.tagFilters, tag)
	}
	d.rebuildDerived()
}

func (d *demoBoardState) toggleAutoSortPriority() {
	if d == nil {
		return
	}
	d.autoSortPriority = !d.autoSortPriority
	d.rebuildDerived()
}

func (d *demoBoardState) summary() ProjectSummary {
	var s ProjectSummary
	if d == nil {
		return s
	}
	s.Total = len(d.tasks)
	for _, t := range d.tasks {
		switch t.Status {
		case model.Planned:
			s.Planned++
		case model.InProgress:
			s.InProgress++
		case model.Done:
			s.Done++
		}
	}
	return s
}

func (d *demoBoardState) rebuildDerived() {
	if d == nil {
		return
	}
	tagSet := make(map[string]bool)
	for _, t := range d.tasks {
		for _, tag := range t.Tags {
			tagSet[tag] = true
		}
	}
	tags := make([]string, 0, len(tagSet))
	for tag := range tagSet {
		tags = append(tags, tag)
	}
	slices.Sort(tags)
	d.allTags = tags
	d.tagFilters = slices.DeleteFunc(d.tagFilters, func(tf string) bool { return !tagSet[tf] })

	var cols [3][]model.Task
	q := strings.ToLower(strings.TrimSpace(d.searchQuery))
	prio := model.Priority(d.priorityFilter)
	filtering := d.hasFilters()
	for _, t := range d.tasks {
		if filtering {
			if (prio != "" && t.Priority != prio) || !taskMatchesTagsAndQuery(t, d.tagFilters, q) {
				continue
			}
		}
		if t.Status.Valid() {
			cols[columnOrder(t.Status)] = append(cols[columnOrder(t.Status)], t)
		}
	}
	if d.autoSortPriority {
		for i := range cols {
			slices.SortStableFunc(cols[i], func(a, b model.Task) int {
				return cmp.Compare(prioritySortRank(a.Priority), prioritySortRank(b.Priority))
			})
		}
	}
	d.filteredByStatus = cols
}

func (w *Workbench) renderDemoBoardView(c *ui.Context, tk *uiTokens, d *demoBoardState, onCreateProject func(), onExit func()) {
	if d == nil {
		return
	}
	sum := d.summary()

	// Top calm PrimaryBg sandbox banner.
	uiCol(c.Key("demo-board-header"), 12, func() {
		uiRowBetween(c.Key("demo-board-banner"), 12, func() {
			uiRow(c, 8, func() {
				ui.Icon(c, iconSparkles()).FontSize(16).TextColor(tk.Primary).Shrink(0)
				ui.Text(c, "示例看板（Mock 预览）· 纯内存试玩，退出后不保存任何数据").FontSize(13).FontWeight(500).TextColor(tk.Text)
			}).Grow(1).MinWidth(0)
			uiRow(c, 6, func() {
				onClick(uiButton(c.Key("demo-create-project"), "创建我的项目", buttonProps{Variant: buttonPrimary, Size: sizeSmall}).Label("创建我的项目"), func() {
					if onCreateProject != nil {
						onCreateProject()
					}
				})
				onClick(uiButton(c.Key("demo-reset"), "重置示例", buttonProps{Variant: buttonText, Size: sizeSmall}).Label("重置示例"), func() {
					d.reset(w.now())
				})
				onClick(uiButton(c.Key("demo-exit"), "退出示例", buttonProps{Variant: buttonText, Size: sizeSmall}).Label("退出示例"), func() {
					if onExit != nil {
						onExit()
					}
				})
			}).Shrink(0)
		}).Padding(10, 16).Radius(16).Background(tk.PrimaryBg).Border(1, tk.Primary.Alpha(pick(tk.Dark, float32(0.28), 0.18)))

		// Project title pill matching Aion's native project header language.
		uiRow(c.Key("demo-project-row"), 8, func() {
			uiRow(c.Key("demo-project-pill"), 8, func() {
				ui.Icon(c, iconSparkles()).FontSize(15).TextColor(tk.Primary).Shrink(0)
				ui.Text(c, demoProjectName).FontSize(14).FontWeight(600).TextColor(tk.Text).SingleLine()
				ui.Text(c, strconv.Itoa(sum.Done)+"/"+strconv.Itoa(sum.Total)).MinWidth(28).TextAlign(ui.Center).
					Font("monospace").FontSize(13).TextColor(tk.TextSecondary).SingleLine()
			}).Height(36).Padding(0, 12, 0, 14).Radius(40).Background(tk.FillTertiary)
		})
	}).Padding(16, 48, 0, 48)

	// Live in-memory filter row + priority auto-sort toggle.
	uiRowBetween(c.Key("demo-filter-row"), 12, func() {
		uiRow(c, 8, func() {
			uiWidthBox(c, 180, func() {
				onChange(&d.searchQuery, func() {
					uiSearchBar(c.Key("demo-search"), &d.searchQuery, searchBarProps{Placeholder: "筛选", ShortKey: "mod+f", Size: sizeSmall}).Label("搜索示例任务")
				}, d.rebuildDerived)
			})
			uiWidthBox(c, 116, func() {
				onSelect(c.Key("demo-priority-filter"), &d.priorityFilter, selectProps{Placeholder: "优先级", Size: sizeSmall, Options: priorityFilterOptions}, "按优先级筛选示例任务", d.rebuildDerived)
			})
			for _, tag := range d.allTags {
				on := slices.Contains(d.tagFilters, tag)
				pill := ui.ButtonBase(c.Key("demo-filter-tag-" + tag)).Height(28).PaddingX(12).Radius(40).FontSize(14).AlignItems(ui.Center).Cursor(ui.CursorPointer).Label("筛选示例标签 " + tag).
					Background(pick(on, tk.Primary, tk.FillTertiary)).TextColor(pick(on, ui.RGB(255, 255, 255), tk.TextSecondary)).FontWeight(pick(on, 500, 400))
				pill.Children(func() { ui.Text(c, "#"+tag).SingleLine() })
				onClick(pill, func() { d.toggleTagFilter(tag) })
			}
			if d.hasFilters() {
				onClick(uiButton(c.Key("demo-clear-filters"), "清除筛选", buttonProps{Variant: buttonText, Size: sizeSmall}).Label("清除示例筛选"), d.clearFilters)
			}
		}).Wrap().Grow(1).MinWidth(0)

		uiRow(c, 8, func() {
			autoSort := d.autoSortPriority
			sortBtn := ui.ButtonBase(c.Key("demo-sort-priority")).Height(28).PaddingX(11).Gap(5).Radius(40).FontSize(13).AlignItems(ui.Center).Cursor(ui.CursorPointer).
				Label("示例自动按优先级排序")
			if autoSort {
				sortBtn.Background(tk.PrimaryBg).Border(1, tk.Primary.Alpha(pick(tk.Dark, float32(0.42), 0.30))).TextColor(tk.Primary).FontWeight(500)
			} else {
				sortBtn.Background(pick(sortBtn.Hovered(), tk.FillSecondary, tk.FillTertiary)).Border(1, ui.Transparent).TextColor(pick(sortBtn.Hovered(), tk.Text, tk.TextSecondary)).FontWeight(400)
			}
			sortBtn.Children(func() {
				ui.Icon(c, iconArrowDownWideNarrow()).FontSize(13)
				ui.Text(c, "按优先级排序").SingleLine()
			})
			onClick(sortBtn, d.toggleAutoSortPriority)
		}).Shrink(0)
	}).Padding(12, 48, 16, 48)

	// 3-column Kanban matching board_view.go's exact radii, spacing, and tokens.
	columns := d.filteredByStatus
	lanes := ui.Row(c.Key("demo-board-lanes")).Grow(1).Basis(0).MinWidth(0).Padding(0, 48, 36, 48).Gap(24).AlignItems(ui.Stretch).AlignSelf(ui.Stretch)
	w.recordTourTarget("board-lanes", lanes)
	lanes.Children(func() {
		for _, col := range []boardColumnSpec{{model.Planned, "计划"}, {model.InProgress, "进行中"}, {model.Done, "已完成"}} {
			w.renderDemoBoardColumn(c.Key("demo-col-"+string(col.Status)), tk, d, col, columns[columnOrder(col.Status)])
		}
	})
}

func (w *Workbench) renderDemoBoardColumn(c *ui.Context, tk *uiTokens, d *demoBoardState, col boardColumnSpec, tasks []model.Task) {
	colAccent := boardColumnAccent(tk, col.Status)
	colBox := ui.Column(c).Grow(1).Basis(0).MinWidth(200).AlignSelf(ui.Stretch).Radius(24).Background(tk.FillTertiary).Padding(16, 12).Label("示例看板列 " + col.Title)
	colOverPayload, colOver := ui.DragOver[demoDragPayload](colBox)
	if payload, dropped := ui.Drop[demoDragPayload](colBox); dropped && payload.FromStatus != col.Status {
		slot := 0
		if d.autoSortPriority {
			slot, _ = priorityBand(tasks, d.taskPriorityByID(payload.TaskID))
		}
		d.moveToVisibleSlot(payload.TaskID, col.Status, slot)
	}

	var hoverCrossCol, showSlot bool
	var hoverPointerY, slotY float32

	colBox.Children(func() {
		uiRowBetween(c, 12, func() {
			uiRow(c, 12, func() {
				uiH2(c, tk, col.Title)
				ui.Text(c, strconv.Itoa(len(tasks))).Font("monospace").FontSize(14).FontWeight(500).TextColor(tk.TextSecondary).SingleLine()
			})
		}).Padding(0, 8, 8, 8)

		scrollBox := ui.Scroll(c.Key("demo-col-scroll-" + string(col.Status))).Grow(1).Basis(0).AlignSelf(ui.Stretch)
		cardEls := make([]ui.Element, len(tasks))
		scrollBox.Children(func() {
			if len(tasks) == 0 {
				ui.Column(c.Key("demo-col-empty-"+string(col.Status))).AlignSelf(ui.Stretch).AlignItems(ui.Center).Padding(24, 12).Children(func() {
					ui.Text(c, pick(d.hasFilters(), "没有匹配的示例任务", "将示例卡片拖到这里")).FontSize(13).TextColor(tk.TextTertiary)
				})
				return
			}
			ui.Column(c.Key("demo-col-cards-"+string(col.Status))).Gap(16).AlignSelf(ui.Stretch).Padding(8, 0).Children(func() {
				for idx, task := range tasks {
					canUp := idx > 0 && (!d.autoSortPriority || tasks[idx-1].Priority == task.Priority)
					canDown := idx < len(tasks)-1 && (!d.autoSortPriority || tasks[idx+1].Priority == task.Priority)
					cardEls[idx] = w.renderDemoTaskCard(c.Key("demo-card-"+task.ID), tk, d, task, canUp, canDown)
				}
			})
		})

		overPayload, isOver := ui.DragOver[demoDragPayload](scrollBox)
		dropPayload, isDropped := ui.Drop[demoDragPayload](scrollBox)
		if colOver && colOverPayload.FromStatus != col.Status {
			_, py, _ := colBox.PointerPosition()
			slot := 0
			if d.autoSortPriority {
				slot, _ = priorityBand(tasks, d.taskPriorityByID(colOverPayload.TaskID))
			}
			hoverCrossCol = true
			hoverPointerY = colBox.Bounds().Y + py
			showSlot = true
			slotY = boardInsertionLineY(scrollBox.Bounds(), cardEls, slot)
		}
		if isOver || isDropped {
			_, py, _ := scrollBox.PointerPosition()
			pointerWinY := scrollBox.Bounds().Y + py
			slot := boardInsertionSlot(cardEls, pointerWinY)
			payload := overPayload
			if isDropped {
				payload = dropPayload
			}
			if d.autoSortPriority {
				bandStart, bandEnd := priorityBand(tasks, d.taskPriorityByID(payload.TaskID))
				slot = min(max(slot, bandStart), bandEnd)
			}
			if isDropped {
				d.moveToVisibleSlot(dropPayload.TaskID, col.Status, slot)
			} else {
				show := true
				if overPayload.FromStatus == col.Status {
					if di := slices.IndexFunc(tasks, func(t model.Task) bool { return t.ID == overPayload.TaskID }); di >= 0 && (slot == di || slot == di+1) {
						show = false
					}
				} else {
					hoverCrossCol = true
				}
				hoverPointerY = pointerWinY
				if show {
					showSlot = true
					slotY = boardInsertionLineY(scrollBox.Bounds(), cardEls, slot)
				}
			}
		}

		slotVisTarget := pick(showSlot, float32(1), 0)
		slotVis := slotVisTarget
		if !c.Preferences().ReduceMotion {
			slotVis = scrollBox.AnimateTo("demo-slot-vis", slotVisTarget, ui.Animation{Duration: 140 * time.Millisecond, Ease: ui.EaseOut})
		}
		scrollBox.DrawOver(func(p *ui.Painter, r ui.Rect) {
			if slotVis <= 0.005 {
				return
			}
			paintBoardInsertionSlot(p, tk, colAccent, r, cardEls, slotY, slotVis, 96)
		})
	})

	glowTarget := pick(hoverCrossCol, float32(1), 0)
	glow := glowTarget
	if !c.Preferences().ReduceMotion {
		glow = colBox.AnimateTo("demo-col-glow", glowTarget, ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut})
	}
	colBox.Draw(func(p *ui.Painter, r ui.Rect) {
		paintColumnAuraFill(p, tk, r, colAccent, glow, hoverPointerY)
	})
	colBox.DrawOver(func(p *ui.Painter, r ui.Rect) {
		paintColumnAuraBorder(p, tk, r, colAccent, glow)
	})
}

func (w *Workbench) renderDemoTaskCard(c *ui.Context, tk *uiTokens, d *demoBoardState, t model.Task, canStepUp, canStepDown bool) ui.Element {
	selected := d.selectedTaskID == t.ID
	dueTrimmed := strings.TrimSpace(t.DueDate)
	card := ui.Column(c).Padding(20).Gap(12).Radius(16).Background(pick(tk.Dark, tk.FillSecondary, tk.BgElevated)).AlignSelf(ui.Stretch).Cursor(ui.CursorPointer).
		Focusable().Label("示例任务卡片 " + t.Title).Drag(demoDragPayload{TaskID: t.ID, FromStatus: t.Status})
	if selected {
		card.InsetShadow(0, 0, 0, 2, tk.Primary)
	} else if tk.Dark {
		card.Border(1, tk.BorderSecondary)
	}

	openFromMenu := false
	switch ch := uiContextMenu(c, card, dropdownMenuProps{ItemsFunc: func() []menuItem {
		return []menuItem{
			{Key: "open", Label: "打开任务详情", Icon: iconSquarePen()}, {Divider: true},
			{Key: "move:planned", Label: "移至 计划", Icon: iconCircleDashed(), Disabled: t.Status == model.Planned},
			{Key: "move:in_progress", Label: "移至 进行中", Icon: iconTimer(), Disabled: t.Status == model.InProgress},
			{Key: "move:done", Label: "移至 已完成", Icon: iconCircleCheck(), Disabled: t.Status == model.Done}, {Divider: true},
			{Key: "step:up", Label: "在列内上移", Icon: iconArrowUp(), Disabled: !canStepUp},
			{Key: "step:down", Label: "在列内下移", Icon: iconArrowDown(), Disabled: !canStepDown},
		}
	}}); ch {
	case "open":
		openFromMenu = true
	case "move:planned", "move:in_progress", "move:done":
		d.moveTask(t.ID, model.Status(strings.TrimPrefix(ch, "move:")), 0)
	case "step:up", "step:down":
		d.stepTask(t.ID, pick(ch == "step:up", -1, 1))
	}

	actionClicked := false
	card.Children(func() {
		ui.Text(c, t.Title).FontSize(14).FontWeight(600).TextColor(pick(t.Status == model.Done, tk.TextSecondary, tk.Text))

		uiRow(c, 6, func() {
			prioOpen := ui.Local(card, "demoPrioOpen", func() bool { return false })
			pLabel, pFg, pBg, pHover := priorityPillSpec(tk, t.Priority)
			if ch := uiDropdownMenu(c.Key("demo-priority-menu-"+t.ID), prioOpen, dropdownMenuProps{Items: priorityQuickMenuItems(t.Priority)}, func(trig ui.Element) {
				trig.Height(24).PaddingX(8).Gap(4).Radius(8).AlignItems(ui.Center).Background(pBg).TextColor(pFg).FontSize(13).FontWeight(500).
					Border(1, pick(trig.Hovered() || *prioOpen, pHover, ui.Transparent)).Cursor(ui.CursorPointer).Label("切换示例优先级 " + t.Title).Children(func() {
					ui.Text(c, pLabel).SingleLine()
					ui.Icon(c, iconChevronDown()).FontSize(10).TextColor(pFg.Alpha(0.75))
				})
				if trig.Clicked() || trig.Pressed() || *prioOpen {
					actionClicked = true
				}
			}); ch != "" {
				actionClicked = true
				d.setPriority(t.ID, model.Priority(ch))
			}
			for _, tag := range t.Tags {
				uiTag(c.Key("demo-card-tag-"+t.ID+"-"+tag), "#"+tag, tagProps{Size: sizeSmall, Variant: tagOutlined})
			}
		}).Wrap().AlignSelf(ui.Stretch)

		hasMeta := dueTrimmed != "" || len(t.Subtasks) > 0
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
			}).Wrap().AlignSelf(ui.Stretch).Padding(4, 0, 0, 0)
		}

		if !card.Dragging() && (selected || card.Hovered()) {
			bar := tk.Elevate(ui.Row(c.Key("demo-card-quick-actions-"+t.ID)).Absolute().Right(14).Bottom(pick(hasMeta, float32(14), 18)).Height(28).Padding(0, 3).Gap(2).Radius(9).
				Background(tk.BgElevated).InsetShadow(0, 0, 0, 1, tk.BorderSecondary).AlignItems(ui.Center).ZIndex(2), boxShadowTertiary)
			bar.Children(func() {
				for _, dst := range []struct {
					st    model.Status
					key   string
					label string
					dot   ui.Color
				}{
					{model.Planned, "demo-to-planned", "计划", tk.Blue},
					{model.InProgress, "demo-to-progress", "进行中", tk.Orange},
					{model.Done, "demo-to-done", "已完成", tk.Green},
				} {
					if t.Status != dst.st && renderQuickMoveButton(c.Key(dst.key), tk, t.Status, dst.st, dst.label, "示例移至"+dst.label+" "+t.Title, dst.dot) {
						actionClicked = true
						d.moveTask(t.ID, dst.st, 0)
					}
				}
				if canStepUp || canStepDown {
					ui.Box(c).Width(1).Height(12).Margin(0, 2).Background(tk.BorderSecondary)
					if canStepUp && renderStepReorderButton(c.Key("demo-step-up"), tk, iconChevronUp(), "示例上移 "+t.Title) {
						actionClicked = true
						d.stepTask(t.ID, -1)
					}
					if canStepDown && renderStepReorderButton(c.Key("demo-step-down"), tk, iconChevronDown(), "示例下移 "+t.Title) {
						actionClicked = true
						d.stepTask(t.ID, 1)
					}
				}
			})
		}
	})

	keyboard := !d.detailOpen() && card.Focused() && (card.Shortcut(0, ui.KeyEnter) || card.Shortcut(0, ui.KeySpace))
	if keyboard || openFromMenu || (card.Clicked() && !actionClicked) {
		d.selectedTaskID = t.ID
	}
	if t.ID == "demo-task-detail" {
		w.recordTourTarget("board-highlight-card", card)
	}
	return card
}

func (w *Workbench) renderDemoTaskDetailModal(c *ui.Context, tk *uiTokens, d *demoBoardState) {
	if !d.detailOpen() {
		return
	}
	idx := d.findTaskIndex(d.selectedTaskID)
	if idx < 0 {
		d.closeDetail()
		return
	}
	task := d.tasks[idx]
	open := true
	uiDialogShell(c.Key("demo-task-detail-dialog"), &open, modalProps{Width: 540, MotionOrigin: &ui.Rect{}}, func(panel ui.Element) {
		panel.AlignSelf(ui.End).Label("示例任务详情弹窗")
		panel.Children(func() {
			// Header bar.
			uiRowBetween(c.Key("demo-detail-header"), 12, func() {
				uiRow(c, 6, func() {
					ui.Icon(c, iconSparkles()).FontSize(14).TextColor(tk.Primary)
					ui.Text(c, "示例任务详情").FontSize(12).FontWeight(500).TextColor(tk.TextSecondary).SingleLine()
				})
				uiClickIcon(c.Key("demo-detail-close"), iconX(), actionIconProps{Title: "关闭示例任务详情"}, func() {
					open = false
				})
			}).Padding(20, 24, 12, 24).Shrink(0)

			// Scrollable body.
			ui.Scroll(c.Key("demo-detail-scroll-" + task.ID)).Shrink(1).AlignSelf(ui.Stretch).Children(func() {
				uiCol(c, 18, func() {
					// Title.
					ui.Text(c.Key("demo-detail-title"), task.Title).FontSize(18).FontWeight(700).TextColor(tk.Text)

					// Status switcher buttons.
					uiField(c.Key("demo-detail-sec-status"), tk, "状态", func() {
						uiRow(c, 8, func() {
							for _, st := range []struct {
								status model.Status
								label  string
								icon   *ui.SVG
							}{
								{model.Planned, "计划", iconCircleDashed()},
								{model.InProgress, "进行中", iconTimer()},
								{model.Done, "已完成", iconCircleCheck()},
							} {
								active := task.Status == st.status
								accent := boardColumnAccent(tk, st.status)
								btn := ui.ButtonBase(c.Key("demo-detail-status-" + string(st.status))).Height(32).PaddingX(12).Gap(6).Radius(12).
									AlignItems(ui.Center).Cursor(ui.CursorPointer).Label("设置示例状态 " + st.label)
								if active {
									btn.Background(tk.Tint(accent, 0.12, 0.20)).Border(1, accent.Alpha(pick(tk.Dark, float32(0.45), 0.35))).TextColor(accent).FontWeight(600)
								} else {
									restBg := pick(tk.Dark, tk.FillSecondary, tk.FillTertiary)
									hoverBgCol := pick(tk.Dark, tk.Fill, tk.FillSecondary)
									btn.Background(pick(btn.Hovered(), hoverBgCol, restBg)).Border(1, pick(tk.Dark, tk.BorderSecondary, ui.Transparent)).TextColor(pick(btn.Hovered(), tk.Text, tk.TextSecondary)).FontWeight(500)
								}
								btn.Children(func() {
									ui.Icon(c, st.icon).FontSize(14)
									ui.Text(c, st.label).FontSize(13).SingleLine()
								})
								onClick(btn, func() {
									if task.Status != st.status {
										d.moveTask(task.ID, st.status, 0)
									}
								})
							}
						}).Wrap()
					})

					// Priority selector & due date.
					uiFieldCols(c.Key("demo-detail-sec-meta"), tk, 12,
						uiFieldSpec{"优先级", func() {
							prioVal := string(task.Priority)
							onChange(&prioVal, func() {
								tr := uiSelect(c.Key("demo-detail-priority-"+task.ID), &prioVal, selectProps{Size: sizeSmall, Options: taskPriorityOptions}).Label("设置示例优先级")
								if tk.Dark {
									tr.Background(pick(tr.Hovered(), tk.Fill, tk.FillSecondary)).Border(1, tk.BorderSecondary)
								}
							}, func() {
								d.setPriority(task.ID, model.Priority(prioVal))
							})
						}},
						uiFieldSpec{"截止日期", func() {
							uiRow(c.Key("demo-detail-due"), 6, func() {
								ui.Icon(c, iconCalendar()).FontSize(13).TextColor(tk.TextTertiary)
								due := strings.TrimSpace(task.DueDate)
								ui.Text(c, textOr(due, "未设置")).FontSize(12).FontFeatures("tnum").TextColor(pick(due == "", tk.TextTertiary, tk.Text)).SingleLine()
							}).MinHeight(24).Padding(0, 10).Radius(tk.BorderRadiusSM).Background(pick(tk.Dark, tk.FillSecondary, tk.FillTertiary)).Border(1, pick(tk.Dark, tk.BorderSecondary, ui.Transparent)).AlignSelf(ui.Stretch)
						}},
					)

					// Tags.
					if len(task.Tags) > 0 {
						uiField(c.Key("demo-detail-sec-tags"), tk, "分类标签", func() {
							uiRow(c, 6, func() {
								for _, tag := range task.Tags {
									uiTag(c.Key("demo-detail-tag-"+tag), "#"+tag, tagProps{Size: sizeSmall, Variant: tagOutlined})
								}
							}).Wrap().AlignSelf(ui.Stretch)
						})
					}

					// Interactive subtasks.
					if len(task.Subtasks) > 0 {
						doneCount, totalCount := 0, len(task.Subtasks)
						for _, st := range task.Subtasks {
							if st.Done {
								doneCount++
							}
						}
						uiCol(c.Key("demo-detail-sec-subtasks"), 8, func() {
							uiRowBetween(c, 8, func() {
								uiRow(c, 6, func() {
									ui.Icon(c, iconSquareCheckBig()).FontSize(14).TextColor(tk.TextSecondary)
									ui.Text(c, fmt.Sprintf("子任务 (%d/%d)", doneCount, totalCount)).FontSize(12).FontWeight(600).TextColor(tk.TextTertiary)
								})
								uiRow(c, 8, func() {
									if doneCount == totalCount {
										uiTag(c.Key("demo-subtasks-all-done"), "子任务已全部完成", tagProps{Size: sizeSmall, Color: tagGreen})
									}
									ui.Text(c, fmt.Sprintf("%.0f%%", float32(doneCount)*100/float32(totalCount))).Font("monospace").FontSize(12).TextColor(tk.Text).SingleLine()
								})
							})
							ui.Progress(c.Key("demo-subtask-progress"), float64(doneCount)/float64(totalCount)).FillWidth().Height(2).Background(pick(tk.Dark, tk.Fill, tk.FillTertiary)).TextColor(tk.Primary)
							uiCol(c.Key("demo-subtask-list-"+task.ID), 6, func() {
								for _, sub := range task.Subtasks {
									uiRow(c.Key("demo-subtask-"+sub.ID), 8, func() {
										done := sub.Done
										ui.Checkbox(c.Key("demo-subtask-cb-"+sub.ID), &done, "").Label("勾选示例子任务 " + sub.Title)
										if done != sub.Done {
											d.toggleSubtask(task.ID, sub.ID)
										}
										ui.Text(c, sub.Title).FontSize(13).TextColor(pick(sub.Done, tk.TextTertiary, tk.Text)).Grow(1)
									}).Padding(6, 10).Radius(tk.BorderRadiusSM).Background(pick(tk.Dark, tk.FillSecondary, tk.FillQuaternary)).Border(1, tk.BorderSecondary).AlignSelf(ui.Stretch)
								}
							})
						})
					}

					// Markdown section with 预览 / 源码 toggle.
					uiCol(c.Key("demo-detail-sec-markdown"), 8, func() {
						if d.mdMode < 0 || d.mdMode > 1 {
							d.mdMode = 0
						}
						uiRowBetween(c, 8, func() {
							uiRow(c, 6, func() {
								ui.Icon(c, iconFileText()).FontSize(14).TextColor(tk.TextSecondary)
								ui.Text(c, "任务描述 (Markdown)").FontSize(12).FontWeight(600).TextColor(tk.TextTertiary)
							})
							ui.Segmented(c.Key("demo-md-mode-"+task.ID), &d.mdMode, "预览", "源码").Label("切换示例 Markdown 视图")
						})
						ui.Box(c.Key("demo-md-box")).Padding(12, 14).Radius(tk.BorderRadius).Background(tk.FillQuaternary).Border(1, tk.BorderSecondary).AlignSelf(ui.Stretch).Children(func() {
							if d.mdMode == 0 {
								uiMarkdown(c.Key("demo-md-preview-"+task.ID), task.Description)
							} else {
								ui.Text(c.Key("demo-md-source-"+task.ID), task.Description).Font("monospace").FontSize(12).LineHeight(1.65).TextColor(tk.Text)
							}
						})
					})
				}).Padding(8, 24, 20, 24)
			})

			// Muted footer note.
			uiRow(c.Key("demo-detail-footer"), 6, func() {
				ui.Icon(c, iconInfo()).FontSize(13).TextColor(tk.TextTertiary).Shrink(0)
				ui.Text(c, "示例任务仅用于试玩，不支持保存自定义编辑或附件").FontSize(12).TextColor(tk.TextTertiary)
			}).Padding(12, 24, 18, 24).BorderWidth(1, 0, 0, 0).BorderColor(tk.BorderSecondary).AlignSelf(ui.Stretch).Shrink(0)
		})
	})
	if !open {
		d.closeDetail()
		c.Invalidate()
	}
}
