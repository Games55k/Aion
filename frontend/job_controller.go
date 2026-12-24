package frontend

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"aion/backend/jobapplications"
	"aion/backend/model"
)

func (w *Workbench) jobSelected() bool { return w.selectedJobID != "" && w.detailJob != nil }
func formatCalendarDate(t time.Time) string {
	return pick(t.IsZero(), "", t.In(time.Local).Format("2006-01-02"))
}
func parseCalendarDateValue(raw string) time.Time {
	t, _ := model.ParseCalendarDate(strings.TrimSpace(raw))
	return t
}

func (w *Workbench) resetSelectedJobState() {
	w.jobDetailState = jobDetailState{
		jobSaveState: "saved", jobBackfillStage: string(model.JobStageInterview1), jobTimelineDesc: w.jobTimelineDesc,
	}
}

func (w *Workbench) syncDetailFromJob(app model.JobApplication) {
	cp := app
	w.selectedJobID, w.detailJob, w.detailJobEpoch = app.ID, &cp, w.currentDataEpoch()
	w.editJobCompany, w.editJobPosition, w.editJobAppliedDate = app.CompanyName, app.PositionName, parseCalendarDateValue(app.AppliedDate)
	w.editJobURL, w.editJobChannel, w.editJobNotes, w.editJobClosureReason = app.ApplicationURL, app.Channel, app.Notes, app.ClosureReason
	w.editJobReasonDirty, w.jobDirty, w.jobSaveState, w.jobSaveErr = false, false, "saved", ""
}

func (w *Workbench) jobInputFromDraft() jobapplications.UpdateDetailsInput {
	in := jobapplications.UpdateDetailsInput{
		ID: w.selectedJobID, CompanyName: strings.TrimSpace(w.editJobCompany), PositionName: strings.TrimSpace(w.editJobPosition),
		AppliedDate: formatCalendarDate(w.editJobAppliedDate), ApplicationURL: strings.TrimSpace(w.editJobURL),
		Channel: strings.TrimSpace(w.editJobChannel), Notes: strings.TrimRight(w.editJobNotes, "\r\n"),
	}
	if w.editJobReasonDirty && w.detailJob != nil && w.detailJob.Lifecycle == model.JobLifecycleClosed {
		r := strings.TrimSpace(w.editJobClosureReason)
		in.ClosureReason = &r
	}
	return in
}

func (w *Workbench) hasUnsavedChangesFromDetailJob() bool {
	if w.detailJob == nil {
		return false
	}
	app, in := *w.detailJob, w.jobInputFromDraft()
	app.CompanyName, app.PositionName, app.AppliedDate = in.CompanyName, in.PositionName, in.AppliedDate
	app.ApplicationURL, app.Channel, app.Notes = in.ApplicationURL, in.Channel, in.Notes
	if in.ClosureReason != nil && app.Lifecycle == model.JobLifecycleClosed {
		app.ClosureReason = *in.ClosureReason
	}
	return app != *w.detailJob
}

func (w *Workbench) TouchJobDetailField() {
	if w.jobSelected() {
		w.jobDirty = true
		_ = w.SaveSelectedJob()
	}
}

func (w *Workbench) SaveSelectedJob() error {
	if !w.jobSelected() {
		return nil
	}
	if w.IsRestoring() || w.detailJobEpoch != w.currentDataEpoch() {
		return fmt.Errorf("%w: backup restore in progress", model.ErrConflict)
	}
	updated, err := w.app.JobApplications.UpdateDetails(context.Background(), w.jobInputFromDraft())
	if err == nil {
		w.detailJob, w.jobLastSavedAt = &updated, w.now()
		w.upsertJobInCache(updated)
		w.jobDirty, w.editJobReasonDirty, w.jobSaveState, w.jobSaveErr = false, false, "saved", ""
		return nil
	}
	w.jobDirty, w.jobSaveErr, w.jobSaveState = true, err.Error(), pick(errors.Is(err, model.ErrInvalid), "validation_error", "error")
	return err
}

func (w *Workbench) DiscardJobChanges() {
	if !w.IsRestoring() && w.jobSelected() {
		w.syncDetailFromJob(*w.detailJob)
	}
}

func (w *Workbench) ReloadJobApplications() {
	if apps, err := w.app.JobApplications.List(context.Background()); err == nil {
		w.jobApps = apps
		w.refreshJobCacheDerived()
	}
}

func (w *Workbench) activeJobView() jobapplications.JobView {
	return pick(w.navPage == NavJobActive, jobapplications.ViewActive, pick(w.navPage == NavJobOffer, jobapplications.ViewOffer, pick(w.navPage == NavJobClosed, jobapplications.ViewClosed, jobapplications.ViewAll)))
}

