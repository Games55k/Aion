package jobapplications

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"time"

	"aion/backend/model"
	"aion/backend/store"
)

type JobView string

const (
	ViewAll    JobView = "all"
	ViewActive JobView = "active"
	ViewOffer  JobView = "offer"
	ViewClosed JobView = "closed"
)

type JobSort string

const (
	SortAppliedDesc JobSort = "applied_desc"
	SortAppliedAsc  JobSort = "applied_asc"
	SortUpdatedDesc JobSort = "updated_desc"
	SortUpdatedAsc  JobSort = "updated_asc"
)

type Filter struct {
	View        JobView
	Query       string
	Stage       model.JobStage
	Outcome     model.JobOutcome
	AppliedDate string
}

type CreateInput struct {
	CompanyName    string         `json:"company_name"`
	PositionName   string         `json:"position_name"`
	AppliedDate    string         `json:"applied_date,omitempty"`
	Stage          model.JobStage `json:"stage,omitempty"`
	ApplicationURL string         `json:"application_url,omitempty"`
	Channel        string         `json:"channel,omitempty"`
	Notes          string         `json:"notes,omitempty"`
}

type UpdateDetailsInput struct {
	ID, CompanyName, PositionName, AppliedDate, ApplicationURL, Channel, Notes string
	ClosureReason                                                              *string
}

type DetailsPatch struct {
	ID             string  `json:"id"`
	CompanyName    *string `json:"company_name,omitempty"`
	PositionName   *string `json:"position_name,omitempty"`
	AppliedDate    *string `json:"applied_date,omitempty"`
	ApplicationURL *string `json:"application_url,omitempty"`
	Channel        *string `json:"channel,omitempty"`
	Notes          *string `json:"notes,omitempty"`
	ClosureReason  *string `json:"closure_reason,omitempty"`
}

type ChangeStageInput struct {
	ID      string         `json:"id"`
	ToStage model.JobStage `json:"to_stage"`
	Note    string         `json:"note,omitempty"`
	EventID string         `json:"-"`
}

type CloseInput struct {
	ID            string           `json:"id"`
	Outcome       model.JobOutcome `json:"outcome"`
	Reason        string           `json:"reason,omitempty"`
	StageOverride model.JobStage   `json:"stage_override,omitempty"`
	EventID       string           `json:"-"`
}

type ReopenInput struct {
	ID      string `json:"id"`
	Note    string `json:"note,omitempty"`
	EventID string `json:"-"`
}

type AddNoteInput struct {
	ApplicationID string `json:"application_id"`
	Note          string `json:"note"`
	OccurredDate  string `json:"occurred_date,omitempty"`
	EventID       string `json:"-"`
}

type BackfillStageInput struct {
	ApplicationID string         `json:"application_id"`
	Stage         model.JobStage `json:"stage"`
	OccurredDate  string         `json:"occurred_date"`
	Note          string         `json:"note,omitempty"`
	EventID       string         `json:"-"`
}

type UpdateEventNoteInput struct {
	ApplicationID, EventID, Note string
}

func matchesNormalizedFilter(app model.JobApplication, view JobView, lowerQuery string, stage model.JobStage, outcome model.JobOutcome, appliedDate string) bool {
	if app.DeletedAt != nil {
		return false
	}
	if (view == ViewActive && app.Lifecycle != model.JobLifecycleActive) ||
		(view == ViewOffer && app.Stage != model.JobStageOffer && !app.ReachedOffer) ||
		(view == ViewClosed && app.Lifecycle != model.JobLifecycleClosed) {
		return false
	}
	if lowerQuery != "" && !model.ContainsFold(app.CompanyName, lowerQuery) && !model.ContainsFold(app.PositionName, lowerQuery) {
		return false
	}
	return (stage == "" || app.Stage == stage) && (outcome == "" || app.Outcome == outcome) && (appliedDate == "" || app.AppliedDate == appliedDate)
}

func (f Filter) Matches(app model.JobApplication) bool {
	return matchesNormalizedFilter(app, f.View, strings.ToLower(strings.TrimSpace(f.Query)), f.Stage, f.Outcome, strings.TrimSpace(f.AppliedDate))
}

func FilterApplications(apps []model.JobApplication, f Filter, sortBy JobSort) []model.JobApplication {
	lowerQuery, appliedDate := strings.ToLower(strings.TrimSpace(f.Query)), strings.TrimSpace(f.AppliedDate)
	out := make([]model.JobApplication, 0, len(apps))
	for _, app := range apps {
		if matchesNormalizedFilter(app, f.View, lowerQuery, f.Stage, f.Outcome, appliedDate) {
			out = append(out, app)
		}
	}
	SortApplications(out, sortBy)
	return out
}

