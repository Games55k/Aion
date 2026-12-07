// Package backup implements consistent full backups and validated replacement.
package backup

import (
	"archive/zip"
	"bufio"
	"bytes"
	"compress/flate"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"aion/backend/model"
	"aion/backend/store"
)

const (
	FormatVersion           = 1
	MaxEntries              = 10002
	MaxFileBytes      int64 = 256 << 20
	MaxTotalBytes     int64 = 2 << 30
	MaxArchiveBytes   int64 = 3 << 30
	maxManifestBytes  int64 = 2 << 20
	backupCopyBufSize       = 64 << 10
)

type Service struct {
	store           *store.Store
	replaceDatabase func(context.Context, *store.ExclusiveScope, string) error
	now             func() time.Time
}

type Options struct{ Now func() time.Time }

func New(s *store.Store, options ...Options) *Service {
	svc := &Service{
		store: s, now: time.Now,
		replaceDatabase: func(ctx context.Context, ex *store.ExclusiveScope, p string) error { return ex.ReplaceDatabase(ctx, p) },
	}
	for _, o := range options {
		if o.Now != nil {
			svc.now = o.Now
		}
	}
	return svc
}

type RestoreResult struct {
	SafetyBackupPath string `json:"safety_backup_path"`
}
type fileRecord struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}
type manifest struct {
	Version       int          `json:"version"`
	SchemaVersion int          `json:"schema_version"`
	CreatedAt     time.Time    `json:"created_at"`
	Kind          string       `json:"kind"`
	Files         []fileRecord `json:"files"`
}
type attachment struct {
	name, hash, mediaType string
	size                  int64
}
type schemaObject struct{ Kind, Name, Table, SQL string }

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: backup: %s", model.ErrInvalid, fmt.Sprintf(format, args...))
}

func wrapZipErr(err error) error {
	if errors.Is(err, zip.ErrFormat) || errors.Is(err, zip.ErrChecksum) || errors.Is(err, zip.ErrAlgorithm) || errors.Is(err, io.ErrUnexpectedEOF) {
		return errors.Join(invalid("corrupt ZIP entry"), err)
	}
	return err
}

func validEntry(s string) bool {
	return s == "manifest.json" || s == "database.sqlite" ||
		(strings.HasPrefix(s, "attachments/") && store.SafeFileName(strings.TrimPrefix(s, "attachments/")))
}

func validHash(s string) bool {
	if len(s) != sha256.Size*2 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil && s == strings.ToLower(s)
}

func regular(path string) (os.FileInfo, error) {
	st, err := os.Lstat(path)
	if err == nil && !st.Mode().IsRegular() {
		return nil, invalid("not a regular file: %s", path)
	}
	return st, err
}

func copyHashBuf(ctx context.Context, dst io.Writer, src io.Reader, limit int64, buf []byte) (int64, string, error) {
	h := sha256.New()
	n, err := io.CopyBuffer(io.MultiWriter(dst, h), io.LimitReader(store.ContextReader{Ctx: ctx, R: src}, limit+1), buf)
	if err == nil && n > limit {
		err = invalid("file exceeds size limit")
	}
	return n, hex.EncodeToString(h.Sum(nil)), err
}

func shouldStoreUncompressed(mediaType string) bool {
	mt, _, _ := strings.Cut(mediaType, ";")
	mt = strings.ToLower(strings.TrimSpace(mt))
	if mt == "image/svg+xml" || mt == "image/bmp" {
		return false
	}
	return strings.HasPrefix(mt, "image/") || strings.HasPrefix(mt, "video/") || strings.HasPrefix(mt, "audio/") ||
		mt == "application/pdf" || mt == "font/woff2" || strings.Contains(mt, "zip") || strings.Contains(mt, "compressed") || mt == "application/zstd"
}

