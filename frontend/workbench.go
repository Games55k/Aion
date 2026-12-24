package frontend

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"aion/backend"
	"aion/backend/backup"
	"aion/backend/jobapplications"
	"aion/backend/model"
	"aion/backend/projects"

	"github.com/egoist/mygo/ui"
)

const (
	ThemeSystem           = "system"
	ThemeLight            = "light"
	ThemeDark             = "dark"
	defaultReleasesURL    = "https://github.com/Games55k/Aion/releases"
	defaultIssuesURL      = "https://github.com/Games55k/Aion/issues"
	themePreference       = "theme"
	backupPreference      = "backup"
	updateCheckPreference = "update_check"
	modulesPreference     = "modules"
)

type NavPage string

const (
	NavFocus            NavPage = "focus"
	NavAllProjects      NavPage = "all_projects"
	NavProjectBoard     NavPage = "project_board"
	NavArchivedProjects NavPage = "archived_projects"
	NavJobAll           NavPage = "job_all"
	NavJobActive        NavPage = "job_active"
	NavJobOffer         NavPage = "job_offer"
	NavJobClosed        NavPage = "job_closed"
	NavTrash            NavPage = "trash"
	NavSettings         NavPage = "settings"
)

func isProjectNavPage(p NavPage) bool {
	return p == NavAllProjects || p == NavProjectBoard || p == NavArchivedProjects
}

// scrollsUnderTopbar reports whether page p is one scroll that runs under
// the floating topbar.
func scrollsUnderTopbar(p NavPage) bool {
	switch p {
	case NavFocus, NavAllProjects, NavArchivedProjects, NavTrash, NavSettings:
		return true
	}
	return false
}

func isJobNavPage(p NavPage) bool {
	return p == NavJobAll || p == NavJobActive || p == NavJobOffer || p == NavJobClosed
}

type UpdateStatus string

const (
	UpdateIdle        UpdateStatus = ""
	UpdateChecking    UpdateStatus = "checking"
	UpdateAvailable   UpdateStatus = "available"
	UpdateUpToDate    UpdateStatus = "up_to_date"
	UpdateDownloading UpdateStatus = "downloading"
	UpdateInstalling  UpdateStatus = "installing"
	UpdateReady       UpdateStatus = "ready"
	UpdateError       UpdateStatus = "error"
)

type UpdateCapability struct {
	Version, AvailableVersion, AvailableNotes, InstalledVersion string
	Status                                                      UpdateStatus
	DownloadedBytes, TotalBytes                                 int64
	LastError, ReleasesURL                                      string
	LastCheck                                                   time.Time
	IsDev, CanSelfUpdate                                        bool
}

type ExternalChange struct {
	Scope, ProjectID, TaskID, JobID string
}

type Host struct {
	PickOpenFiles          func(title string, multiple bool, extensions ...string) ([]string, error)
	PickDirectory          func(title, defaultPath string) (string, error)
	PickSaveFile           func(title, defaultName string, extensions ...string) (string, error)
	OpenPath               func(path string) error
	AttachmentOpenCopy     bool
	RevealPath             func(path string) error
	OpenURL                func(url string) error
	SetTheme               func(theme string)
	UpdateInfo             UpdateCapability
	MCPInfo                MCPCapability
	CheckForUpdates        func()
	InstallUpdate          func()
	CancelUpdate           func()
	SkipUpdateVersion      func(version string)
	RelaunchToUpdate       func()
	SetUpdateCheckPolicy   func(policy backend.UpdateCheckPolicy)
	ProbeLocalIntegrations func(info MCPCapability) []IntegrationState
	ApplyLocalIntegration  func(target IntegrationTarget, info MCPCapability) (IntegrationState, error)
	LoadFavicon            func(ctx context.Context, rawURL string) (*ui.Bitmap, error)
	Now                    func() time.Time
	Dispatch               func(fn func())
	SkipAutoOnboarding     bool
}

type ProjectSummary struct{ Total, Planned, InProgress, Done int }
type DragTaskPayload struct {
	TaskID     string
	FromStatus model.Status
}

func IsImageAttachment(att model.Attachment) bool {
	return strings.HasPrefix(strings.ToLower(att.MediaType), "image/")
}

type projectModalState struct {
	projectModalOpen, projectModalSelectName               bool
	projectModalAnchor                                     ui.Rect
	projectModalEditID, projectModalName, projectModalDesc string
	projectModalIcon, projectModalErr                      string
}

type taskModalState struct {
	taskModalOpen                                                     bool
	taskModalStatus, taskModalPriority, taskModalTitle, taskModalDesc string
	taskModalTags, taskModalErr, taskModalProjectName                 string
	taskModalDueDate                                                  time.Time
	taskModalOpenEpoch                                                uint64
}

type jobCreateState struct {
	jobCreateOpen                                                bool
	jobCreateCompany, jobCreatePosition, jobCreateStage          string
	jobCreateURL, jobCreateChannel, jobCreateNotes, jobCreateErr string
	jobCreateAppliedDate                                         time.Time
}

type jobCloseState struct {
	jobCloseOpen, jobCloseConfirmOffer, jobReopenOpen           bool
	jobCloseAppID, jobCloseOutcome, jobCloseReason, jobCloseErr string
	jobReopenAppID, jobReopenNote                               string
}

type trashModalState struct {
	trashSearch, trashKindFilter                              string
	trashItems                                                []model.TrashItem
	trashParentErrModalOpen, confirmPermDeleteOpen            bool
	confirmClearTrashOpen                                     bool
	trashOrphanTask, trashOrphanParent, confirmPermDeleteItem *model.TrashItem
}

type cmdPaletteState struct {
	cmdPaletteOpen, cmdPaletteNeedFocus            bool
	cmdPaletteFromKeyboard, cmdPaletteRestoreFocus bool
	cmdPaletteQuery                                string
	cmdPaletteIndex                                int
}

type jobListState struct {
	jobApps, filteredJobApps       []model.JobApplication
	jobStats                       model.JobApplicationStats
	jobSearchQuery, jobStageFilter string
	jobOutcomeFilter               string
	jobAppliedDateFilter           time.Time
	jobSortBy                      jobapplications.JobSort
	jobPage, jobPageSize           int
	jobTableScroll                 ui.ScrollState
}

type taskDetailState struct {
	selectedTaskID                      string
	detailTask                          *model.Task
	detailTaskEpoch                     uint64
	detailAttachments                   []model.Attachment
	detailExpanded                      bool
	editTitle, editStatus, editPriority string
	editDueDate                         time.Time
	editTags                            []string
	newTagInput, editDescription        string
	mdMode                              int
	editSubtasks                        []model.Subtask
	newSubtaskTitle, editingSubtaskID   string
	editingSubtaskTitle                 string
	saveState, saveErr                  string
	lastSavedAt                         time.Time
	dirty                               bool
}

type jobDetailState struct {
	selectedJobID                                      string
	detailJob                                          *model.JobApplication
	detailJobEpoch                                     uint64
	detailJobEvents                                    []model.JobApplicationEvent
	jobDetailOpen                                      bool
	editJobCompany, editJobPosition, editJobURL        string
	editJobChannel, editJobNotes, editJobClosureReason string
	editJobAppliedDate                                 time.Time
	editJobReasonDirty, jobDirty                       bool
	jobSaveState, jobSaveErr                           string
	jobLastSavedAt                                     time.Time
	jobNoteInput, jobNoteErr                           string
	jobNoteDate                                        time.Time
	jobBackfillStage, jobBackfillNote, jobBackfillErr  string
	jobBackfillDate                                    time.Time
	jobTimelineDesc, jobBackfillExpanded               bool
	editingJobEventID, editingJobEventNote             string
}

type Workbench struct {
	app  *backend.App
	host Host

	mu                      sync.Mutex
	lastAsyncErr, busyLabel string
	busy, restoring         bool
	busyCancel              context.CancelFunc
	dataEpoch               uint64
	taskWG                  sync.WaitGroup

	topMenuOpen, projectsFocusBoard                   bool
	navigationKeyboard                                bool
	focusFilter, activeModule, activeProjectID        string
	modules                                           []backend.ModuleDescriptor
	hiddenModules                                     map[string]bool
	navPage, lastProjectPage, lastJobPage             NavPage
	contentTopInset                                   float32 // space the floating topbar covers at the top of the page's scroll
	focusTasks                                        []model.Task
	projectsRestoreFocusID                            string
	taskFlight                                        taskDetailFlight
	taskDetailFocusTitle, jobDetailFocusFirst         bool
	taskDetailRestoreFocusID, jobDetailRestoreFocusID string

	jobListState
	jobCreateState
	jobCloseState
	jobDetailState

	activeProjects, archivedProjects           []model.Project
	projectSummaries                           map[string]ProjectSummary
	projectNames, faviconURLKeys               map[string]string
	boardTasks, filteredTasks                  []model.Task
	filteredByStatus                           [3][]model.Task
	paletteArchivedTasks                       []model.Task
	taskAttachments                            map[string][]model.Attachment
	searchQuery, priorityFilter, dueDateFilter string
	boardAutoSortPriority                      bool
	tagFilters, allBoardTags                   []string
	quickTaskTitles                            map[model.Status]string

	taskDetailState

	attachmentPaths                 map[string]string
	attachmentMissing, bitmapFailed map[string]bool
	bitmapCache                     map[string]*ui.Bitmap
	bitmapOrder, faviconOrder       []string
	bitmapLoading                   bool
	bitmapLoader                    func(string) (*ui.Bitmap, error)
	faviconCache                    map[string]faviconEntry
	faviconLoading                  map[string]bool

	projectModalState
	taskModalState
	trashModalState
	cmdPaletteState

	onboarding     backend.OnboardingState
	tourActive     bool
	tourStep       int
	tourReturnPage NavPage
	tourUsingDemo  bool
	tourOpenEpoch  uint64
	tourTargets    map[string]ui.Rect

	shortcuts           map[string]string
	recordingShortcutID string
	shortcutEditErr     string
	topbarHintTargets   map[string]ui.Rect

	themeSetting, backupDirInput                 string
	themeSegmentIdx                              int
	themeSweep                                   themeSweepState
	backupEnabled, backupHistoryExpanded         bool
	backupIntervalSelect, backupKeepSelect       string
	backupStatus                                 backup.AutoStatus
	managedBackups                               []backup.ManagedBackup
	lastExportedZipPath, backupExportErr         string
	attachmentExportErr, attachmentOpenErr       string
	attachmentOpenTaskID, attachmentExportTaskID string
	lastRestoreResult                            *backup.RestoreResult
	lastRestoreError, pendingRestoreZip          string
	confirmRestoreOpen, integrationProbing       bool
	updateInfo                                   UpdateCapability
	mcpInfo                                      MCPCapability
	integrationStates                            map[IntegrationTarget]IntegrationState
	integrationApplying                          map[IntegrationTarget]bool
	integrationTargetVer                         map[IntegrationTarget]uint64
	integrationProbeSeq                          uint64
	integrationFeedback                          *integrationFeedback
	updateCheckEnabled                           bool
	updateCheckIntervalSelect                    string
	updateModalOpen, updateModalFromBadge        bool
	updateModalRestoreFocus                      bool
	settingErrors                                map[string]string
}