func (w *Workbench) rebuildJobDerived() {
	w.filteredJobApps = jobapplications.FilterApplications(w.jobApps, jobapplications.Filter{
		View: w.activeJobView(), Query: w.jobSearchQuery,
		Stage: model.JobStage(w.jobStageFilter), Outcome: model.JobOutcome(w.jobOutcomeFilter),
		AppliedDate: formatCalendarDate(w.jobAppliedDateFilter),
	}, w.jobSortBy)
	w.clampJobPage()
}

func (w *Workbench) pageSizeForJobs() int { return pick(w.jobPageSize <= 0, 20, w.jobPageSize) }

func (w *Workbench) clampJobPage() {
	w.jobPage = pick(len(w.filteredJobApps) == 0, 0, max(0, min(w.jobPage, (len(w.filteredJobApps)-1)/w.pageSizeForJobs())))
}

func (w *Workbench) pagedJobApps() ([]model.JobApplication, int, int) {
	w.clampJobPage()
	total := len(w.filteredJobApps)
	if total == 0 {
		return nil, 0, 1
	}
	size := w.pageSizeForJobs()
	start := w.jobPage * size
	return w.filteredJobApps[start:min(start+size, total)], w.jobPage, (total-1)/size + 1
}

func (w *Workbench) refreshJobCacheDerived() {
	w.jobStats = jobapplications.ComputeStats(w.jobApps)
	w.rebuildJobDerived()
}

func (w *Workbench) upsertJobInCache(app model.JobApplication) {
	if i := slices.IndexFunc(w.jobApps, func(a model.JobApplication) bool { return a.ID == app.ID }); i >= 0 {
		w.jobApps[i] = app
	} else {
		w.jobApps = append(w.jobApps, app)
	}
	w.refreshJobCacheDerived()
}

func (w *Workbench) SetJobPage(page int) { w.jobPage = page; w.clampJobPage() }
func (w *Workbench) ClearJobFilters() {
	w.jobSearchQuery, w.jobStageFilter, w.jobOutcomeFilter, w.jobAppliedDateFilter, w.jobPage = "", "", "", time.Time{}, 0
	w.rebuildJobDerived()
}
func (w *Workbench) activeDuplicateMatches(company, position string) []model.JobApplication {
	return jobapplications.MatchActiveDuplicates(w.jobApps, company, position)
}

func (w *Workbench) OpenJobCreateModal() {
	if !w.IsRestoring() {
		w.cancelTour()
		w.jobCreateState = jobCreateState{jobCreateOpen: true, jobCreateAppliedDate: w.now().In(time.Local), jobCreateStage: string(model.JobStageApplied)}
	}
}

func (w *Workbench) SubmitJobCreateModal() {
	if w.IsRestoring() {
		return
	}
	appliedDate := formatCalendarDate(w.jobCreateAppliedDate)
	if appliedDate == "" {
		w.jobCreateErr = "请选择投递日期"
		return
	}
	created, err := w.app.JobApplications.Create(context.Background(), jobapplications.CreateInput{
		CompanyName: w.jobCreateCompany, PositionName: w.jobCreatePosition, AppliedDate: appliedDate,
		Stage:          model.JobStage(textOr(w.jobCreateStage, string(model.JobStageApplied))),
		ApplicationURL: w.jobCreateURL, Channel: w.jobCreateChannel, Notes: w.jobCreateNotes,
	})
	if err != nil {
		w.jobCreateErr = err.Error()
		return
	}
	w.jobCreateOpen, w.jobCreateErr, w.jobPage = false, "", 0
	w.upsertJobInCache(created)
}

func (w *Workbench) SelectJobApplication(appID string) {
	if w.IsRestoring() || appID == "" {
		return
	}
	if w.selectedJobID == appID && w.detailJob != nil {
		w.jobDetailOpen = true
		return
	}
	if w.flushPendingOrRevealDraft() != nil {
		return
	}
	ctx := context.Background()
	app, err := w.app.JobApplications.Get(ctx, appID)
	if err != nil {
		return
	}
	events, err := w.app.JobApplications.ListEvents(ctx, appID)
	if err != nil {
		return
	}
	now := w.now().In(time.Local)
	w.resetSelectedJobState()
	w.jobDetailOpen, w.jobDetailFocusFirst, w.jobDetailRestoreFocusID, w.jobLastSavedAt = true, true, "", time.Time{}
	w.detailJobEvents, w.jobNoteDate, w.jobBackfillDate = events, now, now
	w.syncDetailFromJob(app)
}

