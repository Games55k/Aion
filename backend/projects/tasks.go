package projects

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"aion/backend/model"
	"aion/backend/store"
)

func marshalNonNil[T any](v []T) (string, error) {
	if v == nil {
		v = []T{}
	}
	b, err := json.Marshal(v)
	return string(b), err
}

func insertTask(ctx context.Context, tx *sql.Tx, t model.Task) error {
	tags, err := marshalNonNil(t.Tags)
	if err != nil {
		return err
	}
	subtasks, err := marshalNonNil(t.Subtasks)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO tasks (`+taskColumns+`) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,NULL)`,
		t.ID, t.ProjectID, t.Title, t.Description, t.Status, t.Priority, tags, subtasks, t.DueDate,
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
		t = model.Task{
			ID: model.NewID(), ProjectID: projectID, Title: in.Title, Description: in.Description,
			Status: in.Status, Priority: in.Priority, Tags: in.Tags, Subtasks: in.Subtasks, DueDate: in.DueDate,
			Position: pos, CreatedAt: now, UpdatedAt: now,
		}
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
	err := s.store.Read(ctx, func(tx *sql.Tx) error { var err error; t, err = visibleTask(ctx, tx, id); return err })
	return t, err
}

func normalizeFilterCommon(status model.Status, priority model.Priority, tags []string, query string) ([]string, string, error) {
	if (status != "" && !status.Valid()) || (priority != "" && !priority.Valid()) {
		return nil, "", invalid("invalid filter status or priority")
	}
	wanted := make([]string, 0, len(tags))
	for _, tag := range tags {
		trimmed := strings.TrimSpace(tag)
		if trimmed == "" {
			return nil, "", invalid("filter tag cannot be blank")
		}
		wanted = append(wanted, trimmed)
	}
	return wanted, strings.ToLower(strings.TrimSpace(query)), nil
}

func queryFilteredTasks(ctx context.Context, tx *sql.Tx, query string, args []any, wantedTags []string, queryText string) ([]model.Task, error) {
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]model.Task, 0)
	for rows.Next() {
		t, matched, err := scanTaskFiltered(rows, wantedTags, queryText)
		if err != nil {
			return nil, err
		}
		if matched {
			result = append(result, t)
		}
	}
	return result, rows.Err()
}

func (s *Service) ListTasks(ctx context.Context, projectID string, filter TaskFilter) ([]model.Task, error) {
	wantedTags, queryText, err := normalizeFilterCommon(filter.Status, filter.Priority, filter.Tags, filter.Query)
	if err != nil {
		return nil, err
	}
	var result []model.Task
	err = s.store.Read(ctx, func(tx *sql.Tx) error {
		if _, err := visibleProject(ctx, tx, projectID); err != nil {
			return err
		}
		query, args := `SELECT `+taskColumns+` FROM tasks WHERE project_id=? AND deleted_at IS NULL`, []any{projectID}
		add := func(cond bool, clause string, v any) {
			if cond {
				query += clause
				args = append(args, v)
			}
		}
		add(filter.Status != "", ` AND status=?`, filter.Status)
		add(filter.Priority != "", ` AND priority=?`, filter.Priority)
		query += ` ORDER BY CASE status WHEN 'planned' THEN 0 WHEN 'in_progress' THEN 1 ELSE 2 END,position,created_at,id`
		result, err = queryFilteredTasks(ctx, tx, query, args, wantedTags, queryText)
		return err
	})
	return result, err
}

func (s *Service) SearchTasks(ctx context.Context, filter SearchTasksFilter) ([]model.Task, error) {
	wantedTags, queryText, err := normalizeFilterCommon(filter.Status, filter.Priority, filter.Tags, filter.Query)
	if err != nil {
		return nil, err
	}
	if (filter.DueBefore != "" && !model.ValidCalendarDate(filter.DueBefore)) || (filter.DueAfter != "" && !model.ValidCalendarDate(filter.DueAfter)) {
		return nil, invalid("due_before and due_after must be real YYYY-MM-DD calendar dates")
	}
	const qualifiedCols = `t.id,t.project_id,t.title,t.description,t.status,t.priority,t.tags,t.subtasks,t.due_date,t.position,t.created_at,t.updated_at,t.completed_at,t.deleted_at`
	var result []model.Task
	err = s.store.Read(ctx, func(tx *sql.Tx) error {
		query, args := `SELECT `+qualifiedCols+` FROM tasks t JOIN projects p ON p.id=t.project_id WHERE t.deleted_at IS NULL AND p.deleted_at IS NULL`, []any(nil)
		add := func(cond bool, clause string, v ...any) {
			if cond {
				query += clause
				args = append(args, v...)
			}
		}
		add(!filter.IncludeArchived, ` AND p.archived=0`)
		pid := strings.TrimSpace(filter.ProjectID)
		add(pid != "", ` AND t.project_id=?`, pid)
		add(filter.Status != "", ` AND t.status=?`, filter.Status)
		add(filter.Priority != "", ` AND t.priority=?`, filter.Priority)
		if filter.HasDueDate != nil {
			add(*filter.HasDueDate, ` AND t.due_date <> ''`)
			add(!*filter.HasDueDate, ` AND t.due_date = ''`)
		}
		add(filter.DueBefore != "", ` AND t.due_date <> '' AND t.due_date <= ?`, filter.DueBefore)
		add(filter.DueAfter != "", ` AND t.due_date <> '' AND t.due_date >= ?`, filter.DueAfter)
		query += ` ORDER BY CASE t.status WHEN 'in_progress' THEN 0 WHEN 'planned' THEN 1 ELSE 2 END, CASE WHEN t.due_date = '' THEN 1 ELSE 0 END, t.due_date ASC, CASE t.priority WHEN 'urgent' THEN 0 WHEN 'high' THEN 1 WHEN 'medium' THEN 2 WHEN 'low' THEN 3 ELSE 4 END, t.updated_at DESC, t.id ASC`
		result, err = queryFilteredTasks(ctx, tx, query, args, wantedTags, queryText)
		return err
	})
	return result, err
}

func (f TaskFilter) Matches(t model.Task) bool {
	if (f.Status != "" && t.Status != f.Status) || (f.Priority != "" && t.Priority != f.Priority) {
		return false
	}
	wanted := make([]string, len(f.Tags))
	for i, tag := range f.Tags {
		wanted[i] = strings.TrimSpace(tag)
	}
	return matchesTagsAndQuery(t, wanted, strings.ToLower(strings.TrimSpace(f.Query)))
}

func (s *Service) CountTasks(ctx context.Context) (map[string]map[model.Status]int, error) {
	var counts map[string]map[model.Status]int
	err := s.store.Read(ctx, func(tx *sql.Tx) error { var err error; counts, err = countTasksTx(ctx, tx); return err })
	return counts, err
}

func (s *Service) UpdateTask(ctx context.Context, id string, in TaskInput) (model.Task, error) {
	return s.PatchTask(ctx, id, TaskPatch{
		Title: &in.Title, Description: &in.Description, Status: &in.Status,
		Priority: &in.Priority, Tags: &in.Tags, Subtasks: &in.Subtasks, DueDate: &in.DueDate,
	})
}

func (s *Service) PatchTask(ctx context.Context, id string, patch TaskPatch) (model.Task, error) {
	var t model.Task
	err := s.store.Write(ctx, func(tx *sql.Tx) error {
		var err error
		if t, err = visibleTask(ctx, tx, id); err != nil {
			return err
		}
		in := TaskInput{Title: t.Title, Description: t.Description, Status: t.Status, Priority: t.Priority, Tags: t.Tags, Subtasks: t.Subtasks, DueDate: t.DueDate}
		applyPtr(&in.Title, patch.Title)
		applyPtr(&in.Description, patch.Description)
		applyPtr(&in.Status, patch.Status)
		applyPtr(&in.Priority, patch.Priority)
		applyPtr(&in.Tags, patch.Tags)
		applyPtr(&in.Subtasks, patch.Subtasks)
		applyPtr(&in.DueDate, patch.DueDate)
		if in, err = normalizeTask(in, false); err != nil {
			return err
		}
		now := s.nowUTC()
		statusChanged := in.Status != t.Status
		var mv columnMove
		if statusChanged {
			if t, mv, err = prepareColumnMove(ctx, tx, t, in.Status, 0, true, now); err != nil {
				return err
			}
		}
		t.Title, t.Description, t.Priority, t.Tags, t.Subtasks, t.DueDate, t.UpdatedAt = in.Title, in.Description, in.Priority, in.Tags, in.Subtasks, in.DueDate, now
		tags, err := marshalNonNil(t.Tags)
		if err != nil {
			return err
		}
		subtasks, err := marshalNonNil(t.Subtasks)
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE tasks SET title=?,description=?,status=?,priority=?,tags=?,subtasks=?,due_date=?,position=?,completed_at=?,updated_at=? WHERE id=?`,
			t.Title, t.Description, t.Status, t.Priority, tags, subtasks, t.DueDate, t.Position, optionalTime(t.CompletedAt), now.Format(time.RFC3339Nano), id); err != nil {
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
	posByID := make(map[string]int)
	ids, err := store.QueryRows(ctx, tx, `SELECT id,position FROM tasks WHERE project_id=? AND status=? AND deleted_at IS NULL ORDER BY position,created_at,id`, func(rows *sql.Rows) (string, error) {
		var id string
		var pos int
		err := rows.Scan(&id, &pos)
		posByID[id] = pos
		return id, err
	}, projectID, status)
	return ids, posByID, err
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
		if cur, ok := oldPos[id]; ok && cur == i {
			continue
		}
		if stmt == nil {
			var err error
			if stmt, err = tx.PrepareContext(ctx, `UPDATE tasks SET position=?,updated_at=? WHERE id=? AND position<>?`); err != nil {
				return err
			}
		}
		if _, err := stmt.ExecContext(ctx, i, nowStr, id, i); err != nil {
			return err
		}
	}
	return nil
}