func readAttachments(ctx context.Context, db *sql.DB) ([]attachment, error) {
	out, err := store.QueryRows(ctx, db, "SELECT storage_name,size,sha256,media_type FROM attachments ORDER BY storage_name", func(rows *sql.Rows) (attachment, error) {
		var a attachment
		if err := rows.Scan(&a.name, &a.size, &a.hash, &a.mediaType); err != nil {
			return a, err
		}
		if !store.SafeFileName(a.name) || a.size < 0 || a.size > MaxFileBytes || !validHash(a.hash) {
			return a, invalid("invalid attachment metadata")
		}
		return a, nil
	})
	if err == nil && len(out)+2 > MaxEntries {
		return nil, invalid("too many attachments")
	}
	return out, err
}

func schema(ctx context.Context, db *sql.DB) ([]schemaObject, error) {
	out, err := store.QueryRows(ctx, db, "SELECT type,name,tbl_name,coalesce(sql,'') FROM sqlite_schema WHERE name NOT GLOB 'sqlite_*' ORDER BY type,name", func(rows *sql.Rows) (schemaObject, error) {
		var o schemaObject
		return o, rows.Scan(&o.Kind, &o.Name, &o.Table, &o.SQL)
	})
	if err == nil && len(out) > 100 {
		return nil, invalid("too many schema objects")
	}
	return out, err
}

func (s *Service) Export(ctx context.Context, destination string) error {
	return s.export(ctx, destination, false)
}
func (s *Service) ExportOverwrite(ctx context.Context, destination string) error {
	return s.export(ctx, destination, true)
}
func (s *Service) export(ctx context.Context, destination string, overwrite bool) error {
	return s.store.BackupOperation(ctx, func(op *store.BackupScope) error {
		_, err := s.exportSnapshot(ctx, op, destination, "manual", overwrite)
		return err
	})
}

type exportSnapshot struct {
	dir  string
	refs []attachment
}

func (s *Service) snapshotLocked(ctx context.Context, db *sql.DB) (*exportSnapshot, error) {
	dir, err := os.MkdirTemp(s.store.Root(), ".backup-export-*")
	if err != nil {
		return nil, err
	}
	ok := false
	defer func() {
		if !ok {
			_ = os.RemoveAll(dir)
		}
	}()
	snapshot := filepath.Join(dir, "database.sqlite")
	if _, err = db.ExecContext(ctx, "VACUUM INTO ?", snapshot); err != nil {
		return nil, err
	}
	if err = os.Chmod(snapshot, 0600); err != nil {
		return nil, err
	}
	refs, err := readAttachments(ctx, db)
	if err != nil {
		return nil, err
	}
	if err = os.Mkdir(filepath.Join(dir, "attachments"), 0700); err != nil {
		return nil, err
	}
	for _, a := range refs {
		if err = ctx.Err(); err != nil {
			return nil, err
		}
		source, target := filepath.Join(s.store.AttachmentsDir(), a.name), filepath.Join(dir, "attachments", a.name)
		info, err := regular(source)
		if err != nil {
			return nil, err
		}
		if err = os.Link(source, target); err != nil {
			return nil, err
		}
		if pinned, err := regular(target); err != nil {
			return nil, err
		} else if !os.SameFile(info, pinned) {
			return nil, invalid("attachment changed while pinning")
		}
	}
	ok = true
	return &exportSnapshot{dir: dir, refs: refs}, nil
}

func (s *Service) exportSnapshot(ctx context.Context, op *store.BackupScope, destination, kind string, overwrite bool) (string, error) {
	var snap *exportSnapshot
	if err := op.Exclusive(ctx, func(db *sql.DB, _ *store.ExclusiveScope) error {
		if _, err := s.store.ValidateExportTarget(destination, overwrite); err != nil {
			return err
		}
		var err error
		snap, err = s.snapshotLocked(ctx, db)
		return err
	}); err != nil {
		return "", err
	}
	defer os.RemoveAll(snap.dir)
	return s.writeArchive(ctx, snap, destination, kind, overwrite)
}

