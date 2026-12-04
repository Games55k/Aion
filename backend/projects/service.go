// Package projects implements local project boards and their recycle bin.
// All reads and mutations share the Store transaction lock with other modules.
package projects

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"aion/backend/model"
	"aion/backend/store"
)

// Options configures optional dependencies for the projects service.
type Options struct {
	// Now supplies timestamps for project and task writes. Defaults to time.Now.
	Now func() time.Time
}

type Service struct {
	store *store.Store
	now   func() time.Time
}

func New(s *store.Store, opts ...Options) *Service {
	now := time.Now
	for _, opt := range opts {
		if opt.Now != nil {
			now = opt.Now
		}
	}
	return &Service{store: s, now: now}
}

func (s *Service) nowUTC() time.Time {
	return s.now().UTC()
}

// ProjectInput replaces editable project content. Identity and lifecycle fields
// are changed only by their dedicated operations.
type ProjectInput struct {
	Name        string `json:"name"`
	Icon        string `json:"icon"`
	Description string `json:"description"`
}

// ProjectPatch changes only non-nil fields, merging within the write transaction.
type ProjectPatch struct {
	Name        *string
	Icon        *string
	Description *string
}

// ProjectFilter includes both archived and unarchived projects if Archived is nil.
// Deleted projects are available only through ListTrash.
type ProjectFilter struct {
	Archived *bool `json:"archived,omitempty"`
}

// TaskInput is a full content replacement, never a persisted model: callers
// cannot change task identity, project, position, or server-owned timestamps.
// CreateTask defaults empty Status/Priority to planned/none. UpdateTask requires
// explicit valid values. Blank subtask IDs receive a new ID.
type TaskInput struct {
	Title       string          `json:"title"`
	Description string          `json:"description"`
	Status      model.Status    `json:"status"`
	Priority    model.Priority  `json:"priority"`
	Tags        []string        `json:"tags"`
	Subtasks    []model.Subtask `json:"subtasks"`
	DueDate     string          `json:"due_date"`
}

// TaskPatch changes only non-nil fields; an empty slice or string explicitly clears a field.
type TaskPatch struct {
	Title       *string
	Description *string
	Status      *model.Status
	Priority    *model.Priority
	Tags        *[]string
	Subtasks    *[]model.Subtask
	DueDate     *string
}

// TaskFilter conditions are combined with AND. Query is a case-insensitive
// literal substring of title, description, or any tag. Tags requires all exact
// tags; empty Status/Priority means any. Filtering never changes board positions.
type TaskFilter struct {
	Query    string         `json:"query"`
	Tags     []string       `json:"tags"`
	Status   model.Status   `json:"status"`
	Priority model.Priority `json:"priority"`
}

// SearchTasksFilter queries non-deleted tasks across projects (excluding archived
// projects by default). Date bounds use inclusive YYYY-MM-DD calendar comparisons.
type SearchTasksFilter struct {
	ProjectID       string         `json:"project_id,omitempty"`
	IncludeArchived bool           `json:"include_archived,omitempty"`
	Query           string         `json:"query,omitempty"`
	Tags            []string       `json:"tags,omitempty"`
	Status          model.Status   `json:"status,omitempty"`
	Priority        model.Priority `json:"priority,omitempty"`
	DueBefore       string         `json:"due_before,omitempty"`
	DueAfter        string         `json:"due_after,omitempty"`
	HasDueDate      *bool          `json:"has_due_date,omitempty"`
}

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", model.ErrInvalid, fmt.Sprintf(format, args...))
}

func normalizeTask(in TaskInput, defaults bool) (TaskInput, error) {
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" {
		return in, invalid("task title is required")
	}
	if defaults && in.Status == "" {
		in.Status = model.Planned
	}
	if defaults && in.Priority == "" {
		in.Priority = model.NoPriority
	}
	if !in.Status.Valid() || !in.Priority.Valid() {
		return in, invalid("invalid status or priority")
	}
	if in.DueDate != "" {
		if !model.ValidCalendarDate(in.DueDate) {
			return in, invalid("due_date must be a real YYYY-MM-DD calendar date")
		}
	}
	tags := make([]string, 0, len(in.Tags))
	seen := make(map[string]bool)
	for _, tag := range in.Tags {
		tag = strings.TrimSpace(tag)
		if tag == "" {
			return in, invalid("tag cannot be blank")
		}
		if !seen[tag] {
			seen[tag] = true
			tags = append(tags, tag)
		}
	}
	in.Tags = tags
	subtasks := make([]model.Subtask, 0, len(in.Subtasks))
	seen = make(map[string]bool)
	for _, sub := range in.Subtasks {
		sub.Title = strings.TrimSpace(sub.Title)
		if sub.Title == "" {
			return in, invalid("subtask title is required")
		}
		if sub.ID == "" {
			sub.ID = model.NewID()
		}
		if sub.ID != strings.TrimSpace(sub.ID) || seen[sub.ID] {
			return in, invalid("subtask IDs must be nonblank and unique")
		}
		seen[sub.ID] = true
		subtasks = append(subtasks, sub)
	}
	in.Subtasks = subtasks
	return in, nil
}

