package frontend

import (
	"context"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"aion/backend/model"
	"aion/backend/projects"

	"github.com/egoist/mygo/ui"
)

func saveProjNavFrameIfRequested(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	dir := os.Getenv("AION_SAVE_PROJ_NAV_DIR")
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", dir, err)
	}
	f, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		t.Fatalf("create %s: %v", name, err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatalf("encode %s: %v", name, err)
	}
}

// Clicking a project card flies the shared project title and All Projects back affordance into the board header, and returning reverses the flight and restores card focus.
func TestProjectsListToBoardSharedElementNavigation(t *testing.T) {
	app, wb, tt := openMotionTestWorkbench(t, false)
	ctx := context.Background()
	p1, err := app.Projects.CreateProject(ctx, projects.ProjectInput{
		Name:        "核心引擎重构",
		Description: "短标题项目",
	})
	if err != nil {
		t.Fatal(err)
	}
	p2, err := app.Projects.CreateProject(ctx, projects.ProjectInput{
		Name:        "跨平台桌面端连续性体验与渲染管线长期演进计划",
		Description: "用于验证长标题与末项飞行轨迹",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.Projects.CreateTask(ctx, p2.ID, projects.TaskInput{Title: "示例任务", Status: model.InProgress}); err != nil {
		t.Fatal(err)
	}
	wb.ReloadProjects()
	wb.NavigateTo(NavAllProjects)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)

	cardTitleStart, ok := tt.Find(p2.Name)
	if !ok {
		t.Fatalf("expected project card title %q visible", p2.Name)
	}
	pageTitleStart, ok := tt.Find("所有项目")
	if !ok {
		t.Fatal("expected 所有项目 page title visible")
	}

	// Forward: All Projects -> Project Board.
	if err := tt.Click("项目卡片 " + p2.Name); err != nil {
		t.Fatalf("click project card: %v", err)
	}
	if wb.navPage != NavProjectBoard || wb.activeProjectID != p2.ID {
		t.Fatalf("expected board for p2, page=%v active=%s", wb.navPage, wb.activeProjectID)
	}

	tt.Advance(70 * time.Millisecond)
	saveProjNavFrameIfRequested(t, tt, "01_list_to_board_mid_light.png")
	boardTitleMid, ok := tt.Find(p2.Name)
	if !ok {
		t.Fatal("expected active board project title visible mid-flight")
	}
	backBtnMid, ok := tt.Find("所有项目")
	if !ok {
		t.Fatal("expected 所有项目 back button visible mid-flight")
	}

	tt.Advance(240 * time.Millisecond)
	saveProjNavFrameIfRequested(t, tt, "02_list_to_board_settled_light.png")
	boardTitleEnd, _ := tt.Find(p2.Name)
	backBtnEnd, _ := tt.Find("所有项目")

	// The project card sits well below the board header pill, so mid-flight Y must lie strictly between start and settled Y.
	if !(cardTitleStart.Y > boardTitleEnd.Y+40) {
		t.Fatalf("expected card title below board pill: card=%.1f board=%.1f", cardTitleStart.Y, boardTitleEnd.Y)
	}
	if !(boardTitleMid.Y < cardTitleStart.Y-2 && boardTitleMid.Y > boardTitleEnd.Y+2) {
		t.Fatalf("expected project title flying smoothly from %.1f to %.1f, got mid=%.1f", cardTitleStart.Y, boardTitleEnd.Y, boardTitleMid.Y)
	}
	if !(pageTitleStart.X > backBtnEnd.X+20 || pageTitleStart.Y > backBtnEnd.Y+10) {
		t.Fatalf("expected page title distinct from back button: start=%+v end=%+v", pageTitleStart, backBtnEnd)
	}
	if math.Abs(float64(backBtnMid.X-backBtnEnd.X)) < 1 && math.Abs(float64(backBtnMid.Y-backBtnEnd.Y)) < 1 {
		t.Fatalf("expected back affordance flying from %+v to %+v, mid=%+v", pageTitleStart, backBtnEnd, backBtnMid)
	}

	// Backward: click 所有项目 back button -> reverses flight and restores keyboard focus to p2's card.
	if err := tt.Click("所有项目"); err != nil {
		t.Fatalf("click back to all projects: %v", err)
	}
	if wb.navPage != NavAllProjects {
		t.Fatalf("expected NavAllProjects, got %v", wb.navPage)
	}
	if !tt.Focused("项目卡片 " + p2.Name) {
		t.Fatalf("expected focus restored to project card %q after returning from board", p2.Name)
	}

	tt.Advance(70 * time.Millisecond)
	saveProjNavFrameIfRequested(t, tt, "03_board_to_list_mid_light.png")
	cardTitleBackMid, _ := tt.Find(p2.Name)
	if !(cardTitleBackMid.Y > boardTitleEnd.Y+2 && cardTitleBackMid.Y < cardTitleStart.Y-2) {
		t.Fatalf("expected project title flying back down between %.1f and %.1f, got %.1f", boardTitleEnd.Y, cardTitleStart.Y, cardTitleBackMid.Y)
	}

	// Mid-flight rapid re-enter via keyboard Enter on focused project card works cleanly.
	tt.Key(0, ui.KeyEnter)
	if wb.navPage != NavProjectBoard || wb.activeProjectID != p2.ID {
		t.Fatalf("expected keyboard Enter on focused card to reopen board, page=%v id=%s", wb.navPage, wb.activeProjectID)
	}
	tt.SetDark(true)
	tt.Advance(80 * time.Millisecond)
	saveProjNavFrameIfRequested(t, tt, "04_list_to_board_mid_dark.png")
	tt.Advance(240 * time.Millisecond)

	// Return to list, archive p1, and verify p2 smoothly slides up into p1's slot.
	if err := tt.Click("所有项目"); err != nil {
		t.Fatalf("click back to all projects (dark): %v", err)
	}
	tt.Advance(300 * time.Millisecond)
	p1Before, _ := tt.Find("项目卡片 " + p1.Name)
	p2Before, _ := tt.Find("项目卡片 " + p2.Name)
	if !(p2Before.Y > p1Before.Y+20) {
		t.Fatalf("expected p2 below p1: p1=%.1f p2=%.1f", p1Before.Y, p2Before.Y)
	}
	if err := tt.Click("归档项目 " + p1.Name); err != nil {
		t.Fatalf("archive p1: %v", err)
	}
	wb.WaitForTasks()
	tt.Frame()
	tt.Advance(80 * time.Millisecond)
	p2Mid, _ := tt.Find("项目卡片 " + p2.Name)
	if !(p2Mid.Y < p2Before.Y-1 && p2Mid.Y > p1Before.Y+1) {
		t.Fatalf("expected p2 gliding upward after archiving p1 between %.1f and %.1f, got %.1f", p1Before.Y, p2Before.Y, p2Mid.Y)
	}
	tt.Advance(200 * time.Millisecond)
	p2End, _ := tt.Find("项目卡片 " + p2.Name)
	if math.Abs(float64(p2End.Y-p1Before.Y)) > 1 {
		t.Fatalf("expected p2 settled at p1's slot %.1f, got %.1f", p1Before.Y, p2End.Y)
	}
}

// Under ReduceMotion, All Projects <-> Project Board navigation disables shared-element flight and lands at destination coordinates immediately.
func TestProjectsListToBoardReducedMotionNoFlight(t *testing.T) {
	app, wb, tt := openMotionTestWorkbench(t, true)
	ctx := context.Background()
	p, err := app.Projects.CreateProject(ctx, projects.ProjectInput{Name: "减弱动态项目"})
	if err != nil {
		t.Fatal(err)
	}
	wb.ReloadProjects()
	wb.NavigateTo(NavAllProjects)
	tt.Frame()
	tt.Advance(200 * time.Millisecond)

	if err := tt.Click("项目卡片 " + p.Name); err != nil {
		t.Fatalf("click project card under ReduceMotion: %v", err)
	}
	titleAt0, ok := tt.Find(p.Name)
	if !ok {
		t.Fatal("expected board project title visible at t=0 under ReduceMotion")
	}
	tt.Advance(200 * time.Millisecond)
	titleSettled, _ := tt.Find(p.Name)
	if math.Abs(float64(titleAt0.X-titleSettled.X)) > 0.5 || math.Abs(float64(titleAt0.Y-titleSettled.Y)) > 0.5 {
		t.Fatalf("expected zero shared-element flight under ReduceMotion: t0=%+v settled=%+v", titleAt0, titleSettled)
	}
}
