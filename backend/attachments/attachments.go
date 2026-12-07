// Package attachments manages local attachment copies independently of their sources.
package attachments

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"aion/backend/model"
	"aion/backend/store"
)

type Service struct {
	store    *store.Store
	openMu   sync.Mutex
	openDirs []string
}

const MaxFileBytes int64 = 256 << 20

func New(s *store.Store) *Service { return &Service{store: s} }

func (s *Service) Import(ctx context.Context, taskID, sourcePath string) (model.Attachment, error) {
	name := filepath.Base(sourcePath)
	if strings.TrimSpace(taskID) == "" || !store.SafeFileName(name) {
		return model.Attachment{}, model.ErrInvalid
	}
	var originalDB *sql.DB
	if err := s.store.Exclusive(ctx, func(db *sql.DB) error {
		originalDB = db
		return visibleTask(ctx, db, taskID)
	}); err != nil {
		return model.Attachment{}, err
	}
	stageDir, err := os.MkdirTemp(s.store.Root(), ".attachment-import-*")
	if err != nil {
		return model.Attachment{}, err
	}
	defer os.RemoveAll(stageDir)
	stagedPath := filepath.Join(stageDir, "payload")
	a, err := prepareImport(ctx, sourcePath, stagedPath)
	if err != nil {
		return model.Attachment{}, err
	}
	a.ID, a.TaskID, a.Name, a.StorageName = model.NewID(), taskID, name, model.NewID()
	if err = s.store.Exclusive(ctx, func(db *sql.DB) error {
		if db != originalDB {
			return fmt.Errorf("%w: database changed during attachment import", model.ErrConflict)
		}
		return s.publishImport(ctx, db, stagedPath, &a)
	}); err != nil {
		return model.Attachment{}, err
	}
	return a, nil
}

func prepareImport(ctx context.Context, sourcePath, stagedPath string) (model.Attachment, error) {
	source, err := store.OpenRegular(sourcePath)
	if err != nil {
		return model.Attachment{}, fmt.Errorf("open attachment source: %w", err)
	}
	defer source.Close()
	if info, err := source.Stat(); err != nil {
		return model.Attachment{}, err
	} else if info.Size() > MaxFileBytes {
		return model.Attachment{}, fmt.Errorf("%w: attachment exceeds 256 MiB", model.ErrInvalid)
	}
	target, err := os.OpenFile(stagedPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return model.Attachment{}, err
	}
	header := make([]byte, 512)
	n, readErr := io.ReadFull(store.ContextReader{Ctx: ctx, R: source}, header)
	if readErr != nil && readErr != io.EOF && readErr != io.ErrUnexpectedEOF {
		return model.Attachment{}, errors.Join(readErr, target.Close())
	}
	header = header[:n]
	hash := sha256.New()
	size, copyErr := io.Copy(io.MultiWriter(target, hash), io.LimitReader(store.ContextReader{Ctx: ctx, R: io.MultiReader(bytes.NewReader(header), source)}, MaxFileBytes+1))
	if copyErr == nil && size > MaxFileBytes {
		copyErr = fmt.Errorf("%w: attachment exceeds 256 MiB", model.ErrInvalid)
	}
	if copyErr == nil {
		copyErr = target.Sync()
	}
	if err := errors.Join(copyErr, target.Close()); err != nil {
		return model.Attachment{}, err
	}
	return model.Attachment{MediaType: http.DetectContentType(header), Size: size, SHA256: hex.EncodeToString(hash.Sum(nil))}, nil
}