func SortApplications(apps []model.JobApplication, sortBy JobSort) {
	slices.SortFunc(apps, func(a, b model.JobApplication) int {
		var c int
		switch sortBy {
		case SortAppliedAsc:
			c = cmp.Or(cmp.Compare(a.AppliedDate, b.AppliedDate), b.UpdatedAt.Compare(a.UpdatedAt))
		case SortUpdatedDesc:
			c = cmp.Or(b.UpdatedAt.Compare(a.UpdatedAt), cmp.Compare(b.AppliedDate, a.AppliedDate))
		case SortUpdatedAsc:
			c = cmp.Or(a.UpdatedAt.Compare(b.UpdatedAt), cmp.Compare(a.AppliedDate, b.AppliedDate))
		default:
			c = cmp.Or(cmp.Compare(b.AppliedDate, a.AppliedDate), b.UpdatedAt.Compare(a.UpdatedAt))
		}
		return cmp.Or(c, b.CreatedAt.Compare(a.CreatedAt), cmp.Compare(a.ID, b.ID))
	})
}

func ComputeStats(apps []model.JobApplication) model.JobApplicationStats {
	var stats model.JobApplicationStats
	for _, app := range apps {
		if app.DeletedAt != nil {
			continue
		}
		stats.Total++
		if app.Lifecycle == model.JobLifecycleActive {
			stats.Active++
		} else if app.Lifecycle == model.JobLifecycleClosed {
			stats.Closed++
		}
		if app.Stage == model.JobStageOffer || app.ReachedOffer {
			stats.Offered++
		}
	}
	return stats
}

func (s *Service) List(ctx context.Context) ([]model.JobApplication, error) {
	var out []model.JobApplication
	err := s.s.Read(ctx, func(ro *sql.Tx) error {
		var err error
		out, err = store.QueryRows(ctx, ro, selectApplicationColumns+` WHERE deleted_at IS NULL`, func(r *sql.Rows) (model.JobApplication, error) { return scanApplication(r) })
		return err
	})
	if err != nil {
		return nil, err
	}
	SortApplications(out, SortAppliedDesc)
	return out, nil
}

func (s *Service) Get(ctx context.Context, id string) (model.JobApplication, error) {
	var app model.JobApplication
	err := s.s.Read(ctx, func(ro *sql.Tx) error { var err error; app, err = getApplicationTx(ctx, ro, id); return err })
	return app, err
}

func MatchActiveDuplicates(apps []model.JobApplication, companyName, positionName string) []model.JobApplication {
	company, position := strings.TrimSpace(companyName), strings.TrimSpace(positionName)
	if company == "" || position == "" {
		return nil
	}
	var dupes []model.JobApplication
	for _, app := range apps {
		if app.DeletedAt == nil && app.Lifecycle == model.JobLifecycleActive &&
			strings.EqualFold(strings.TrimSpace(app.CompanyName), company) &&
			strings.EqualFold(strings.TrimSpace(app.PositionName), position) {
			dupes = append(dupes, app)
		}
	}
	return dupes
}

func normalizeDetails(company, position, appliedDate, rawURL, channel, notes string) (string, string, string, string, string, string, error) {
	company, position, appliedDate = strings.TrimSpace(company), strings.TrimSpace(position), strings.TrimSpace(appliedDate)
	if company == "" {
		return "", "", "", "", "", "", invalid("公司名称不能为空")
	}
	if position == "" {
		return "", "", "", "", "", "", invalid("岗位名称不能为空")
	}
	if _, err := model.ParseCalendarDate(appliedDate); err != nil {
		return "", "", "", "", "", "", invalid("投递日期不能为空且须为 YYYY-MM-DD 格式")
	}
	appURL, err := model.ValidateJobURL(rawURL)
	if err != nil {
		return "", "", "", "", "", "", err
	}
	return company, position, appliedDate, appURL, strings.TrimSpace(channel), strings.TrimRight(notes, "\r\n"), nil
}

