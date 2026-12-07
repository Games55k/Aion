// Package ipc provides safe local-only RPC over a Unix domain socket so external
// processes can share a running Aion GUI instance's Store without lock conflicts.
package ipc

import (
	"encoding/json"
	"errors"
	"fmt"

	"aion/backend/jobapplications"
	"aion/backend/model"
	"aion/backend/projects"
)

const (
	MethodWorkspaceSummary  = "workspace.summary"
	MethodProjectsList      = "projects.list"
	MethodProjectsCreate    = "projects.create"
	MethodProjectsUpdate    = "projects.update"
	MethodProjectsArchive   = "projects.archive"
	MethodProjectsTrash     = "projects.trash"
	MethodTasksList         = "tasks.list"
	MethodTasksSearch       = "tasks.search"
	MethodTasksGet          = "tasks.get"
	MethodTasksCreate       = "tasks.create"
	MethodTasksUpdate       = "tasks.update"
	MethodTasksMove         = "tasks.move"
	MethodTasksAttach       = "tasks.attach"
	MethodTasksTrash        = "tasks.trash"
	MethodJobsList          = "jobs.list"
	MethodJobsGet           = "jobs.get"
	MethodJobsCreate        = "jobs.create"
	MethodJobsUpdate        = "jobs.update"
	MethodJobsChangeStage   = "jobs.change_stage"
	MethodJobsAddNote       = "jobs.add_note"
	MethodJobsBackfillStage = "jobs.backfill_stage"
	MethodJobsClose         = "jobs.close"
	MethodJobsReopen        = "jobs.reopen"
	MethodJobsTrash         = "jobs.trash"
	MethodTrashList         = "trash.list"
	MethodTrashRestore      = "trash.restore"
)

type ChangeScope string

const (
	ScopeProjects ChangeScope = "projects"
	ScopeTasks    ChangeScope = "tasks"
	ScopeJobs     ChangeScope = "job_applications"
	ScopeTrash    ChangeScope = "trash"
)

type ChangeEvent struct {
	Scope     ChangeScope `json:"scope"`
	ProjectID string      `json:"project_id,omitempty"`
	TaskID    string      `json:"task_id,omitempty"`
	JobID     string      `json:"job_id,omitempty"`
}

const (
	ErrCodeInvalid       = "invalid"
	ErrCodeNotFound      = "not_found"
	ErrCodeConflict      = "conflict"
	ErrCodeParentDeleted = "parent_deleted"
	ErrCodeUnknownMethod = "unknown_method"
	ErrCodeInternal      = "internal"
)

