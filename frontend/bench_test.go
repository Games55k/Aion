package frontend

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"aion/backend"
	"aion/backend/jobapplications"
	"aion/backend/model"
	"aion/backend/projects"

	"github.com/egoist/mygo/ui"
)

func openBenchWorkbench(b *testing.B, projectCount, tasksPerProject, jobCount int) (*backend.App, *Workbench, *ui.Tester) {
	b.Helper()
	now := time.Date(2026, 11, 25, 10, 0, 0, 0, time.Local)
	ctx := context.Background()
	app, err := backend.Open(ctx, backend.Options{
		DataDir:          b.TempDir(),
		DisableScheduler: true,
		Now:              func() time.Time { return now },
	})
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = app.Close() })

	statuses := []model.Status{model.Planned, model.InProgress, model.Done}
	priorities := []model.Priority{model.NoPriority, model.Low, model.Medium, model.High, model.Urgent}
	for p := 0; p < projectCount; p++ {
		proj, err := app.Projects.CreateProject(ctx, projects.ProjectInput{
			Name:        fmt.Sprintf("Project %02d", p),
			Icon:        "code",
			Description: "Benchmark project",
		})
		if err != nil {
			b.Fatal(err)
		}
		for i := 0; i < tasksPerProject; i++ {
			due := ""
			if i%4 == 0 {
				due = "2026-11-28"
			} else if i%7 == 0 {
				due = "2026-11-20"
			}
			_, err := app.Projects.CreateTask(ctx, proj.ID, projects.TaskInput{
				Title:       fmt.Sprintf("Task %d-%03d Ship performance update", p, i),
				Description: "Markdown description with details for benchmark search",
				Status:      statuses[i%3],
				Priority:    priorities[i%5],
				Tags:        []string{"perf", fmt.Sprintf("tag-%d", i%6)},
				Subtasks:    []model.Subtask{{Title: "Step 1", Done: true}, {Title: "Step 2"}},
				DueDate:     due,
			})
			if err != nil {
				b.Fatal(err)
			}
		}
	}

	stages := model.AllJobStages()
	for i := 0; i < jobCount; i++ {
		_, err := app.JobApplications.Create(ctx, jobapplications.CreateInput{
			CompanyName:    fmt.Sprintf("Acme Corp %03d", i),
			PositionName:   fmt.Sprintf("Staff Engineer %d", i%12),
			AppliedDate:    fmt.Sprintf("2026-11-%02d", (i%25)+1),
			Stage:          stages[i%len(stages)],
			ApplicationURL: fmt.Sprintf("https://acme-%d.example.com/jobs/%d", i%25, i),
			Channel:        "官网",
			Notes:          "First round went well\nWaiting for feedback",
		})
		if err != nil {
			b.Fatal(err)
		}
	}

	wb := New(app, Host{Now: func() time.Time { return now }})
	tt := ui.NewTesterWith(wb.View, 1320, 840, ui.TesterOptions{
		Preferences: ui.Preferences{ReduceMotion: true},
	})
	tt.Frame()
	return app, wb, tt
}

// Benchmarks per-frame UI layout/render pass on the Kanban board with 120 cards.
func BenchmarkUIFrameBoard120Tasks(b *testing.B) {
	_, wb, tt := openBenchWorkbench(b, 3, 120, 20)
	wb.NavigateTo(NavProjectBoard)
	tt.Frame()
	tt.Advance(2 * time.Second)
	tt.Frame()
	if tt.FramePending() {
		b.Log("WARNING: Board view still has FramePending after 2s!")
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		tt.Frame()
	}
}

// Benchmarks per-frame UI pass on the Focus ("今天") view with 300 tasks and 200 jobs.
func BenchmarkUIFrameFocusView(b *testing.B) {
	_, wb, tt := openBenchWorkbench(b, 3, 100, 200)
	wb.NavigateTo(NavFocus)
	tt.Frame()
	tt.Advance(2 * time.Second)
	tt.Frame()
	if tt.FramePending() {
		b.Log("WARNING: Focus view still has FramePending after 2s!")
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		tt.Frame()
	}
}

// Benchmarks per-frame UI pass on the Jobs table view with 200 job applications.
func BenchmarkUIFrameJobsView(b *testing.B) {
	_, wb, tt := openBenchWorkbench(b, 1, 20, 200)
	wb.NavigateTo(NavJobAll)
	tt.Frame()
	tt.Advance(2 * time.Second)
	tt.Frame()
	if tt.FramePending() {
		b.Log("WARNING: Jobs view still has FramePending after 2s!")
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		tt.Frame()
	}
}

