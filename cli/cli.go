// Package cli implements Aion's lightweight local command-line interface.
package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"

	"aion/backend/model"
	"aion/ipc"
)

func IsSubcommand(arg string) bool {
	return slices.Contains([]string{"summary", "project", "task", "job", "trash", "help", "-h", "--help"}, arg)
}

func decodeFmt[T any](fn func(T)) func(json.RawMessage) error {
	return func(raw json.RawMessage) error {
		var v T
		if err := json.Unmarshal(raw, &v); err != nil {
			return err
		}
		fn(v)
		return nil
	}
}

func msgFmt(w io.Writer, fn func() string) func(json.RawMessage) error {
	return func(json.RawMessage) error { _, err := fmt.Fprintln(w, fn()); return err }
}

func Run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprintln(stdout, `Aion Local Workbench CLI

Usage:
  aion                                         Launch the native macOS GUI
  aion mcp [-data-dir <dir>]                   Run stdio MCP server for AI agents
  aion summary [-data-dir <dir>] [-json]       Show workspace summary

  aion project list|add|archive|trash [flags]  Manage projects
  aion task list|add|move|done|attach|trash    Manage tasks across projects
  aion job list|add|stage|note|close|reopen|trash  Manage job applications
  aion trash list|restore [flags]              Inspect or restore soft-deleted items

Global flags accepted by subcommands:
  -data-dir <dir>   Target a custom Aion data directory
  -json             Output formatted JSON instead of human-readable text`)
		return nil
	}
	name, rest := args[0], args[1:]
	switch name {
	case "summary":
	case "project", "task", "job", "trash":
		if len(rest) == 0 {
			return fmt.Errorf("%s requires a subcommand", name)
		}
		name, rest = name+" "+rest[0], rest[1:]
	default:
		return fmt.Errorf("unknown command %q (run 'aion help' for usage)", args[0])
	}

	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	dataDir, asJSON := fs.String("data-dir", "", ""), fs.Bool("json", false, "")
	var method string
	var buildParams func() (any, error)
	var format func(json.RawMessage) error
	idParam := func(id string) any { return ipc.IDParams{ID: id} }
	set := func(m string, p func() (any, error), f func(json.RawMessage) error) {
		method, buildParams, format = m, p, f
	}
	setID := func(m, msg string, p func(string) any) {
		id := fs.String("id", "", "")
		set(m, func() (any, error) { return p(*id), nil }, msgFmt(stdout, func() string { return fmt.Sprintf(msg, *id) }))
	}

	switch name {
	case "summary":
		set(ipc.MethodWorkspaceSummary, nil, decodeFmt(func(sum ipc.WorkspaceSummary) {
			fmt.Fprintf(stdout, "Projects: %d active (%d archived) | Jobs: %d active, %d offer, %d closed | Trash: %d\n",
				len(sum.Projects), sum.ArchivedCount, sum.JobStats.Active, sum.JobStats.Offered, sum.JobStats.Closed, sum.TrashCount)
			for _, p := range sum.Projects {
				fmt.Fprintf(stdout, "  [project] %s (%s)  planned=%d in_progress=%d done=%d\n", p.Project.Name, p.Project.ID, p.Planned, p.InProgress, p.Done)
			}
			for _, j := range sum.ActiveJobs {
				fmt.Fprintf(stdout, "  [job]     %s · %s (%s)  stage=%s applied=%s\n", j.CompanyName, j.PositionName, j.ID, j.Stage, j.AppliedDate)
			}
		}))
	case "project list":
		archived := fs.String("archived", "", "")
		set(ipc.MethodProjectsList, func() (any, error) {
			var p ipc.ListProjectsParams
			switch v := strings.ToLower(strings.TrimSpace(*archived)); v {
			case "true", "false":
				b := v == "true"
				p.Archived = &b
			case "":
			default:
				return nil, fmt.Errorf("invalid -archived value %q (use true or false)", *archived)
			}
			return p, nil
		}, decodeFmt(func(list []model.Project) {
			for _, p := range list {
				state := "active"
				if p.Archived {
					state = "archived"
				}
				fmt.Fprintf(stdout, "%s  [%s]  %s\n", p.ID, state, p.Name)
			}
		}))
	case "project add":
		name, icon, desc := fs.String("name", "", ""), fs.String("icon", "", ""), fs.String("desc", "", "")
		set(ipc.MethodProjectsCreate, func() (any, error) { return ipc.CreateProjectParams{Name: *name, Icon: *icon, Description: *desc}, nil },
			decodeFmt(func(p model.Project) { fmt.Fprintf(stdout, "created project %s (%s)\n", p.ID, p.Name) }))
	case "project archive":
		id, undo := fs.String("id", "", ""), fs.Bool("undo", false, "")
		set(ipc.MethodProjectsArchive, func() (any, error) { return ipc.ArchiveProjectParams{ID: *id, Archived: !*undo}, nil },
			msgFmt(stdout, func() string { return fmt.Sprintf("updated archive=%v for project %s", !*undo, *id) }))
	case "project trash":
		setID(ipc.MethodProjectsTrash, "moved project %s to trash", idParam)
	case "task list":
		proj, q, st, prio := fs.String("project", "", ""), fs.String("q", "", ""), fs.String("status", "", ""), fs.String("priority", "", "")
		tags, before, after := fs.String("tags", "", ""), fs.String("due-before", "", ""), fs.String("due-after", "", "")
		arch, limit := fs.Bool("archived", false, ""), fs.Int("limit", 50, "")
		set(ipc.MethodTasksSearch, func() (any, error) {
			return ipc.SearchTasksParams{ProjectID: *proj, IncludeArchived: *arch, Query: *q, Tags: splitCSV(*tags), Status: model.Status(*st), Priority: model.Priority(*prio), DueBefore: *before, DueAfter: *after, Limit: *limit}, nil
		}, decodeFmt(func(items []ipc.TaskSearchItem) {
			for _, it := range items {
				due := ""
				if it.Task.DueDate != "" {
					due = " due=" + it.Task.DueDate
				}
				fmt.Fprintf(stdout, "%s  [%s/%s]  (%s)  %s%s\n", it.Task.ID, it.Task.Status, it.Task.Priority, it.ProjectName, it.Task.Title, due)
			}
		}))
	case "task add":
		proj, title, desc := fs.String("project", "", ""), fs.String("title", "", ""), fs.String("desc", "", "")
		st, prio, tags, due := fs.String("status", "", ""), fs.String("priority", "", ""), fs.String("tags", "", ""), fs.String("due", "", "")
		set(ipc.MethodTasksCreate, func() (any, error) {
			return ipc.CreateTaskParams{ProjectID: *proj, Title: *title, Description: *desc, Status: model.Status(*st), Priority: model.Priority(*prio), Tags: splitCSV(*tags), DueDate: *due}, nil
		}, decodeFmt(func(t model.Task) { fmt.Fprintf(stdout, "created task %s (%s)\n", t.ID, t.Title) }))
	case "task move":
		id, st, idx := fs.String("id", "", ""), fs.String("status", "", ""), fs.Int("index", 0, "")
		set(ipc.MethodTasksMove, func() (any, error) { return ipc.MoveTaskParams{ID: *id, Status: model.Status(*st), Index: *idx}, nil },
			msgFmt(stdout, func() string { return fmt.Sprintf("moved task %s to %s[%d]", *id, *st, *idx) }))
	case "task done":
		setID(ipc.MethodTasksMove, "marked task %s done", func(id string) any { return ipc.MoveTaskParams{ID: id, Status: model.Done} })
	case "task attach":
		id, file := fs.String("id", "", ""), fs.String("file", "", "")
		set(ipc.MethodTasksAttach, func() (any, error) { return ipc.AttachTaskFileParams{TaskID: *id, Path: *file}, nil },
			decodeFmt(func(att model.Attachment) {
				fmt.Fprintf(stdout, "attached %s (%s) to task %s\n", att.Name, att.ID, att.TaskID)
			}))
	case "task trash":
		setID(ipc.MethodTasksTrash, "moved task %s to trash", idParam)
	case "job list":
		view, q, stage, out, sortBy := fs.String("view", "all", ""), fs.String("q", "", ""), fs.String("stage", "", ""), fs.String("outcome", "", ""), fs.String("sort", "applied_desc", "")
		set(ipc.MethodJobsList, func() (any, error) {
			return ipc.ListJobsParams{View: *view, Query: *q, Stage: model.JobStage(*stage), Outcome: model.JobOutcome(*out), Sort: *sortBy}, nil
		}, decodeFmt(func(res ipc.ListJobsResult) {
			for _, a := range res.Applications {
				fmt.Fprintf(stdout, "%s  [%s/%s]  %s · %s  (%s)\n", a.ID, a.Lifecycle, a.Stage, a.CompanyName, a.PositionName, a.AppliedDate)
			}
		}))
	case "job add":
		comp, pos, date, stage := fs.String("company", "", ""), fs.String("position", "", ""), fs.String("date", "", ""), fs.String("stage", "", "")
		url, ch, notes := fs.String("url", "", ""), fs.String("channel", "", ""), fs.String("notes", "", "")
		set(ipc.MethodJobsCreate, func() (any, error) {
			return ipc.CreateJobParams{CompanyName: *comp, PositionName: *pos, AppliedDate: *date, Stage: model.JobStage(*stage), ApplicationURL: *url, Channel: *ch, Notes: *notes}, nil
		}, decodeFmt(func(a model.JobApplication) {
			fmt.Fprintf(stdout, "created job %s (%s · %s)\n", a.ID, a.CompanyName, a.PositionName)
		}))
	case "job stage":
		id, to, note := fs.String("id", "", ""), fs.String("to", "", ""), fs.String("note", "", "")
		set(ipc.MethodJobsChangeStage, func() (any, error) {
			return ipc.ChangeJobStageParams{ID: *id, ToStage: model.JobStage(*to), Note: *note}, nil
		},
			msgFmt(stdout, func() string { return fmt.Sprintf("updated job %s stage to %s", *id, *to) }))
	case "job note":
		id, note, date := fs.String("id", "", ""), fs.String("note", "", ""), fs.String("date", "", "")
		set(ipc.MethodJobsAddNote, func() (any, error) {
			return ipc.AddJobNoteParams{ApplicationID: *id, Note: *note, OccurredDate: *date}, nil
		},
			msgFmt(stdout, func() string { return fmt.Sprintf("added timeline note to job %s", *id) }))
	case "job close":
		id, out, reason, ov := fs.String("id", "", ""), fs.String("outcome", "", ""), fs.String("reason", "", ""), fs.String("stage-override", "", "")
		set(ipc.MethodJobsClose, func() (any, error) {
			return ipc.CloseJobParams{ID: *id, Outcome: model.JobOutcome(*out), Reason: *reason, StageOverride: model.JobStage(*ov)}, nil
		}, msgFmt(stdout, func() string { return fmt.Sprintf("closed job %s (%s)", *id, *out) }))
	case "job reopen":
		id, note := fs.String("id", "", ""), fs.String("note", "", "")
		set(ipc.MethodJobsReopen, func() (any, error) { return ipc.ReopenJobParams{ID: *id, Note: *note}, nil },
			msgFmt(stdout, func() string { return fmt.Sprintf("reopened job %s", *id) }))
	case "job trash":
		setID(ipc.MethodJobsTrash, "moved job %s to trash", idParam)
	case "trash list":
		set(ipc.MethodTrashList, nil, decodeFmt(func(items []model.TrashItem) {
			for _, it := range items {
				fmt.Fprintf(stdout, "%s  [%s]  %s\n", it.ID, it.Kind, it.Name)
			}
		}))
	case "trash restore":
		kind, id := fs.String("kind", "", ""), fs.String("id", "", "")
		set(ipc.MethodTrashRestore, func() (any, error) { return ipc.RestoreTrashParams{Kind: *kind, ID: *id}, nil },
			msgFmt(stdout, func() string { return fmt.Sprintf("restored %s %s from trash", *kind, *id) }))
	default:
		return fmt.Errorf("unknown subcommand %q", name)
	}
	if err := fs.Parse(rest); err != nil {
		return err
	}
	var params any
	if buildParams != nil {
		var err error
		if params, err = buildParams(); err != nil {
			return err
		}
	}
	router, err := ipc.NewRouter(ipc.RouterOptions{DataDir: *dataDir})
	if err != nil {
		return err
	}
	raw, err := router.Call(ctx, method, params)
	if err != nil {
		return err
	}
	if *asJSON {
		var buf bytes.Buffer
		if json.Indent(&buf, raw, "", "  ") == nil {
			_, err = fmt.Fprintln(stdout, buf.String())
		} else {
			_, err = fmt.Fprintln(stdout, string(raw))
		}
		return err
	}
	return format(raw)
}

func splitCSV(raw string) []string {
	var out []string
	for _, p := range strings.Split(strings.TrimSpace(raw), ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