func New(app *backend.App, host Host) *Workbench {
	w := &Workbench{
		app: app, host: host,
		settingErrors: map[string]string{}, integrationStates: map[IntegrationTarget]IntegrationState{},
		integrationApplying: map[IntegrationTarget]bool{}, integrationTargetVer: map[IntegrationTarget]uint64{},
		activeModule: "projects", hiddenModules: map[string]bool{},
		navPage: NavAllProjects, lastProjectPage: NavAllProjects, lastJobPage: NavJobAll,
		projectSummaries: map[string]ProjectSummary{}, projectNames: map[string]string{},
		taskAttachments: map[string][]model.Attachment{}, quickTaskTitles: map[model.Status]string{},
		attachmentPaths: map[string]string{}, attachmentMissing: map[string]bool{},
		bitmapCache: map[string]*ui.Bitmap{}, bitmapFailed: map[string]bool{},
		faviconCache: map[string]faviconEntry{}, faviconLoading: map[string]bool{},
		taskDetailState: taskDetailState{saveState: "saved"},
		jobDetailState:  jobDetailState{jobSaveState: "saved", jobBackfillStage: string(model.JobStageInterview1), jobTimelineDesc: true},
		jobListState:    jobListState{jobSortBy: jobapplications.SortAppliedDesc, jobPageSize: 20},
		themeSetting:    ThemeSystem, updateInfo: host.UpdateInfo, mcpInfo: host.MCPInfo,
		updateCheckEnabled: true, updateCheckIntervalSelect: "24h",
		shortcuts: backend.DefaultShortcuts(), topbarHintTargets: map[string]ui.Rect{},
	}
	w.host.Dispatch = nil
	w.ReloadAll()
	if len(w.activeProjects) > 0 {
		w.SelectProject(w.activeProjects[0].ID)
	}
	if !host.SkipAutoOnboarding && !w.onboarding.Dismissed {
		if len(w.activeProjects) == 0 {
			w.navPage = NavFocus
		}
		w.StartTour()
	}
	w.host = host
	return w
}

func lockedGet[T any](mu *sync.Mutex, p *T) T { mu.Lock(); defer mu.Unlock(); return *p }
func lockedSet[T any](mu *sync.Mutex, p *T, v T) {
	mu.Lock()
	*p = v
	mu.Unlock()
}
func callOpt(fn func()) {
	if fn != nil {
		fn()
	}
}

func (w *Workbench) hostSnapshot() Host                     { return lockedGet(&w.mu, &w.host) }
func (w *Workbench) UpdateCapability() UpdateCapability     { return lockedGet(&w.mu, &w.updateInfo) }
func (w *Workbench) SetUpdateCapability(u UpdateCapability) { lockedSet(&w.mu, &w.updateInfo, u) }
func (w *Workbench) IsBusy() bool                           { return lockedGet(&w.mu, &w.busy) }
func (w *Workbench) BusyLabel() string                      { return lockedGet(&w.mu, &w.busyLabel) }
func (w *Workbench) currentDataEpoch() uint64               { return lockedGet(&w.mu, &w.dataEpoch) }
func (w *Workbench) LastAsyncError() string                 { return lockedGet(&w.mu, &w.lastAsyncErr) }
func (w *Workbench) WaitForTasks()                          { w.taskWG.Wait() }
func (w *Workbench) IsRestoring() bool                      { w.mu.Lock(); defer w.mu.Unlock(); return w.restoring }
func (w *Workbench) setRestoring(v bool)                    { w.mu.Lock(); w.restoring = v; w.mu.Unlock() }
func (w *Workbench) OpenUpdateModal()                       { w.updateModalOpen = true }
func (w *Workbench) UpdateModalOpen() bool                  { return w.updateModalOpen }
func (w *Workbench) CheckForUpdatesAndShow()                { w.OpenUpdateModal(); w.CheckForUpdates() }
func (w *Workbench) InstallUpdate()                         { callOpt(w.hostSnapshot().InstallUpdate) }
func (w *Workbench) CancelUpdate()                          { callOpt(w.hostSnapshot().CancelUpdate) }
func (w *Workbench) RelaunchToUpdate()                      { callOpt(w.hostSnapshot().RelaunchToUpdate) }
func (w *Workbench) CancelBusyTask()                        { callOpt(lockedGet(&w.mu, &w.busyCancel)) }
func (w *Workbench) OpenFeedbackPage()                      { w.openURL(w.IssuesURL()) }
func (w *Workbench) OpenReleasesPage()                      { w.openURL(w.ReleasesURL()) }
func (w *Workbench) ReleasesURL() string {
	return textOr(strings.TrimSpace(w.UpdateCapability().ReleasesURL), defaultReleasesURL)
}
func (w *Workbench) openURL(u string) {
	if fn := w.hostSnapshot().OpenURL; fn != nil {
		_ = fn(u)
	}
}
func (w *Workbench) SetHost(host Host) {
	w.mu.Lock()
	w.host, w.updateInfo, w.mcpInfo = host, host.UpdateInfo, host.MCPInfo
	w.mu.Unlock()
}
func (w *Workbench) SkipUpdateVersion(v string) {
	w.CloseUpdateModal()
	if fn := w.hostSnapshot().SkipUpdateVersion; fn != nil {
		fn(v)
	}
}
func (w *Workbench) bumpDataEpoch() uint64 {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.dataEpoch++
	return w.dataEpoch
}
func (w *Workbench) runDialog(pick func() func()) {
	w.runAsyncTask("正在打开文件选择器...", func(context.Context) func() { return pick() })
}

func (w *Workbench) IssuesURL() string {
	if base, ok := strings.CutSuffix(strings.TrimRight(w.ReleasesURL(), "/"), "/releases"); ok && base != "" {
		return base + "/issues"
	}
	return defaultIssuesURL
}

func (w *Workbench) CloseUpdateModal() {
	if w.updateModalOpen && w.updateModalFromBadge {
		w.updateModalRestoreFocus = true
	}
	w.updateModalOpen, w.updateModalFromBadge = false, false
}

func (w *Workbench) CheckForUpdates() {
	w.mu.Lock()
	check := w.host.CheckForUpdates
	if check != nil && w.updateInfo.CanSelfUpdate && !w.updateInfo.IsDev && w.updateInfo.InstalledVersion == "" &&
		w.updateInfo.Status != UpdateDownloading && w.updateInfo.Status != UpdateInstalling && w.updateInfo.Status != UpdateReady {
		w.updateInfo.Status, w.updateInfo.LastError = UpdateChecking, ""
	}
	w.mu.Unlock()
	callOpt(check)
}

func (w *Workbench) now() time.Time { return pick(w.host.Now != nil, w.host.Now, time.Now)() }

func (w *Workbench) RecordAsyncError(err error) {
	if err != nil {
		lockedSet(&w.mu, &w.lastAsyncErr, err.Error())
	}
}

func (w *Workbench) setSettingError(key string, err error) {
	if err == nil {
		delete(w.settingErrors, key)
	} else {
		w.settingErrors[key] = err.Error()
	}
}

func operationError(err error) string {
	return pick(err == nil || errors.Is(err, context.Canceled), "", fmt.Sprint(err))
}

func (w *Workbench) hasSettingErrors() bool {
	for _, msg := range w.settingErrors {
		if msg != "" {
			return true
		}
	}
	return false
}

func (w *Workbench) renderSettingErrors(c *ui.Context) {
	uiCol(c.Key("setting-errors"), 8, func() {
		for _, pref := range []struct{ key, title string }{
			{themePreference, "外观设置失败"}, {backupPreference, "备份设置失败"},
			{updateCheckPreference, "更新检查设置失败"}, {modulesPreference, "模块显示设置失败"},
		} {
			if msg := w.settingErrors[pref.key]; msg != "" {
				uiAlert(c.Key("setting-error-"+pref.key), pref.title, alertProps{Type: alertError, Description: msg})
			}
		}
	}).Shrink(0)
}

func (w *Workbench) runAsyncTask(label string, bg func(ctx context.Context) func()) bool {
	if w.host.Dispatch == nil {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		callOpt(bg(ctx))
		return true
	}
	w.mu.Lock()
	if w.busy {
		w.mu.Unlock()
		return false
	}
	ctx, cancel := context.WithCancel(context.Background())
	w.busy, w.busyLabel, w.busyCancel = true, label, cancel
	dispatch := w.host.Dispatch
	w.mu.Unlock()
	w.taskWG.Go(func() {
		apply := bg(ctx)
		dispatch(func() {
			w.mu.Lock()
			w.busy, w.busyLabel, w.busyCancel = false, "", nil
			w.mu.Unlock()
			cancel()
			callOpt(apply)
		})
	})
	return true
}

func (w *Workbench) flushErrorDetail(err error) string {
	if w.jobSelected() && strings.TrimSpace(w.jobSaveErr) != "" {
		return w.jobSaveErr
	}
	if strings.TrimSpace(w.saveErr) != "" {
		return w.saveErr
	}
	return pick(err != nil, fmt.Sprint(err), "存在未保存修改")
}

