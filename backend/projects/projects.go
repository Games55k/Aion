package projects

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"aion/backend/model"
)

const (
	TrashProject = "project"
	TrashTask    = "task"
	TrashQuery   = `SELECT id,'project',name,'',deleted_at FROM projects WHERE deleted_at IS NOT NULL
			UNION ALL SELECT id,'task',title,project_id,deleted_at FROM tasks WHERE deleted_at IS NOT NULL`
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

func (s *Service) CreateProjectWithTask(ctx context.Context, projectIn ProjectInput, taskIn TaskInput) (model.Project, model.Task, error) {
	projectIn.Name = strings.TrimSpace(projectIn.Name)
	if projectIn.Name == "" {
		return model.Project{}, model.Task{}, invalid("project name is required")
	}
	taskIn, err := normalizeTask(taskIn, true)
	if err != nil {
		return model.Project{}, model.Task{}, err
	}
	var p model.Project
	var t model.Task
	err = s.store.Write(ctx, func(tx *sql.Tx) error {
		now := s.nowUTC()
		nowStr := now.Format(time.RFC3339Nano)
		p = model.Project{
			ID:          model.NewID(),
			Name:        projectIn.Name,
			Icon:        projectIn.Icon,
			Description: projectIn.Description,
			CreatedAt:   now,
			UpdatedAt:   now,
		}
		t = model.Task{
			ID:          model.NewID(),
			ProjectID:   p.ID,
			Title:       taskIn.Title,
			Description: taskIn.Description,
			Status:      taskIn.Status,
			Priority:    taskIn.Priority,
			Tags:        taskIn.Tags,
			Subtasks:    taskIn.Subtasks,
			DueDate:     taskIn.DueDate,
			Position:    0,
			CreatedAt:   now,
			UpdatedAt:   now,
		}
		if t.Status == model.Done {
			t.CompletedAt = &now
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO projects (`+projectColumns+`) VALUES (?,?,?,?,?,?,?,NULL)`,
			p.ID, p.Name, p.Icon, p.Description, false, nowStr, nowStr); err != nil {
			return err
		}
		return insertTask(ctx, tx, t)
	})
	if err != nil {
		return model.Project{}, model.Task{}, err
	}
	return p, t, nil
}

func (s *Service) ListProjectsWithCounts(ctx context.Context, filter ProjectFilter) ([]model.Project, map[string]map[model.Status]int, error) {
	var list []model.Project
	var counts map[string]map[model.Status]int
	err := s.store.Read(ctx, func(tx *sql.Tx) error {
		var err error
		if list, err = listProjectsTx(ctx, tx, filter); err != nil {
			return err
		}
		counts, err = countTasksTx(ctx, tx)
		return err
	})
	return list, counts, err
}

func (s *Service) ListProjects(ctx context.Context, filter ProjectFilter) ([]model.Project, error) {
	var list []model.Project
	err := s.store.Read(ctx, func(tx *sql.Tx) error {
		var err error
		list, err = listProjectsTx(ctx, tx, filter)
		return err
	})
	return list, err
}

func (s *Service) UpdateProject(ctx context.Context, id string, in ProjectInput) (model.Project, error) {
	return s.PatchProject(ctx, id, ProjectPatch{Name: &in.Name, Icon: &in.Icon, Description: &in.Description})
}

func liveProject(ctx context.Context, tx *sql.Tx, id string) (model.Project, error) {
	p, err := projectByID(ctx, tx, id)
	if err == nil && p.DeletedAt != nil {
		err = model.ErrNotFound
	}
	return p, err
}

func (s *Service) PatchProject(ctx context.Context, id string, patch ProjectPatch) (model.Project, error) {
	var p model.Project
	err := s.store.Write(ctx, func(tx *sql.Tx) error {
		var err error
		if p, err = liveProject(ctx, tx, id); err != nil {
			return err
		}
		applyPtr(&p.Name, patch.Name)
		applyPtr(&p.Icon, patch.Icon)
		applyPtr(&p.Description, patch.Description)
		if p.Name = strings.TrimSpace(p.Name); p.Name == "" {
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
		if p, err = liveProject(ctx, tx, id); err != nil {
			return err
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

func (s *Service) DeleteProject(ctx context.Context, id string) error {
	return s.setProjectDeleted(ctx, id, true)
}
func (s *Service) RestoreProject(ctx context.Context, id string) error {
	return s.setProjectDeleted(ctx, id, false)
}
func (s *Service) setProjectDeleted(ctx context.Context, id string, del bool) error {
	return s.store.Write(ctx, func(tx *sql.Tx) error {
		p, err := projectByID(ctx, tx, id)
		if err != nil {
			return err
		}
		if (p.DeletedAt != nil) == del {
			return model.ErrConflict
		}
		now := s.nowUTC().Format(time.RFC3339Nano)
		if del {
			_, err = tx.ExecContext(ctx, `UPDATE projects SET deleted_at=?,updated_at=? WHERE id=?`, now, now, id)
		} else {
			_, err = tx.ExecContext(ctx, `UPDATE projects SET deleted_at=NULL,updated_at=? WHERE id=?`, now, id)
		}
		return err
	})
}

func (s *Service) ListTrash(ctx context.Context) ([]model.TrashItem, error) {
	return s.store.ListTrash(ctx, TrashQuery)
}
func (s *Service) ClearTrash(ctx context.Context) error {
	return s.store.Write(ctx, func(tx *sql.Tx) error { return ClearTrashTx(ctx, tx) })
}

func (s *Service) RestoreTrash(ctx context.Context, kind, id string) error {
	switch kind {
	case TrashProject:
		return s.RestoreProject(ctx, id)
	case TrashTask:
		return s.RestoreTask(ctx, id)
	default:
		return invalid("unknown trash kind %q", kind)
	}
}

func (s *Service) PermanentlyDelete(ctx context.Context, kind, id string) error {
	if kind != TrashProject && kind != TrashTask {
		return invalid("unknown trash kind %q", kind)
	}
	return s.store.Write(ctx, func(tx *sql.Tx) error {
		table := "tasks"
		var deletedAt *time.Time
		if kind == TrashProject {
			table = "projects"
			p, err := projectByID(ctx, tx, id)
			if err != nil {
				return err
			}
			deletedAt = p.DeletedAt
		} else if t, err := taskByID(ctx, tx, id); err != nil {
			return err
		} else {
			deletedAt = t.DeletedAt
		}
		if deletedAt == nil {
			return model.ErrConflict
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE id=?`, id)
		return err
	})
}

func ClearTrashTx(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM projects WHERE deleted_at IS NOT NULL`); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM tasks WHERE deleted_at IS NOT NULL`)
	return err
}
