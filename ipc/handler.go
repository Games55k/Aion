package ipc

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"aion/backend"
	"aion/backend/jobapplications"
	"aion/backend/model"
	"aion/backend/projects"
)

type Handler struct {
	app      *backend.App
	onChange func(ChangeEvent)
}

func NewHandler(app *backend.App, onChange func(ChangeEvent)) *Handler {
	return &Handler{app: app, onChange: onChange}
}

func (h *Handler) notify(ev ChangeEvent) {
	if h.onChange != nil {
		h.onChange(ev)
	}
}

func withReq[R any](v, msg string, fn func() (R, error)) (R, error) {
	if strings.TrimSpace(v) == "" {
		var zero R
		return zero, fmt.Errorf("%w: %s", model.ErrInvalid, msg)
	}
	return fn()
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

func rpc[P, R any](raw json.RawMessage, fn func(P) (R, error)) (any, error) {
	var p P
	if len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, fmt.Errorf("%w: invalid parameters: %v", model.ErrInvalid, err)
		}
	}
	return fn(p)
}

func rpcMut[P, R any](h *Handler, raw json.RawMessage, fn func(P) (R, error), evFn func(P, R) ChangeEvent) (any, error) {
	return rpc(raw, func(p P) (R, error) {
		res, err := fn(p)
		if err == nil {
			h.notify(evFn(p, res))
		}
		return res, err
	})
}

func rpcID[R any](raw json.RawMessage, fn func(string) (R, error)) (any, error) {
	return rpc(raw, func(p IDParams) (R, error) {
		return withReq(p.ID, "id is required", func() (R, error) { return fn(p.ID) })
	})
}

func rpcProject[P any](h *Handler, raw json.RawMessage, fn func(P) (model.Project, error)) (any, error) {
	return rpcMut(h, raw, fn, func(_ P, res model.Project) ChangeEvent { return ChangeEvent{Scope: ScopeProjects, ProjectID: res.ID} })
}

func rpcTask[P any](h *Handler, raw json.RawMessage, fn func(P) (model.Task, error)) (any, error) {
	return rpcMut(h, raw, fn, func(_ P, res model.Task) ChangeEvent {
		return ChangeEvent{Scope: ScopeTasks, ProjectID: res.ProjectID, TaskID: res.ID}
	})
}

func rpcJob[P any](h *Handler, raw json.RawMessage, fn func(P) (model.JobApplication, error)) (any, error) {
	return rpcMut(h, raw, fn, func(_ P, res model.JobApplication) ChangeEvent { return ChangeEvent{Scope: ScopeJobs, JobID: res.ID} })
}

func rpcJobEv[P any](h *Handler, raw json.RawMessage, fn func(P) (model.JobApplicationEvent, error)) (any, error) {
	return rpcMut(h, raw, fn, func(_ P, ev model.JobApplicationEvent) ChangeEvent {
		return ChangeEvent{Scope: ScopeJobs, JobID: ev.ApplicationID}
	})
}

func rpcTrash(h *Handler, raw json.RawMessage, del func(string) error, ev func(string) ChangeEvent) (any, error) {
	return rpcID(raw, func(id string) (OKResult, error) {
		err := del(id)
		if err == nil {
			h.notify(ev(id))
		}
		return OKResult{OK: true}, err
	})
}

