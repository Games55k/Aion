// Package store owns SQLite lifecycle and the shared consistency lock.
package store

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"aion/backend/model"

	_ "modernc.org/sqlite"
)

const SchemaVersion = 3

type Store struct {
	backupMu sync.Mutex
	mu       sync.Mutex
	db       *sql.DB
	root     string
	lock     *os.File
	closed   bool
	fresh    bool
}

func Open(root string) (*Store, error) {
	if root == "" {
		return nil, errors.New("data directory is required")
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	for _, p := range []string{root, filepath.Join(root, "attachments")} {
		if err = os.MkdirAll(p, 0700); err != nil {
			return nil, err
		}
		if st, e := os.Lstat(p); e == nil && (st.Mode()&os.ModeSymlink != 0 || !st.IsDir()) {
			return nil, fmt.Errorf("unsafe data directory: %s", p)
		}
	}
	lockPath := filepath.Join(root, ".aion.lock")
	if st, err := os.Lstat(lockPath); err == nil && !st.Mode().IsRegular() {
		return nil, fmt.Errorf("unsafe lock file: %s", lockPath)
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	lock, err := openLockFile(lockPath)
	if err != nil {
		return nil, err
	}
	s := &Store{root: root, lock: lock}
	_, statErr := os.Lstat(s.DBPath())
	dbMissing := errors.Is(statErr, os.ErrNotExist)
	s.db, err = openDB(s.DBPath(), "rwc")
	var startVersion int
	if err == nil {
		startVersion, err = migrateDBFrom(context.Background(), s.db, SchemaVersion)
	}
	if err != nil {
		s.Close()
		return nil, err
	}
	s.fresh = dbMissing || startVersion == 0
	return s, nil
}

func SQLiteFileURL(path string) url.URL {
	p := filepath.ToSlash(path)
	if len(p) >= 2 && p[1] == ':' {
		p = "/" + p
	}
	return url.URL{Scheme: "file", Path: p}
}

func openDB(path, mode string) (*sql.DB, error) {
	st, statErr := os.Lstat(path)
	if statErr == nil && !st.Mode().IsRegular() {
		return nil, errors.New("unsafe database path")
	}
	u := SQLiteFileURL(path)
	u.RawQuery = url.Values{
		"mode":    {mode},
		"_pragma": {"foreign_keys(1)", "busy_timeout(5000)", "temp_store(MEMORY)", "cache_size(-8000)"},
	}.Encode()
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err = db.Exec("PRAGMA journal_mode=DELETE"); err != nil {
		db.Close()
		return nil, err
	}
	if statErr != nil || st.Mode().Perm() != 0600 {
		if err = os.Chmod(path, 0600); err != nil {
			db.Close()
			return nil, err
		}
	}
	return db, nil
}

func (s *Store) Root() string           { return s.root }
func (s *Store) DBPath() string         { return filepath.Join(s.root, "aion.sqlite") }
func (s *Store) AttachmentsDir() string { return filepath.Join(s.root, "attachments") }
func (s *Store) IsFresh() bool          { return s.fresh }

func migrateDB(ctx context.Context, db *sql.DB, targetVersion int) error {
	_, err := migrateDBFrom(ctx, db, targetVersion)
	return err
}

func migrateDBFrom(ctx context.Context, db *sql.DB, targetVersion int) (int, error) {
	if targetVersion < 1 || targetVersion > SchemaVersion {
		return 0, fmt.Errorf("unsupported target schema version %d", targetVersion)
	}
	var version int
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return 0, err
	}
	if version < 0 || version > SchemaVersion {
		return version, fmt.Errorf("unsupported database version %d", version)
	}
	if version >= targetVersion {
		if version == targetVersion {
			return version, nil
		}
		return version, fmt.Errorf("cannot downgrade database version %d to %d", version, targetVersion)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return version, err
	}
	defer tx.Rollback()
	for v := version; v < targetVersion; v++ {
		for _, stmt := range schemaSteps[v] {
			if _, err = tx.ExecContext(ctx, stmt); err != nil {
				return version, err
			}
		}
	}
	if _, err = tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version=%d", targetVersion)); err != nil {
		return version, err
	}
	return version, tx.Commit()
}

