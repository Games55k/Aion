package mcp

import (
	"aion/backend/model"
	"aion/ipc"
)

type toolSpec struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	ipcMethod   string
}

type M = map[string]any

func enumStrings[T ~string](vals []T) []string {
	out := make([]string, len(vals))
	for i, v := range vals {
		out[i] = string(v)
	}
	return out
}

func objSchema(props M, required ...string) M {
	if props == nil {
		props = M{}
	}
	s := M{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

func prop(typ, desc string) M             { return M{"type": typ, "description": desc} }
func strProp(desc string) M               { return prop("string", desc) }
func boolProp(desc string) M              { return prop("boolean", desc) }
func intProp(desc string) M               { return prop("integer", desc) }
func patProp(desc, pat string) M          { return M{"type": "string", "description": desc, "pattern": pat} }
func dateProp(desc string) M              { return patProp(desc, `^\d{4}-\d{2}-\d{2}$`) }
func clearableDateProp(desc string) M     { return patProp(desc, `^(\d{4}-\d{2}-\d{2})?$`) }
func enumProp(desc string, v ...string) M { return M{"type": "string", "description": desc, "enum": v} }
func strArrayProp(desc string) M {
	return M{"type": "array", "description": desc, "items": M{"type": "string"}}
}
func subtasksProp(desc string) M {
	return M{"type": "array", "description": desc, "items": objSchema(M{
		"id": strProp("Optional existing subtask ID; omit for new subtasks."), "title": strProp("Subtask title."), "done": boolProp("Whether the subtask is completed."),
	}, "title")}
}

func tool(name, desc, method string, props M, req ...string) toolSpec {
	return toolSpec{Name: name, Description: desc, InputSchema: objSchema(props, req...), ipcMethod: method}
}

func idTool(name, desc, method, idDesc string) toolSpec {
	return tool(name, desc, method, M{"id": strProp(idDesc)}, "id")
}

var (
	taskStatuses  = enumStrings(model.AllStatuses())
	taskPriority  = enumStrings(model.AllPriorities())
	jobStages     = enumStrings(model.AllJobStages())
	jobOutcomes   = enumStrings(model.AllJobOutcomes())
	jobViews      = []string{"all", "active", "offer", "closed"}
	jobSorts      = []string{"applied_desc", "applied_asc", "updated_desc", "updated_asc"}
	trashKindList = []string{"project", "task", "job_application"}
)

func builtinTools() []toolSpec {
	return []toolSpec{
		tool("get_workspace_summary", "Get a compact overview of the Aion workspace: active projects with task counts, archived project count, job application stats, up to 20 most recently updated active job applications, and trash count.", ipc.MethodWorkspaceSummary, nil),

		tool("list_projects", "List non-deleted Aion projects. Omit archived to list both active and archived projects.", ipc.MethodProjectsList, M{
			"archived": boolProp("Filter by archived state (true = archived only, false = active only)."),
		}),
		tool("create_project", "Create a new project board in Aion.", ipc.MethodProjectsCreate, M{
			"name": strProp("Project display name."), "icon": strProp("Optional icon key."), "description": strProp("Optional project description."),
		}, "name"),
		tool("update_project", "Update an existing project's name, icon, or description. Only provided fields are modified.", ipc.MethodProjectsUpdate, M{
			"id": strProp("Project ID."), "name": strProp("New project name."), "icon": strProp("New icon key."), "description": strProp("New project description."),
		}, "id"),
		tool("archive_project", "Archive or unarchive a project.", ipc.MethodProjectsArchive, M{
			"id": strProp("Project ID."), "archived": boolProp("True to archive, false to unarchive."),
		}, "id", "archived"),
		idTool("trash_project", "Soft-delete a project into the Aion Trash (recoverable via restore_trash_item).", ipc.MethodProjectsTrash, "Project ID to move to Trash."),

		tool("search_tasks", "Search non-deleted tasks across all active projects (or optionally archived projects too), with optional query, status, priority, tags, and due-date range filters. Each result includes project_name.", ipc.MethodTasksSearch, M{
			"project_id": strProp("Optional project ID to restrict search."), "include_archived": boolProp("Set true to include tasks in archived projects (default false)."),
			"query": strProp("Optional case-insensitive substring matched against title, description, or tags."), "status": enumProp("Optional board column status filter.", taskStatuses...),
			"priority": enumProp("Optional priority filter.", taskPriority...), "tags": strArrayProp("Optional exact tags filter (task must match all listed tags)."),
			"due_before": dateProp("Optional inclusive upper bound on due_date (YYYY-MM-DD)."), "due_after": dateProp("Optional inclusive lower bound on due_date (YYYY-MM-DD)."),
			"has_due_date": boolProp("Optional filter for whether due_date is set."), "limit": intProp("Maximum number of results to return (default 50, max 200)."),
		}),
		tool("list_tasks", "List non-deleted tasks inside a project, with optional search query, status, priority, and tag filters.", ipc.MethodTasksList, M{
			"project_id": strProp("Project ID."), "query": strProp("Optional case-insensitive substring matched against title, description, or tags."),
			"status": enumProp("Optional board column status filter.", taskStatuses...), "priority": enumProp("Optional priority filter.", taskPriority...),
			"tags": strArrayProp("Optional exact tags filter (task must match all listed tags)."),
		}, "project_id"),
		idTool("get_task", "Get full details of a single task, including Markdown description, subtasks, tags, and attachment metadata.", ipc.MethodTasksGet, "Task ID."),
		tool("create_task", "Create a new task card in a project board. Defaults status to 'planned' and priority to 'none'.", ipc.MethodTasksCreate, M{
			"project_id": strProp("Target project ID."), "title": strProp("Task title."), "description": strProp("Optional Markdown description."),
			"status": enumProp("Initial status column.", taskStatuses...), "priority": enumProp("Task priority.", taskPriority...),
			"tags": strArrayProp("Optional list of tags."), "subtasks": subtasksProp("Optional list of subtasks."),
			"due_date": dateProp("Optional due date in YYYY-MM-DD format."),
		}, "project_id", "title"),
		tool("update_task", "Partially update a task. Only fields explicitly supplied are modified; omitted fields are preserved.", ipc.MethodTasksUpdate, M{
			"id": strProp("Task ID."), "title": strProp("New task title."), "description": strProp("New Markdown description."),
			"status": enumProp("New status column.", taskStatuses...), "priority": enumProp("New priority.", taskPriority...),
			"tags": strArrayProp("Replacement tag list (pass [] to clear tags)."), "subtasks": subtasksProp("Replacement subtask list (preserve existing IDs when editing)."),
			"due_date": clearableDateProp("New due date in YYYY-MM-DD format, or empty string to clear."),
		}, "id"),
		tool("move_task", "Move a task to a status column and 0-based position index on the Kanban board.", ipc.MethodTasksMove, M{
			"id": strProp("Task ID."), "status": enumProp("Target board status column.", taskStatuses...), "index": intProp("0-based target index in the column (0 = top)."),
		}, "id", "status", "index"),
		tool("attach_file_to_task", "Copy a local regular file into Aion's managed attachment storage and attach it to a task.", ipc.MethodTasksAttach, M{
			"task_id": strProp("Target task ID."), "path": strProp("Absolute path to an existing local regular file to import as a managed attachment."),
		}, "task_id", "path"),
		idTool("trash_task", "Soft-delete a task into the Aion Trash (recoverable via restore_trash_item).", ipc.MethodTasksTrash, "Task ID to move to Trash."),

		tool("list_job_applications", "List non-deleted job applications with aggregate stats and optional view, search query, stage, outcome, date, and sort options.", ipc.MethodJobsList, M{
			"view": enumProp("Slice view: all, active, offer, or closed.", jobViews...), "query": strProp("Case-insensitive substring matched against company or position name."),
			"stage": enumProp("Optional pipeline stage filter.", jobStages...), "outcome": enumProp("Optional closure outcome filter.", jobOutcomes...),
			"applied_date": dateProp("Optional exact applied date filter (YYYY-MM-DD)."), "sort": enumProp("Sort order.", jobSorts...),
		}),
		idTool("get_job_application", "Get a job application and its complete chronological timeline events.", ipc.MethodJobsGet, "Job application ID."),
		tool("create_job_application", "Create a new job application record in the 求职 module.", ipc.MethodJobsCreate, M{
			"company_name": strProp("Company name."), "position_name": strProp("Job title / position name."),
			"applied_date": dateProp("Applied date in YYYY-MM-DD format (defaults to today if omitted)."), "stage": enumProp("Initial pipeline stage (defaults to applied).", jobStages...),
			"application_url": strProp("Optional http/https job posting or portal URL."), "channel": strProp("Optional application source/channel (e.g. 官网, 内推, Boss直聘)."),
			"notes": strProp("Optional notes."),
		}, "company_name", "position_name"),
		tool("update_job_application", "Partially update job application metadata without changing workflow stage/lifecycle. Only supplied fields are modified.", ipc.MethodJobsUpdate, M{
			"id": strProp("Job application ID."), "company_name": strProp("New company name."), "position_name": strProp("New position name."),
			"applied_date": dateProp("New applied date (YYYY-MM-DD)."), "application_url": strProp("New http/https URL, or empty string to clear."),
			"channel": strProp("New channel."), "notes": strProp("New notes."), "closure_reason": strProp("Updated closure reason (only valid when lifecycle is closed)."),
		}, "id"),
		tool("change_job_stage", "Advance or change a job application's current pipeline stage and append a stage_changed timeline event.", ipc.MethodJobsChangeStage, M{
			"id": strProp("Job application ID."), "to_stage": enumProp("New current pipeline stage.", jobStages...), "note": strProp("Optional note recorded on the stage change event."),
		}, "id", "to_stage"),
		tool("add_job_note", "Append a manual note entry to a job application's timeline without modifying current stage or lifecycle.", ipc.MethodJobsAddNote, M{
			"application_id": strProp("Job application ID."), "note": strProp("Timeline note content."), "occurred_date": dateProp("Optional calendar date (YYYY-MM-DD); defaults to today."),
		}, "application_id", "note"),
		tool("backfill_job_stage", "Insert a historical stage event into a job application's timeline without overwriting its current stage or lifecycle.", ipc.MethodJobsBackfillStage, M{
			"application_id": strProp("Job application ID."), "stage": enumProp("Historical stage to backfill.", jobStages...),
			"occurred_date": dateProp("Historical occurrence date (YYYY-MM-DD)."), "note": strProp("Optional note for the backfilled stage."),
		}, "application_id", "stage", "occurred_date"),
		tool("close_job_application", "Close an active job application with a closure outcome and optional reason. Offer outcomes require stage='offer' or stage_override='offer'.", ipc.MethodJobsClose, M{
			"id": strProp("Job application ID."), "outcome": enumProp("Closure outcome.", jobOutcomes...),
			"reason": strProp("Optional closure reason."), "stage_override": enumProp("Optional stage override applied atomically when closing (e.g. offer).", jobStages...),
		}, "id", "outcome"),
		tool("reopen_job_application", "Reopen a previously closed job application and record a reopened timeline event.", ipc.MethodJobsReopen, M{
			"id": strProp("Job application ID."), "note": strProp("Optional note explaining why it was reopened."),
		}, "id"),
		idTool("trash_job_application", "Soft-delete a job application into the Aion Trash (recoverable via restore_trash_item).", ipc.MethodJobsTrash, "Job application ID to move to Trash."),

		tool("list_trash", "List soft-deleted projects, tasks, and job applications currently in the Aion Trash.", ipc.MethodTrashList, nil),
		tool("restore_trash_item", "Restore a soft-deleted project, task, or job application from the Aion Trash.", ipc.MethodTrashRestore, M{
			"kind": enumProp("Trash item kind.", trashKindList...), "id": strProp("ID of the trashed item to restore."),
		}, "kind", "id"),
	}
}