func (s *Service) exportLocked(ctx context.Context, db *sql.DB, destination, kind string, overwrite bool) (string, error) {
	snap, err := s.snapshotLocked(ctx, db)
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(snap.dir)
	return s.writeArchive(ctx, snap, destination, kind, overwrite)
}

func (s *Service) writeArchive(ctx context.Context, snap *exportSnapshot, destination, kind string, allowOverwrite bool) (string, error) {
	resolvedDest, err := s.store.ValidateExportTarget(destination, allowOverwrite)
	if err != nil {
		return "", err
	}
	f, err := os.CreateTemp(filepath.Dir(resolvedDest), ".aion-backup-*.tmp")
	if err != nil {
		return "", err
	}
	tempPath := f.Name()
	defer func() { _ = f.Close(); _ = os.Remove(tempPath) }()
	archiveSum, bw := sha256.New(), bufio.NewWriterSize(f, backupCopyBufSize)
	zw := zip.NewWriter(io.MultiWriter(bw, archiveSum))
	zw.RegisterCompressor(zip.Deflate, func(out io.Writer) (io.WriteCloser, error) { return flate.NewWriter(out, flate.BestSpeed) })
	defer zw.Close()

	m, copyBuf := manifest{Version: FormatVersion, SchemaVersion: store.SchemaVersion, CreatedAt: s.now().UTC(), Kind: kind}, make([]byte, backupCopyBufSize)
	var total int64
	add := func(name, path string, expected *attachment) error {
		src, err := store.OpenRegular(path)
		if err != nil {
			return err
		}
		defer src.Close()
		st, err := src.Stat()
		if err != nil {
			return err
		}
		if st.Size() > MaxFileBytes || st.Size() > MaxTotalBytes-maxManifestBytes-total {
			return invalid("backup exceeds size limit")
		}
		method := zip.Deflate
		if expected != nil && shouldStoreUncompressed(expected.mediaType) {
			method = zip.Store
		}
		w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: method})
		if err != nil {
			return err
		}
		n, h, err := copyHashBuf(ctx, w, src, MaxFileBytes, copyBuf)
		if err != nil {
			return err
		}
		if n != st.Size() || (expected != nil && (n != expected.size || h != expected.hash)) {
			return invalid("attachment size/hash mismatch: %s", name)
		}
		total += n
		m.Files = append(m.Files, fileRecord{Path: name, Size: n, SHA256: h})
		return nil
	}
	if err = add("database.sqlite", filepath.Join(snap.dir, "database.sqlite"), nil); err != nil {
		return "", err
	}
	for _, a := range snap.refs {
		if err = add("attachments/"+a.name, filepath.Join(snap.dir, "attachments", a.name), &a); err != nil {
			return "", err
		}
	}
	if b, err := json.Marshal(m); err != nil {
		return "", err
	} else if int64(len(b)) > maxManifestBytes {
		return "", invalid("manifest too large")
	} else if w, err := zw.Create("manifest.json"); err != nil {
		return "", err
	} else if _, err = w.Write(b); err != nil {
		return "", err
	}
	if err = errors.Join(zw.Close(), bw.Flush()); err != nil {
		return "", err
	}
	if st, err := f.Stat(); err != nil {
		return "", err
	} else if st.Size() > MaxArchiveBytes {
		return "", invalid("archive too large")
	}
	if err = errors.Join(f.Sync(), f.Close(), ctx.Err()); err != nil {
		return "", err
	}
	return hex.EncodeToString(archiveSum.Sum(nil)), s.store.PublishExportFile(tempPath, resolvedDest, allowOverwrite)
}