func (s *Service) publishImport(ctx context.Context, db *sql.DB, stagedPath string, a *model.Attachment) (err error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := visibleTask(ctx, tx, a.TaskID); err != nil {
		return err
	}
	dir, err := s.openManagedDir()
	if err != nil {
		return err
	}
	defer dir.Close()
	if err := linkStagedInManagedDir(stagedPath, dir, a.StorageName); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, unlinkInManagedDir(dir, a.StorageName))
		}
	}()
	a.CreatedAt = time.Now().UTC()
	_, err = tx.ExecContext(ctx, `INSERT INTO attachments(id,task_id,name,storage_name,media_type,size,sha256,created_at) VALUES(?,?,?,?,?,?,?,?)`,
		a.ID, a.TaskID, a.Name, a.StorageName, a.MediaType, a.Size, a.SHA256, a.CreatedAt.Format(time.RFC3339Nano))
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) List(ctx context.Context, taskID string) ([]model.Attachment, error) {
	var out []model.Attachment
	err := s.store.Read(ctx, func(tx *sql.Tx) error {
		if err := visibleTask(ctx, tx, taskID); err != nil {
			return err
		}
		var err error
		out, err = store.QueryRows(ctx, tx, `SELECT id,task_id,name,storage_name,media_type,size,sha256,created_at FROM attachments WHERE task_id=?`, func(r *sql.Rows) (model.Attachment, error) { return scanAttachment(r) }, taskID)
		return err
	})
	if err != nil {
		return nil, err
	}
	sortByImportOrder(out)
	return out, nil
}

func (s *Service) ListByProject(ctx context.Context, projectID string) (map[string][]model.Attachment, error) {
	var list []model.Attachment
	err := s.store.Read(ctx, func(tx *sql.Tx) error {
		var deleted sql.NullString
		err := tx.QueryRowContext(ctx, `SELECT deleted_at FROM projects WHERE id=?`, projectID).Scan(&deleted)
		if errors.Is(err, sql.ErrNoRows) {
			return model.ErrNotFound
		}
		if err != nil {
			return err
		}
		if deleted.Valid {
			return model.ErrParentDeleted
		}
		list, err = store.QueryRows(ctx, tx, `SELECT a.id,a.task_id,a.name,a.storage_name,a.media_type,a.size,a.sha256,a.created_at FROM attachments a JOIN tasks t ON t.id=a.task_id WHERE t.project_id=? AND t.deleted_at IS NULL`, func(r *sql.Rows) (model.Attachment, error) { return scanAttachment(r) }, projectID)
		return err
	})
	if err != nil {
		return nil, err
	}
	byTask := make(map[string][]model.Attachment)
	for _, a := range list {
		byTask[a.TaskID] = append(byTask[a.TaskID], a)
	}
	for _, items := range byTask {
		sortByImportOrder(items)
	}
	return byTask, nil
}

func (s *Service) Export(ctx context.Context, attachmentID, destinationPath string) error {
	return s.export(ctx, attachmentID, destinationPath, false)
}
func (s *Service) ExportOverwrite(ctx context.Context, attachmentID, destinationPath string) error {
	return s.export(ctx, attachmentID, destinationPath, true)
}

func (s *Service) export(ctx context.Context, attachmentID, destinationPath string, allowOverwrite bool) error {
	var a model.Attachment
	var source *os.File
	var resolvedDest string
	err := s.store.Read(ctx, func(tx *sql.Tx) error {
		var err error
		if a, err = visibleAttachment(ctx, tx, attachmentID); err != nil {
			return err
		}
		if source, err = s.openManaged(a.StorageName); err != nil {
			return err
		}
		resolvedDest, err = s.store.ValidateExportTarget(destinationPath, allowOverwrite)
		return err
	})
	if source != nil {
		defer source.Close()
	}
	if err != nil {
		return err
	}
	target, err := os.CreateTemp(filepath.Dir(resolvedDest), ".aion-attachment-export-*.tmp")
	if err != nil {
		return err
	}
	stagePath := target.Name()
	defer os.Remove(stagePath)
	hash := sha256.New()
	size, copyErr := io.Copy(io.MultiWriter(target, hash), io.LimitReader(store.ContextReader{Ctx: ctx, R: source}, min(max(a.Size, 0), MaxFileBytes)+1))
	if copyErr == nil && (size != a.Size || hex.EncodeToString(hash.Sum(nil)) != a.SHA256) {
		copyErr = fmt.Errorf("%w: attachment content mismatch", model.ErrInvalid)
	}
	if copyErr == nil {
		copyErr = target.Sync()
	}
	if err = errors.Join(copyErr, target.Close()); err != nil {
		return err
	}
	return s.store.Exclusive(ctx, func(_ *sql.DB) error {
		return s.store.PublishExportFile(stagePath, resolvedDest, allowOverwrite)
	})
}