func (w *Workbench) flushPendingOrRevealDraft() error {
	err := w.FlushPending()
	if err != nil {
		if w.jobSelected() {
			w.jobDetailOpen = true
		} else {
			w.detailExpanded = true
		}
	}
	return err
}

func (w *Workbench) hasUnsavedChangesFromDetailTask() bool {
	if w.selectedTaskID == "" || w.detailTask == nil {
		return false
	}
	t := w.detailTask
	return strings.TrimSpace(w.editTitle) != t.Title || w.editDescription != t.Description ||
		w.editStatus != string(t.Status) || w.editPriority != string(t.Priority) ||
		formatCalendarDate(w.editDueDate) != strings.TrimSpace(t.DueDate) ||
		!slices.Equal(w.editTags, t.Tags) || !slices.Equal(w.editSubtasks, t.Subtasks)
}

func (w *Workbench) hasActiveTaskDraft() bool { return w.dirty || w.hasUnsavedChangesFromDetailTask() }
func (w *Workbench) hasActiveJobDraft() bool  { return w.jobDirty || w.hasUnsavedChangesFromDetailJob() }

func (w *Workbench) FlushPending() error {
	if w.IsRestoring() || (w.detailTask != nil && w.detailTaskEpoch != w.currentDataEpoch()) || (w.detailJob != nil && w.detailJobEpoch != w.currentDataEpoch()) {
		return fmt.Errorf("%w: backup restore in progress", model.ErrConflict)
	}
	if w.selectedTaskID != "" && w.detailTask != nil && w.hasActiveTaskDraft() {
		if err := w.SaveSelectedTask(); err != nil {
			return err
		}
	}
	if w.selectedJobID != "" && w.detailJob != nil && w.hasActiveJobDraft() {
		return w.SaveSelectedJob()
	}
	return nil
}

func (w *Workbench) defaultModulePage(modID string) NavPage {
	if modID == "job_applications" {
		return pick(isJobNavPage(w.lastJobPage), w.lastJobPage, NavJobAll)
	}
	return pick(isProjectNavPage(w.lastProjectPage) && (w.lastProjectPage != NavProjectBoard || w.activeProjectID != ""), w.lastProjectPage, NavAllProjects)
}

func (w *Workbench) PrepareClose() bool {
	if w.IsBusy() {
		return false
	}
	if w.FlushPending() != nil {
		if w.jobSelected() {
			w.activeModule, w.jobDetailOpen = "job_applications", true
			if !isJobNavPage(w.navPage) {
				w.navPage = w.defaultModulePage("job_applications")
			}
		} else {
			w.activeModule, w.navPage, w.lastProjectPage, w.detailExpanded = "projects", NavProjectBoard, NavProjectBoard, true
		}
		return false
	}
	return true
}

func (w *Workbench) HandleExternalChange(change ExternalChange) {
	if w.IsRestoring() {
		return
	}
	switch change.Scope {
	case "projects", "tasks":
		w.ReloadProjects()
		w.ReloadFocusTasks()
	case "job_applications":
		w.ReloadJobApplications()
		if w.selectedJobID != "" && (change.JobID == "" || change.JobID == w.selectedJobID) {
			w.reloadSelectedJobExternal(w.selectedJobID)
		}
	default:
		w.ReloadTrash()
		w.ReloadProjects()
		w.ReloadFocusTasks()
		w.ReloadJobApplications()
		if w.selectedJobID != "" {
			w.reloadSelectedJobExternal(w.selectedJobID)
		}
	}
}

func (w *Workbench) reloadSelectedJobExternal(appID string) {
	ctx := context.Background()
	app, err := w.app.JobApplications.Get(ctx, appID)
	if errors.Is(err, model.ErrNotFound) {
		if !w.hasActiveJobDraft() {
			w.resetSelectedJobState()
		}
		return
	}
	if err != nil {
		return
	}
	if events, err := w.app.JobApplications.ListEvents(ctx, appID); err == nil {
		w.detailJobEvents = events
	}
	if !w.hasActiveJobDraft() {
		w.syncDetailFromJob(app)
	}
}

func (w *Workbench) ReloadAll() {
	w.modules = w.app.Modules.List()
	if len(w.modules) > 0 && w.activeModule == "" {
		w.activeModule = w.modules[0].ID
	}
	w.ReloadProjects()
	w.ReloadFocusTasks()
	w.ReloadJobApplications()
	w.ReloadTrash()
	w.ReloadSettings()
	w.ensureVisibleModuleSelection()
}

func (w *Workbench) rebuildProjectNames() {
	names := make(map[string]string, len(w.activeProjects)+len(w.archivedProjects)+len(w.trashItems))
	for _, list := range [][]model.Project{w.activeProjects, w.archivedProjects} {
		for _, p := range list {
			names[p.ID] = p.Name
		}
	}
	for _, it := range w.trashItems {
		if it.Kind == projects.TrashProject {
			names[it.ID] = it.Name
		}
	}
	w.projectNames = names
}

func (w *Workbench) canMutate() bool { return !w.IsRestoring() && w.flushPendingOrRevealDraft() == nil }

func (w *Workbench) clearBoardCache() {
	w.boardTasks, w.filteredTasks, w.allBoardTags = nil, nil, nil
	w.filteredByStatus, w.taskAttachments = [3][]model.Task{}, map[string][]model.Attachment{}
}

func (w *Workbench) ReloadProjects() {
	all, counts, err := w.app.Projects.ListProjectsWithCounts(context.Background(), projects.ProjectFilter{})
	if err != nil {
		return
	}
	var active, archived []model.Project
	summaries := make(map[string]ProjectSummary, len(all))
	for _, p := range all {
		if p.Archived {
			archived = append(archived, p)
		} else {
			active = append(active, p)
		}
		c := counts[p.ID]
		summaries[p.ID] = ProjectSummary{c[model.Planned] + c[model.InProgress] + c[model.Done], c[model.Planned], c[model.InProgress], c[model.Done]}
	}
	w.activeProjects, w.archivedProjects, w.projectSummaries = active, archived, summaries
	w.rebuildProjectNames()
	if w.activeProjectID == "" {
		return
	}
	if !slices.ContainsFunc(all, func(p model.Project) bool { return p.ID == w.activeProjectID }) {
		w.activeProjectID = ""
		w.clearBoardCache()
		if !w.hasActiveTaskDraft() {
			w.resetSelectedTaskState()
		}
		if w.navPage == NavProjectBoard {
			w.navPage = NavAllProjects
		}
	} else {
		w.ReloadBoardTasks()
	}
}

func (w *Workbench) ActiveProject() *model.Project {
	for _, list := range [][]model.Project{w.activeProjects, w.archivedProjects} {
		if i := slices.IndexFunc(list, func(p model.Project) bool { return p.ID == w.activeProjectID }); i >= 0 {
			return &list[i]
		}
	}
	return nil
}

func (w *Workbench) SelectProject(projectID string) {
	if !w.canMutate() {
		return
	}
	w.CancelRecordingShortcut()
	w.cancelTour()
	if w.activeProjectID != projectID {
		w.clearBoardCache()
		w.activeProjectID, w.searchQuery, w.priorityFilter, w.tagFilters = projectID, "", "", nil
		w.resetSelectedTaskState()
	}
	prev := w.navPage
	w.activeModule, w.lastProjectPage, w.navPage = "projects", NavProjectBoard, NavProjectBoard
	if prev == NavAllProjects || prev == NavArchivedProjects {
		w.projectsFocusBoard, w.projectsRestoreFocusID = true, ""
	}
	w.ReloadBoardTasks()
}

func topNavGroupKey(p NavPage) string {
	return pick(p == NavFocus, "focus", pick(isJobNavPage(p), "jobs", pick(p == NavSettings, "settings", pick(p == NavTrash, "trash", "projects"))))
}

func (w *Workbench) rememberNavPage(p NavPage) {
	if isProjectNavPage(p) {
		w.lastProjectPage = p
	} else if isJobNavPage(p) {
		w.lastJobPage = p
	}
}

func (w *Workbench) IsGlobalPage() bool {
	return w.navPage == NavFocus || w.navPage == NavTrash || w.navPage == NavSettings
}

func (w *Workbench) SwitchModule(modID string) {
	if w.IsRestoring() || modID == "" || !w.IsModuleVisible(modID) {
		return
	}
	w.CancelRecordingShortcut()
	w.rememberNavPage(w.navPage)
	if (w.activeModule == modID && !w.IsGlobalPage()) || w.flushPendingOrRevealDraft() != nil {
		return
	}
	target := w.defaultModulePage(modID)
	if modID == "job_applications" {
		w.activeModule, w.lastJobPage, w.navPage = modID, target, target
		w.rebuildJobDerived()
		if !w.IsBusy() {
			w.ReloadJobApplications()
		}
		return
	}
	w.activeModule, w.navPage = "projects", target
	if !w.IsBusy() {
		pick(target == NavProjectBoard, w.ReloadBoardTasks, w.ReloadProjects)()
	}
}

func (w *Workbench) NavigateTo(page NavPage) {
	if w.IsRestoring() {
		return
	}
	w.CancelRecordingShortcut()
	prev := w.navPage
	w.rememberNavPage(prev)
	if w.flushPendingOrRevealDraft() != nil {
		return
	}
	w.navPage = page
	if prev == NavProjectBoard && page == NavAllProjects {
		w.projectsRestoreFocusID, w.projectsFocusBoard = w.activeProjectID, false
	}
	if isProjectNavPage(page) {
		w.activeModule, w.lastProjectPage = "projects", page
	} else if isJobNavPage(page) {
		w.activeModule, w.lastJobPage = "job_applications", page
		w.rebuildJobDerived()
	}
	if w.IsBusy() {
		return
	}
	switch page {
	case NavFocus:
		w.ReloadFocusTasks()
		w.ReloadProjects()
		w.ReloadJobApplications()
	case NavAllProjects, NavArchivedProjects:
		w.ReloadProjects()
	case NavJobAll, NavJobActive, NavJobOffer, NavJobClosed:
		w.ReloadJobApplications()
	case NavTrash:
		w.ReloadTrash()
	case NavSettings:
		w.ReloadSettings()
	case NavProjectBoard:
		w.ReloadBoardTasks()
	}
}