var schemaSteps = [][]string{
	{
		`CREATE TABLE projects(id TEXT PRIMARY KEY,name TEXT NOT NULL,icon TEXT NOT NULL,description TEXT NOT NULL,archived INTEGER NOT NULL DEFAULT 0 CHECK(archived IN(0,1)),created_at TEXT NOT NULL,updated_at TEXT NOT NULL,deleted_at TEXT)`,
		`CREATE TABLE tasks(id TEXT PRIMARY KEY,project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,title TEXT NOT NULL,description TEXT NOT NULL,status TEXT NOT NULL CHECK(status IN('planned','in_progress','done')),priority TEXT NOT NULL CHECK(priority IN('none','low','medium','high','urgent')),tags TEXT NOT NULL DEFAULT '[]',subtasks TEXT NOT NULL DEFAULT '[]',due_date TEXT NOT NULL DEFAULT '',position INTEGER NOT NULL DEFAULT 0,created_at TEXT NOT NULL,updated_at TEXT NOT NULL,completed_at TEXT,deleted_at TEXT)`,
		`CREATE INDEX tasks_board ON tasks(project_id,status,position)`,
		`CREATE TABLE attachments(id TEXT PRIMARY KEY,task_id TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,name TEXT NOT NULL,storage_name TEXT NOT NULL UNIQUE,media_type TEXT NOT NULL,size INTEGER NOT NULL CHECK(size>=0),sha256 TEXT NOT NULL,created_at TEXT NOT NULL)`,
		`CREATE INDEX attachments_task ON attachments(task_id)`,
		`CREATE TABLE settings(key TEXT PRIMARY KEY,value TEXT NOT NULL)`,
	},
	{
		`CREATE TABLE job_applications(id TEXT PRIMARY KEY,company_name TEXT NOT NULL,position_name TEXT NOT NULL,applied_date TEXT NOT NULL,stage TEXT NOT NULL CHECK(stage IN('applied','screening','assessment','interview_1','interview_2','interview_3','hr','offer')),lifecycle TEXT NOT NULL CHECK(lifecycle IN('active','closed')),outcome TEXT NOT NULL DEFAULT '' CHECK(outcome IN('','rejected','offer_accepted','offer_declined','withdrawn','position_cancelled','other')),closure_reason TEXT NOT NULL DEFAULT '',closed_at TEXT,application_url TEXT NOT NULL DEFAULT '',channel TEXT NOT NULL DEFAULT '',next_follow_up_date TEXT NOT NULL DEFAULT '',notes TEXT NOT NULL DEFAULT '',created_at TEXT NOT NULL,updated_at TEXT NOT NULL,deleted_at TEXT,CHECK((lifecycle='active' AND outcome='' AND closure_reason='' AND closed_at IS NULL) OR (lifecycle='closed' AND outcome IN('rejected','offer_accepted','offer_declined','withdrawn','position_cancelled','other') AND closed_at IS NOT NULL)))`,
		`CREATE INDEX job_applications_active_list ON job_applications(deleted_at,lifecycle,applied_date,updated_at,id)`,
		`CREATE INDEX job_applications_stage ON job_applications(deleted_at,stage)`,
		`CREATE TABLE job_application_events(id TEXT PRIMARY KEY,application_id TEXT NOT NULL REFERENCES job_applications(id) ON DELETE CASCADE,event_type TEXT NOT NULL CHECK(event_type IN('created','stage_changed','stage_backfilled','closed','reopened','note_added')),from_stage TEXT NOT NULL DEFAULT '' CHECK(from_stage IN('','applied','screening','assessment','interview_1','interview_2','interview_3','hr','offer')),to_stage TEXT NOT NULL DEFAULT '' CHECK(to_stage IN('','applied','screening','assessment','interview_1','interview_2','interview_3','hr','offer')),outcome TEXT NOT NULL DEFAULT '' CHECK(outcome IN('','rejected','offer_accepted','offer_declined','withdrawn','position_cancelled','other')),reason TEXT NOT NULL DEFAULT '',note TEXT NOT NULL DEFAULT '',occurred_at TEXT NOT NULL,created_at TEXT NOT NULL)`,
		`CREATE INDEX job_application_events_app ON job_application_events(application_id,occurred_at,created_at,id)`,
	},
	{"ALTER TABLE job_applications DROP COLUMN next_follow_up_date"},
}

