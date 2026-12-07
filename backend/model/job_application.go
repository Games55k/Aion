package model

import (
	"fmt"
	"net/url"
	"strings"
	"time"
)

type JobStage string

const (
	JobStageApplied    JobStage = "applied"
	JobStageScreening  JobStage = "screening"
	JobStageAssessment JobStage = "assessment"
	JobStageInterview1 JobStage = "interview_1"
	JobStageInterview2 JobStage = "interview_2"
	JobStageInterview3 JobStage = "interview_3"
	JobStageHR         JobStage = "hr"
	JobStageOffer      JobStage = "offer"
)

type (
	JobLifecycle string
	JobOutcome   string
	JobEventType string
)

const (
	JobLifecycleActive          JobLifecycle = "active"
	JobLifecycleClosed          JobLifecycle = "closed"
	JobOutcomeRejected          JobOutcome   = "rejected"
	JobOutcomeOfferAccepted     JobOutcome   = "offer_accepted"
	JobOutcomeOfferDeclined     JobOutcome   = "offer_declined"
	JobOutcomeWithdrawn         JobOutcome   = "withdrawn"
	JobOutcomePositionCancelled JobOutcome   = "position_cancelled"
	JobOutcomeOther             JobOutcome   = "other"
	JobEventCreated             JobEventType = "created"
	JobEventStageChanged        JobEventType = "stage_changed"
	JobEventStageBackfilled     JobEventType = "stage_backfilled"
	JobEventClosed              JobEventType = "closed"
	JobEventReopened            JobEventType = "reopened"
	JobEventNoteAdded           JobEventType = "note_added"
)

var (
	jobStageOrder    = []JobStage{JobStageApplied, JobStageScreening, JobStageAssessment, JobStageInterview1, JobStageInterview2, JobStageInterview3, JobStageHR, JobStageOffer}
	jobStageLabels   = map[JobStage]string{JobStageApplied: "已投递", JobStageScreening: "简历筛选中", JobStageAssessment: "笔试 / 测评", JobStageInterview1: "一面", JobStageInterview2: "二面", JobStageInterview3: "三面", JobStageHR: "HR 面", JobStageOffer: "Offer"}
	jobLifecycleMap  = map[JobLifecycle]string{JobLifecycleActive: "进行中", JobLifecycleClosed: "已结束"}
	jobOutcomeOrder  = []JobOutcome{JobOutcomeRejected, JobOutcomeOfferAccepted, JobOutcomeOfferDeclined, JobOutcomeWithdrawn, JobOutcomePositionCancelled, JobOutcomeOther}
	jobOutcomeLabels = map[JobOutcome]string{JobOutcomeRejected: "未通过", JobOutcomeOfferAccepted: "接受 Offer", JobOutcomeOfferDeclined: "拒绝 Offer", JobOutcomeWithdrawn: "主动放弃", JobOutcomePositionCancelled: "岗位取消", JobOutcomeOther: "其他"}
	jobEventLabels   = map[JobEventType]string{JobEventCreated: "创建投递", JobEventStageChanged: "阶段变更", JobEventStageBackfilled: "补录阶段", JobEventClosed: "流程结束", JobEventReopened: "重新开启", JobEventNoteAdded: "添加备注"}
)

func (s JobStage) Valid() bool       { _, ok := jobStageLabels[s]; return ok }
func (s JobStage) Label() string     { return mapLabel(jobStageLabels, s) }
func AllJobStages() []JobStage       { return append([]JobStage(nil), jobStageOrder...) }
func (l JobLifecycle) Valid() bool   { _, ok := jobLifecycleMap[l]; return ok }
func (l JobLifecycle) Label() string { return mapLabel(jobLifecycleMap, l) }
func (o JobOutcome) Valid() bool     { _, ok := jobOutcomeLabels[o]; return ok }
func (o JobOutcome) Label() string   { return mapLabel(jobOutcomeLabels, o) }
func (o JobOutcome) RequiresOfferStage() bool {
	return o == JobOutcomeOfferAccepted || o == JobOutcomeOfferDeclined
}
func AllJobOutcomes() []JobOutcome   { return append([]JobOutcome(nil), jobOutcomeOrder...) }
func (t JobEventType) Valid() bool   { _, ok := jobEventLabels[t]; return ok }
func (t JobEventType) Label() string { return mapLabel(jobEventLabels, t) }

func mapLabel[K ~string](m map[K]string, k K) string {
	if v, ok := m[k]; ok {
		return v
	}
	return string(k)
}

type JobApplication struct {
	ID             string       `json:"id"`
	CompanyName    string       `json:"company_name"`
	PositionName   string       `json:"position_name"`
	AppliedDate    string       `json:"applied_date"`
	Stage          JobStage     `json:"stage"`
	Lifecycle      JobLifecycle `json:"lifecycle"`
	Outcome        JobOutcome   `json:"outcome,omitempty"`
	ClosureReason  string       `json:"closure_reason,omitempty"`
	ClosedAt       *time.Time   `json:"closed_at,omitempty"`
	ApplicationURL string       `json:"application_url,omitempty"`
	Channel        string       `json:"channel,omitempty"`
	Notes          string       `json:"notes,omitempty"`
	ReachedOffer   bool         `json:"reached_offer"`
	CreatedAt      time.Time    `json:"created_at"`
	UpdatedAt      time.Time    `json:"updated_at"`
	DeletedAt      *time.Time   `json:"deleted_at,omitempty"`
}

type JobApplicationEvent struct {
	ID            string       `json:"id"`
	ApplicationID string       `json:"application_id"`
	EventType     JobEventType `json:"event_type"`
	FromStage     JobStage     `json:"from_stage,omitempty"`
	ToStage       JobStage     `json:"to_stage,omitempty"`
	Outcome       JobOutcome   `json:"outcome,omitempty"`
	Reason        string       `json:"reason,omitempty"`
	Note          string       `json:"note,omitempty"`
	OccurredAt    time.Time    `json:"occurred_at"`
	CreatedAt     time.Time    `json:"created_at"`
}

type JobApplicationStats struct {
	Total   int `json:"total"`
	Active  int `json:"active"`
	Offered int `json:"offered"`
	Closed  int `json:"closed"`
}

func ParseCalendarDate(raw string) (time.Time, error) {
	s := strings.TrimSpace(raw)
	if len(s) != 10 {
		return time.Time{}, fmt.Errorf("%w: date must use YYYY-MM-DD format", ErrInvalid)
	}
	t, err := time.ParseInLocation("2006-01-02", s, time.Local)
	if err != nil {
		return time.Time{}, fmt.Errorf("%w: invalid calendar date %q", ErrInvalid, raw)
	}
	return t, nil
}

func ValidateJobURL(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	if strings.ContainsAny(s, " \t\r\n") {
		return "", fmt.Errorf("%w: application URL cannot contain whitespace", ErrInvalid)
	}
	u, err := url.ParseRequestURI(s)
	if err != nil {
		return "", fmt.Errorf("%w: invalid application URL", ErrInvalid)
	}
	if scheme := strings.ToLower(u.Scheme); (scheme != "http" && scheme != "https") || u.Hostname() == "" {
		return "", fmt.Errorf("%w: application URL must use http or https with a valid host", ErrInvalid)
	}
	return s, nil
}