func (w *Workbench) detailModalOpen() bool {
	return w.navPage == NavProjectBoard && w.detailExpanded && w.selectedTaskID != "" && w.detailTask != nil
}
func (w *Workbench) jobDetailModalOpen() bool {
	return isJobNavPage(w.navPage) && w.jobDetailOpen && w.jobSelected()
}

func (w *Workbench) hasOpenModal() bool {
	return w.projectModalOpen || w.taskModalOpen || w.detailModalOpen() ||
		w.jobCreateOpen || w.jobDetailModalOpen() || w.jobCloseOpen || w.jobReopenOpen ||
		w.trashParentErrModalOpen || w.confirmPermDeleteOpen || w.confirmClearTrashOpen ||
		w.confirmRestoreOpen || w.cmdPaletteOpen || w.updateModalOpen ||
		w.isTourActive()
}

func (w *Workbench) OpenSettings() {
	if w.hasOpenModal() {
		return
	}
	if w.navPage != NavSettings {
		w.NavigateTo(NavSettings)
	}
}

func (w *Workbench) ReloadBoardTasks() {
	if w.activeProjectID == "" {
		w.clearBoardCache()
		w.pruneAttachmentCaches()
		return
	}
	ctx := context.Background()
	unfiltered, err := w.app.Projects.ListTasks(ctx, w.activeProjectID, projects.TaskFilter{})
	if err != nil {
		return
	}
	attMap, err := w.app.Attachments.ListByProject(ctx, w.activeProjectID)
	if err != nil {
		return
	}
	w.boardTasks, w.taskAttachments = unfiltered, attMap
	w.rebuildBoardDerived()
	if w.selectedTaskID == "" {
		w.pruneAttachmentCaches()
		return
	}
	idx := slices.IndexFunc(unfiltered, func(t model.Task) bool { return t.ID == w.selectedTaskID })
	if idx < 0 {
		if !w.hasActiveTaskDraft() {
			w.resetSelectedTaskState()
		}
		return
	}
	t := unfiltered[idx]
	if !w.hasActiveTaskDraft() {
		w.syncDetailFromTask(t)
		return
	}
	w.detailTask, w.detailAttachments = &t, slices.Clone(attMap[t.ID])
	w.cacheAttachments(w.detailAttachments)
}

func columnOrder(s model.Status) int {
	return pick(s == model.InProgress, 1, pick(s == model.Done, 2, 0))
}

func (w *Workbench) rebuildBoardDerived() {
	s, tagSet := ProjectSummary{Total: len(w.boardTasks)}, map[string]bool{}
	for _, t := range w.boardTasks {
		switch t.Status {
		case model.Planned:
			s.Planned++
		case model.InProgress:
			s.InProgress++
		case model.Done:
			s.Done++
		}
		for _, tag := range t.Tags {
			tagSet[tag] = true
		}
	}
	w.projectSummaries[w.activeProjectID] = s
	tags := make([]string, 0, len(tagSet))
	for tag := range tagSet {
		tags = append(tags, tag)
	}
	slices.Sort(tags)
	w.allBoardTags = tags
	w.tagFilters = slices.DeleteFunc(w.tagFilters, func(tf string) bool { return !tagSet[tf] })
	w.applyBoardFilters()
}

func (w *Workbench) applyBoardFilters() {
	var cols [3][]model.Task
	var today, soonCutoff string
	hasFilters := w.HasBoardFilters()
	if hasFilters && (w.dueDateFilter == "overdue" || w.dueDateFilter == "due_soon") {
		nowLocal := w.now().Local()
		today, soonCutoff = nowLocal.Format("2006-01-02"), nowLocal.AddDate(0, 0, 7).Format("2006-01-02")
	}
	q, prio := strings.ToLower(strings.TrimSpace(w.searchQuery)), model.Priority(w.priorityFilter)
	filtered := make([]model.Task, 0, len(w.boardTasks))
	for _, t := range w.boardTasks {
		if hasFilters {
			if (prio != "" && t.Priority != prio) || !taskMatchesTagsAndQuery(t, w.tagFilters, q) ||
				(w.dueDateFilter == "overdue" && (t.DueDate == "" || t.DueDate >= today || t.Status == model.Done)) ||
				(w.dueDateFilter == "due_soon" && (t.DueDate == "" || t.DueDate < today || t.DueDate > soonCutoff || t.Status == model.Done)) ||
				(w.dueDateFilter == "none" && strings.TrimSpace(t.DueDate) != "") {
				continue
			}
		}
		filtered = append(filtered, t)
		if t.Status.Valid() {
			cols[columnOrder(t.Status)] = append(cols[columnOrder(t.Status)], t)
		}
	}
	if w.boardAutoSortPriority {
		sortByPriority := func(tasks []model.Task) {
			slices.SortStableFunc(tasks, func(a, b model.Task) int {
				return cmp.Compare(prioritySortRank(a.Priority), prioritySortRank(b.Priority))
			})
		}
		for i := range cols {
			sortByPriority(cols[i])
		}
		filtered = filtered[:0]
		for i := range cols {
			filtered = append(filtered, cols[i]...)
		}
	}
	w.filteredTasks, w.filteredByStatus = filtered, cols
}

func prioritySortRank(p model.Priority) int {
	switch p {
	case model.Urgent:
		return 0
	case model.High:
		return 1
	case model.Medium:
		return 2
	case model.Low:
		return 3
	default:
		return 4
	}
}

// priorityBand returns the half-open index range [start, end) in a priority-sorted
// column where tasks with priority p belong.
func priorityBand(tasks []model.Task, p model.Priority) (int, int) {
	rank := prioritySortRank(p)
	start := 0
	for start < len(tasks) && prioritySortRank(tasks[start].Priority) < rank {
		start++
	}
	end := start
	for end < len(tasks) && prioritySortRank(tasks[end].Priority) == rank {
		end++
	}
	return start, end
}

func (w *Workbench) BoardAutoSortPriority() bool { return w.boardAutoSortPriority }

func (w *Workbench) SetBoardAutoSortPriority(enabled bool) {
	if w.IsRestoring() || w.boardAutoSortPriority == enabled {
		return
	}
	if err := w.app.Settings.SetBoardAutoSortPriority(context.Background(), enabled); err != nil {
		return
	}
	w.boardAutoSortPriority = enabled
	w.applyBoardFilters()
}

func (w *Workbench) ToggleBoardAutoSortPriority() {
	w.SetBoardAutoSortPriority(!w.boardAutoSortPriority)
}

func (w *Workbench) taskPriorityByID(taskID string) model.Priority {
	if i := slices.IndexFunc(w.boardTasks, func(t model.Task) bool { return t.ID == taskID }); i >= 0 {
		return w.boardTasks[i].Priority
	}
	return model.NoPriority
}

func taskMatchesTagsAndQuery(t model.Task, wantedTags []string, q string) bool {
	for _, wanted := range wantedTags {
		if !slices.Contains(t.Tags, strings.TrimSpace(wanted)) {
			return false
		}
	}
	return q == "" || model.ContainsFold(t.Title, q) || model.ContainsFold(t.Description, q) ||
		slices.ContainsFunc(t.Tags, func(tag string) bool { return model.ContainsFold(tag, q) })
}

func (w *Workbench) HasBoardFilters() bool {
	return strings.TrimSpace(w.searchQuery) != "" || w.priorityFilter != "" || w.dueDateFilter != "" || len(w.tagFilters) > 0
}

func (w *Workbench) ClearBoardFilters() {
	if !w.IsRestoring() {
		w.searchQuery, w.priorityFilter, w.dueDateFilter, w.tagFilters = "", "", "", nil
		w.rebuildBoardDerived()
	}
}

func (w *Workbench) ToggleTagFilter(tag string) {
	if w.IsRestoring() {
		return
	}
	if i := slices.Index(w.tagFilters, tag); i >= 0 {
		w.tagFilters = slices.Delete(w.tagFilters, i, i+1)
	} else {
		w.tagFilters = append(w.tagFilters, tag)
	}
	w.rebuildBoardDerived()
}

func (w *Workbench) tasksInColumn(status model.Status) []model.Task {
	if !status.Valid() {
		return nil
	}
	return w.filteredByStatus[columnOrder(status)]
}
func (w *Workbench) TasksInColumn(status model.Status) []model.Task {
	return slices.Clone(w.tasksInColumn(status))
}

func (w *Workbench) UnfilteredTasksInColumn(status model.Status) []model.Task {
	var out []model.Task
	for _, t := range w.boardTasks {
		if t.Status == status {
			out = append(out, t)
		}
	}
	return out
}

func (w *Workbench) SelectTask(taskID string) {
	if w.IsRestoring() {
		return
	}
	w.cancelTour()
	if w.selectedTaskID == taskID && w.detailTask != nil {
		if !w.detailExpanded {
			w.taskDetailFocusTitle = true
		}
		w.detailExpanded = true
		return
	}
	if w.flushPendingOrRevealDraft() != nil {
		return
	}
	ctx := context.Background()
	t, err := w.app.Projects.GetTask(ctx, taskID)
	if err != nil {
		return
	}
	atts, err := w.app.Attachments.List(ctx, taskID)
	if err != nil {
		return
	}
	w.taskFlight.sourceID, w.taskFlight.keyboard = "", w.navigationKeyboard
	w.taskAttachments[t.ID] = atts
	w.selectedTaskID, w.detailExpanded, w.taskDetailFocusTitle, w.taskDetailRestoreFocusID, w.lastSavedAt = t.ID, true, true, "", time.Time{}
	w.clearDetailTransientInputs()
	w.syncDetailFromTask(t)
}

func (w *Workbench) clearDetailTransientInputs() {
	w.editingSubtaskID, w.editingSubtaskTitle, w.newSubtaskTitle, w.newTagInput = "", "", "", ""
}