// Benchmarks Command Palette item building and per-frame rendering while open across 300 tasks + 200 jobs.
func BenchmarkUIFrameCommandPaletteOpen(b *testing.B) {
	_, wb, tt := openBenchWorkbench(b, 3, 100, 200)
	wb.OpenCommandPalette()
	wb.cmdPaletteQuery = "perf"
	tt.Frame()
	tt.Advance(2 * time.Second)
	tt.Frame()
	if tt.FramePending() {
		b.Log("WARNING: CommandPalette still has FramePending after 2s!")
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		tt.Frame()
	}
}

// Benchmarks computeFocusTasks + focusActiveJobs + focusBadgeCount directly (hot per-frame pure Go logic).
func BenchmarkFocusViewDerivedLogic(b *testing.B) {
	_, wb, _ := openBenchWorkbench(b, 5, 100, 300)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		_ = wb.focusBadgeCount()
		_ = wb.computeFocusTasks()
		_ = wb.focusActiveJobs()
	}
}

// Benchmarks buildCommandPaletteItems directly on repeated frames with same query.
func BenchmarkCommandPaletteItemsSameQuery(b *testing.B) {
	_, wb, _ := openBenchWorkbench(b, 5, 100, 300)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		items := wb.buildCommandPaletteItems("engineer")
		if len(items) == 0 {
			b.Fatal("expected palette items")
		}
	}
}

// Benchmarks icon lookup overhead across a typical frame's icon calls.
func BenchmarkIconLookupHotPath(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		_ = iconChevronDown()
		_ = iconCalendar()
		_ = iconSquareCheckBig()
		_ = iconPaperclip()
		_ = iconSquarePen()
		_ = iconCircleDashed()
		_ = iconTimer()
		_ = iconCircleCheck()
		_ = iconArrowUp()
		_ = iconArrowDown()
		_ = iconTrash2()
	}
}

// Benchmarks tagColorsFor color resolution on non-status named colors.
func BenchmarkTagColorsFor(b *testing.B) {
	tk := lightPalette()
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		_ = tagColorsFor(tk, tagGray, tagFilled)
		_ = tagColorsFor(tk, tagBlue, tagOutlined)
		_ = tagColorsFor(tk, tagGreen, tagFilled)
		_ = tagColorsFor(tk, tagCyan, tagFilled)
	}
}

// Benchmarks unitSettle spring initialization cost.
func BenchmarkUnitSettle(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		_ = unitSettle(0.7, 0.003)
	}
}

// Benchmarks ReloadAll startup cost with 5 projects, 250 tasks, and 100 jobs.
func BenchmarkWorkbenchReloadAll(b *testing.B) {
	_, wb, _ := openBenchWorkbench(b, 5, 50, 100)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		wb.ReloadAll()
	}
}

// Benchmarks disk favicon cache hit when 256 cached icons exist on disk.
func BenchmarkFaviconDiskCacheHit256(b *testing.B) {
	dir := b.TempDir()
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	img := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 10, G: 132, B: 255, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		b.Fatal(err)
	}
	data := buf.Bytes()
	var target string
	for i := 0; i < maxFaviconDiskEntries; i++ {
		p := filepath.Join(dir, fmt.Sprintf("%032x.png", i))
		if err := os.WriteFile(p, data, 0o600); err != nil {
			b.Fatal(err)
		}
		if i == 100 {
			target = p
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if _, err := loadFaviconDiskCache(target, now); err != nil {
			b.Fatal(err)
		}
	}
}

// Benchmarks decoding an already-bounded 800x600 PNG attachment preview.
func BenchmarkDecodeAttachmentPreview800x600(b *testing.B) {
	src := image.NewRGBA(image.Rect(0, 0, 800, 600))
	for y := 0; y < 600; y++ {
		for x := 0; x < 800; x++ {
			src.SetRGBA(x, y, color.RGBA{R: byte(x), G: byte(y), B: 120, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		b.Fatal(err)
	}
	raw := buf.Bytes()
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if _, err := decodeAttachmentPreview(bytes.NewReader(raw)); err != nil {
			b.Fatal(err)
		}
	}
}