func checkDirectory(f *os.File, size int64) error {
	if size < 22 || size > MaxArchiveBytes {
		return invalid("invalid archive size")
	}
	b := make([]byte, min(size, int64(65557)))
	if _, err := f.ReadAt(b, size-int64(len(b))); err != nil {
		return err
	}
	le := binary.LittleEndian
	for i := len(b) - 22; i >= 0; i-- {
		if le.Uint32(b[i:]) != 0x06054b50 || i+22+int(le.Uint16(b[i+20:])) != len(b) {
			continue
		}
		e := b[i:]
		count, dirSize, dirOff := le.Uint16(e[10:]), int64(le.Uint32(e[12:])), int64(le.Uint32(e[16:]))
		if le.Uint16(e[4:]) != 0 || le.Uint16(e[6:]) != 0 || le.Uint16(e[8:]) != count || count == 0 || int(count) > MaxEntries || dirSize > 16<<20 || dirOff == 0xffffffff || dirOff+dirSize != size-int64(len(b))+int64(i) {
			return invalid("unsupported central directory")
		}
		directory := make([]byte, dirSize)
		if _, err := f.ReadAt(directory, dirOff); err != nil {
			return err
		}
		actual := 0
		for cursor := 0; cursor < len(directory); {
			if len(directory)-cursor < 46 || le.Uint32(directory[cursor:]) != 0x02014b50 {
				return invalid("invalid central directory record")
			}
			h := directory[cursor:]
			length := 46 + int(le.Uint16(h[28:])) + int(le.Uint16(h[30:])) + int(le.Uint16(h[32:]))
			if length > len(h) || le.Uint16(h[34:]) != 0 || le.Uint32(h[20:]) == 0xffffffff || le.Uint32(h[24:]) == 0xffffffff || int64(le.Uint32(h[42:])) >= dirOff {
				return invalid("unsupported central directory record")
			}
			if actual++; actual > MaxEntries || actual > int(count) {
				return invalid("actual ZIP entry count exceeds limit")
			}
			cursor += length
		}
		if actual != int(count) {
			return invalid("central directory count mismatch")
		}
		return nil
	}
	return invalid("missing ZIP directory")
}

func decodeJSON(b []byte, dst any) error {
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err := d.Decode(dst); err != nil {
		return err
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return invalid("trailing JSON")
	}
	return nil
}