type RPCError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *RPCError) Error() string {
	if e == nil {
		return ""
	}
	if e.Code == "" {
		return e.Message
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

var codeToModelErr = map[string]error{
	ErrCodeNotFound: model.ErrNotFound, ErrCodeInvalid: model.ErrInvalid,
	ErrCodeConflict: model.ErrConflict, ErrCodeParentDeleted: model.ErrParentDeleted,
}

func (e *RPCError) Is(target error) bool { return e != nil && codeToModelErr[e.Code] == target }

func encodeError(err error) *RPCError {
	if err == nil {
		return nil
	}
	var rpcErr *RPCError
	if errors.As(err, &rpcErr) {
		return rpcErr
	}
	code := ErrCodeInternal
	for _, p := range []struct {
		t error
		c string
	}{{model.ErrParentDeleted, ErrCodeParentDeleted}, {model.ErrNotFound, ErrCodeNotFound}, {model.ErrConflict, ErrCodeConflict}, {model.ErrInvalid, ErrCodeInvalid}} {
		if errors.Is(err, p.t) {
			code = p.c
			break
		}
	}
	return &RPCError{Code: code, Message: err.Error()}
}

type rpcRequest struct {
	Method string          `json:"method"`
	Params json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	Result json.RawMessage `json:"result,omitempty"`
	Error  *RPCError       `json:"error,omitempty"`
}

type WorkspaceSummary struct {
	Projects      []ProjectSummaryItem      `json:"projects"`
	ArchivedCount int                       `json:"archived_projects_count"`
	JobStats      model.JobApplicationStats `json:"job_stats"`
	ActiveJobs    []model.JobApplication    `json:"active_jobs"`
	TrashCount    int                       `json:"trash_count"`
}

type ProjectSummaryItem struct {
	Project    model.Project `json:"project"`
	Planned    int           `json:"planned"`
	InProgress int           `json:"in_progress"`
	Done       int           `json:"done"`
	Total      int           `json:"total"`
}

type (
	ListProjectsParams     = projects.ProjectFilter
	CreateProjectParams    = projects.ProjectInput
	CreateJobParams        = jobapplications.CreateInput
	UpdateJobParams        = jobapplications.DetailsPatch
	ChangeJobStageParams   = jobapplications.ChangeStageInput
	AddJobNoteParams       = jobapplications.AddNoteInput
	BackfillJobStageParams = jobapplications.BackfillStageInput
	CloseJobParams         = jobapplications.CloseInput
	ReopenJobParams        = jobapplications.ReopenInput
)

type IDParams struct {
	ID string `json:"id"`
}
type OKResult struct {
	OK bool `json:"ok"`
}
type RestoreTrashParams struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}
type AttachTaskFileParams struct {
	TaskID string `json:"task_id"`
	Path   string `json:"path"`
}
type TaskSearchItem struct {
	Task        model.Task `json:"task"`
	ProjectName string     `json:"project_name"`
}
type TaskDetail struct {
	Task        model.Task         `json:"task"`
	Attachments []model.Attachment `json:"attachments"`
}
type ListJobsResult struct {
	Stats        model.JobApplicationStats `json:"stats"`
	Applications []model.JobApplication    `json:"applications"`
}
type JobDetail struct {
	Application model.JobApplication        `json:"application"`
	Events      []model.JobApplicationEvent `json:"events"`
}
type ArchiveProjectParams struct {
	ID       string `json:"id"`
	Archived bool   `json:"archived"`
}
type MoveTaskParams struct {
	ID     string       `json:"id"`
	Status model.Status `json:"status"`
	Index  int          `json:"index"`
}

type UpdateProjectParams struct {
	ID          string  `json:"id"`
	Name        *string `json:"name,omitempty"`
	Icon        *string `json:"icon,omitempty"`
	Description *string `json:"description,omitempty"`
}

type ListTasksParams struct {
	ProjectID string         `json:"project_id"`
	Query     string         `json:"query,omitempty"`
	Tags      []string       `json:"tags,omitempty"`
	Status    model.Status   `json:"status,omitempty"`
	Priority  model.Priority `json:"priority,omitempty"`
}

type SearchTasksParams struct {
	ProjectID       string         `json:"project_id,omitempty"`
	IncludeArchived bool           `json:"include_archived,omitempty"`
	Query           string         `json:"query,omitempty"`
	Tags            []string       `json:"tags,omitempty"`
	Status          model.Status   `json:"status,omitempty"`
	Priority        model.Priority `json:"priority,omitempty"`
	DueBefore       string         `json:"due_before,omitempty"`
	DueAfter        string         `json:"due_after,omitempty"`
	HasDueDate      *bool          `json:"has_due_date,omitempty"`
	Limit           int            `json:"limit,omitempty"`
}

type CreateTaskParams struct {
	ProjectID   string          `json:"project_id"`
	Title       string          `json:"title"`
	Description string          `json:"description,omitempty"`
	Status      model.Status    `json:"status,omitempty"`
	Priority    model.Priority  `json:"priority,omitempty"`
	Tags        []string        `json:"tags,omitempty"`
	Subtasks    []model.Subtask `json:"subtasks,omitempty"`
	DueDate     string          `json:"due_date,omitempty"`
}

type UpdateTaskParams struct {
	ID          string           `json:"id"`
	Title       *string          `json:"title,omitempty"`
	Description *string          `json:"description,omitempty"`
	Status      *model.Status    `json:"status,omitempty"`
	Priority    *model.Priority  `json:"priority,omitempty"`
	Tags        *[]string        `json:"tags,omitempty"`
	Subtasks    *[]model.Subtask `json:"subtasks,omitempty"`
	DueDate     *string          `json:"due_date,omitempty"`
}

type ListJobsParams struct {
	View        string           `json:"view,omitempty"`
	Query       string           `json:"query,omitempty"`
	Stage       model.JobStage   `json:"stage,omitempty"`
	Outcome     model.JobOutcome `json:"outcome,omitempty"`
	AppliedDate string           `json:"applied_date,omitempty"`
	Sort        string           `json:"sort,omitempty"`
}
