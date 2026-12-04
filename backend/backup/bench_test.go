package backup

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"
	"time"

	"aion/backend/store"
)

func seedBackupBenchStore(b *testing.B, taskCount, pngCount int) *store.Store {
	b.Helper()
	s, err := store.Open(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = s.Close() })
	now := "2026-11-20T10:00:00Z"

	// Generate noisy PNG data (realistic incompressible image payload ~1.5 MiB each).
	rng := rand.New(rand.NewPCG(42, 99))
	img := image.NewRGBA(image.Rect(0, 0, 768, 768))
	for y := 0; y < 768; y++ {
		for x := 0; x < 768; x++ {
			v := rng.Uint32()
			img.SetRGBA(x, y, color.RGBA{R: byte(v), G: byte(v >> 8), B: byte(v >> 16), A: 255})
		}
	}
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		b.Fatal(err)
	}
	pngBytes := pngBuf.Bytes()
	pngHash := sha256.Sum256(pngBytes)
	pngHashHex := hex.EncodeToString(pngHash[:])

	err = s.Exclusive(context.Background(), func(db *sql.DB) error {
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if _, err := tx.Exec(`INSERT INTO projects(id,name,icon,description,archived,created_at,updated_at,deleted_at) VALUES('p1','Bench','folder','desc',0,?,?,NULL)`, now, now); err != nil {
			return err
		}
		for i := 0; i < taskCount; i++ {
			tid := fmt.Sprintf("t-%04d", i)
			if _, err := tx.Exec(`INSERT INTO tasks(id,project_id,title,description,status,priority,tags,subtasks,due_date,position,created_at,updated_at,completed_at,deleted_at) VALUES(?,'p1','Task title','Markdown body','planned','medium','[]','[]','2026-12-01',?,?,?,NULL,NULL)`, tid, i, now, now); err != nil {
				return err
			}
		}
		for i := 0; i < pngCount; i++ {
			name := fmt.Sprintf("img-%02d", i)
			if err := os.WriteFile(filepath.Join(s.AttachmentsDir(), name), pngBytes, 0600); err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO attachments(id,task_id,name,storage_name,media_type,size,sha256,created_at) VALUES(?,'t-0000',?,?, 'image/png', ?, ?, ?)`,
				fmt.Sprintf("a-%02d", i), fmt.Sprintf("photo-%02d.png", i), name, len(pngBytes), pngHashHex, now); err != nil {
				return err
			}
		}
		return tx.Commit()
	})
	if err != nil {
		b.Fatal(err)
	}
	return s
}

// Benchmarks full backup Export with 500 tasks and 8 noisy PNG attachments (~14 MiB).
func BenchmarkBackupExportWithPNGAttachments(b *testing.B) {
	s := seedBackupBenchStore(b, 500, 8)
	svc := New(s, Options{Now: func() time.Time { return time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC) }})
	outDir := b.TempDir()
	ctx := context.Background()
	b.ReportAllocs()
	b.ResetTimer()
	i := 0
	for b.Loop() {
		dest := filepath.Join(outDir, fmt.Sprintf("backup-%d.zip", i))
		i++
		if err := svc.Export(ctx, dest); err != nil {
			b.Fatal(err)
		}
		_ = os.Remove(dest)
	}
}

// Benchmarks backup database validation (validateValues) across 1000 tasks.
func BenchmarkBackupValidateDB(b *testing.B) {
	s := seedBackupBenchStore(b, 1000, 0)
	ctx := context.Background()
	var expected []schemaObject
	snap := filepath.Join(b.TempDir(), "snap.sqlite")
	if err := s.Exclusive(ctx, func(db *sql.DB) error {
		var err error
		expected, err = schema(ctx, db)
		if err != nil {
			return err
		}
		_, err = db.ExecContext(ctx, "VACUUM INTO ?", snap)
		return err
	}); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if _, err := validateDB(ctx, snap, expected); err != nil {
			b.Fatal(err)
		}
	}
}
