package backup

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"

	"aion/backend/model"
	"aion/backend/store"
)

func checkTS(req []string, opt ...sql.NullString) error {
	for _, raw := range req {
		if _, err := model.ParseTimestamp(raw); err != nil {
			return invalid("invalid timestamp")
		}
	}
	for _, raw := range opt {
		if raw.Valid {
			if _, err := model.ParseTimestamp(raw.String); err != nil {
				return invalid("invalid timestamp")
			}
		}
	}
	return nil
}

func forEachRow(ctx context.Context, db *sql.DB, query string, fn func(*sql.Rows) error) error {
	_, err := store.QueryRows(ctx, db, query, func(rows *sql.Rows) (struct{}, error) { return struct{}{}, fn(rows) })
	return err
}

func validateValues(ctx context.Context, db *sql.DB) error {
	if err := forEachRow(ctx, db, `SELECT created_at,updated_at,deleted_at FROM projects UNION ALL SELECT created_at,NULL,NULL FROM attachments`, func(rows *sql.Rows) error {
		var created string
		var opt1, opt2 sql.NullString
		if err := rows.Scan(&created, &opt1, &opt2); err != nil {
			return err
		}
		return checkTS([]string{created}, opt1, opt2)
	}); err != nil {
		return err
	}
	var tagValues []string
	if err := forEachRow(ctx, db, "SELECT created_at,updated_at,deleted_at,completed_at,tags,subtasks,due_date FROM tasks", func(rows *sql.Rows) error {
		var created, updated, tags, subtasks, due string
		var deleted, completed sql.NullString
		if err := rows.Scan(&created, &updated, &deleted, &completed, &tags, &subtasks, &due); err != nil {
			return err
		}
		if err := checkTS([]string{created, updated}, deleted, completed); err != nil {
			return err
		}
		if tags != "[]" {
			tagValues = tagValues[:0]
			if len(tags) == 0 || tags[0] != '[' || json.Unmarshal([]byte(tags), &tagValues) != nil {
				return invalid("invalid tags JSON")
			}
		}
		if subtasks != "[]" {
			var subValues []model.Subtask
			if len(subtasks) == 0 || subtasks[0] != '[' || decodeJSON([]byte(subtasks), &subValues) != nil {
				return invalid("invalid subtasks JSON")
			}
		}
		if due != "" && !model.ValidCalendarDate(strings.TrimSpace(due)) {
			return invalid("invalid due date")
		}
		return nil
	}); err != nil {
		return err
	}
	if err := forEachRow(ctx, db, `SELECT created_at,updated_at,deleted_at,closed_at,company_name,position_name,applied_date,stage,lifecycle,outcome,closure_reason,application_url FROM job_applications`, func(rows *sql.Rows) error {
		var created, updated, company, position, appliedDate, reason, appURL string
		var stage model.JobStage
		var lifecycle model.JobLifecycle
		var outcome model.JobOutcome
		var deleted, closedAt sql.NullString
		if err := rows.Scan(&created, &updated, &deleted, &closedAt, &company, &position, &appliedDate, &stage, &lifecycle, &outcome, &reason, &appURL); err != nil {
			return err
		}
		if err := checkTS([]string{created, updated}, deleted, closedAt); err != nil {
			return err
		}
		if strings.TrimSpace(company) == "" || strings.TrimSpace(position) == "" || !model.ValidCalendarDate(strings.TrimSpace(appliedDate)) || !stage.Valid() || !lifecycle.Valid() {
			return invalid("invalid job application fields")
		}
		if appURL != "" {
			if _, err := model.ValidateJobURL(appURL); err != nil {
				return invalid("invalid application URL")
			}
		}
		if (lifecycle == model.JobLifecycleActive && (outcome != "" || reason != "" || closedAt.Valid)) ||
			(lifecycle == model.JobLifecycleClosed && (!outcome.Valid() || !closedAt.Valid)) {
			return invalid("invalid job application lifecycle state")
		}
		return nil
	}); err != nil {
		return err
	}
	return forEachRow(ctx, db, `SELECT created_at,occurred_at,event_type,from_stage,to_stage,outcome FROM job_application_events`, func(rows *sql.Rows) error {
		var created, occurred string
		var evType model.JobEventType
		var fromStage, toStage model.JobStage
		var outcome model.JobOutcome
		if err := rows.Scan(&created, &occurred, &evType, &fromStage, &toStage, &outcome); err != nil {
			return err
		}
		if err := checkTS([]string{created, occurred}); err != nil {
			return err
		}
		if !evType.Valid() || (fromStage != "" && !fromStage.Valid()) || (toStage != "" && !toStage.Valid()) || (outcome != "" && !outcome.Valid()) {
			return invalid("invalid job application event")
		}
		return nil
	})
}
