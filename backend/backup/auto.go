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
	MaxSafetyBackups  = 5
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

type ManagedBackup struct {
	Path      string    `json:"path"`
	Kind      string    `json:"kind"`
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
	return p, err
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
		norm, err := s.normalizePolicy(p)
		if err != nil {
			return err
		}
		if norm.Directory == s.defaultPolicy().Directory {
			norm.Directory = ""
		}
		b, err := json.Marshal(norm)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", policyKey, string(b))
		return err
	})
}

func (s *Service) loadState() (autoState, error) {
	st := autoState{Version: 1}
	f, err := store.OpenRegular(s.statePath())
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
	return store.AtomicWriteFile(s.store.Root(), ".backup-state-*.tmp", s.statePath(), b)
}

func (s *Service) Status(ctx context.Context) (AutoStatus, error) {
	if err := ctx.Err(); err != nil {
		return AutoStatus{}, err
	}
	st, err := s.loadState()
	return st.AutoStatus, err
}

func (s *Service) ListManagedBackups(ctx context.Context) ([]ManagedBackup, error) {
	_, managed, err := s.StatusAndManagedBackups(ctx)
	return managed, err
}

func (s *Service) StatusAndManagedBackups(ctx context.Context) (AutoStatus, []ManagedBackup, error) {
	if err := ctx.Err(); err != nil {
		return AutoStatus{}, nil, err
	}
	st, err := s.loadState()
	if err != nil {
		return AutoStatus{}, nil, err
	}
	out := make([]ManagedBackup, 0, len(st.Files)+len(st.Safety))
	for kind, items := range map[string][]ownedBackup{"auto": st.Files, "safety": st.Safety} {
		for _, f := range items {
			if strings.TrimSpace(f.Path) != "" {
				out = append(out, ManagedBackup{Path: f.Path, Kind: kind, CreatedAt: f.CreatedAt})
			}
		}
	}
	slices.SortFunc(out, func(a, b ManagedBackup) int {
		return cmp.Or(b.CreatedAt.Compare(a.CreatedAt), cmp.Compare(b.Path, a.Path))
	})
	return st.AutoStatus, out, nil
}

func archiveHash(ctx context.Context, path string) (string, error) {
	f, err := store.OpenRegular(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	_, h, err := copyHashBuf(ctx, io.Discard, f, MaxArchiveBytes, make([]byte, backupCopyBufSize))
	return h, err
}

func truncateUTF8(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	end := 0
	for i := range s {
		if i > maxBytes {
			break
		}
		end = i
	}
	return s[:end]
}

func (s *Service) rotate(ctx context.Context, files []ownedBackup, keep int, keepFile os.FileInfo) ([]ownedBackup, error) {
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

func (s *Service) recordSafetyBackup(ctx context.Context, path, hash string, restoring os.FileInfo) {
	st, err := s.loadState()
	if err != nil {
		return
	}
	st.Safety = append(st.Safety, ownedBackup{Path: path, SHA256: hash, CreatedAt: s.now().UTC()})
	if s.saveState(st) != nil {
		return
	}
	st.Safety, _ = s.rotate(ctx, st.Safety, MaxSafetyBackups, restoring)
	_ = s.saveState(st)
}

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
		st.LastSuccess, st.LastError = now, ""
		st.Files = append(st.Files, ownedBackup{Path: path, SHA256: h, CreatedAt: now})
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