func (w *Workbench) resetSelectedTaskState() {
	w.taskDetailState = taskDetailState{detailTaskEpoch: w.currentDataEpoch(), saveState: "saved", mdMode: w.mdMode}
	w.clearAttachmentCaches()
}

func (w *Workbench) DiscardSelectedTaskDraft() {
	if w.IsRestoring() {
		return
	}
	if w.detailTask != nil {
		w.clearDetailTransientInputs()
		w.syncDetailFromTask(*w.detailTask)
	} else {
		w.resetSelectedTaskState()
	}
}

func (w *Workbench) ClearSelectedTask() {
	if !w.canMutate() {
		return
	}
	prevID := w.selectedTaskID
	w.resetSelectedTaskState()
	if prevID != "" && w.navPage == NavProjectBoard {
		w.taskDetailRestoreFocusID = prevID
	}
}

func (w *Workbench) syncDetailFromTask(t model.Task) {
	w.detailTask, w.detailTaskEpoch = &t, w.currentDataEpoch()
	w.detailAttachments = slices.Clone(w.taskAttachments[t.ID])
	w.cacheAttachments(w.detailAttachments)
	w.editTitle, w.editStatus, w.editPriority, w.editDescription = t.Title, string(t.Status), string(t.Priority), t.Description
	w.editDueDate, w.editTags, w.editSubtasks = parseCalendarDateValue(t.DueDate), slices.Clone(t.Tags), slices.Clone(t.Subtasks)
	w.dirty, w.saveState, w.saveErr = false, "saved", ""
}

func (w *Workbench) SaveSelectedTask() error {
	if w.IsRestoring() || w.detailTaskEpoch != w.currentDataEpoch() {
		return fmt.Errorf("%w: backup restore in progress", model.ErrConflict)
	}
	if w.selectedTaskID == "" || w.detailTask == nil {
		return nil
	}
	in := projects.TaskInput{
		Title: strings.TrimSpace(w.editTitle), Description: w.editDescription,
		Status: model.Status(w.editStatus), Priority: model.Priority(w.editPriority),
		Tags: slices.Clone(w.editTags), Subtasks: slices.Clone(w.editSubtasks),
		DueDate: formatCalendarDate(w.editDueDate),
	}
	if in.Title == "" {
		w.dirty, w.saveState, w.saveErr = true, "validation_error", "任务标题不能为空"
		return model.ErrInvalid
	}
	updated, err := w.app.Projects.UpdateTask(context.Background(), w.selectedTaskID, in)
	if err != nil {
		w.dirty, w.saveState, w.saveErr = true, "error", err.Error()
		return err
	}
	w.detailTask, w.lastSavedAt = &updated, w.now()
	w.editTags, w.editSubtasks = slices.Clone(updated.Tags), slices.Clone(updated.Subtasks)
	w.dirty, w.saveState, w.saveErr = false, "saved", ""
	idx := slices.IndexFunc(w.boardTasks, func(t model.Task) bool { return t.ID == updated.ID })
	if idx < 0 || w.boardTasks[idx].Status != updated.Status {
		w.ReloadBoardTasks()
	} else {
		w.boardTasks[idx] = updated
		w.rebuildBoardDerived()
	}
	return nil
}

func (w *Workbench) SetTaskPriority(taskID string, priority model.Priority) {
	if !w.canMutate() {
		return
	}
	idx := slices.IndexFunc(w.boardTasks, func(t model.Task) bool { return t.ID == taskID })
	if idx >= 0 && w.boardTasks[idx].Priority != priority && w.app.Projects.SetTaskPriority(context.Background(), taskID, priority) == nil {
		w.ReloadBoardTasks()
	}
}

func (w *Workbench) MoveTaskToColumn(taskID string, targetStatus model.Status, unfilteredIndex int) {
	if !w.canMutate() {
		return
	}
	if unfilteredIndex < 0 {
		dest := w.UnfilteredTasksInColumn(targetStatus)
		unfilteredIndex = len(dest) - pick(slices.ContainsFunc(dest, func(t model.Task) bool { return t.ID == taskID }), 1, 0)
	}
	if _, err := w.app.Projects.MoveTask(context.Background(), taskID, targetStatus, unfilteredIndex); err == nil {
		w.ReloadBoardTasks()
	}
}

func (w *Workbench) MoveOrReorderTaskToSlot(draggedTaskID string, targetStatus model.Status, visibleSlot int) {
	if draggedTaskID == "" || !targetStatus.Valid() || !w.canMutate() {
		return
	}
	di := slices.IndexFunc(w.boardTasks, func(t model.Task) bool { return t.ID == draggedTaskID })
	if di < 0 {
		return
	}
	visible := w.TasksInColumn(targetStatus)
	visibleSlot = min(max(visibleSlot, 0), len(visible))
	dragged := w.boardTasks[di]
	if dragged.Status == targetStatus {
		draggedIdx := slices.IndexFunc(visible, func(t model.Task) bool { return t.ID == draggedTaskID })
		if draggedIdx < 0 {
			return
		}
		if w.boardAutoSortPriority {
			bandStart, bandEnd := priorityBand(visible, dragged.Priority)
			visibleSlot = min(max(visibleSlot, bandStart), bandEnd)
			if visibleSlot == draggedIdx || visibleSlot == draggedIdx+1 {
				return
			}
			ids := make([]string, 0, bandEnd-bandStart)
			for _, t := range visible[bandStart:bandEnd] {
				if t.ID != draggedTaskID {
					ids = append(ids, t.ID)
				}
			}
			insertAt := visibleSlot - bandStart
			if visibleSlot > draggedIdx {
				insertAt--
			}
			if w.app.Projects.ReorderTasks(context.Background(), w.activeProjectID, targetStatus, slices.Insert(ids, insertAt, draggedTaskID)) == nil {
				w.ReloadBoardTasks()
			}
			return
		}
		if visibleSlot == draggedIdx || visibleSlot == draggedIdx+1 {
			return
		}
		ids := make([]string, 0, len(visible))
		for _, t := range visible {
			if t.ID != draggedTaskID {
				ids = append(ids, t.ID)
			}
		}
		if visibleSlot > draggedIdx {
			visibleSlot--
		}
		if w.app.Projects.ReorderTasks(context.Background(), w.activeProjectID, targetStatus, slices.Insert(ids, visibleSlot, draggedTaskID)) == nil {
			w.ReloadBoardTasks()
		}
		return
	}
	destTasks, destIdx := w.UnfilteredTasksInColumn(targetStatus), 0
	if w.boardAutoSortPriority {
		bandStart, bandEnd := priorityBand(visible, dragged.Priority)
		visibleSlot = min(max(visibleSlot, bandStart), bandEnd)
		switch {
		case bandStart == bandEnd:
			destIdx = len(destTasks)
		case visibleSlot < bandEnd:
			if idx := slices.IndexFunc(destTasks, func(t model.Task) bool { return t.ID == visible[visibleSlot].ID }); idx >= 0 {
				destIdx = idx
			}
		default:
			if idx := slices.IndexFunc(destTasks, func(t model.Task) bool { return t.ID == visible[bandEnd-1].ID }); idx >= 0 {
				destIdx = idx + 1
			} else {
				destIdx = len(destTasks)
			}
		}
	} else if len(visible) > 0 {
		refID := visible[min(visibleSlot, len(visible)-1)].ID
		if idx := slices.IndexFunc(destTasks, func(t model.Task) bool { return t.ID == refID }); idx >= 0 {
			destIdx = idx + pick(visibleSlot >= len(visible), 1, 0)
		} else if visibleSlot >= len(visible) {
			destIdx = len(destTasks)
		}
	}
	w.MoveTaskToColumn(draggedTaskID, targetStatus, destIdx)
}

func (w *Workbench) StepTaskInColumn(taskID string, status model.Status, delta int) {
	if visible := w.TasksInColumn(status); delta != 0 {
		if idx := slices.IndexFunc(visible, func(t model.Task) bool { return t.ID == taskID }); idx >= 0 && idx+delta >= 0 && idx+delta < len(visible) {
			if w.boardAutoSortPriority && visible[idx].Priority != visible[idx+delta].Priority {
				return
			}
			w.MoveOrReorderTaskToSlot(taskID, status, idx+delta+pick(delta > 0, 1, 0))
		}
	}
}

func (w *Workbench) OpenCreateProjectModal() {
	if !w.IsRestoring() {
		w.cancelTour()
		w.projectModalState = projectModalState{projectModalOpen: true, projectModalIcon: "folder"}
	}
}

func (w *Workbench) OpenEditProjectModal(p model.Project) {
	if !w.IsRestoring() {
		w.projectModalState = projectModalState{
			projectModalOpen: true, projectModalSelectName: true, projectModalEditID: p.ID, projectModalName: p.Name,
			projectModalDesc: p.Description, projectModalIcon: textOr(strings.TrimSpace(p.Icon), "folder"),
		}
	}
}

func (w *Workbench) pendingSaveModalErr(err error) string {
	return "当前打开的任务存在未保存修改（" + w.flushErrorDetail(err) + "），请先修正或放弃修改"
}

func (w *Workbench) SubmitProjectModal() bool {
	if w.IsRestoring() {
		return false
	}
	name := strings.TrimSpace(w.projectModalName)
	if name == "" {
		w.projectModalErr = "项目名称不能为空"
		return false
	}
	input, editID := projects.ProjectInput{Name: name, Description: strings.TrimSpace(w.projectModalDesc), Icon: textOr(strings.TrimSpace(w.projectModalIcon), "folder")}, w.projectModalEditID
	if editID == "" {
		if err := w.FlushPending(); err != nil {
			w.projectModalErr = w.pendingSaveModalErr(err)
			return false
		}
	}
	project, err := pick(editID == "",
		func() (model.Project, error) { return w.app.Projects.CreateProject(context.Background(), input) },
		func() (model.Project, error) {
			return w.app.Projects.UpdateProject(context.Background(), editID, input)
		})()
	if err != nil {
		w.projectModalErr = err.Error()
		return false
	}
	w.projectModalOpen = false
	w.ReloadProjects()
	if editID == "" {
		w.SelectProject(project.ID)
	}
	return true
}