func (s *Store) Read(ctx context.Context, fn func(*sql.Tx) error) error {
	return s.transaction(ctx, fn)
}
func (s *Store) Write(ctx context.Context, fn func(*sql.Tx) error) error {
	return s.transaction(ctx, fn)
}
func (s *Store) transaction(ctx context.Context, fn func(*sql.Tx) error) error {
	return s.Exclusive(ctx, func(db *sql.DB) error {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if err = fn(tx); err != nil {
			return err
		}
		return tx.Commit()
	})
}

type BackupScope struct{ s *Store }

func (b *BackupScope) Exclusive(ctx context.Context, fn func(*sql.DB, *ExclusiveScope) error) error {
	if b == nil || b.s == nil {
		return errors.New("invalid backup scope")
	}
	return b.s.ExclusiveScope(ctx, fn)
}

type ExclusiveScope struct{ s *Store }

func (e *ExclusiveScope) ReplaceDatabase(ctx context.Context, stagedPath string) error {
	if e == nil || e.s == nil {
		return errors.New("invalid exclusive scope")
	}
	return e.s.replaceDatabaseLocked(ctx, stagedPath)
}

func (s *Store) BackupOperation(ctx context.Context, fn func(*BackupScope) error) error {
	s.backupMu.Lock()
	defer s.backupMu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	return fn(&BackupScope{s: s})
}

func (s *Store) Exclusive(ctx context.Context, fn func(*sql.DB) error) error {
	return s.ExclusiveScope(ctx, func(db *sql.DB, _ *ExclusiveScope) error { return fn(db) })
}

func (s *Store) ExclusiveScope(ctx context.Context, fn func(*sql.DB, *ExclusiveScope) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return errors.New("store is closed")
	}
	if s.db == nil {
		return errors.New("store database is unavailable")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return fn(s.db, &ExclusiveScope{s: s})
}

func (s *Store) Close() error {
	s.backupMu.Lock()
	defer s.backupMu.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	var err error
	if s.db != nil {
		err = s.db.Close()
	}
	if s.lock != nil {
		err = errors.Join(err, unlockLockFile(s.lock), s.lock.Close())
	}
	return err
}

func (s *Store) replaceDatabaseLocked(ctx context.Context, stagedPath string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	src, err := os.Open(stagedPath)
	if err != nil {
		return err
	}
	defer src.Close()
	tmp, err := os.CreateTemp(s.root, ".restore-db-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err = io.Copy(tmp, src); err == nil {
		err = tmp.Sync()
	}
	if err = errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	probe, err := openDB(name, "rw")
	if err != nil {
		return err
	}
	var v int
	var integrity string
	if err = probe.QueryRowContext(ctx, "PRAGMA user_version").Scan(&v); err == nil {
		err = probe.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&integrity)
	}
	if err = errors.Join(err, probe.Close()); err != nil {
		return err
	}
	if v != SchemaVersion || integrity != "ok" {
		return errors.New("invalid restore database")
	}
	old := filepath.Join(s.root, ".previous-db-"+filepath.Base(name))
	err, s.db = s.db.Close(), nil
	reopen := func() error { var e error; s.db, e = openDB(s.DBPath(), "rw"); return e }
	if err != nil {
		return errors.Join(err, reopen())
	}
	if err = os.Rename(s.DBPath(), old); err != nil {
		return errors.Join(err, reopen())
	}
	rollback := func(cause error) error {
		if rerr := os.Rename(old, s.DBPath()); rerr != nil {
			return errors.Join(cause, fmt.Errorf("database rollback failed; original retained at %s: %w", old, rerr))
		}
		return errors.Join(cause, reopen())
	}
	if err = os.Rename(name, s.DBPath()); err != nil {
		return rollback(err)
	}
	if err = reopen(); err != nil {
		return rollback(err)
	}
	_ = os.Remove(old)
	return nil
}

func SafeFileName(name string) bool {
	return strings.TrimSpace(name) != "" && name != "." && name != ".." && len(name) <= 255 &&
		!strings.ContainsAny(name, "/\\:") && strings.IndexFunc(name, unicode.IsControl) < 0
}

