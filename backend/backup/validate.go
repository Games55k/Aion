package backup

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"

	"aion/backend/model"
)

// SQLite integrity_check verifies physical pages and SQL constraints. Check the
// structured strings consumed by Go readers as well, before installing the DB.
func validateValues(ctx context.Context, db *sql.DB) error {
	if err := validateProjectAndAttachmentTimestamps(ctx, db); err != nil {
		return err
	}
	if err := validateTaskRows(ctx, db); err != nil {
		return err
	}
	if err := validateJobApplicationRows(ctx, db); err != nil {
		return err
	}
	return validateJobApplicationEventRows(ctx, db)
}

func validateRequiredTS(raw string) error {
	if _, err := model.ParseTimestamp(raw); err != nil {
		return invalid("invalid timestamp")
	}
	return nil
}

func validateOptionalTS(raw sql.NullString) error {
	if !raw.Valid {
		return nil
	}
	return validateRequiredTS(raw.String)
}

func validateProjectAndAttachmentTimestamps(ctx context.Context, db *sql.DB) error {
	const query = `SELECT created_at,updated_at,deleted_at FROM projects
		UNION ALL SELECT created_at,NULL,NULL FROM attachments`
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var created string
		var opt1, opt2 sql.NullString
		if err = rows.Scan(&created, &opt1, &opt2); err != nil {
			return err
		}
		if err = validateRequiredTS(created); err != nil {
			return err
		}
		if err = validateOptionalTS(opt1); err != nil {
			return err
		}
		if err = validateOptionalTS(opt2); err != nil {
			return err
		}
	}
	return rows.Err()
}

func validateTaskRows(ctx context.Context, db *sql.DB) error {
	rows, err := db.QueryContext(ctx, "SELECT created_at,updated_at,deleted_at,completed_at,tags,subtasks,due_date FROM tasks")
	if err != nil {
		return err
	}
	defer rows.Close()
	var tagValues []string
	for rows.Next() {
		var created, updated, tags, subtasks, due string
		var deleted, completed sql.NullString
		if err = rows.Scan(&created, &updated, &deleted, &completed, &tags, &subtasks, &due); err != nil {
			return err
		}
		if err = validateRequiredTS(created); err != nil {
			return err
		}
		if err = validateRequiredTS(updated); err != nil {
			return err
		}
		if err = validateOptionalTS(deleted); err != nil {
			return err
		}
		if err = validateOptionalTS(completed); err != nil {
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
	}
	return rows.Err()
}

func validateJobApplicationRows(ctx context.Context, db *sql.DB) error {
	rows, err := db.QueryContext(ctx, `SELECT created_at,updated_at,deleted_at,closed_at,company_name,position_name,applied_date,stage,lifecycle,outcome,closure_reason,application_url FROM job_applications`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var created, updated, company, position, appliedDate, stageRaw, lifecycleRaw, outcomeRaw, reason, appURL string
		var deleted, closedAt sql.NullString
		if err = rows.Scan(&created, &updated, &deleted, &closedAt, &company, &position, &appliedDate, &stageRaw, &lifecycleRaw, &outcomeRaw, &reason, &appURL); err != nil {
			return err
		}
		if err = validateRequiredTS(created); err != nil {
			return err
		}
		if err = validateRequiredTS(updated); err != nil {
			return err
		}
		if err = validateOptionalTS(deleted); err != nil {
			return err
		}
		if err = validateOptionalTS(closedAt); err != nil {
			return err
		}
		if strings.TrimSpace(company) == "" || strings.TrimSpace(position) == "" {
			return invalid("blank job application company or position")
		}
		if !model.ValidCalendarDate(strings.TrimSpace(appliedDate)) {
			return invalid("invalid applied date")
		}
		if appURL != "" {
			if _, err = model.ValidateJobURL(appURL); err != nil {
				return invalid("invalid application URL")
			}
		}
		stage := model.JobStage(stageRaw)
		lifecycle := model.JobLifecycle(lifecycleRaw)
		outcome := model.JobOutcome(outcomeRaw)
		if !stage.Valid() || !lifecycle.Valid() {
			return invalid("invalid job application stage or lifecycle")
		}
		switch lifecycle {
		case model.JobLifecycleActive:
			if outcome != "" || reason != "" || closedAt.Valid {
				return invalid("active job application cannot hold closure fields")
			}
		case model.JobLifecycleClosed:
			if !outcome.Valid() || !closedAt.Valid {
				return invalid("closed job application requires outcome and closed_at")
			}
			// Closing enforces the Offer stage at that instant. The user may
			// subsequently correct the stage while retaining the outcome.
		}
	}
	return rows.Err()
}

func validateJobApplicationEventRows(ctx context.Context, db *sql.DB) error {
	rows, err := db.QueryContext(ctx, `SELECT created_at,occurred_at,event_type,from_stage,to_stage,outcome FROM job_application_events`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var created, occurred, typeRaw, fromRaw, toRaw, outcomeRaw string
		if err = rows.Scan(&created, &occurred, &typeRaw, &fromRaw, &toRaw, &outcomeRaw); err != nil {
			return err
		}
		if err = validateRequiredTS(created); err != nil {
			return err
		}
		if err = validateRequiredTS(occurred); err != nil {
			return err
		}
		if !model.JobEventType(typeRaw).Valid() {
			return invalid("invalid job application event type")
		}
		if fromRaw != "" && !model.JobStage(fromRaw).Valid() {
			return invalid("invalid job event from_stage")
		}
		if toRaw != "" && !model.JobStage(toRaw).Valid() {
			return invalid("invalid job event to_stage")
		}
		if outcomeRaw != "" && !model.JobOutcome(outcomeRaw).Valid() {
			return invalid("invalid job event outcome")
		}
	}
	return rows.Err()
}
