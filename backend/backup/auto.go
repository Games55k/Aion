package backup

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"aion/backend/model"
	"aion/backend/store"
)

const (
	policyKey         = "backup.auto.policy"
	maxStateBytes     = 2 << 20
	maxLastErrorBytes = 4096
	// MaxSafetyBackups is how many pre-restore safety archives are retained.
	MaxSafetyBackups = 5
)

type Policy struct {
	Enabled   bool          `json:"enabled"`
	Interval  time.Duration `json:"interval"`
	Keep      int           `json:"keep"`
	Directory string        `json:"directory"`
}

type AutoStatus struct {
	LastSuccess time.Time `json:"last_success"`
	LastError   string    `json:"last_error"`
}

// ManagedBackup describes one locally tracked automatic or pre-restore safety backup archive.
type ManagedBackup struct {
	Path      string    `json:"path"`
	Kind      string    `json:"kind"` // "auto" or "safety"
	CreatedAt time.Time `json:"created_at"`
}

type ownedBackup struct {
	Path      string    `json:"path"`
	SHA256    string    `json:"sha256"`
	CreatedAt time.Time `json:"created_at"`
}
type autoState struct {
	Version int `json:"version"`
	AutoStatus
	Files  []ownedBackup `json:"files"`
	Safety []ownedBackup `json:"safety,omitempty"`
}

func (s *Service) statePath() string { return filepath.Join(s.store.Root(), ".backup-auto-state.json") }
func (s *Service) defaultPolicy() Policy {
	return Policy{Enabled: true, Interval: 24 * time.Hour, Keep: 7, Directory: filepath.Join(s.store.Root(), "backups")}
}
func (s *Service) normalizePolicy(p Policy) (Policy, error) {
	if p.Interval < time.Minute || p.Interval > 365*24*time.Hour || p.Keep < 1 || p.Keep > 365 {
		return p, invalid("interval must be 1m..365d and keep must be 1..365")
	}
	if p.Directory == "" {
		p.Directory = s.defaultPolicy().Directory
	}
	var err error
	p.Directory, err = s.store.ValidateBackupDir(p.Directory)
	if err != nil {
		return p, err
	}
	return p, nil
}
func (s *Service) policyLocked(ctx context.Context, db *sql.DB) (Policy, error) {
	var raw string
	err := db.QueryRowContext(ctx, "SELECT value FROM settings WHERE key=?", policyKey).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return s.normalizePolicy(s.defaultPolicy())
	}
	if err != nil {
		return Policy{}, err
	}
	var p Policy
	if len(raw) > 8192 {
		return p, invalid("policy too large")
	}
	if err = decodeJSON([]byte(raw), &p); err != nil {
		return p, invalid("invalid automatic backup policy: %v", err)
	}
	return s.normalizePolicy(p)
}
func (s *Service) GetPolicy(ctx context.Context) (Policy, error) {
	var p Policy
	err := s.store.Exclusive(ctx, func(db *sql.DB) error { var err error; p, err = s.policyLocked(ctx, db); return err })
	return p, err
}
func (s *Service) SetPolicy(ctx context.Context, p Policy) error {
	return s.store.Write(ctx, func(tx *sql.Tx) error {
		normalized, err := s.normalizePolicy(p)
		if err != nil {
			return err
		}
		// Persist the default directory as "" so it keeps resolving against the
		// current store root after the database is restored into another one.
		if normalized.Directory == s.defaultPolicy().Directory {
			normalized.Directory = ""
		}
		b, err := json.Marshal(normalized)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", policyKey, string(b))
		return err
	})
}