func (w *Workbench) CloseJobDetail() {
	if w.flushPendingOrRevealDraft() != nil {
		return
	}
	prevID := w.selectedJobID
	w.resetSelectedJobState()
	if prevID != "" && isJobNavPage(w.navPage) {
		w.jobDetailRestoreFocusID = prevID
	}
}

func (w *Workbench) applyJobWorkflow(appID string, updated model.JobApplication, syncReason bool) {
	w.upsertJobInCache(updated)
	if w.selectedJobID != appID || w.detailJob == nil {
		return
	}
	w.detailJob.Stage, w.detailJob.Lifecycle, w.detailJob.Outcome = updated.Stage, updated.Lifecycle, updated.Outcome
	w.detailJob.ClosureReason, w.detailJob.ClosedAt, w.detailJob.ReachedOffer, w.detailJob.UpdatedAt = updated.ClosureReason, updated.ClosedAt, updated.ReachedOffer, updated.UpdatedAt
	if syncReason {
		w.editJobClosureReason, w.editJobReasonDirty = updated.ClosureReason, false
	}
	if events, err := w.app.JobApplications.ListEvents(context.Background(), appID); err == nil {
		w.detailJobEvents = events
	}
}

func (w *Workbench) refreshJobEventsAfterMutation(appID string) {
	ctx := context.Background()
	if updated, err := w.app.JobApplications.Get(ctx, appID); err == nil {
		w.upsertJobInCache(updated)
		if w.selectedJobID == appID && w.detailJob != nil {
			w.detailJob.UpdatedAt = updated.UpdatedAt
		}
	}
	if events, err := w.app.JobApplications.ListEvents(ctx, appID); err == nil && w.selectedJobID == appID {
		w.detailJobEvents = events
	}
}

func (w *Workbench) ChangeJobStage(appID string, toStage model.JobStage) {
	if !w.IsRestoring() && toStage.Valid() {
		if updated, err := w.app.JobApplications.ChangeStage(context.Background(), jobapplications.ChangeStageInput{ID: appID, ToStage: toStage}); err == nil {
			w.applyJobWorkflow(appID, updated, false)
		}
	}
}

func (w *Workbench) currentStageForJob(appID string) model.JobStage {
	if w.selectedJobID == appID && w.detailJob != nil {
		return w.detailJob.Stage
	}
	if i := slices.IndexFunc(w.jobApps, func(a model.JobApplication) bool { return a.ID == appID }); i >= 0 {
		return w.jobApps[i].Stage
	}
	return ""
}

func (w *Workbench) QuickCloseJobApplication(appID string, outcome model.JobOutcome) {
	if !w.canMutate() || appID == "" || !outcome.Valid() {
		return
	}
	if outcome.RequiresOfferStage() && w.currentStageForJob(appID) != model.JobStageOffer {
		w.OpenJobCloseModal(appID)
		if w.jobCloseOpen {
			w.jobCloseOutcome = string(outcome)
		}
		return
	}
	if updated, err := w.app.JobApplications.Close(context.Background(), jobapplications.CloseInput{ID: appID, Outcome: outcome}); err == nil {
		w.applyJobWorkflow(appID, updated, true)
	}
}

func (w *Workbench) OpenJobCloseModal(appID string) {
	if w.canMutate() {
		w.jobCloseAppID, w.jobCloseOutcome, w.jobCloseReason, w.jobCloseConfirmOffer, w.jobCloseErr, w.jobCloseOpen = appID, string(model.JobOutcomeRejected), "", false, "", true
	}
}

func (w *Workbench) SubmitJobCloseModal() {
	if w.IsRestoring() || w.jobCloseAppID == "" {
		return
	}
	outcome := model.JobOutcome(w.jobCloseOutcome)
	var stageOverride model.JobStage
	if outcome.RequiresOfferStage() && w.currentStageForJob(w.jobCloseAppID) != model.JobStageOffer {
		if !w.jobCloseConfirmOffer {
			w.jobCloseErr = fmt.Sprintf("选择「%s」要求阶段为 Offer，请勾选确认同步调整阶段为 Offer", outcome.Label())
			return
		}
		stageOverride = model.JobStageOffer
	}
	updated, err := w.app.JobApplications.Close(context.Background(), jobapplications.CloseInput{
		ID: w.jobCloseAppID, Outcome: outcome, Reason: strings.TrimSpace(w.jobCloseReason), StageOverride: stageOverride,
	})
	if err != nil {
		w.jobCloseErr = err.Error()
		return
	}
	appID := w.jobCloseAppID
	w.jobCloseOpen, w.jobCloseErr = false, ""
	w.applyJobWorkflow(appID, updated, true)
}

