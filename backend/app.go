// Package backend exposes Aion's local application services to a native host.
package backend

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"aion/backend/attachments"
	"aion/backend/backup"
	"aion/backend/jobapplications"
	"aion/backend/model"
	"aion/backend/projects"
	"aion/backend/store"
)

const allTrashQuery = projects.TrashQuery + " UNION ALL " + jobapplications.TrashQuery

type Options struct {
	DataDir          string
	DisableScheduler bool
	Now              func() time.Time
}

type App struct {
	Projects        *projects.Service
	JobApplications *jobapplications.Service
	Attachments     *attachments.Service
	Backups         *backup.Service
	Settings        *Settings
	Modules         *Registry
	s               *store.Store
	cancel          context.CancelFunc
	workers         sync.WaitGroup
	once            sync.Once
	closeErr        error
	errors          chan error
}

func DefaultDataDir() (string, error) {
	root, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "Aion"), nil
}

func Open(ctx context.Context, options Options) (*App, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	root := options.DataDir
	if root == "" {
		var err error
		if root, err = DefaultDataDir(); err != nil {
			return nil, err
		}
	}
	s, err := store.Open(root)
	if err != nil {
		return nil, err
	}
	a := &App{
		Projects:        projects.New(s, projects.Options{Now: options.Now}),
		JobApplications: jobapplications.New(s, jobapplications.Options{Now: options.Now}),
		Attachments:     attachments.New(s),
		Backups:         backup.New(s, backup.Options{Now: options.Now}),
		Settings:        &Settings{s: s},
		Modules:         &Registry{},
		s:               s,
		errors:          make(chan error, 1),
	}
	for _, m := range []ModuleDescriptor{
		{ID: "projects", Name: "项目", Version: 1},
		{ID: "job_applications", Name: "求职", Version: 1},
	} {
		if err = a.Modules.Register(m); err != nil {
			s.Close()
			return nil, err
		}
	}
	workerCtx, cancel := context.WithCancel(ctx)
	a.cancel = cancel
	if !options.DisableScheduler {
		a.workers.Add(1)
		go a.schedule(workerCtx)
	}
	return a, nil
}

func (a *App) DataDir() string { return a.s.Root() }
func (a *App) IsFreshDB() bool { return a.s.IsFresh() }

type AttachmentCleanupError struct{ Err error }

func (e *AttachmentCleanupError) Error() string { return e.Err.Error() }
func (e *AttachmentCleanupError) Unwrap() error { return e.Err }

func (a *App) gcAttachments(ctx context.Context, prefix string) error {
	if _, err := a.Attachments.GC(ctx); err != nil {
		return &AttachmentCleanupError{Err: fmt.Errorf("%s; attachment cleanup: %w", prefix, err)}
	}
	return nil
}

func (a *App) ListTrash(ctx context.Context) ([]model.TrashItem, error) {
	return a.s.ListTrash(ctx, allTrashQuery)
}

func (a *App) CountTrash(ctx context.Context) (int, error) {
	return a.s.CountTrash(ctx, allTrashQuery)
}

func (a *App) RestoreTrash(ctx context.Context, kind, id string) error {
	if kind == jobapplications.TrashKind {
		return a.JobApplications.Restore(ctx, id)
	}
	return a.Projects.RestoreTrash(ctx, kind, id)
}

func (a *App) PermanentlyDelete(ctx context.Context, kind, id string) error {
	if kind == jobapplications.TrashKind {
		return a.JobApplications.PermanentlyDelete(ctx, id)
	}
	if err := a.Projects.PermanentlyDelete(ctx, kind, id); err != nil {
		return err
	}
	return a.gcAttachments(ctx, "item deleted")
}

func (a *App) ClearTrash(ctx context.Context) error {
	if err := a.s.Write(ctx, func(tx *sql.Tx) error {
		if err := projects.ClearTrashTx(ctx, tx); err != nil {
			return err
		}
		return jobapplications.ClearTrashTx(ctx, tx)
	}); err != nil {
		return err
	}
	return a.gcAttachments(ctx, "trash cleared")
}

func (a *App) Errors() <-chan error { return a.errors }

func (a *App) schedule(ctx context.Context) {
	defer a.workers.Done()
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		if _, err := a.Backups.RunDue(ctx); err != nil && ctx.Err() == nil {
			select {
			case a.errors <- fmt.Errorf("automatic backup: %w", err):
			default:
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (a *App) Close() error {
	a.once.Do(func() {
		a.cancel()
		a.workers.Wait()
		a.closeErr = errors.Join(a.Attachments.CloseOpenCopies(), a.s.Close())
		close(a.errors)
	})
	return a.closeErr
}