func OpenRegular(path string) (*os.File, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, model.ErrInvalid
	}
	f, err := OpenReadOnlyNoFollow(path)
	if err != nil {
		return nil, err
	}
	opened, err := f.Stat()
	if err != nil || !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		_ = f.Close()
		return nil, errors.Join(model.ErrInvalid, err)
	}
	return f, nil
}

type ContextReader struct {
	Ctx context.Context
	R   io.Reader
}

func (r ContextReader) Read(p []byte) (int, error) {
	if err := r.Ctx.Err(); err != nil {
		return 0, err
	}
	return r.R.Read(p)
}

func AtomicWriteFile(dir, prefix, target string, data []byte) error {
	f, err := os.CreateTemp(dir, prefix)
	if err != nil {
		return err
	}
	tmp := f.Name()
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err == nil {
		err = os.Rename(tmp, target)
	}
	if err != nil {
		_ = os.Remove(tmp)
	}
	return err
}

func isProtectedRootEntry(name string) bool {
	lower := strings.ToLower(name)
	return strings.HasPrefix(lower, "aion.sqlite") || strings.HasPrefix(name, ".") || lower == "attachments" || lower == "backups"
}

func (s *Store) storeStats() (managedStat, rootStat os.FileInfo, err error) {
	managedStat, err = os.Lstat(s.AttachmentsDir())
	if err != nil {
		return nil, nil, err
	}
	if !managedStat.IsDir() || managedStat.Mode()&os.ModeSymlink != 0 {
		return nil, nil, fmt.Errorf("%w: unsafe attachment directory", model.ErrInvalid)
	}
	rootStat, err = os.Stat(s.root)
	return managedStat, rootStat, err
}

func isWithinManagedDir(dirPath string, managedStat, rootStat os.FileInfo) bool {
	cur := filepath.Clean(dirPath)
	for prev := ""; ; {
		if st, err := os.Stat(cur); err == nil {
			if managedStat != nil && os.SameFile(st, managedStat) {
				return true
			}
			if rootStat != nil && os.SameFile(st, rootStat) && prev != "" {
				lc := strings.ToLower(prev)
				if lc == "attachments" || strings.HasPrefix(lc, ".") || strings.HasPrefix(lc, "aion.sqlite") {
					return true
				}
			}
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return false
		}
		prev, cur = filepath.Base(cur), parent
	}
}