const projectColumns = `id,name,icon,description,archived,created_at,updated_at,deleted_at`
const taskColumns = `id,project_id,title,description,status,priority,tags,subtasks,due_date,position,created_at,updated_at,completed_at,deleted_at`

type scanner interface{ Scan(...any) error }

func parseOptional(value sql.NullString) (*time.Time, error) {
	if !value.Valid {
		return nil, nil
	}
	t, err := model.ParseTimestamp(value.String)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func scanProject(row scanner) (model.Project, error) {
	var p model.Project
	var created, updated string
	var deleted sql.NullString
	err := row.Scan(&p.ID, &p.Name, &p.Icon, &p.Description, &p.Archived, &created, &updated, &deleted)
	if errors.Is(err, sql.ErrNoRows) {
		return p, model.ErrNotFound
	}
	if err != nil {
		return p, err
	}
	if p.CreatedAt, err = model.ParseTimestamp(created); err != nil {
		return p, err
	}
	if p.UpdatedAt, err = model.ParseTimestamp(updated); err != nil {
		return p, err
	}
	p.DeletedAt, err = parseOptional(deleted)
	return p, err
}

func decodeTagsJSON(raw string) ([]string, error) {
	if raw == "[]" {
		return []string{}, nil
	}
	var out []string
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil, err
	}
	return out, nil
}

func decodeSubtasksJSON(raw string) ([]model.Subtask, error) {
	if raw == "[]" {
		return []model.Subtask{}, nil
	}
	var out []model.Subtask
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil, err
	}
	return out, nil
}

func scanTask(row scanner) (model.Task, error) {
	t, _, err := scanTaskFiltered(row, nil, "")
	return t, err
}

func scanTaskFiltered(row scanner, wantedTags []string, queryText string) (model.Task, bool, error) {
	var t model.Task
	var tagsRaw, subtasksRaw, created, updated string
	var completed, deleted sql.NullString
	err := row.Scan(&t.ID, &t.ProjectID, &t.Title, &t.Description, &t.Status, &t.Priority,
		&tagsRaw, &subtasksRaw, &t.DueDate, &t.Position, &created, &updated, &completed, &deleted)
	if errors.Is(err, sql.ErrNoRows) {
		return t, false, model.ErrNotFound
	}
	if err != nil {
		return t, false, err
	}
	tagsDecoded := false
	if len(wantedTags) > 0 {
		if tagsRaw == "[]" {
			return model.Task{}, false, nil
		}
		if t.Tags, err = decodeTagsJSON(tagsRaw); err != nil {
			return t, false, err
		}
		tagsDecoded = true
		for _, wanted := range wantedTags {
			found := false
			for _, tag := range t.Tags {
				if tag == wanted {
					found = true
					break
				}
			}
			if !found {
				return model.Task{}, false, nil
			}
		}
	}
	if queryText != "" && !model.ContainsFold(t.Title, queryText) && !model.ContainsFold(t.Description, queryText) {
		if !tagsDecoded {
			if tagsRaw == "[]" {
				return model.Task{}, false, nil
			}
			if t.Tags, err = decodeTagsJSON(tagsRaw); err != nil {
				return t, false, err
			}
			tagsDecoded = true
		}
		matchedTag := false
		for _, tag := range t.Tags {
			if model.ContainsFold(tag, queryText) {
				matchedTag = true
				break
			}
		}
		if !matchedTag {
			return model.Task{}, false, nil
		}
	}
	if !tagsDecoded {
		if t.Tags, err = decodeTagsJSON(tagsRaw); err != nil {
			return t, false, err
		}
	}
	if t.Subtasks, err = decodeSubtasksJSON(subtasksRaw); err != nil {
		return t, false, err
	}
	if t.CreatedAt, err = model.ParseTimestamp(created); err != nil {
		return t, false, err
	}
	if t.UpdatedAt, err = model.ParseTimestamp(updated); err != nil {
		return t, false, err
	}
	if t.CompletedAt, err = parseOptional(completed); err != nil {
		return t, false, err
	}
	t.DeletedAt, err = parseOptional(deleted)
	return t, err == nil, err
}

func projectByID(ctx context.Context, tx *sql.Tx, id string) (model.Project, error) {
	return scanProject(tx.QueryRowContext(ctx, `SELECT `+projectColumns+` FROM projects WHERE id=?`, id))
}

func taskByID(ctx context.Context, tx *sql.Tx, id string) (model.Task, error) {
	return scanTask(tx.QueryRowContext(ctx, `SELECT `+taskColumns+` FROM tasks WHERE id=?`, id))
}

func visibleProject(ctx context.Context, tx *sql.Tx, id string) (model.Project, error) {
	p, err := projectByID(ctx, tx, id)
	if err == nil && p.DeletedAt != nil {
		err = model.ErrParentDeleted
	}
	return p, err
}

func visibleTask(ctx context.Context, tx *sql.Tx, id string) (model.Task, error) {
	t, err := taskByID(ctx, tx, id)
	if err != nil {
		return t, err
	}
	if t.DeletedAt != nil {
		return t, model.ErrNotFound
	}
	_, err = visibleProject(ctx, tx, t.ProjectID)
	return t, err
}

func optionalTime(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UTC().Format(time.RFC3339Nano)
}