func (s *Service) stage(ctx context.Context, source string, expected []schemaObject) (string, error) {
	f, err := store.OpenRegular(source)
	if err != nil {
		return "", err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return "", err
	}
	if err = checkDirectory(f, st.Size()); err != nil {
		return "", err
	}
	z, err := zip.NewReader(f, st.Size())
	if err != nil {
		return "", invalid("invalid ZIP: %v", err)
	}
	if len(z.File) > MaxEntries {
		return "", invalid("too many entries")
	}
	entries := make(map[string]*zip.File, len(z.File))
	var total uint64
	for _, e := range z.File {
		if !validEntry(e.Name) || !e.Mode().IsRegular() || e.Flags&1 != 0 || (e.Method != zip.Store && e.Method != zip.Deflate) {
			return "", invalid("unsafe ZIP entry: %q", e.Name)
		}
		if _, ok := entries[e.Name]; ok {
			return "", invalid("duplicate entry: %s", e.Name)
		}
		limit := uint64(MaxFileBytes)
		if e.Name == "manifest.json" {
			limit = uint64(maxManifestBytes)
		}
		if e.UncompressedSize64 > limit || e.UncompressedSize64 > uint64(MaxTotalBytes)-total {
			return "", invalid("archive exceeds resource limit")
		}
		total += e.UncompressedSize64
		entries[e.Name] = e
	}
	me, ok := entries["manifest.json"]
	if !ok {
		return "", invalid("missing manifest")
	}
	r, err := me.Open()
	if err != nil {
		return "", wrapZipErr(err)
	}
	b, err := io.ReadAll(io.LimitReader(store.ContextReader{Ctx: ctx, R: r}, maxManifestBytes+1))
	if err = errors.Join(err, r.Close()); err != nil {
		return "", wrapZipErr(err)
	}
	var m manifest
	if int64(len(b)) > maxManifestBytes || decodeJSON(b, &m) != nil {
		return "", invalid("invalid manifest")
	}
	if m.Version != FormatVersion || m.CreatedAt.IsZero() || (m.Kind != "manual" && m.Kind != "auto" && m.Kind != "safety") {
		return "", invalid("unsupported manifest")
	}
	if m.SchemaVersion != store.SchemaVersion {
		return "", invalid("不支持的备份数据库版本 %d，当前仅支持版本 %d", m.SchemaVersion, store.SchemaVersion)
	}
	if len(m.Files)+1 != len(entries) {
		return "", invalid("manifest entry count mismatch")
	}
	dir, err := os.MkdirTemp(s.store.Root(), ".backup-restore-*")
	if err != nil {
		return "", err
	}
	keep := false
	defer func() {
		if !keep {
			_ = os.RemoveAll(dir)
		}
	}()
	if err = os.Mkdir(filepath.Join(dir, "attachments"), 0700); err != nil {
		return "", err
	}
	records, copyBuf, outBuf := make(map[string]fileRecord, len(m.Files)), make([]byte, backupCopyBufSize), bufio.NewWriterSize(nil, backupCopyBufSize)
	for _, rec := range m.Files {
		e, ok := entries[rec.Path]
		if !ok || rec.Path == "manifest.json" || !validEntry(rec.Path) || rec.Size < 0 || rec.Size > MaxFileBytes || uint64(rec.Size) != e.UncompressedSize64 || !validHash(rec.SHA256) {
			return "", invalid("invalid file record")
		}
		if _, dup := records[rec.Path]; dup {
			return "", invalid("duplicate manifest record")
		}
		records[rec.Path] = rec
		r, err := e.Open()
		if err != nil {
			return "", wrapZipErr(err)
		}
		out, err := os.OpenFile(filepath.Join(dir, filepath.FromSlash(rec.Path)), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			_ = r.Close()
			return "", err
		}
		outBuf.Reset(out)
		n, h, copyErr := copyHashBuf(ctx, outBuf, r, rec.Size, copyBuf)
		if zipErr := wrapZipErr(errors.Join(copyErr, r.Close())); zipErr != nil {
			_ = out.Close()
			return "", zipErr
		}
		if err = errors.Join(outBuf.Flush(), out.Close()); err != nil {
			return "", err
		}
		if n != rec.Size || h != rec.SHA256 {
			return "", invalid("file size/hash mismatch: %s", rec.Path)
		}
	}
	if _, ok := records["database.sqlite"]; !ok {
		return "", invalid("missing database")
	}
	refs, err := validateDB(ctx, filepath.Join(dir, "database.sqlite"), expected)
	if err != nil {
		return "", err
	}
	if len(refs)+1 != len(records) {
		return "", invalid("unreferenced or missing attachment")
	}
	for _, a := range refs {
		if rec, ok := records["attachments/"+a.name]; !ok || rec.Size != a.size || rec.SHA256 != a.hash {
			return "", invalid("missing or invalid attachment reference: %s", a.name)
		}
	}
	keep = true
	return dir, nil
}

func validateDB(ctx context.Context, path string, expected []schemaObject) ([]attachment, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	u := store.SQLiteFileURL(path)
	u.RawQuery = url.Values{"mode": {"ro"}, "immutable": {"1"}}.Encode()
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err = db.ExecContext(ctx, "PRAGMA trusted_schema=OFF; PRAGMA query_only=ON"); err != nil {
		return nil, invalid("invalid SQLite: %v", err)
	}
	var version int
	if err = db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil || version != store.SchemaVersion {
		return nil, invalid("unsupported database schema %d: %v", version, err)
	}
	if actual, err := schema(ctx, db); err != nil || !reflect.DeepEqual(actual, expected) {
		return nil, invalid("database schema mismatch: %v", err)
	}
	var integrity string
	if err = db.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&integrity); err != nil || integrity != "ok" {
		return nil, invalid("database integrity failed: %v %s", err, integrity)
	}
	if err = forEachRow(ctx, db, "PRAGMA foreign_key_check", func(*sql.Rows) error { return invalid("broken foreign key reference") }); err != nil {
		return nil, err
	}
	if err = validateValues(ctx, db); err != nil {
		return nil, err
	}
	return readAttachments(ctx, db)
}