func (h *Handler) Call(ctx context.Context, method string, raw json.RawMessage) (any, error) {
	switch method {
	case MethodWorkspaceSummary:
		return h.workspaceSummary(ctx)
	case MethodProjectsList:
		return rpc(raw, func(p ListProjectsParams) ([]model.Project, error) {
			list, err := h.app.Projects.ListProjects(ctx, p)
			return nonNil(list), err
		})
	case MethodProjectsCreate:
		return rpcProject(h, raw, func(p CreateProjectParams) (model.Project, error) { return h.app.Projects.CreateProject(ctx, p) })
	case MethodProjectsUpdate:
		return rpcProject(h, raw, func(p UpdateProjectParams) (model.Project, error) {
			return withReq(p.ID, "id is required", func() (model.Project, error) {
				return h.app.Projects.PatchProject(ctx, p.ID, projects.ProjectPatch{Name: p.Name, Icon: p.Icon, Description: p.Description})
			})
		})
	case MethodProjectsArchive:
		return rpcProject(h, raw, func(p ArchiveProjectParams) (model.Project, error) {
			return withReq(p.ID, "id is required", func() (model.Project, error) { return h.app.Projects.ArchiveProject(ctx, p.ID, p.Archived) })
		})
	case MethodProjectsTrash:
		return rpcTrash(h, raw, func(id string) error { return h.app.Projects.DeleteProject(ctx, id) }, func(id string) ChangeEvent { return ChangeEvent{Scope: ScopeTrash, ProjectID: id} })
	case MethodTasksList:
		return rpc(raw, func(p ListTasksParams) ([]model.Task, error) {
			return withReq(p.ProjectID, "project_id is required", func() ([]model.Task, error) {
				list, err := h.app.Projects.ListTasks(ctx, p.ProjectID, projects.TaskFilter{Query: p.Query, Tags: p.Tags, Status: p.Status, Priority: p.Priority})
				return nonNil(list), err
			})
		})
	case MethodTasksSearch:
		return rpc(raw, func(p SearchTasksParams) ([]TaskSearchItem, error) {
			tasks, err := h.app.Projects.SearchTasks(ctx, projects.SearchTasksFilter{
				ProjectID: p.ProjectID, IncludeArchived: p.IncludeArchived, Query: p.Query, Tags: p.Tags,
				Status: p.Status, Priority: p.Priority, DueBefore: p.DueBefore, DueAfter: p.DueAfter, HasDueDate: p.HasDueDate,
			})
			if err != nil {
				return nil, err
			}
			limit := 50
			if p.Limit > 0 {
				limit = min(p.Limit, 200)
			}
			if tasks = tasks[:min(len(tasks), limit)]; len(tasks) == 0 {
				return []TaskSearchItem{}, nil
			}
			allProjects, err := h.app.Projects.ListProjects(ctx, projects.ProjectFilter{})
			if err != nil {
				return nil, err
			}
			projNames := make(map[string]string, len(allProjects))
			for _, proj := range allProjects {
				projNames[proj.ID] = proj.Name
			}
			out := make([]TaskSearchItem, len(tasks))
			for i, t := range tasks {
				out[i] = TaskSearchItem{Task: t, ProjectName: projNames[t.ProjectID]}
			}
			return out, nil
		})
	case MethodTasksAttach:
		return rpc(raw, func(p AttachTaskFileParams) (model.Attachment, error) {
			if strings.TrimSpace(p.TaskID) == "" || strings.TrimSpace(p.Path) == "" {
				return model.Attachment{}, fmt.Errorf("%w: task_id and path are required", model.ErrInvalid)
			}
			task, err := h.app.Projects.GetTask(ctx, p.TaskID)
			if err != nil {
				return model.Attachment{}, err
			}
			att, err := h.app.Attachments.Import(ctx, p.TaskID, p.Path)
			if err == nil {
				h.notify(ChangeEvent{Scope: ScopeTasks, ProjectID: task.ProjectID, TaskID: task.ID})
			}
			return att, err
		})
	case MethodTasksGet:
		return rpcID(raw, func(id string) (TaskDetail, error) {
			task, err := h.app.Projects.GetTask(ctx, id)
			if err != nil {
				return TaskDetail{}, err
			}
			atts, err := h.app.Attachments.List(ctx, id)
			return TaskDetail{Task: task, Attachments: nonNil(atts)}, err
		})
	case MethodTasksCreate:
		return rpcTask(h, raw, func(p CreateTaskParams) (model.Task, error) {
			return withReq(p.ProjectID, "project_id is required", func() (model.Task, error) {
				return h.app.Projects.CreateTask(ctx, p.ProjectID, projects.TaskInput{
					Title: p.Title, Description: p.Description, Status: p.Status, Priority: p.Priority, Tags: p.Tags, Subtasks: p.Subtasks, DueDate: p.DueDate,
				})
			})
		})
	case MethodTasksUpdate:
		return rpcTask(h, raw, func(p UpdateTaskParams) (model.Task, error) {
			return withReq(p.ID, "id is required", func() (model.Task, error) {
				return h.app.Projects.PatchTask(ctx, p.ID, projects.TaskPatch{
					Title: p.Title, Description: p.Description, Status: p.Status, Priority: p.Priority, Tags: p.Tags, Subtasks: p.Subtasks, DueDate: p.DueDate,
				})
			})
		})
	case MethodTasksMove:
		return rpcTask(h, raw, func(p MoveTaskParams) (model.Task, error) {
			return withReq(p.ID, "id is required", func() (model.Task, error) { return h.app.Projects.MoveTask(ctx, p.ID, p.Status, p.Index) })
		})
	case MethodTasksTrash:
		return rpcID(raw, func(id string) (OKResult, error) {
			var projectID string
			if existing, err := h.app.Projects.GetTask(ctx, id); err == nil {
				projectID = existing.ProjectID
			}
			err := h.app.Projects.DeleteTask(ctx, id)
			if err == nil {
				h.notify(ChangeEvent{Scope: ScopeTrash, ProjectID: projectID, TaskID: id})
			}
			return OKResult{OK: true}, err
		})
	case MethodJobsList:
		return rpc(raw, func(p ListJobsParams) (ListJobsResult, error) {
			all, err := h.app.JobApplications.List(ctx)
			if err != nil {
				return ListJobsResult{}, err
			}
			filtered := jobapplications.FilterApplications(all, jobapplications.Filter{
				View: jobapplications.JobView(p.View), Query: p.Query, Stage: p.Stage, Outcome: p.Outcome, AppliedDate: p.AppliedDate,
			}, jobapplications.JobSort(p.Sort))
			return ListJobsResult{Stats: jobapplications.ComputeStats(all), Applications: nonNil(filtered)}, nil
		})
	case MethodJobsGet:
		return rpcID(raw, func(id string) (JobDetail, error) {
			app, err := h.app.JobApplications.Get(ctx, id)
			if err != nil {
				return JobDetail{}, err
			}
			events, err := h.app.JobApplications.ListEvents(ctx, id)
			return JobDetail{Application: app, Events: nonNil(events)}, err
		})
	case MethodJobsCreate:
		return rpcJob(h, raw, func(p CreateJobParams) (model.JobApplication, error) { return h.app.JobApplications.Create(ctx, p) })
	case MethodJobsUpdate:
		return rpcJob(h, raw, func(p UpdateJobParams) (model.JobApplication, error) {
			return withReq(p.ID, "id is required", func() (model.JobApplication, error) { return h.app.JobApplications.PatchDetails(ctx, p) })
		})
	case MethodJobsChangeStage:
		return rpcJob(h, raw, func(p ChangeJobStageParams) (model.JobApplication, error) {
			return h.app.JobApplications.ChangeStage(ctx, p)
		})
	case MethodJobsAddNote:
		return rpcJobEv(h, raw, func(p AddJobNoteParams) (model.JobApplicationEvent, error) {
			return h.app.JobApplications.AddNoteEvent(ctx, p)
		})
	case MethodJobsBackfillStage:
		return rpcJobEv(h, raw, func(p BackfillJobStageParams) (model.JobApplicationEvent, error) {
			return h.app.JobApplications.BackfillStageEvent(ctx, p)
		})
	case MethodJobsClose:
		return rpcJob(h, raw, func(p CloseJobParams) (model.JobApplication, error) { return h.app.JobApplications.Close(ctx, p) })
	case MethodJobsReopen:
		return rpcJob(h, raw, func(p ReopenJobParams) (model.JobApplication, error) { return h.app.JobApplications.Reopen(ctx, p) })
	case MethodJobsTrash:
		return rpcTrash(h, raw, func(id string) error { return h.app.JobApplications.Delete(ctx, id) }, func(id string) ChangeEvent { return ChangeEvent{Scope: ScopeTrash, JobID: id} })
	case MethodTrashList:
		items, err := h.app.ListTrash(ctx)
		return nonNil(items), err
	case MethodTrashRestore:
		return rpcMut(h, raw, func(p RestoreTrashParams) (OKResult, error) {
			if strings.TrimSpace(p.Kind) == "" || strings.TrimSpace(p.ID) == "" {
				return OKResult{}, fmt.Errorf("%w: kind and id are required", model.ErrInvalid)
			}
			return OKResult{OK: true}, h.app.RestoreTrash(ctx, p.Kind, p.ID)
		}, func(RestoreTrashParams, OKResult) ChangeEvent { return ChangeEvent{Scope: ScopeTrash} })
	default:
		return nil, &RPCError{Code: ErrCodeUnknownMethod, Message: fmt.Sprintf("unknown method %q", method)}
	}
}