func (s *Service) loadState() (autoState, error) {
	st := autoState{Version: 1}
	f, err := openRegular(s.statePath())
	if errors.Is(err, os.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return st, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxStateBytes+1))
	if err != nil {
		return st, err
	}
	if len(b) > maxStateBytes {
		return st, invalid("automatic state too large")
	}
	if err = decodeJSON(b, &st); err != nil {
		return st, err
	}
	if st.Version != 1 || len(st.Files) > 4096 || len(st.Safety) > 4096 {
		return st, invalid("unsupported automatic backup state")
	}
	for prefix, items := range map[string][]ownedBackup{"auto-": st.Files, "safety-": st.Safety} {
		for _, item := range items {
			if !filepath.IsAbs(item.Path) || !validHash(item.SHA256) || !strings.HasPrefix(filepath.Base(item.Path), prefix) || filepath.Ext(item.Path) != ".zip" || item.CreatedAt.IsZero() {
				return st, invalid("invalid backup ownership")
			}
		}
	}
	return st, nil
}
func (s *Service) saveState(st autoState) error {
	b, err := json.Marshal(st)
	if err != nil {
		return err
	}
	if len(b) > maxStateBytes {
		return invalid("automatic state too large")
	}
	if _, err = regular(s.statePath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	f, err := os.CreateTemp(s.store.Root(), ".backup-state-*.tmp")
	if err != nil {
		return err
	}
	tempPath := f.Name()
	closed := false
	renamed := false
	defer func() {
		if !closed {
			_ = f.Close()
		}
		if !renamed {
			_ = os.Remove(tempPath)
		}
	}()
	if _, err = f.Write(b); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	closed = true
	if err = f.Close(); err != nil {
		return err
	}
	if err = os.Rename(tempPath, s.statePath()); err != nil {
		return err
	}
	renamed = true
	return nil
}
func (s *Service) Status(ctx context.Context) (AutoStatus, error) {
	if err := ctx.Err(); err != nil {
		return AutoStatus{}, err
	}
	// State is published by atomic rename; readers need neither operation nor Store locks.
	st, err := s.loadState()
	return st.AutoStatus, err
}

// ListManagedBackups returns locally tracked automatic and pre-restore safety archives,
// newest first, without acquiring Store or backup operation locks.
func (s *Service) ListManagedBackups(ctx context.Context) ([]ManagedBackup, error) {
	_, managed, err := s.StatusAndManagedBackups(ctx)
	return managed, err
}

// StatusAndManagedBackups reads automatic backup status and locally tracked archives
// in a single pass over the state file, without acquiring Store or backup operation locks.
func (s *Service) StatusAndManagedBackups(ctx context.Context) (AutoStatus, []ManagedBackup, error) {
	if err := ctx.Err(); err != nil {
		return AutoStatus{}, nil, err
	}
	st, err := s.loadState()
	if err != nil {
		return AutoStatus{}, nil, err
	}
	out := make([]ManagedBackup, 0, len(st.Files)+len(st.Safety))
	for _, f := range st.Files {
		if strings.TrimSpace(f.Path) == "" {
			continue
		}
		out = append(out, ManagedBackup{Path: f.Path, Kind: "auto", CreatedAt: f.CreatedAt})
	}
	for _, f := range st.Safety {
		if strings.TrimSpace(f.Path) == "" {
			continue
		}
		out = append(out, ManagedBackup{Path: f.Path, Kind: "safety", CreatedAt: f.CreatedAt})
	}
	slices.SortFunc(out, func(a, b ManagedBackup) int {
		if c := b.CreatedAt.Compare(a.CreatedAt); c != 0 {
			return c
		}
		return cmp.Compare(b.Path, a.Path)
	})
	return st.AutoStatus, out, nil
}

func archiveHash(ctx context.Context, path string) (string, error) {
	f, err := openRegular(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	buf := make([]byte, backupCopyBufSize)
	_, h, err := copyHashBuf(ctx, io.Discard, f, MaxArchiveBytes, buf)
	return h, err
}

func truncateUTF8(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	var end int
	for i := range s {
		if i > maxBytes {
			break
		}
		end = i
	}
	return s[:end]
}

// rotate only touches paths recorded locally after successful creation; neither
// filenames nor an archive's own manifest establish ownership. Hash mismatches
// lose ownership and are preserved (a user may have replaced a file manually).
// The current restore source is retained in addition to the newest keep entries.
func (s *Service) rotate(ctx context.Context, files []ownedBackup, keep int, keepFile os.FileInfo) ([]ownedBackup, error) {
	// Ownership is appended in creation order. Sorting by wall time could
	// prune the archive we just made after the system clock moves backwards.
	var protected []ownedBackup
	for len(files) > keep {
		if err := ctx.Err(); err != nil {
			return append(protected, files...), err
		}
		old := files[0]
		if keepFile != nil {
			if info, err := os.Stat(old.Path); err == nil && os.SameFile(info, keepFile) {
				protected = append(protected, old)
				files = files[1:]
				continue
			}
		}
		h, err := archiveHash(ctx, old.Path)
		// A missing file, or a replaced symlink/special file, is never removed.
		if err != nil && !errors.Is(err, os.ErrNotExist) && !errors.Is(err, model.ErrInvalid) {
			return append(protected, files...), err
		}
		if err == nil && h == old.SHA256 {
			if err = os.Remove(old.Path); err != nil {
				return append(protected, files...), err
			}
		}
		files = files[1:]
	}
	return append(protected, files...), nil
}

// recordSafetyBackup takes ownership of a new pre-restore archive and prunes
// the oldest owned ones beyond MaxSafetyBackups, never the archive being
// restored. It is best effort: a bookkeeping failure only leaves extra archives
// on disk and must not fail or undo the restore.
func (s *Service) recordSafetyBackup(ctx context.Context, path, hash string, restoring os.FileInfo) {
	st, err := s.loadState()
	if err != nil {
		return
	}
	st.Safety = append(st.Safety, ownedBackup{Path: path, SHA256: hash, CreatedAt: s.now().UTC()})
	// Persist ownership BEFORE deleting anything.
	if s.saveState(st) != nil {
		return
	}
	st.Safety, _ = s.rotate(ctx, st.Safety, MaxSafetyBackups, restoring)
	_ = s.saveState(st)
}

// RunDue is synchronous. The application owns the periodic goroutine and must
// stop it before Store.Close. Last-success/error never come from restored SQL.
func (s *Service) RunDue(ctx context.Context) (string, error) {
	var created string
	err := s.store.BackupOperation(ctx, func(op *store.BackupScope) error {
		st, err := s.loadState()
		if err != nil {
			return err
		}
		fail := func(cause error) error {
			st.LastError = truncateUTF8(cause.Error(), maxLastErrorBytes)
			return errors.Join(cause, s.saveState(st))
		}
		p, err := s.GetPolicy(ctx)
		if err != nil {
			return fail(err)
		}
		now := s.now().UTC()
		if !p.Enabled || (!st.LastSuccess.IsZero() && now.Before(st.LastSuccess.Add(p.Interval))) {
			return nil
		}
		if err = os.MkdirAll(p.Directory, 0700); err != nil {
			return fail(err)
		}
		path := filepath.Join(p.Directory, "auto-"+model.NewID()+".zip")
		h, err := s.exportSnapshot(ctx, op, path, "auto", false)
		if err != nil {
			return fail(err)
		}
		created = path
		st.LastSuccess = now
		st.LastError = ""
		st.Files = append(st.Files, ownedBackup{Path: path, SHA256: h, CreatedAt: now})
		// Persist success and ownership BEFORE deleting anything. If persistence
		// fails all previous valid archives remain intact.
		if err = s.saveState(st); err != nil {
			return fmt.Errorf("save automatic backup status: %w", err)
		}
		if st.Files, err = s.rotate(ctx, st.Files, p.Keep, nil); err != nil {
			return fail(fmt.Errorf("rotate automatic backups: %w", err))
		}
		return s.saveState(st)
	})
	return created, err
}