func (s *Service) Create(ctx context.Context, in CreateInput) (model.JobApplication, error) {
	if strings.TrimSpace(in.AppliedDate) == "" {
		in.AppliedDate = s.todayLocalDate()
	}
	company, position, appliedDate, appURL, channel, notes, err := normalizeDetails(
		in.CompanyName, in.PositionName, in.AppliedDate, in.ApplicationURL, in.Channel, in.Notes)
	if err != nil {
		return model.JobApplication{}, err
	}
	stage := cmp.Or(in.Stage, model.JobStageApplied)
	if !stage.Valid() {
		return model.JobApplication{}, invalid("无效的当前阶段 %q", stage)
	}
	occurredTime, err := s.resolveEventTime(appliedDate)
	if err != nil {
		return model.JobApplication{}, err
	}
	nowTS, occurredTS, appID := s.timestamp(), occurredTime.Format(time.RFC3339Nano), model.NewID()
	var created model.JobApplication
	err = s.s.Write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO job_applications(id, company_name, position_name, applied_date, stage, lifecycle, outcome, closure_reason, closed_at, application_url, channel, notes, created_at, updated_at, deleted_at) VALUES(?,?,?,?,?,?,?,?,NULL,?,?,?,?,?,NULL)`,
			appID, company, position, appliedDate, stage, model.JobLifecycleActive, "", "", appURL, channel, notes, nowTS, nowTS); err != nil {
			return err
		}
		if err := insertEventTx(ctx, tx, model.JobApplicationEvent{ID: model.NewID(), ApplicationID: appID, EventType: model.JobEventCreated, ToStage: stage}, occurredTS, nowTS); err != nil {
			return err
		}
		created, err = getApplicationTx(ctx, tx, appID)
		return err
	})
	return created, err
}

func (s *Service) UpdateDetails(ctx context.Context, in UpdateDetailsInput) (model.JobApplication, error) {
	return s.PatchDetails(ctx, DetailsPatch{
		ID: in.ID, CompanyName: &in.CompanyName, PositionName: &in.PositionName,
		AppliedDate: &in.AppliedDate, ApplicationURL: &in.ApplicationURL,
		Channel: &in.Channel, Notes: &in.Notes, ClosureReason: in.ClosureReason,
	})
}

func pickStr(ptr *string, cur string) string {
	if ptr != nil {
		return *ptr
	}
	return cur
}

func (s *Service) PatchDetails(ctx context.Context, patch DetailsPatch) (model.JobApplication, error) {
	var updated model.JobApplication
	err := s.s.Write(ctx, func(tx *sql.Tx) error {
		cur, err := getApplicationTx(ctx, tx, patch.ID)
		if err != nil {
			return err
		}
		company, position, appliedDate, appURL, channel, notes, err := normalizeDetails(
			pickStr(patch.CompanyName, cur.CompanyName), pickStr(patch.PositionName, cur.PositionName),
			pickStr(patch.AppliedDate, cur.AppliedDate), pickStr(patch.ApplicationURL, cur.ApplicationURL),
			pickStr(patch.Channel, cur.Channel), pickStr(patch.Notes, cur.Notes))
		if err != nil {
			return err
		}
		closureReason := cur.ClosureReason
		if patch.ClosureReason != nil {
			trimmed := strings.TrimSpace(*patch.ClosureReason)
			if cur.Lifecycle == model.JobLifecycleActive && trimmed != "" {
				return invalid("进行中的记录不能设置结束原因")
			}
			if cur.Lifecycle == model.JobLifecycleClosed {
				closureReason = trimmed
			} else {
				closureReason = ""
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE job_applications SET company_name=?, position_name=?, applied_date=?, application_url=?, channel=?, notes=?, closure_reason=?, updated_at=? WHERE id=? AND deleted_at IS NULL`,
			company, position, appliedDate, appURL, channel, notes, closureReason, s.timestamp(), patch.ID); err != nil {
			return err
		}
		updated, err = getApplicationTx(ctx, tx, patch.ID)
		return err
	})
	return updated, err
}

func (s *Service) mutateAppWithEvent(ctx context.Context, appID, rawEventID string, fn func(*sql.Tx, model.JobApplication, string, string) error) (model.JobApplication, error) {
	eventID, nowTS := resolveEventID(rawEventID), s.timestamp()
	var updated model.JobApplication
	err := s.s.Write(ctx, func(tx *sql.Tx) error {
		cur, err := getApplicationTx(ctx, tx, appID)
		if err != nil {
			return err
		}
		if _, exists, err := findEventByIDTx(ctx, tx, appID, eventID); err != nil || exists {
			updated = cur
			return err
		}
		if err := fn(tx, cur, eventID, nowTS); err != nil {
			return err
		}
		updated, err = getApplicationTx(ctx, tx, appID)
		return err
	})
	return updated, err
}