func (w *Workbench) ArchiveProject(projectID string)   { w.setProjectArchived(projectID, true) }
func (w *Workbench) UnarchiveProject(projectID string) { w.setProjectArchived(projectID, false) }
func (w *Workbench) setProjectArchived(projectID string, archived bool) {
	if (!archived && !w.IsRestoring()) || (archived && w.canMutate()) {
		if _, err := w.app.Projects.ArchiveProject(context.Background(), projectID, archived); err == nil {
			w.ReloadProjects()
		}
	}
}

func (w *Workbench) SoftDeleteProject(projectID string) {
	if !w.canMutate() || w.app.Projects.DeleteProject(context.Background(), projectID) != nil {
		return
	}
	wasActive := w.activeProjectID == projectID
	if wasActive {
		w.resetSelectedTaskState()
		w.activeProjectID = ""
		w.clearBoardCache()
	}
	w.ReloadProjects()
	if wasActive && w.navPage == NavProjectBoard {
		if len(w.activeProjects) > 0 {
			w.SelectProject(w.activeProjects[0].ID)
		} else {
			w.NavigateTo(NavAllProjects)
		}
	}
	w.ReloadTrash()
}

func (w *Workbench) OpenCreateTaskModal(status model.Status) {
	if !w.IsRestoring() {
		w.cancelTour()
		w.taskModalState = taskModalState{
			taskModalOpen:        true,
			taskModalStatus:      textOr(string(status), string(model.Planned)),
			taskModalPriority:    string(model.Medium),
			taskModalProjectName: "",
			taskModalOpenEpoch:   w.currentDataEpoch(),
		}
	}
}

func (w *Workbench) SubmitTaskModal() bool {
	if w.IsRestoring() || w.taskModalOpenEpoch != w.currentDataEpoch() {
		return false
	}
	needsProject := len(w.activeProjects) == 0
	var projName string
	if needsProject {
		projName = strings.TrimSpace(w.taskModalProjectName)
		if projName == "" {
			w.taskModalErr = "项目名称不能为空"
			return false
		}
	}
	title := strings.TrimSpace(w.taskModalTitle)
	if title == "" {
		w.taskModalErr = "任务标题不能为空"
		return false
	}
	if err := w.FlushPending(); err != nil {
		w.taskModalErr = w.pendingSaveModalErr(err)
		return false
	}
	var tags []string
	for _, part := range strings.FieldsFunc(w.taskModalTags, func(r rune) bool { return r == ',' || r == '，' || r == ';' || r == '；' }) {
		if t := strings.TrimSpace(part); t != "" && !slices.Contains(tags, t) {
			tags = append(tags, t)
		}
	}
	input := projects.TaskInput{
		Title: title, Description: w.taskModalDesc, Status: model.Status(w.taskModalStatus),
		Priority: model.Priority(w.taskModalPriority), Tags: tags, DueDate: formatCalendarDate(w.taskModalDueDate),
	}
	if needsProject {
		proj, _, err := w.app.Projects.CreateProjectWithTask(context.Background(), projects.ProjectInput{Name: projName, Icon: defaultProjectIcon}, input)
		if err != nil {
			w.taskModalErr = err.Error()
			return false
		}
		w.taskModalOpen = false
		w.ReloadProjects()
		w.ReloadFocusTasks()
		w.SelectProject(proj.ID)
		return true
	}
	targetProjectID := w.activeProjectID
	if targetProjectID == "" {
		targetProjectID = w.activeProjects[0].ID
	}
	if _, err := w.app.Projects.CreateTask(context.Background(), targetProjectID, input); err != nil {
		w.taskModalErr = err.Error()
		return false
	}
	w.taskModalOpen = false
	w.ReloadProjects()
	w.ReloadFocusTasks()
	if w.activeProjectID != targetProjectID || w.navPage != NavProjectBoard {
		w.SelectProject(targetProjectID)
	} else {
		w.ReloadBoardTasks()
	}
	return true
}

func (w *Workbench) QuickCreateTask(status model.Status, title string) (*model.Task, error) {
	if w.IsRestoring() {
		return nil, fmt.Errorf("%w: backup restore in progress", model.ErrConflict)
	}
	if w.activeProjectID == "" {
		return nil, fmt.Errorf("%w: 请先选择或创建一个项目", model.ErrInvalid)
	}
	if title = strings.TrimSpace(title); title == "" {
		return nil, model.ErrInvalid
	}
	if err := w.flushPendingOrRevealDraft(); err != nil {
		return nil, err
	}
	task, err := w.app.Projects.CreateTask(context.Background(), w.activeProjectID, projects.TaskInput{Title: title, Status: status, Priority: model.NoPriority})
	if err != nil {
		return nil, err
	}
	w.quickTaskTitles[status] = ""
	w.ReloadBoardTasks()
	return &task, nil
}

func (w *Workbench) SoftDeleteTask(taskID string) {
	if w.IsRestoring() || taskID == "" {
		return
	}
	if w.selectedTaskID != taskID && w.flushPendingOrRevealDraft() != nil {
		return
	}
	if w.app.Projects.DeleteTask(context.Background(), taskID) != nil {
		return
	}
	if w.selectedTaskID == taskID {
		w.resetSelectedTaskState()
	}
	w.ReloadBoardTasks()
	w.ReloadTrash()
}

func (w *Workbench) importAttachments(label string, getPaths func() []string) {
	if w.selectedTaskID == "" || !w.canRunBackupOp() {
		return
	}
	taskID := w.selectedTaskID
	w.runAsyncTask(label, func(ctx context.Context) func() {
		imported := 0
		for _, p := range getPaths() {
			if p = strings.TrimSpace(p); p != "" {
				if _, err := w.app.Attachments.Import(ctx, taskID, p); err == nil {
					imported++
				}
			}
		}
		return func() {
			if imported > 0 {
				w.ReloadBoardTasks()
			}
		}
	})
}

func (w *Workbench) ImportAttachmentsToSelectedTask(paths []string) {
	if len(paths) > 0 {
		pathsCopy := slices.Clone(paths)
		w.importAttachments("正在导入附件...", func() []string { return pathsCopy })
	}
}

func (w *Workbench) PickAndImportAttachmentsToSelectedTask() {
	if pick := w.host.PickOpenFiles; pick != nil {
		w.importAttachments("正在选择并导入附件...", func() []string { paths, _ := pick("选择要导入到任务的附件", true); return paths })
	}
}

func (w *Workbench) RemoveAttachmentFromSelectedTask(attachmentID string) {
	if w.selectedTaskID == "" || !w.canRunBackupOp() {
		return
	}
	w.runAsyncTask("正在移除附件并清理存储...", func(ctx context.Context) func() {
		if w.app.Attachments.Remove(ctx, attachmentID) != nil {
			return nil
		}
		_, _ = w.app.Attachments.GC(ctx)
		return func() {
			delete(w.attachmentPaths, attachmentID)
			delete(w.attachmentMissing, attachmentID)
			delete(w.bitmapCache, attachmentID)
			delete(w.bitmapFailed, attachmentID)
			w.ReloadBoardTasks()
		}
	})
}

func (w *Workbench) PickAndExportAttachment(att model.Attachment) {
	pick := w.host.PickSaveFile
	if w.IsRestoring() || pick == nil || w.IsBusy() {
		return
	}
	var exts []string
	if ext := strings.TrimPrefix(filepath.Ext(att.Name), "."); ext != "" {
		exts = []string{ext}
	}
	w.attachmentExportErr, w.attachmentExportTaskID = "", att.TaskID
	w.runAsyncTask("正在导出附件...", func(ctx context.Context) func() {
		dest, err := pick("导出附件", att.Name, exts...)
		if err == nil {
			if dest = strings.TrimSpace(dest); dest == "" {
				return nil
			}
			err = w.app.Attachments.ExportOverwrite(ctx, att.ID, dest)
		}
		return func() { w.attachmentExportErr = operationError(err) }
	})
}

func (w *Workbench) resolveManagedAttachmentPathLockFree(att model.Attachment) string {
	if w.app == nil || w.app.DataDir() == "" {
		return ""
	}
	name := strings.TrimSpace(att.StorageName)
	if name == "" || name == "." || name == ".." || name != filepath.Base(name) || strings.ContainsAny(name, "/\\:\x00") {
		return ""
	}
	candidate := filepath.Join(w.app.DataDir(), "attachments", name)
	if st, err := os.Lstat(candidate); err != nil || !st.Mode().IsRegular() {
		return ""
	}
	return candidate
}

func (w *Workbench) cacheAttachments(atts []model.Attachment) {
	for _, att := range atts {
		if p := w.resolveManagedAttachmentPathLockFree(att); p != "" {
			w.attachmentPaths[att.ID] = p
			delete(w.attachmentMissing, att.ID)
		} else {
			delete(w.attachmentPaths, att.ID)
			w.attachmentMissing[att.ID] = true
		}
	}
	w.pruneAttachmentCaches()
}

func (w *Workbench) clearAttachmentCaches() {
	w.attachmentPaths, w.attachmentMissing = map[string]string{}, map[string]bool{}
	w.bitmapCache, w.bitmapFailed, w.bitmapOrder = map[string]*ui.Bitmap{}, map[string]bool{}, nil
}

func pruneMap[V any](m map[string]V, keep map[string]bool) {
	for id := range m {
		if !keep[id] {
			delete(m, id)
		}
	}
}

func (w *Workbench) pruneAttachmentCaches() {
	defer func() {
		w.bitmapOrder = slices.DeleteFunc(w.bitmapOrder, func(id string) bool { return w.bitmapCache[id] == nil })
	}()
	if w.selectedTaskID == "" || len(w.detailAttachments) == 0 {
		w.clearAttachmentCaches()
		return
	}
	keep := make(map[string]bool, len(w.detailAttachments))
	for _, att := range w.detailAttachments {
		keep[att.ID] = true
	}
	pruneMap(w.attachmentPaths, keep)
	pruneMap(w.attachmentMissing, keep)
	pruneMap(w.bitmapCache, keep)
	pruneMap(w.bitmapFailed, keep)
}

