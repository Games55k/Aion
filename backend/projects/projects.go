package projects

import (
	"context"
	"database/sql"
	"sort"
	"strings"
	"time"

	"aion/backend/model"
)

func (s *Service) CreateProject(ctx context.Context, in ProjectInput) (model.Project, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return model.Project{}, invalid("project name is required")
	}
	now := s.nowUTC()
	nowStr := now.Format(time.RFC3339Nano)
	p := model.Project{ID: model.NewID(), Name: in.Name, Icon: in.Icon, Description: in.Description, CreatedAt: now, UpdatedAt: now}
	err := s.store.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO projects (`+projectColumns+`) VALUES (?,?,?,?,?,?,?,NULL)`,
			p.ID, p.Name, p.Icon, p.Description, false, nowStr, nowStr)
		return err
	})
	if err != nil {
		return model.Project{}, err
	}
	return p, nil
}

// ListProjectsWithCounts loads all visible projects and their per-status live task counts
// in a single consistent SQLite read snapshot.
func (s *Service) ListProjectsWithCounts(ctx context.Context, filter ProjectFilter) ([]model.Project, map[string]map[model.Status]int, error) {
	result := make([]model.Project, 0)
	counts := make(map[string]map[model.Status]int)
	err := s.store.Read(ctx, func(tx *sql.Tx) error {
		query := `SELECT ` + projectColumns + ` FROM projects WHERE deleted_at IS NULL`
		var args []any
		if filter.Archived != nil {
			query += ` AND archived=?`
			args = append(args, *filter.Archived)
		}
		rows, err := tx.QueryContext(ctx, query, args...)
		if err != nil {
			return err
		}
		for rows.Next() {
			p, err := scanProject(rows)
			if err != nil {
				rows.Close()
				return err
			}
			result = append(result, p)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		if err := rows.Close(); err != nil {
			return err
		}
		cRows, err := tx.QueryContext(ctx, `SELECT t.project_id,t.status,COUNT(*) FROM tasks t
			JOIN projects p ON p.id=t.project_id
			WHERE t.deleted_at IS NULL AND p.deleted_at IS NULL GROUP BY t.project_id,t.status`)
		if err != nil {
			return err
		}
		defer cRows.Close()
		for cRows.Next() {
			var projectID string
			var status model.Status
			var n int
			if err := cRows.Scan(&projectID, &status, &n); err != nil {
				return err
			}
			if counts[projectID] == nil {
				counts[projectID] = make(map[model.Status]int, 3)
			}
			counts[projectID][status] = n
		}
		return cRows.Err()
	})
	if err != nil {
		return nil, nil, err
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].CreatedAt.Equal(result[j].CreatedAt) {
			return result[i].ID < result[j].ID
		}
		return result[i].CreatedAt.Before(result[j].CreatedAt)
	})
	return result, counts, nil
}

func (s *Service) ListProjects(ctx context.Context, filter ProjectFilter) ([]model.Project, error) {
	result := make([]model.Project, 0)
	err := s.store.Read(ctx, func(tx *sql.Tx) error {
		query := `SELECT ` + projectColumns + ` FROM projects WHERE deleted_at IS NULL`
		var args []any
		if filter.Archived != nil {
			query += ` AND archived=?`
			args = append(args, *filter.Archived)
		}
		rows, err := tx.QueryContext(ctx, query, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			p, err := scanProject(rows)
			if err != nil {
				return err
			}
			result = append(result, p)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	// RFC3339Nano omits trailing fractional zeros, so SQL text ordering alone
	// is not chronological for all timestamps within the same second.
	sort.Slice(result, func(i, j int) bool {
		if result[i].CreatedAt.Equal(result[j].CreatedAt) {
			return result[i].ID < result[j].ID
		}
		return result[i].CreatedAt.Before(result[j].CreatedAt)
	})
	return result, nil
}

func (s *Service) UpdateProject(ctx context.Context, id string, in ProjectInput) (model.Project, error) {
	return s.PatchProject(ctx, id, ProjectPatch{Name: &in.Name, Icon: &in.Icon, Description: &in.Description})
}

// PatchProject reads and merges editable fields under the same Store write lock.
func (s *Service) PatchProject(ctx context.Context, id string, patch ProjectPatch) (model.Project, error) {
	var p model.Project
	err := s.store.Write(ctx, func(tx *sql.Tx) error {
		var err error
		p, err = projectByID(ctx, tx, id)
		if err != nil {
			return err
		}
		if p.DeletedAt != nil {
			return model.ErrNotFound
		}
		if patch.Name != nil {
			p.Name = strings.TrimSpace(*patch.Name)
		}
		if patch.Icon != nil {
			p.Icon = *patch.Icon
		}
		if patch.Description != nil {
			p.Description = *patch.Description
		}
		if p.Name == "" {
			return invalid("project name is required")
		}
		p.UpdatedAt = s.nowUTC()
		_, err = tx.ExecContext(ctx, `UPDATE projects SET name=?,icon=?,description=?,updated_at=? WHERE id=?`,
			p.Name, p.Icon, p.Description, p.UpdatedAt.Format(time.RFC3339Nano), id)
		return err
	})
	if err != nil {
		return model.Project{}, err
	}
	return p, nil
}

func (s *Service) ArchiveProject(ctx context.Context, id string, archived bool) (model.Project, error) {
	var p model.Project
	err := s.store.Write(ctx, func(tx *sql.Tx) error {
		var err error
		p, err = projectByID(ctx, tx, id)
		if err != nil {
			return err
		}
		if p.DeletedAt != nil {
			return model.ErrNotFound
		}
		p.Archived, p.UpdatedAt = archived, s.nowUTC()
		_, err = tx.ExecContext(ctx, `UPDATE projects SET archived=?,updated_at=? WHERE id=?`, archived, p.UpdatedAt.Format(time.RFC3339Nano), id)
		return err
	})
	if err != nil {
		return model.Project{}, err
	}
	return p, nil
}

// DeleteProject marks ONLY the project. Task deletion provenance and board
// positions are unchanged, including tasks independently deleted beforehand.
func (s *Service) DeleteProject(ctx context.Context, id string) error {
	return s.store.Write(ctx, func(tx *sql.Tx) error {
		p, err := projectByID(ctx, tx, id)
		if err != nil {
			return err
		}
		if p.DeletedAt != nil {
			return model.ErrConflict
		}
		now := s.nowUTC().Format(time.RFC3339Nano)
		_, err = tx.ExecContext(ctx, `UPDATE projects SET deleted_at=?,updated_at=? WHERE id=?`, now, now, id)
		return err
	})
}

func (s *Service) restoreProject(ctx context.Context, tx *sql.Tx, id string) error {
	p, err := projectByID(ctx, tx, id)
	if err != nil {
		return err
	}
	if p.DeletedAt == nil {
		return model.ErrConflict
	}
	_, err = tx.ExecContext(ctx, `UPDATE projects SET deleted_at=NULL,updated_at=? WHERE id=?`, s.nowUTC().Format(time.RFC3339Nano), id)
	return err
}

func (s *Service) RestoreProject(ctx context.Context, id string) error {
	return s.store.Write(ctx, func(tx *sql.Tx) error { return s.restoreProject(ctx, tx, id) })
}