func (s *Service) OpenCopy(ctx context.Context, attachmentID string, open func(string) error) error {
	var a model.Attachment
	if err := s.store.Read(ctx, func(tx *sql.Tx) error { var err error; a, err = visibleAttachment(ctx, tx, attachmentID); return err }); err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "aion-open-*")
	if err != nil {
		return err
	}
	path := filepath.Join(dir, "attachment"+filepath.Ext(a.Name))
	if err = s.Export(ctx, attachmentID, path); err == nil {
		err = open(path)
	}
	if err != nil {
		return errors.Join(err, os.RemoveAll(dir))
	}
	s.openMu.Lock()
	s.openDirs = append(s.openDirs, dir)
	s.openMu.Unlock()
	return nil
}

func (s *Service) CloseOpenCopies() error {
	s.openMu.Lock()
	defer s.openMu.Unlock()
	var err error
	for _, dir := range s.openDirs {
		err = errors.Join(err, os.RemoveAll(dir))
	}
	s.openDirs = nil
	return err
}

func (s *Service) Remove(ctx context.Context, attachmentID string) error {
	return s.store.Write(ctx, func(tx *sql.Tx) error {
		if _, err := visibleAttachment(ctx, tx, attachmentID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM attachments WHERE id=?`, attachmentID)
		return err
	})
}

func (s *Service) GC(ctx context.Context) (int, error) {
	removed := 0
	err := s.store.Read(ctx, func(tx *sql.Tx) error {
		referenced := make(map[string]bool)
		if _, err := store.QueryRows(ctx, tx, `SELECT storage_name FROM attachments`, func(rows *sql.Rows) (struct{}, error) {
			var name string
			err := rows.Scan(&name)
			referenced[name] = true
			return struct{}{}, err
		}); err != nil {
			return err
		}
		if info, err := os.Lstat(s.store.AttachmentsDir()); err != nil {
			return err
		} else if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return model.ErrInvalid
		}
		root, err := os.OpenRoot(s.store.AttachmentsDir())
		if err != nil {
			return err
		}
		defer root.Close()
		dir, err := root.Open(".")
		if err != nil {
			return err
		}
		entries, err := dir.ReadDir(-1)
		if err = errors.Join(err, dir.Close()); err != nil {
			return err
		}
		for _, entry := range entries {
			if err = ctx.Err(); err != nil {
				return err
			}
			if referenced[entry.Name()] {
				continue
			}
			if st, err := root.Lstat(entry.Name()); err != nil {
				return err
			} else if !st.Mode().IsRegular() {
				continue
			}
			if err = root.Remove(entry.Name()); err != nil {
				return err
			}
			removed++
		}
		return nil
	})
	return removed, err
}

func visibleTask(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, taskID string) error {
	var taskDeleted, projectDeleted sql.NullString
	err := q.QueryRowContext(ctx, `SELECT t.deleted_at,p.deleted_at FROM tasks t JOIN projects p ON p.id=t.project_id WHERE t.id=?`, taskID).Scan(&taskDeleted, &projectDeleted)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && taskDeleted.Valid) {
		return model.ErrNotFound
	}
	if err != nil {
		return err
	}
	if projectDeleted.Valid {
		return model.ErrParentDeleted
	}
	return nil
}

func sortByImportOrder(list []model.Attachment) {
	slices.SortFunc(list, func(a, b model.Attachment) int {
		return cmp.Or(a.CreatedAt.Compare(b.CreatedAt), cmp.Compare(a.ID, b.ID))
	})
}

func scanAttachment(row interface{ Scan(...any) error }) (model.Attachment, error) {
	var a model.Attachment
	var ts string
	err := row.Scan(&a.ID, &a.TaskID, &a.Name, &a.StorageName, &a.MediaType, &a.Size, &a.SHA256, &ts)
	if err == nil {
		a.CreatedAt, err = model.ParseTimestamp(ts)
	}
	return a, err
}

func visibleAttachment(ctx context.Context, tx *sql.Tx, id string) (model.Attachment, error) {
	a, err := scanAttachment(tx.QueryRowContext(ctx, `SELECT id,task_id,name,storage_name,media_type,size,sha256,created_at FROM attachments WHERE id=?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return a, model.ErrNotFound
	}
	if err != nil {
		return a, err
	}
	return a, visibleTask(ctx, tx, a.TaskID)
}
