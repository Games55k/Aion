package projects

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"aion/backend/model"
)

func insertTask(ctx context.Context, tx *sql.Tx, t model.Task) error {
	tagsList := t.Tags
	if tagsList == nil {
		tagsList = []string{}
	}
	subtasksList := t.Subtasks
	if subtasksList == nil {
		subtasksList = []model.Subtask{}
	}
	tags, err := json.Marshal(tagsList)
	if err != nil {
		return err
	}
	subtasks, err := json.Marshal(subtasksList)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO tasks (`+taskColumns+`) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,NULL)`,
		t.ID, t.ProjectID, t.Title, t.Description, t.Status, t.Priority, string(tags), string(subtasks), t.DueDate,
		t.Position, t.CreatedAt.UTC().Format(time.RFC3339Nano), t.UpdatedAt.UTC().Format(time.RFC3339Nano), optionalTime(t.CompletedAt))
	return err
}

func (s *Service) CreateTask(ctx context.Context, projectID string, in TaskInput) (model.Task, error) {
	in, err := normalizeTask(in, true)
	if err != nil {
		return model.Task{}, err
	}
	var t model.Task
	err = s.store.Write(ctx, func(tx *sql.Tx) error {
		if _, err := visibleProject(ctx, tx, projectID); err != nil {
			return err
		}
		var pos int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM tasks WHERE project_id=? AND status=? AND deleted_at IS NULL`, projectID, in.Status).Scan(&pos); err != nil {
			return err
		}
		now := s.nowUTC()
		t = model.Task{ID: model.NewID(), ProjectID: projectID, Title: in.Title, Description: in.Description,
			Status: in.Status, Priority: in.Priority, Tags: in.Tags, Subtasks: in.Subtasks, DueDate: in.DueDate,
			Position: pos, CreatedAt: now, UpdatedAt: now}
		if t.Status == model.Done {
			t.CompletedAt = &now
		}
		return insertTask(ctx, tx, t)
	})
	if err != nil {
		return model.Task{}, err
	}
	return t, nil
}

func (s *Service) GetTask(ctx context.Context, id string) (model.Task, error) {
	var t model.Task
	err := s.store.Read(ctx, func(tx *sql.Tx) error {
		var err error
		t, err = visibleTask(ctx, tx, id)
		return err
	})
	if err != nil {
		return model.Task{}, err
	}
	return t, nil
}