func (w *Workbench) AttachmentManagedPath(att model.Attachment) string {
	if p := w.attachmentPaths[att.ID]; p != "" {
		return p
	}
	if w.attachmentMissing[att.ID] {
		return ""
	}
	if p := w.resolveManagedAttachmentPathLockFree(att); p != "" {
		w.attachmentPaths[att.ID] = p
		return p
	}
	w.attachmentMissing[att.ID] = true
	return ""
}

func (w *Workbench) ReloadTrash() {
	if items, err := w.app.ListTrash(context.Background()); err == nil {
		w.trashItems = items
		w.rebuildProjectNames()
	}
}

func (w *Workbench) RestoreTrashItem(item model.TrashItem) {
	if w.IsRestoring() {
		return
	}
	ctx := context.Background()
	err := w.app.RestoreTrash(ctx, item.Kind, item.ID)
	if errors.Is(err, model.ErrParentDeleted) {
		cp := item
		w.trashOrphanTask, w.trashOrphanParent, w.trashParentErrModalOpen = &cp, nil, true
		if i := slices.IndexFunc(w.trashItems, func(t model.TrashItem) bool { return t.Kind == projects.TrashProject && t.ID == item.ProjectID }); i >= 0 {
			parent := w.trashItems[i]
			w.trashOrphanParent = &parent
		}
		return
	}
	if err != nil {
		return
	}
	if item.Kind == jobapplications.TrashKind {
		w.ReloadJobApplications()
	} else {
		w.ReloadProjects()
	}
	w.ReloadTrash()
}

func (w *Workbench) RestoreOrphanTaskWithParent() {
	if w.IsRestoring() {
		return
	}
	if w.trashOrphanTask == nil {
		w.trashParentErrModalOpen = false
		return
	}
	taskItem := *w.trashOrphanTask
	ctx := context.Background()
	if taskItem.ProjectID != "" && w.app.Projects.RestoreProject(ctx, taskItem.ProjectID) != nil {
		return
	}
	if taskItem.ID != "" {
		_ = w.app.Projects.RestoreTask(ctx, taskItem.ID)
	}
	w.trashParentErrModalOpen, w.trashOrphanTask, w.trashOrphanParent = false, nil, nil
	w.ReloadProjects()
	w.ReloadTrash()
}

func (w *Workbench) finishTrashCleanup(err error) bool {
	var cleanupErr *backend.AttachmentCleanupError
	if err != nil && !errors.As(err, &cleanupErr) {
		return false
	}
	w.ReloadProjects()
	w.ReloadJobApplications()
	w.ReloadTrash()
	w.pruneAttachmentCaches()
	return true
}

func (w *Workbench) ConfirmPermanentDelete() {
	if w.IsRestoring() || w.IsBusy() {
		return
	}
	if w.confirmPermDeleteItem == nil {
		w.confirmPermDeleteOpen = false
		return
	}
	item := *w.confirmPermDeleteItem
	w.confirmPermDeleteOpen, w.confirmPermDeleteItem = false, nil
	if !w.runAsyncTask("正在彻底删除并清理未引用附件...", func(ctx context.Context) func() {
		err := w.app.PermanentlyDelete(ctx, item.Kind, item.ID)
		return func() {
			if w.finishTrashCleanup(err) && w.trashOrphanTask != nil &&
				(w.trashOrphanTask.ID == item.ID || (item.Kind == projects.TrashProject && w.trashOrphanTask.ProjectID == item.ID)) {
				w.trashParentErrModalOpen, w.trashOrphanTask, w.trashOrphanParent = false, nil, nil
			}
		}
	}) {
		cp := item
		w.confirmPermDeleteItem, w.confirmPermDeleteOpen = &cp, true
	}
}

func (w *Workbench) ConfirmClearTrash() {
	if w.IsRestoring() || w.IsBusy() {
		return
	}
	w.confirmClearTrashOpen = false
	if !w.runAsyncTask("正在清空回收站并清理未引用附件...", func(ctx context.Context) func() {
		err := w.app.ClearTrash(ctx)
		return func() {
			if w.finishTrashCleanup(err) {
				w.trashParentErrModalOpen, w.trashOrphanTask, w.trashOrphanParent = false, nil, nil
				w.confirmPermDeleteOpen, w.confirmPermDeleteItem = false, nil
			}
		}
	}) {
		w.confirmClearTrashOpen = true
	}
}

func themeSegmentForSetting(th string) int {
	return pick(th == ThemeLight, 1, pick(th == ThemeDark, 2, 0))
}

func (w *Workbench) ReloadSettings() {
	w.probeLocalIntegrations(true)
	ctx := context.Background()
	ws := w.app.Settings.LoadWorkbenchSettings(ctx)
	if ws.ThemeErr == nil {
		w.themeSetting = ws.Theme
	}
	w.themeSegmentIdx = themeSegmentForSetting(w.themeSetting)
	if pol, err := w.app.Backups.GetPolicy(ctx); err == nil {
		w.applyBackupPolicy(pol)
	}
	if st, managed, err := w.app.Backups.StatusAndManagedBackups(ctx); err == nil {
		w.backupStatus, w.managedBackups = st, managed
	}
	if ws.UpdateCheckErr == nil {
		w.applyUpdateCheckPolicy(ws.UpdateCheckPolicy)
	}
	if ws.HiddenModulesErr == nil {
		w.applyHiddenModules(ws.HiddenModules)
	}
	if ws.BoardAutoSortPriorityErr == nil && w.boardAutoSortPriority != ws.BoardAutoSortPriority {
		w.boardAutoSortPriority = ws.BoardAutoSortPriority
		w.applyBoardFilters()
	}
	w.onboarding = ws.Onboarding
	if ws.ShortcutsErr == nil && len(ws.Shortcuts) > 0 {
		w.shortcuts = ws.Shortcuts
	}
}

func (w *Workbench) applyBackupPolicy(pol backup.Policy) {
	w.backupEnabled, w.backupIntervalSelect, w.backupKeepSelect, w.backupDirInput = pol.Enabled, formatIntervalOption(pol.Interval, backupIntervalOptions), fmt.Sprint(pol.Keep), pol.Directory
}
func (w *Workbench) applyUpdateCheckPolicy(pol backend.UpdateCheckPolicy) {
	w.updateCheckEnabled, w.updateCheckIntervalSelect = pol.Enabled, formatIntervalOption(pol.Interval, updateCheckIntervalOptions)
}
func (w *Workbench) currentUpdateCheckPolicy() backend.UpdateCheckPolicy {
	return backend.UpdateCheckPolicy{Enabled: w.updateCheckEnabled, Interval: parseIntervalOption(w.updateCheckIntervalSelect)}
}

func formatIntervalOption(d time.Duration, presets []selectOption) string {
	if i := slices.IndexFunc(presets, func(o selectOption) bool { return parseIntervalOption(o.Value) == d }); i >= 0 {
		return presets[i].Value
	}
	return d.String()
}

func parseIntervalOption(val string) time.Duration {
	if d, err := time.ParseDuration(val); err == nil && d > 0 {
		return d
	}
	return 24 * time.Hour
}

func intervalLabel(d time.Duration) string {
	return pick(d%(24*time.Hour) == 0, fmt.Sprintf("每 %d 天", d/(24*time.Hour)), pick(d%time.Hour == 0, fmt.Sprintf("每 %d 小时", d/time.Hour), "每 "+d.String()))
}

func withCurrentOption(presets []selectOption, current, label string) []selectOption {
	if current == "" || slices.ContainsFunc(presets, func(o selectOption) bool { return o.Value == current }) {
		return presets
	}
	return append(slices.Clone(presets), selectOption{Value: current, Label: label})
}

func (w *Workbench) ApplyThemeSetting(th string) {
	defer func() { w.themeSegmentIdx = themeSegmentForSetting(w.themeSetting) }()
	if w.IsRestoring() {
		return
	}
	err := w.app.Settings.SetTheme(context.Background(), th)
	w.setSettingError(themePreference, err)
	if err == nil {
		w.themeSetting = th
		if w.host.SetTheme != nil {
			w.host.SetTheme(th)
		}
	}
}

func (w *Workbench) SaveBackupPolicy() {
	if w.IsRestoring() {
		return
	}
	keep := 7
	if parsed, err := strconv.Atoi(strings.TrimSpace(w.backupKeepSelect)); err == nil {
		keep = parsed
	}
	pol, ctx := backup.Policy{Enabled: w.backupEnabled, Interval: parseIntervalOption(w.backupIntervalSelect), Keep: keep, Directory: strings.TrimSpace(w.backupDirInput)}, context.Background()
	err := w.app.Backups.SetPolicy(ctx, pol)
	w.setSettingError(backupPreference, err)
	if err == nil {
		if saved, gErr := w.app.Backups.GetPolicy(ctx); gErr == nil {
			w.applyBackupPolicy(saved)
		}
	}
}

func (w *Workbench) SaveUpdateCheckPolicy() {
	if w.IsRestoring() {
		return
	}
	pol, ctx := w.currentUpdateCheckPolicy(), context.Background()
	err := w.app.Settings.SetUpdateCheckPolicy(ctx, pol)
	w.setSettingError(updateCheckPreference, err)
	saved, loadErr := w.app.Settings.UpdateCheckPolicy(ctx)
	if loadErr == nil {
		w.applyUpdateCheckPolicy(saved)
	}
	if err == nil {
		if notify := w.hostSnapshot().SetUpdateCheckPolicy; notify != nil {
			notify(pick(loadErr == nil, saved, pol))
		}
	}
}

func (w *Workbench) canRunBackupOp() bool {
	return !w.IsRestoring() && !w.IsBusy() && w.flushPendingOrRevealDraft() == nil
}