func (s *Service) ChangeStage(ctx context.Context, in ChangeStageInput) (model.JobApplication, error) {
	if !in.ToStage.Valid() {
		return model.JobApplication{}, invalid("无效的阶段 %q", in.ToStage)
	}
	note := strings.TrimSpace(in.Note)
	return s.mutateAppWithEvent(ctx, in.ID, in.EventID, func(tx *sql.Tx, cur model.JobApplication, eventID, nowTS string) error {
		if cur.Stage == in.ToStage {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE job_applications SET stage=?, updated_at=? WHERE id=? AND deleted_at IS NULL`, in.ToStage, nowTS, in.ID); err != nil {
			return err
		}
		return insertEventTx(ctx, tx, model.JobApplicationEvent{
			ID: eventID, ApplicationID: in.ID, EventType: model.JobEventStageChanged, FromStage: cur.Stage, ToStage: in.ToStage, Note: note,
		}, nowTS, nowTS)
	})
}

func (s *Service) Close(ctx context.Context, in CloseInput) (model.JobApplication, error) {
	if !in.Outcome.Valid() {
		return model.JobApplication{}, invalid("结束流程必须选择有效的结束结果")
	}
	if in.StageOverride != "" && !in.StageOverride.Valid() {
		return model.JobApplication{}, invalid("无效的阶段 %q", in.StageOverride)
	}
	reason := strings.TrimSpace(in.Reason)
	return s.mutateAppWithEvent(ctx, in.ID, in.EventID, func(tx *sql.Tx, cur model.JobApplication, eventID, nowTS string) error {
		if cur.Lifecycle == model.JobLifecycleClosed {
			return fmt.Errorf("%w: 记录已处于结束状态", model.ErrConflict)
		}
		targetStage := cmp.Or(in.StageOverride, cur.Stage)
		if in.Outcome.RequiresOfferStage() && targetStage != model.JobStageOffer {
			return invalid("选择「%s」要求当前阶段为 Offer", in.Outcome.Label())
		}
		if _, err := tx.ExecContext(ctx, `UPDATE job_applications SET stage=?, lifecycle=?, outcome=?, closure_reason=?, closed_at=?, updated_at=? WHERE id=? AND deleted_at IS NULL`,
			targetStage, model.JobLifecycleClosed, in.Outcome, reason, nowTS, nowTS, in.ID); err != nil {
			return err
		}
		return insertEventTx(ctx, tx, model.JobApplicationEvent{
			ID: eventID, ApplicationID: in.ID, EventType: model.JobEventClosed, FromStage: cur.Stage, ToStage: targetStage, Outcome: in.Outcome, Reason: reason,
		}, nowTS, nowTS)
	})
}

func (s *Service) Reopen(ctx context.Context, in ReopenInput) (model.JobApplication, error) {
	note := strings.TrimSpace(in.Note)
	return s.mutateAppWithEvent(ctx, in.ID, in.EventID, func(tx *sql.Tx, cur model.JobApplication, eventID, nowTS string) error {
		if cur.Lifecycle == model.JobLifecycleActive {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE job_applications SET lifecycle=?, outcome='', closure_reason='', closed_at=NULL, updated_at=? WHERE id=? AND deleted_at IS NULL`,
			model.JobLifecycleActive, nowTS, in.ID); err != nil {
			return err
		}
		return insertEventTx(ctx, tx, model.JobApplicationEvent{
			ID: eventID, ApplicationID: in.ID, EventType: model.JobEventReopened, FromStage: cur.Stage, ToStage: cur.Stage, Outcome: cur.Outcome, Reason: cur.ClosureReason, Note: note,
		}, nowTS, nowTS)
	})
}

func (s *Service) ListEvents(ctx context.Context, applicationID string) ([]model.JobApplicationEvent, error) {
	var events []model.JobApplicationEvent
	err := s.s.Read(ctx, func(ro *sql.Tx) error {
		if _, err := getApplicationTx(ctx, ro, applicationID); err != nil {
			return err
		}
		var err error
		events, err = store.QueryRows(ctx, ro, `SELECT id, application_id, event_type, from_stage, to_stage, outcome, reason, note, occurred_at, created_at FROM job_application_events WHERE application_id = ?`, func(r *sql.Rows) (model.JobApplicationEvent, error) { return scanEvent(r) }, applicationID)
		return err
	})
	if err != nil {
		return nil, err
	}
	slices.SortFunc(events, func(a, b model.JobApplicationEvent) int {
		return cmp.Or(a.OccurredAt.Compare(b.OccurredAt), a.CreatedAt.Compare(b.CreatedAt), cmp.Compare(a.ID, b.ID))
	})
	return events, nil
}