type columnMove struct {
	oldStatus    model.Status
	source, dest []string
	oldPos       map[string]int
}

func prepareColumnMove(ctx context.Context, tx *sql.Tx, t model.Task, status model.Status, index int, appendEnd bool, now time.Time) (model.Task, columnMove, error) {
	mv := columnMove{oldStatus: t.Status}
	var err error
	if mv.source, mv.oldPos, err = columnIDsWithPos(ctx, tx, t.ProjectID, mv.oldStatus); err != nil {
		return t, mv, err
	}
	mv.source = slices.DeleteFunc(mv.source, func(id string) bool { return id == t.ID })
	mv.dest = mv.source
	if mv.oldStatus != status {
		var destPos map[string]int
		if mv.dest, destPos, err = columnIDsWithPos(ctx, tx, t.ProjectID, status); err != nil {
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
	mv.dest = slices.Insert(mv.dest, index, t.ID)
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

func (s *Service) MoveTask(ctx context.Context, id string, status model.Status, index int) (model.Task, error) {
	if !status.Valid() || index < 0 {
		return model.Task{}, invalid("invalid move status or index")
	}
	var t model.Task
	err := s.store.Write(ctx, func(tx *sql.Tx) error {
		var err error
		if t, err = visibleTask(ctx, tx, id); err != nil {
			return err
		}
		now := s.nowUTC()
		var mv columnMove
		if t, mv, err = prepareColumnMove(ctx, tx, t, status, index, false, now); err != nil {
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

func (s *Service) RestoreTask(ctx context.Context, id string) error {
	return s.store.Write(ctx, func(tx *sql.Tx) error {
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
		now := s.nowUTC()
		if _, err = tx.ExecContext(ctx, `UPDATE tasks SET deleted_at=NULL,updated_at=? WHERE id=?`, now.Format(time.RFC3339Nano), id); err != nil {
			return err
		}
		oldPos[id] = t.Position
		return writeColumn(ctx, tx, slices.Insert(ids, max(0, min(t.Position, len(ids))), id), oldPos, now)
	})
}