func (w *Workbench) RunDueBackupNow() {
	if !w.canRunBackupOp() {
		return
	}
	w.runAsyncTask("正在检查并执行到期自动备份...", func(ctx context.Context) func() {
		path, err := w.app.Backups.RunDue(ctx)
		st, managed, stErr := w.app.Backups.StatusAndManagedBackups(ctx)
		return func() {
			if stErr == nil {
				w.backupStatus, w.managedBackups = st, managed
			}
			if err != nil {
				if !errors.Is(err, context.Canceled) {
					w.RecordAsyncError(err)
				}
				return
			}
			if path != "" || (stErr == nil && st.LastError == "") {
				lockedSet(&w.mu, &w.lastAsyncErr, "")
			}
		}
	})
}

func (w *Workbench) PickAndExportManualBackup() {
	pick := w.host.PickSaveFile
	if pick == nil || !w.canRunBackupOp() {
		return
	}
	w.backupExportErr, w.lastExportedZipPath = "", ""
	defaultName := "aion-backup-" + w.now().Local().Format("20060102-150405") + ".zip"
	w.runAsyncTask("正在导出完整备份 (.zip)...", func(ctx context.Context) func() {
		dest, err := pick("导出 Aion 完整备份", defaultName, "zip")
		if err == nil {
			if dest = strings.TrimSpace(dest); dest == "" {
				return nil
			}
			err = w.app.Backups.ExportOverwrite(ctx, dest)
		}
		return func() {
			w.backupExportErr = operationError(err)
			if err == nil {
				w.lastExportedZipPath = dest
			}
		}
	})
}

func (w *Workbench) RequestRestoreBackup(zipPath string) {
	if !w.IsRestoring() {
		if zipPath = strings.TrimSpace(zipPath); zipPath != "" {
			w.pendingRestoreZip, w.confirmRestoreOpen = zipPath, true
		}
	}
}

func (w *Workbench) applyRestoredState(res backup.RestoreResult) {
	w.CancelRecordingShortcut()
	w.cancelTour()
	w.shortcuts = backend.DefaultShortcuts()
	w.lastRestoreResult, w.lastRestoreError, w.backupExportErr, w.attachmentExportErr = &res, "", "", ""
	clear(w.settingErrors)
	lockedSet(&w.mu, &w.lastAsyncErr, "")
	w.activeProjectID, w.focusTasks, w.paletteArchivedTasks = "", nil, nil
	w.hiddenModules, w.projectNames = map[string]bool{}, map[string]string{}
	w.clearBoardCache()
	w.searchQuery, w.priorityFilter, w.tagFilters, w.quickTaskTitles = "", "", nil, map[model.Status]string{}
	w.projectModalState, w.taskModalState, w.trashModalState, w.cmdPaletteState = projectModalState{}, taskModalState{}, trashModalState{}, cmdPaletteState{}
	w.pendingRestoreZip, w.confirmRestoreOpen = "", false
	w.jobListState = jobListState{jobSortBy: jobapplications.SortAppliedDesc, jobPageSize: w.pageSizeForJobs()}
	w.jobCreateState, w.jobCloseState = jobCreateState{}, jobCloseState{}
	w.jobTimelineDesc = true
	w.resetSelectedTaskState()
	w.resetSelectedJobState()
	w.ReloadAll()
	if len(w.activeProjects) > 0 {
		w.activeProjectID = w.activeProjects[0].ID
	} else if w.navPage == NavProjectBoard {
		w.navPage, w.lastProjectPage = NavAllProjects, NavAllProjects
	}
	w.ReloadBoardTasks()
	if w.host.SetTheme != nil {
		w.host.SetTheme(w.themeSetting)
	}
	if w.host.SetUpdateCheckPolicy != nil {
		w.host.SetUpdateCheckPolicy(w.currentUpdateCheckPolicy())
	}
}

func (w *Workbench) TriggerRestoreBackup() {
	if w.IsBusy() || w.IsRestoring() {
		return
	}
	w.confirmRestoreOpen = false
	if zipPath := strings.TrimSpace(w.pendingRestoreZip); zipPath != "" {
		w.CancelRecordingShortcut()
		w.cancelTour()
		w.taskModalOpen, w.projectModalOpen = false, false
		w.setRestoring(true)
		if !w.runAsyncTask("正在校验备份包并执行完整恢复...", func(ctx context.Context) func() {
			res, err := w.app.Backups.Restore(ctx, zipPath)
			if err == nil {
				w.bumpDataEpoch()
			}
			return func() {
				defer w.setRestoring(false)
				if err != nil {
					w.lastRestoreResult, w.lastRestoreError = nil, err.Error()+pick(res.SafetyBackupPath != "", "\n恢复前安全备份："+res.SafetyBackupPath, "")
					return
				}
				w.applyRestoredState(res)
			}
		}) {
			w.setRestoring(false)
		}
	}
}

func (w *Workbench) View(c *ui.Context) {
	targetDark := c.Theme().Dark
	switch w.themeSetting {
	case ThemeLight:
		targetDark = false
	case ThemeDark:
		targetDark = true
	}
	visualDark := w.themeSweep.prepare(c, targetDark)
	c.SetTheme(pick(visualDark, uiDarkTheme, uiLightTheme))
	tk := tokensOf(c)
	if w.recordingShortcutID == "" {
		onAction := func(actionID string, fn func()) {
			if mods, key, ok := w.shortcutBinding(actionID); ok {
				c.OnWindowShortcut(mods, key, func() {
					if !c.ShortcutRepeated() {
						w.navigationKeyboard = true
						fn()
					}
				})
			}
		}
		onNav := func(actionID string, fn func()) {
			onAction(actionID, func() {
				if !w.hasOpenModal() {
					fn()
				}
			})
		}
		onAction(backend.ShortcutNavSettings, w.OpenSettings)
		onAction(backend.ShortcutCommandPalette, func() { w.cmdPaletteFromKeyboard = true; w.ToggleCommandPalette() })
		onNav(backend.ShortcutNavFocus, func() { w.NavigateTo(NavFocus) })
		onNav(backend.ShortcutNavProjects, func() { w.SwitchModule("projects") })
		onNav(backend.ShortcutNavJobs, func() { w.SwitchModule("job_applications") })
	}
	// The topbar floats over the page: pages that scroll as a whole scroll
	// under its glass, the others start below it.
	if w.tourActive && !w.isTourActive() {
		w.cancelTour()
	}
	if w.isTourActive() {
		if w.tourTargets == nil {
			w.tourTargets = make(map[string]ui.Rect)
		} else {
			clear(w.tourTargets)
		}
	}
	if w.topbarHintTargets == nil {
		w.topbarHintTargets = make(map[string]ui.Rect)
	} else {
		clear(w.topbarHintTargets)
	}
	topHeight := topbarHeight(c)
	tourPreview := w.isTourPreviewActive()
	underBar := !tourPreview && scrollsUnderTopbar(w.navPage) && !w.hasSettingErrors()
	w.contentTopInset = pick(underBar, topHeight, 0)
	root := ui.Box(c).Fill().Background(tk.BgLayout).TextColor(tk.Text).FontSize(tk.FontSize)
	w.themeSweep.attachCapture(root)
	w.taskFlight.seen = false
	w.taskFlight.update(c, root, "task-detail", w.detailModalOpen(), pick(w.taskFlight.keyboard, 260*time.Millisecond, 350*time.Millisecond))
	root.ObserveInput(func(e ui.InputEvent) {
		switch e.Kind {
		case ui.InputKeyDown:
			w.navigationKeyboard = true
			if w.recordingShortcutID != "" && !e.Repeat {
				w.handleShortcutRecordKey(e.Mods, e.Key)
			}
		case ui.InputPointerDown:
			w.navigationKeyboard = false
		}
	}).Children(func() {
		host := ui.Column(c).Fill().PaddingTop(pick(underBar, 0, topHeight))
		host.Children(func() {
			w.renderSettingErrors(c)
			group := pick(tourPreview, "projects", topNavGroupKey(w.navPage))
			lastGroup := ui.Local(host, "last-module", func() string { return group })
			request := moduleFocusRequest(c)
			*request = *lastGroup != group && !w.hasOpenModal() && !w.projectsFocusBoard && w.projectsRestoreFocusID == ""
			*lastGroup = group
			index := slices.Index([]string{"focus", "projects", "jobs", "settings", "trash"}, group)
			pane := ui.Column(c.Key("workspace-tab-" + group)).Grow(1).Basis(0).MinWidth(0).MinHeight(0).AlignSelf(ui.Stretch).Background(tk.BgLayout)
			tabPane(c, host, pane, index, w.navigationKeyboard).Children(func() {
				if tourPreview {
					w.renderTourPreviewBoard(c, tk)
					return
				}
				switch w.navPage {
				case NavFocus:
					w.renderFocusView(c, tk)
				case NavArchivedProjects:
					w.renderProjectsView(c, tk, true)
				case NavProjectBoard:
					w.renderBoardView(c, tk)
				case NavJobAll, NavJobActive, NavJobOffer, NavJobClosed:
					w.renderJobApplicationsView(c, tk)
				case NavTrash:
					w.renderTrashView(c, tk)
				case NavSettings:
					w.renderSettingsView(c, tk)
				default:
					w.renderProjectsView(c, tk, false)
				}
			})
			*request = false
		})
		if underBar {
			ui.Box(c.Key("topbar-scroll-edge")).Absolute().Top(0).Left(0).Right(0).Height(topHeight + 10).PassThrough().Material(glassScrollEdge(tk))
		}
		w.renderTopbar(c, tk)
		w.themeSweep.renderOverlay(c)
	})
	w.renderProjectModal(c, tk)
	w.renderTaskCreateModal(c, tk)
	w.renderTaskDetailModal(c, tk, root)
	w.renderJobCreateModal(c, tk)
	w.renderJobDetailModal(c, tk)
	w.renderJobCloseModal(c, tk)
	w.renderJobReopenModal(c, tk)
	w.renderTrashModals(c, tk)
	w.renderSettingsModals(c, tk)
	w.renderCommandPaletteModal(c, tk)
	w.renderUpdateModal(c, tk)
	w.renderOnboardingTour(c, tk)
	w.renderCmdHintOverlay(c, tk)
}