func (s *Service) Restore(ctx context.Context, source string) (RestoreResult, error) {
	var result RestoreResult
	err := s.store.BackupOperation(ctx, func(op *store.BackupScope) error { var e error; result, e = s.restore(ctx, op, source); return e })
	return result, err
}

func (s *Service) restore(ctx context.Context, op *store.BackupScope, source string) (RestoreResult, error) {
	var result RestoreResult
	var expected []schemaObject
	if err := op.Exclusive(ctx, func(db *sql.DB, _ *store.ExclusiveScope) error { var e error; expected, e = schema(ctx, db); return e }); err != nil {
		return result, err
	}
	dir, err := s.stage(ctx, source, expected)
	if err != nil {
		return result, err
	}
	restoring, _ := os.Stat(source)
	defer func() {
		if dir != "" {
			_ = os.RemoveAll(dir)
		}
	}()
	err = op.Exclusive(ctx, func(db *sql.DB, ex *store.ExclusiveScope) error {
		backupDir := filepath.Join(s.store.Root(), "backups")
		if st, err := os.Lstat(backupDir); err == nil && (!st.IsDir() || st.Mode()&os.ModeSymlink != 0) {
			return invalid("unsafe backups directory")
		} else if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err := os.MkdirAll(backupDir, 0700); err != nil {
			return err
		}
		safety := filepath.Join(backupDir, "safety-"+model.NewID()+".zip")
		hash, err := s.exportLocked(ctx, db, safety, "safety", false)
		if err != nil {
			return fmt.Errorf("safety backup: %w", err)
		}
		result.SafetyBackupPath = safety
		s.recordSafetyBackup(ctx, safety, hash, restoring)
		if err := s.keepLocalBackupDirectory(ctx, db, filepath.Join(dir, "database.sqlite")); err != nil {
			return fmt.Errorf("prepare restored backup policy: %w", err)
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		old, live := filepath.Join(dir, "previous-attachments"), s.store.AttachmentsDir()
		rollbackAttachments := func(cause error) error {
			if rerr := os.Rename(old, live); rerr != nil {
				dir = ""
				return errors.Join(cause, fmt.Errorf("attachment rollback failed; retained staging at %s: %w", filepath.Dir(old), rerr))
			}
			return cause
		}
		if err := os.Rename(live, old); err != nil {
			return err
		}
		if err := os.Rename(filepath.Join(dir, "attachments"), live); err != nil {
			return rollbackAttachments(err)
		}
		if err := s.replaceDatabase(ctx, ex, filepath.Join(dir, "database.sqlite")); err != nil {
			return rollbackAttachments(errors.Join(err, os.Rename(live, filepath.Join(dir, "failed-attachments"))))
		}
		return nil
	})
	return result, err
}

func (s *Service) keepLocalBackupDirectory(ctx context.Context, live *sql.DB, staged string) error {
	local := ""
	if p, err := s.policyLocked(ctx, live); err == nil && p.Directory != s.defaultPolicy().Directory {
		local = p.Directory
	}
	u := store.SQLiteFileURL(staged)
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	restored := s.defaultPolicy()
	var raw string
	switch err = db.QueryRowContext(ctx, "SELECT value FROM settings WHERE key=?", policyKey).Scan(&raw); {
	case errors.Is(err, sql.ErrNoRows):
		if local == "" {
			return nil
		}
	case err != nil:
		return err
	case decodeJSON([]byte(raw), &restored) != nil:
		return nil
	}
	restored.Directory = local
	b, err := json.Marshal(restored)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, "INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", policyKey, string(b))
	return errors.Join(err, db.Close())
}