func (h *Handler) workspaceSummary(ctx context.Context) (WorkspaceSummary, error) {
	allProjects, counts, err := h.app.Projects.ListProjectsWithCounts(ctx, projects.ProjectFilter{})
	if err != nil {
		return WorkspaceSummary{}, err
	}
	activeProjects, archivedCount := make([]ProjectSummaryItem, 0, len(allProjects)), 0
	for _, p := range allProjects {
		if p.Archived {
			archivedCount++
			continue
		}
		c := counts[p.ID]
		activeProjects = append(activeProjects, ProjectSummaryItem{
			Project: p, Planned: c[model.Planned], InProgress: c[model.InProgress], Done: c[model.Done],
			Total: c[model.Planned] + c[model.InProgress] + c[model.Done],
		})
	}
	allJobs, err := h.app.JobApplications.List(ctx)
	if err != nil {
		return WorkspaceSummary{}, err
	}
	activeJobs := jobapplications.FilterApplications(allJobs, jobapplications.Filter{View: jobapplications.ViewActive}, jobapplications.SortUpdatedDesc)
	trashCount, err := h.app.CountTrash(ctx)
	if err != nil {
		return WorkspaceSummary{}, err
	}
	return WorkspaceSummary{
		Projects: activeProjects, ArchivedCount: archivedCount,
		JobStats: jobapplications.ComputeStats(allJobs), ActiveJobs: nonNil(activeJobs[:min(len(activeJobs), 20)]), TrashCount: trashCount,
	}, nil
}