func (s *Store) ValidateBackupDir(dirPath string) (string, error) {
	dirPath = strings.TrimSpace(dirPath)
	if dirPath == "" {
		return "", fmt.Errorf("%w: backup directory is required", model.ErrInvalid)
	}
	absDir, err := filepath.Abs(dirPath)
	if err != nil {
		return "", err
	}
	if st, err := os.Lstat(absDir); err == nil && (!st.IsDir() || st.Mode()&os.ModeSymlink != 0) {
		return "", fmt.Errorf("%w: backup directory must be a real directory", model.ErrInvalid)
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	managedStat, rootStat, err := s.storeStats()
	if err != nil {
		return "", err
	}
	if st, err := os.Stat(absDir); err == nil && os.SameFile(st, rootStat) {
		return "", fmt.Errorf("%w: backup directory cannot be the store root", model.ErrInvalid)
	}
	if filepath.Clean(absDir) == filepath.Clean(s.root) || isWithinManagedDir(absDir, managedStat, rootStat) {
		return "", fmt.Errorf("%w: backup directory overlaps protected store path", model.ErrInvalid)
	}
	return absDir, nil
}

func (s *Store) ValidateExportTarget(destinationPath string, allowOverwrite bool) (string, error) {
	destinationPath = strings.TrimSpace(destinationPath)
	if destinationPath == "" {
		return "", fmt.Errorf("%w: destination is required", model.ErrInvalid)
	}
	base := filepath.Base(destinationPath)
	if strings.HasSuffix(destinationPath, "/") || strings.HasSuffix(destinationPath, "\\") || !SafeFileName(base) {
		return "", fmt.Errorf("%w: invalid destination file name", model.ErrInvalid)
	}
	absDest, err := filepath.Abs(destinationPath)
	if err != nil {
		return "", err
	}
	managedStat, rootStat, err := s.storeStats()
	if err != nil {
		return "", err
	}
	if isWithinManagedDir(filepath.Dir(absDest), managedStat, rootStat) {
		return "", fmt.Errorf("%w: export into managed attachment storage is forbidden", model.ErrInvalid)
	}
	if allowOverwrite {
		if _, statErr := os.Lstat(filepath.Dir(absDest)); errors.Is(statErr, os.ErrNotExist) {
			if mkErr := os.MkdirAll(filepath.Dir(absDest), 0o755); mkErr != nil {
				return "", mkErr
			}
		}
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(absDest))
	if err != nil {
		return "", err
	}
	parentStat, err := os.Stat(parent)
	if err != nil {
		return "", err
	}
	resolvedDest := filepath.Join(parent, base)
	if isWithinManagedDir(parent, managedStat, rootStat) {
		return "", fmt.Errorf("%w: export into managed attachment storage is forbidden", model.ErrInvalid)
	}
	if os.SameFile(parentStat, rootStat) && isProtectedRootEntry(base) {
		return "", fmt.Errorf("%w: destination overlaps protected store path: %s", model.ErrInvalid, base)
	}
	if st, err := os.Lstat(resolvedDest); err == nil {
		if !allowOverwrite {
			return "", errors.Join(model.ErrConflict, fmt.Errorf("destination already exists: %s: %w", resolvedDest, os.ErrExist))
		}
		if !st.Mode().IsRegular() {
			return "", errors.Join(model.ErrConflict, model.ErrInvalid, fmt.Errorf("destination is not a regular file: %s", resolvedDest))
		}
		if os.SameFile(st, managedStat) || os.SameFile(st, rootStat) {
			return "", fmt.Errorf("%w: destination aliases store directory", model.ErrInvalid)
		}
		for _, name := range []string{"aion.sqlite", "aion.sqlite-wal", "aion.sqlite-shm", "aion.sqlite-journal", ".aion.lock", ".backup-auto-state.json"} {
			if pst, perr := os.Stat(filepath.Join(s.root, name)); perr == nil && os.SameFile(st, pst) {
				return "", fmt.Errorf("%w: destination aliases live store file", model.ErrInvalid)
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	return resolvedDest, nil
}

func (s *Store) PublishExportFile(stagedPath, destinationPath string, allowOverwrite bool) error {
	resolvedDest, err := s.ValidateExportTarget(destinationPath, allowOverwrite)
	if err != nil {
		return err
	}
	if st, err := os.Lstat(stagedPath); err != nil {
		return err
	} else if !st.Mode().IsRegular() {
		return fmt.Errorf("%w: staged file is not a regular file", model.ErrInvalid)
	}
	if !allowOverwrite {
		if err := os.Link(stagedPath, resolvedDest); errors.Is(err, os.ErrExist) {
			return errors.Join(model.ErrConflict, err)
		} else {
			return err
		}
	}
	return os.Rename(stagedPath, resolvedDest)
}

type RowQuerier interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func QueryRows[T any](ctx context.Context, q RowQuerier, query string, scan func(*sql.Rows) (T, error), args ...any) ([]T, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]T, 0)
	for rows.Next() {
		item, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func ParseOptionalTime(ns sql.NullString) (*time.Time, error) {
	if !ns.Valid || ns.String == "" {
		return nil, nil
	}
	t, err := model.ParseTimestamp(ns.String)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (s *Store) ListTrash(ctx context.Context, query string) ([]model.TrashItem, error) {
	var items []model.TrashItem
	err := s.Read(ctx, func(tx *sql.Tx) error {
		var err error
		items, err = QueryRows(ctx, tx, query, func(rows *sql.Rows) (model.TrashItem, error) {
			var item model.TrashItem
			var deleted string
			err := rows.Scan(&item.ID, &item.Kind, &item.Name, &item.ProjectID, &deleted)
			if err == nil {
				item.DeletedAt, err = model.ParseTimestamp(deleted)
			}
			return item, err
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	slices.SortFunc(items, func(x, y model.TrashItem) int {
		return cmp.Or(y.DeletedAt.Compare(x.DeletedAt), cmp.Compare(x.Kind, y.Kind), cmp.Compare(x.ID, y.ID))
	})
	return items, nil
}

func (s *Store) CountTrash(ctx context.Context, query string) (int, error) {
	var count int
	err := s.Read(ctx, func(tx *sql.Tx) error {
		return tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM ("+query+")").Scan(&count)
	})
	return count, err
}
