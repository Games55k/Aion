// Package projects implements local project boards and their recycle bin.
package projects

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"aion/backend/model"
	"aion/backend/store"
)

type Options struct{ Now func() time.Time }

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

func (s *Service) nowUTC() time.Time { return s.now().UTC() }

type ProjectInput struct {
	Name        string `json:"name"`
	Icon        string `json:"icon"`
	Description string `json:"description"`
}

type ProjectPatch struct {
	Name        *string `json:"name,omitempty"`
	Icon        *string `json:"icon,omitempty"`
	Description *string `json:"description,omitempty"`
}

type ProjectFilter struct {
	Archived *bool `json:"archived,omitempty"`
}

type TaskInput struct {
	Title       string          `json:"title"`
	Description string          `json:"description"`
	Status      model.Status    `json:"status"`
	Priority    model.Priority  `json:"priority"`
	Tags        []string        `json:"tags"`
	Subtasks    []model.Subtask `json:"subtasks"`
	DueDate     string          `json:"due_date"`
}

type TaskPatch struct {
	Title       *string          `json:"title,omitempty"`
	Description *string          `json:"description,omitempty"`
	Status      *model.Status    `json:"status,omitempty"`
	Priority    *model.Priority  `json:"priority,omitempty"`
	Tags        *[]string        `json:"tags,omitempty"`
	Subtasks    *[]model.Subtask `json:"subtasks,omitempty"`
	DueDate     *string          `json:"due_date,omitempty"`
}

type TaskFilter struct {
	Query    string         `json:"query"`
	Tags     []string       `json:"tags"`
	Status   model.Status   `json:"status"`
	Priority model.Priority `json:"priority"`
}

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

func applyPtr[T any](dst, src *T) {
	if src != nil {
		*dst = *src
	}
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
	if in.DueDate != "" && !model.ValidCalendarDate(in.DueDate) {
		return in, invalid("due_date must be a real YYYY-MM-DD calendar date")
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

const (
	projectColumns = `id,name,icon,description,archived,created_at,updated_at,deleted_at`
	taskColumns    = `id,project_id,title,description,status,priority,tags,subtasks,due_date,position,created_at,updated_at,completed_at,deleted_at`
)

type scanner interface{ Scan(...any) error }

func decodeJSONSlice[T any](raw string) ([]T, error) {
	if raw == "[]" {
		return []T{}, nil
	}
	var out []T
	return out, json.Unmarshal([]byte(raw), &out)
}

func scanProject(row scanner) (model.Project, error) {
	var p model.Project
	var created, updated string
	var deleted sql.NullString
	err := row.Scan(&p.ID, &p.Name, &p.Icon, &p.Description, &p.Archived, &created, &updated, &deleted)
	if errors.Is(err, sql.ErrNoRows) {
		return p, model.ErrNotFound
	}
	if err == nil {
		if p.CreatedAt, err = model.ParseTimestamp(created); err == nil {
			if p.UpdatedAt, err = model.ParseTimestamp(updated); err == nil {
				p.DeletedAt, err = store.ParseOptionalTime(deleted)
			}
		}
	}
	return p, err
}

func matchesTagsAndQuery(t model.Task, wantedTags []string, lowerQuery string) bool {
	for _, w := range wantedTags {
		if !slices.Contains(t.Tags, w) {
			return false
		}
	}
	return lowerQuery == "" || model.ContainsFold(t.Title, lowerQuery) || model.ContainsFold(t.Description, lowerQuery) ||
		slices.ContainsFunc(t.Tags, func(tag string) bool { return model.ContainsFold(tag, lowerQuery) })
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
	if len(wantedTags) > 0 && tagsRaw == "[]" {
		return model.Task{}, false, nil
	}
	if t.Tags, err = decodeJSONSlice[string](tagsRaw); err != nil {
		return t, false, err
	}
	if !matchesTagsAndQuery(t, wantedTags, queryText) {
		return model.Task{}, false, nil
	}
	if t.Subtasks, err = decodeJSONSlice[model.Subtask](subtasksRaw); err == nil {
		if t.CreatedAt, err = model.ParseTimestamp(created); err == nil {
			if t.UpdatedAt, err = model.ParseTimestamp(updated); err == nil {
				if t.CompletedAt, err = store.ParseOptionalTime(completed); err == nil {
					t.DeletedAt, err = store.ParseOptionalTime(deleted)
				}
			}
		}
	}
	return t, err == nil, err
}

func scanTask(row scanner) (model.Task, error) {
	t, _, err := scanTaskFiltered(row, nil, "")
	return t, err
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

func listProjectsTx(ctx context.Context, tx *sql.Tx, filter ProjectFilter) ([]model.Project, error) {
	query := `SELECT ` + projectColumns + ` FROM projects WHERE deleted_at IS NULL`
	var args []any
	if filter.Archived != nil {
		query += ` AND archived=?`
		args = append(args, *filter.Archived)
	}
	out, err := store.QueryRows(ctx, tx, query, func(rows *sql.Rows) (model.Project, error) { return scanProject(rows) }, args...)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(out, func(a, b model.Project) int { return cmp.Or(a.CreatedAt.Compare(b.CreatedAt), cmp.Compare(a.ID, b.ID)) })
	return out, nil
}

func countTasksTx(ctx context.Context, tx *sql.Tx) (map[string]map[model.Status]int, error) {
	counts := make(map[string]map[model.Status]int)
	_, err := store.QueryRows(ctx, tx, `SELECT t.project_id,t.status,COUNT(*) FROM tasks t
		JOIN projects p ON p.id=t.project_id WHERE t.deleted_at IS NULL AND p.deleted_at IS NULL GROUP BY t.project_id,t.status`, func(rows *sql.Rows) (struct{}, error) {
		var projectID string
		var status model.Status
		var n int
		if err := rows.Scan(&projectID, &status, &n); err != nil {
			return struct{}{}, err
		}
		if counts[projectID] == nil {
			counts[projectID] = make(map[model.Status]int, 3)
		}
		counts[projectID][status] = n
		return struct{}{}, nil
	})
	return counts, err
}