func (s *Service) appendEvent(ctx context.Context, appID, rawEventID string, occurred time.Time, ev model.JobApplicationEvent) (model.JobApplicationEvent, error) {
	ev.ID, ev.ApplicationID = resolveEventID(rawEventID), appID
	occurredTS := occurred.Format(time.RFC3339Nano)
	var created model.JobApplicationEvent
	err := s.s.Write(ctx, func(tx *sql.Tx) error {
		if _, err := getApplicationTx(ctx, tx, appID); err != nil {
			return err
		}
		if existing, exists, err := findEventByIDTx(ctx, tx, appID, ev.ID); err != nil || exists {
			created = existing
			return err
		}
		nowTS := s.timestamp()
		if err := insertEventTx(ctx, tx, ev, occurredTS, nowTS); err != nil {
			return err
		}
		if err := touchApplicationTx(ctx, tx, appID, nowTS); err != nil {
			return err
		}
		var err error
		created, _, err = findEventByIDTx(ctx, tx, appID, ev.ID)
		return err
	})
	return created, err
}

func (s *Service) AddNoteEvent(ctx context.Context, in AddNoteInput) (model.JobApplicationEvent, error) {
	note := strings.TrimSpace(in.Note)
	if note == "" {
		return model.JobApplicationEvent{}, invalid("时间线备注不能为空")
	}
	occurred, err := s.resolveEventTime(in.OccurredDate)
	if err != nil {
		return model.JobApplicationEvent{}, err
	}
	return s.appendEvent(ctx, in.ApplicationID, in.EventID, occurred, model.JobApplicationEvent{EventType: model.JobEventNoteAdded, Note: note})
}

func (s *Service) BackfillStageEvent(ctx context.Context, in BackfillStageInput) (model.JobApplicationEvent, error) {
	if !in.Stage.Valid() {
		return model.JobApplicationEvent{}, invalid("无效的补录阶段 %q", in.Stage)
	}
	dateStr := strings.TrimSpace(in.OccurredDate)
	if _, err := model.ParseCalendarDate(dateStr); err != nil {
		return model.JobApplicationEvent{}, invalid("补录日期不能为空且须为 YYYY-MM-DD 格式")
	}
	occurred, err := s.resolveEventTime(dateStr)
	if err != nil {
		return model.JobApplicationEvent{}, err
	}
	return s.appendEvent(ctx, in.ApplicationID, in.EventID, occurred, model.JobApplicationEvent{
		EventType: model.JobEventStageBackfilled, ToStage: in.Stage, Note: strings.TrimSpace(in.Note),
	})
}

func (s *Service) withEvent(ctx context.Context, appID, eventID string, fn func(*sql.Tx, string, string, model.JobApplicationEvent, bool) error) error {
	appID, eventID = strings.TrimSpace(appID), strings.TrimSpace(eventID)
	if appID == "" || eventID == "" {
		return invalid("投递记录与事件标识不能为空")
	}
	return s.s.Write(ctx, func(tx *sql.Tx) error {
		if _, err := getApplicationTx(ctx, tx, appID); err != nil {
			return err
		}
		existing, exists, err := findEventByIDTx(ctx, tx, appID, eventID)
		if err != nil {
			return err
		}
		return fn(tx, appID, eventID, existing, exists)
	})
}

func (s *Service) UpdateEventNote(ctx context.Context, in UpdateEventNoteInput) (model.JobApplicationEvent, error) {
	note := strings.TrimSpace(in.Note)
	var updated model.JobApplicationEvent
	err := s.withEvent(ctx, in.ApplicationID, in.EventID, func(tx *sql.Tx, appID, eventID string, existing model.JobApplicationEvent, exists bool) error {
		if !exists {
			return model.ErrNotFound
		}
		if existing.EventType == model.JobEventNoteAdded && note == "" {
			return invalid("时间线备注不能为空")
		}
		if _, err := tx.ExecContext(ctx, `UPDATE job_application_events SET note=? WHERE id=? AND application_id=?`, note, eventID, appID); err != nil {
			return err
		}
		if err := touchApplicationTx(ctx, tx, appID, s.timestamp()); err != nil {
			return err
		}
		var err error
		updated, _, err = findEventByIDTx(ctx, tx, appID, eventID)
		return err
	})
	return updated, err
}

func (s *Service) DeleteEvent(ctx context.Context, applicationID, eventID string) error {
	return s.withEvent(ctx, applicationID, eventID, func(tx *sql.Tx, appID, evID string, existing model.JobApplicationEvent, exists bool) error {
		if !exists {
			return nil
		}
		if existing.EventType == model.JobEventCreated {
			return invalid("初始创建节点不可删除")
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM job_application_events WHERE id=? AND application_id=?`, evID, appID); err != nil {
			return err
		}
		return touchApplicationTx(ctx, tx, appID, s.timestamp())
	})
}