func (w *Workbench) OpenJobReopenModal(appID string) {
	if !w.IsRestoring() && appID != "" {
		w.jobReopenAppID, w.jobReopenNote, w.jobReopenOpen = appID, "", true
	}
}

func (w *Workbench) SubmitJobReopenModal() {
	if w.IsRestoring() || w.jobReopenAppID == "" {
		return
	}
	appID, note := w.jobReopenAppID, strings.TrimSpace(w.jobReopenNote)
	w.jobReopenOpen, w.jobReopenAppID, w.jobReopenNote = false, "", ""
	w.reopenJobWithNote(appID, note)
}

func (w *Workbench) ReopenJobApplication(appID string) { w.reopenJobWithNote(appID, "") }

func (w *Workbench) reopenJobWithNote(appID, note string) {
	if w.canMutate() && appID != "" {
		if updated, err := w.app.JobApplications.Reopen(context.Background(), jobapplications.ReopenInput{ID: appID, Note: note}); err == nil {
			w.applyJobWorkflow(appID, updated, true)
		}
	}
}

func (w *Workbench) AddJobTimelineNote(appID string) {
	if w.IsRestoring() || appID == "" {
		return
	}
	if _, err := w.app.JobApplications.AddNoteEvent(context.Background(), jobapplications.AddNoteInput{
		ApplicationID: appID, Note: w.jobNoteInput, OccurredDate: formatCalendarDate(w.jobNoteDate),
	}); err != nil {
		w.jobNoteErr = err.Error()
		return
	}
	w.jobNoteErr, w.jobNoteInput = "", ""
	w.refreshJobEventsAfterMutation(appID)
}

func (w *Workbench) BackfillJobStageEvent(appID string) {
	if w.IsRestoring() || appID == "" {
		return
	}
	if _, err := w.app.JobApplications.BackfillStageEvent(context.Background(), jobapplications.BackfillStageInput{
		ApplicationID: appID, Note: w.jobBackfillNote, Stage: model.JobStage(w.jobBackfillStage), OccurredDate: formatCalendarDate(w.jobBackfillDate),
	}); err != nil {
		w.jobBackfillErr = err.Error()
		return
	}
	w.jobBackfillErr, w.jobBackfillNote = "", ""
	w.refreshJobEventsAfterMutation(appID)
}

func (w *Workbench) StartEditJobTimelineEvent(ev model.JobApplicationEvent) {
	if !w.IsRestoring() && ev.ID != "" {
		w.editingJobEventID, w.editingJobEventNote = ev.ID, ev.Note
	}
}
func (w *Workbench) CancelEditJobTimelineEvent() { w.editingJobEventID, w.editingJobEventNote = "", "" }

func (w *Workbench) SaveJobTimelineEventNote(appID, eventID string) {
	if !w.IsRestoring() && appID != "" && eventID != "" {
		if _, err := w.app.JobApplications.UpdateEventNote(context.Background(), jobapplications.UpdateEventNoteInput{
			ApplicationID: appID, EventID: eventID, Note: w.editingJobEventNote,
		}); err == nil {
			w.CancelEditJobTimelineEvent()
			w.refreshJobEventsAfterMutation(appID)
		}
	}
}

func (w *Workbench) DeleteJobTimelineEvent(appID, eventID string) {
	if !w.IsRestoring() && appID != "" && eventID != "" {
		if w.app.JobApplications.DeleteEvent(context.Background(), appID, eventID) == nil {
			if w.editingJobEventID == eventID {
				w.CancelEditJobTimelineEvent()
			}
			w.refreshJobEventsAfterMutation(appID)
		}
	}
}

func (w *Workbench) DeleteJobApplication(appID string) {
	if w.IsRestoring() || appID == "" || w.app.JobApplications.Delete(context.Background(), appID) != nil {
		return
	}
	if w.selectedJobID == appID {
		w.resetSelectedJobState()
	}
	w.jobApps = slices.DeleteFunc(w.jobApps, func(a model.JobApplication) bool { return a.ID == appID })
	w.refreshJobCacheDerived()
	w.ReloadTrash()
}

func (w *Workbench) OpenJobURL(rawURL string) {
	if cleaned, err := model.ValidateJobURL(rawURL); err == nil && cleaned != "" && w.host.OpenURL != nil {
		_ = w.host.OpenURL(cleaned)
	}
}