func (s *Service) ListTasks(ctx context.Context, projectID string, filter TaskFilter) ([]model.Task, error) {
	if (filter.Status != "" && !filter.Status.Valid()) || (filter.Priority != "" && !filter.Priority.Valid()) {
		return nil, invalid("invalid filter status or priority")
	}
	wantedTags := make([]string, 0, len(filter.Tags))
	for _, tag := range filter.Tags {
		trimmed := strings.TrimSpace(tag)
		if trimmed == "" {
			return nil, invalid("filter tag cannot be blank")
		}
		wantedTags = append(wantedTags, trimmed)
	}
	queryText := strings.ToLower(strings.TrimSpace(filter.Query))

	result := make([]model.Task, 0)
	err := s.store.Read(ctx, func(tx *sql.Tx) error {
		if _, err := visibleProject(ctx, tx, projectID); err != nil {
			return err
		}
		query := `SELECT ` + taskColumns + ` FROM tasks WHERE project_id=? AND deleted_at IS NULL`
		args := []any{projectID}
		if filter.Status != "" {
			query += ` AND status=?`
			args = append(args, filter.Status)
		}
		if filter.Priority != "" {
			query += ` AND priority=?`
			args = append(args, filter.Priority)
		}
		query += ` ORDER BY CASE status WHEN 'planned' THEN 0 WHEN 'in_progress' THEN 1 ELSE 2 END,position,created_at,id`
		rows, err := tx.QueryContext(ctx, query, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			t, matched, err := scanTaskFiltered(rows, wantedTags, queryText)
			if err != nil {
				return err
			}
			if matched {
				result = append(result, t)
			}
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// SearchTasks queries non-deleted tasks across visible projects in a single read snapshot.
// By default archived projects are excluded unless filter.IncludeArchived is true.
func (s *Service) SearchTasks(ctx context.Context, filter SearchTasksFilter) ([]model.Task, error) {
	if (filter.Status != "" && !filter.Status.Valid()) || (filter.Priority != "" && !filter.Priority.Valid()) {
		return nil, invalid("invalid filter status or priority")
	}
	if filter.DueBefore != "" {
		if !model.ValidCalendarDate(filter.DueBefore) {
			return nil, invalid("due_before must be a real YYYY-MM-DD calendar date")
		}
	}
	if filter.DueAfter != "" {
		if !model.ValidCalendarDate(filter.DueAfter) {
			return nil, invalid("due_after must be a real YYYY-MM-DD calendar date")
		}
	}
	wantedTags := make([]string, 0, len(filter.Tags))
	for _, tag := range filter.Tags {
		trimmed := strings.TrimSpace(tag)
		if trimmed == "" {
			return nil, invalid("filter tag cannot be blank")
		}
		wantedTags = append(wantedTags, trimmed)
	}
	queryText := strings.ToLower(strings.TrimSpace(filter.Query))

	const qualifiedTaskColumns = `t.id,t.project_id,t.title,t.description,t.status,t.priority,t.tags,t.subtasks,t.due_date,t.position,t.created_at,t.updated_at,t.completed_at,t.deleted_at`
	result := make([]model.Task, 0)
	err := s.store.Read(ctx, func(tx *sql.Tx) error {
		query := `SELECT ` + qualifiedTaskColumns + ` FROM tasks t
			JOIN projects p ON p.id=t.project_id
			WHERE t.deleted_at IS NULL AND p.deleted_at IS NULL`
		var args []any
		if !filter.IncludeArchived {
			query += ` AND p.archived=0`
		}
		if pid := strings.TrimSpace(filter.ProjectID); pid != "" {
			query += ` AND t.project_id=?`
			args = append(args, pid)
		}
		if filter.Status != "" {
			query += ` AND t.status=?`
			args = append(args, filter.Status)
		}
		if filter.Priority != "" {
			query += ` AND t.priority=?`
			args = append(args, filter.Priority)
		}
		if filter.HasDueDate != nil {
			if *filter.HasDueDate {
				query += ` AND t.due_date <> ''`
			} else {
				query += ` AND t.due_date = ''`
			}
		}
		if filter.DueBefore != "" {
			query += ` AND t.due_date <> '' AND t.due_date <= ?`
			args = append(args, filter.DueBefore)
		}
		if filter.DueAfter != "" {
			query += ` AND t.due_date <> '' AND t.due_date >= ?`
			args = append(args, filter.DueAfter)
		}
		query += ` ORDER BY
			CASE t.status WHEN 'in_progress' THEN 0 WHEN 'planned' THEN 1 ELSE 2 END,
			CASE WHEN t.due_date = '' THEN 1 ELSE 0 END,
			t.due_date ASC,
			CASE t.priority WHEN 'urgent' THEN 0 WHEN 'high' THEN 1 WHEN 'medium' THEN 2 WHEN 'low' THEN 3 ELSE 4 END,
			t.updated_at DESC,
			t.id ASC`
		rows, err := tx.QueryContext(ctx, query, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			t, matched, err := scanTaskFiltered(rows, wantedTags, queryText)
			if err != nil {
				return err
			}
			if matched {
				result = append(result, t)
			}
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func matchesTextAndTags(t model.Task, wantedTags []string, queryText string) bool {
	for _, wanted := range wantedTags {
		found := false
		for _, tag := range t.Tags {
			if tag == wanted {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	if queryText == "" || model.ContainsFold(t.Title, queryText) || model.ContainsFold(t.Description, queryText) {
		return true
	}
	for _, tag := range t.Tags {
		if model.ContainsFold(tag, queryText) {
			return true
		}
	}
	return false
}

// Matches reports whether t satisfies the filter, using the same rules as
// ListTasks, so callers holding a task list can refilter without a query.
func (f TaskFilter) Matches(t model.Task) bool {
	if (f.Status != "" && t.Status != f.Status) || (f.Priority != "" && t.Priority != f.Priority) {
		return false
	}
	for _, rawTag := range f.Tags {
		wanted := strings.TrimSpace(rawTag)
		found := false
		for _, tag := range t.Tags {
			if tag == wanted {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	queryText := strings.TrimSpace(f.Query)
	if queryText == "" {
		return true
	}
	lowerQuery := strings.ToLower(queryText)
	if model.ContainsFold(t.Title, lowerQuery) || model.ContainsFold(t.Description, lowerQuery) {
		return true
	}
	for _, tag := range t.Tags {
		if model.ContainsFold(tag, lowerQuery) {
			return true
		}
	}
	return false
}

// CountTasks returns live task counts per visible project and status in one query.
// Archived projects remain visible; soft-deleted projects and their tasks do not.
func (s *Service) CountTasks(ctx context.Context) (map[string]map[model.Status]int, error) {
	counts := make(map[string]map[model.Status]int)
	err := s.store.Read(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `SELECT t.project_id,t.status,COUNT(*) FROM tasks t
			JOIN projects p ON p.id=t.project_id
			WHERE t.deleted_at IS NULL AND p.deleted_at IS NULL GROUP BY t.project_id,t.status`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var projectID string
			var status model.Status
			var n int
			if err := rows.Scan(&projectID, &status, &n); err != nil {
				return err
			}
			if counts[projectID] == nil {
				counts[projectID] = make(map[model.Status]int, 3)
			}
			counts[projectID][status] = n
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	return counts, nil
}

// UpdateTask replaces all content fields. Changing Status appends the task to
// the destination column. Use MoveTask to choose an explicit destination index.
func (s *Service) UpdateTask(ctx context.Context, id string, in TaskInput) (model.Task, error) {
	return s.PatchTask(ctx, id, TaskPatch{
		Title: &in.Title, Description: &in.Description, Status: &in.Status,
		Priority: &in.Priority, Tags: &in.Tags, Subtasks: &in.Subtasks, DueDate: &in.DueDate,
	})
}

// PatchTask merges fields atomically and uses the same column move semantics as UpdateTask.
func (s *Service) PatchTask(ctx context.Context, id string, patch TaskPatch) (model.Task, error) {
	var t model.Task
	err := s.store.Write(ctx, func(tx *sql.Tx) error {
		var err error
		t, err = visibleTask(ctx, tx, id)
		if err != nil {
			return err
		}
		in := TaskInput{Title: t.Title, Description: t.Description, Status: t.Status,
			Priority: t.Priority, Tags: t.Tags, Subtasks: t.Subtasks, DueDate: t.DueDate}
		if patch.Title != nil {
			in.Title = *patch.Title
		}
		if patch.Description != nil {
			in.Description = *patch.Description
		}
		if patch.Status != nil {
			in.Status = *patch.Status
		}
		if patch.Priority != nil {
			in.Priority = *patch.Priority
		}
		if patch.Tags != nil {
			in.Tags = *patch.Tags
		}
		if patch.Subtasks != nil {
			in.Subtasks = *patch.Subtasks
		}
		if patch.DueDate != nil {
			in.DueDate = *patch.DueDate
		}
		in, err = normalizeTask(in, false)
		if err != nil {
			return err
		}
		now := s.nowUTC()
		statusChanged := in.Status != t.Status
		var mv columnMove
		if statusChanged {
			t, mv, err = prepareColumnMove(ctx, tx, t, in.Status, 0, true, now)
			if err != nil {
				return err
			}
		}
		t.Title, t.Description, t.Priority = in.Title, in.Description, in.Priority
		t.Tags, t.Subtasks, t.DueDate, t.UpdatedAt = in.Tags, in.Subtasks, in.DueDate, now
		tags, err := json.Marshal(t.Tags)
		if err != nil {
			return err
		}
		subtasks, err := json.Marshal(t.Subtasks)
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE tasks SET title=?,description=?,status=?,priority=?,tags=?,subtasks=?,due_date=?,position=?,completed_at=?,updated_at=? WHERE id=?`,
			t.Title, t.Description, t.Status, t.Priority, string(tags), string(subtasks), t.DueDate, t.Position, optionalTime(t.CompletedAt), now.Format(time.RFC3339Nano), id); err != nil {
			return err
		}
		if statusChanged {
			mv.oldPos[id] = t.Position
			return writeMovedColumns(ctx, tx, t.Status, mv, now)
		}
		return nil
	})
	if err != nil {
		return model.Task{}, err
	}
	return t, nil
}

// SetTaskPriority updates only the task's priority and modification time.
func (s *Service) SetTaskPriority(ctx context.Context, id string, priority model.Priority) error {
	if !priority.Valid() {
		return invalid("invalid priority")
	}
	return s.store.Write(ctx, func(tx *sql.Tx) error {
		if _, err := visibleTask(ctx, tx, id); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE tasks SET priority=?,updated_at=? WHERE id=?`, priority, s.nowUTC().Format(time.RFC3339Nano), id)
		return err
	})
}

func columnIDsWithPos(ctx context.Context, tx *sql.Tx, projectID string, status model.Status) ([]string, map[string]int, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id,position FROM tasks WHERE project_id=? AND status=? AND deleted_at IS NULL ORDER BY position,created_at,id`, projectID, status)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	ids := make([]string, 0)
	posByID := make(map[string]int)
	for rows.Next() {
		var id string
		var pos int
		if err := rows.Scan(&id, &pos); err != nil {
			return nil, nil, err
		}
		ids = append(ids, id)
		posByID[id] = pos
	}
	return ids, posByID, rows.Err()
}

func writeColumn(ctx context.Context, tx *sql.Tx, ids []string, oldPos map[string]int, now time.Time) error {
	nowStr := now.Format(time.RFC3339Nano)
	var stmt *sql.Stmt
	defer func() {
		if stmt != nil {
			_ = stmt.Close()
		}
	}()
	for i, id := range ids {
		if oldPos != nil {
			if cur, ok := oldPos[id]; ok && cur == i {
				continue
			}
		}
		if stmt == nil {
			var err error
			stmt, err = tx.PrepareContext(ctx, `UPDATE tasks SET position=?,updated_at=? WHERE id=? AND position<>?`)
			if err != nil {
				return err
			}
		}
		if _, err := stmt.ExecContext(ctx, i, nowStr, id, i); err != nil {
			return err
		}
	}
	return nil
}

func without(ids []string, excluded string) []string {
	result := make([]string, 0, len(ids))
	for _, id := range ids {
		if id != excluded {
			result = append(result, id)
		}
	}
	return result
}

func insertAt(ids []string, index int, id string) []string {
	ids = append(ids, "")
	copy(ids[index+1:], ids[index:])
	ids[index] = id
	return ids
}

type columnMove struct {
	oldStatus model.Status
	source    []string
	dest      []string
	oldPos    map[string]int
}

func prepareColumnMove(ctx context.Context, tx *sql.Tx, t model.Task, status model.Status, index int, appendEnd bool, now time.Time) (model.Task, columnMove, error) {
	mv := columnMove{oldStatus: t.Status}
	var err error
	mv.source, mv.oldPos, err = columnIDsWithPos(ctx, tx, t.ProjectID, mv.oldStatus)
	if err != nil {
		return t, mv, err
	}
	mv.source = without(mv.source, t.ID)
	mv.dest = mv.source
	if mv.oldStatus != status {
		var destPos map[string]int
		mv.dest, destPos, err = columnIDsWithPos(ctx, tx, t.ProjectID, status)
		if err != nil {
			return t, mv, err
		}
		for id, pos := range destPos {
			mv.oldPos[id] = pos
		}
	}
	if appendEnd {
		index = len(mv.dest)
	}
	if index < 0 || index > len(mv.dest) {
		return t, mv, invalid("destination index must be between 0 and %d", len(mv.dest))
	}
	mv.dest = insertAt(mv.dest, index, t.ID)
	if mv.oldStatus != status {
		if status == model.Done {
			t.CompletedAt = &now
		} else {
			t.CompletedAt = nil
		}
	}
	t.Status, t.Position, t.UpdatedAt = status, index, now
	return t, mv, nil
}

func writeMovedColumns(ctx context.Context, tx *sql.Tx, status model.Status, mv columnMove, now time.Time) error {
	if mv.oldStatus != status {
		if err := writeColumn(ctx, tx, mv.source, mv.oldPos, now); err != nil {
			return err
		}
	}
	return writeColumn(ctx, tx, mv.dest, mv.oldPos, now)
}

// MoveTask inserts at a zero-based index in the destination column AFTER
// removing the task from its old column. 0..destination length is valid.
// The relative order of every other task is preserved, even when moving from
// a filtered board. A task cannot move to a different project.
func (s *Service) MoveTask(ctx context.Context, id string, status model.Status, index int) (model.Task, error) {
	if !status.Valid() || index < 0 {
		return model.Task{}, invalid("invalid move status or index")
	}
	var t model.Task
	err := s.store.Write(ctx, func(tx *sql.Tx) error {
		var err error
		t, err = visibleTask(ctx, tx, id)
		if err != nil {
			return err
		}
		now := s.nowUTC()
		var mv columnMove
		t, mv, err = prepareColumnMove(ctx, tx, t, status, index, false, now)
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE tasks SET status=?,position=?,completed_at=?,updated_at=? WHERE id=?`,
			t.Status, t.Position, optionalTime(t.CompletedAt), now.Format(time.RFC3339Nano), t.ID); err != nil {
			return err
		}
		mv.oldPos[t.ID] = t.Position
		return writeMovedColumns(ctx, tx, t.Status, mv, now)
	})
	if err != nil {
		return model.Task{}, err
	}
	return t, nil
}

// ReorderTasks permutes the slots occupied by the supplied IDs, in the supplied
// order. Unlisted tasks keep their slots. This supports filtered subsets without
// erasing or moving hidden tasks; pass all column IDs for a complete reorder.
// Duplicate IDs and IDs outside this live project/column are rejected atomically.
func (s *Service) ReorderTasks(ctx context.Context, projectID string, status model.Status, ids []string) error {
	if !status.Valid() {
		return invalid("invalid reorder status")
	}
	selected := make(map[string]bool, len(ids))
	for _, id := range ids {
		if id == "" || selected[id] {
			return invalid("reorder IDs must be nonblank and unique")
		}
		selected[id] = true
	}
	return s.store.Write(ctx, func(tx *sql.Tx) error {
		if _, err := visibleProject(ctx, tx, projectID); err != nil {
			return err
		}
		column, oldPos, err := columnIDsWithPos(ctx, tx, projectID, status)
		if err != nil {
			return err
		}
		slots := make([]int, 0, len(ids))
		for i, id := range column {
			if selected[id] {
				slots = append(slots, i)
			}
		}
		if len(slots) != len(ids) {
			return invalid("reorder IDs must belong to the live project and column")
		}
		for i, slot := range slots {
			column[slot] = ids[i]
		}
		return writeColumn(ctx, tx, column, oldPos, s.nowUTC())
	})
}

// DeleteTask moves a live task to the recycle bin. An independently deleted
// task returns ErrConflict, and a live task under a deleted project returns ErrParentDeleted.
func (s *Service) DeleteTask(ctx context.Context, id string) error {
	return s.store.Write(ctx, func(tx *sql.Tx) error {
		t, err := taskByID(ctx, tx, id)
		if err != nil {
			return err
		}
		if t.DeletedAt != nil {
			return model.ErrConflict
		}
		if _, err = visibleProject(ctx, tx, t.ProjectID); err != nil {
			return err
		}
		now := s.nowUTC()
		nowStr := now.Format(time.RFC3339Nano)
		if _, err = tx.ExecContext(ctx, `UPDATE tasks SET deleted_at=?,updated_at=? WHERE id=?`, nowStr, nowStr, id); err != nil {
			return err
		}
		ids, oldPos, err := columnIDsWithPos(ctx, tx, t.ProjectID, t.Status)
		if err != nil {
			return err
		}
		return writeColumn(ctx, tx, ids, oldPos, now)
	})
}

func (s *Service) restoreTask(ctx context.Context, tx *sql.Tx, id string) error {
	t, err := taskByID(ctx, tx, id)
	if err != nil {
		return err
	}
	if _, err = visibleProject(ctx, tx, t.ProjectID); err != nil {
		return err
	}
	if t.DeletedAt == nil {
		return model.ErrConflict
	}
	ids, oldPos, err := columnIDsWithPos(ctx, tx, t.ProjectID, t.Status)
	if err != nil {
		return err
	}
	index := max(0, min(t.Position, len(ids)))
	now := s.nowUTC()
	if _, err = tx.ExecContext(ctx, `UPDATE tasks SET deleted_at=NULL,updated_at=? WHERE id=?`, now.Format(time.RFC3339Nano), id); err != nil {
		return err
	}
	oldPos[id] = t.Position
	return writeColumn(ctx, tx, insertAt(ids, index, id), oldPos, now)
}

func (s *Service) RestoreTask(ctx context.Context, id string) error {
	return s.store.Write(ctx, func(tx *sql.Tx) error { return s.restoreTask(ctx, tx, id) })
}
