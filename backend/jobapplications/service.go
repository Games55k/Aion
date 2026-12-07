package jobapplications

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"aion/backend/model"
	"aion/backend/store"
)

const (
	TrashKind  = "job_application"
	TrashQuery = `SELECT id,'` + TrashKind + `',company_name || ' / ' || position_name,'',deleted_at FROM job_applications WHERE deleted_at IS NOT NULL`
)

type Options struct{ Now func() time.Time }

type Service struct {
	s   *store.Store
	now func() time.Time
}

func New(s *store.Store, opts ...Options) *Service {
	nowFn := time.Now
	for _, opt := range opts {
		if opt.Now != nil {
			nowFn = opt.Now
		}
	}
	return &Service{s: s, now: nowFn}
}

func (s *Service) nowUTC() time.Time      { return s.now().UTC() }
func (s *Service) timestamp() string      { return s.nowUTC().Format(time.RFC3339Nano) }
func (s *Service) todayLocalDate() string { return s.now().In(time.Local).Format("2006-01-02") }

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", model.ErrInvalid, fmt.Sprintf(format, args...))
}

func resolveEventID(raw string) string {
	if s := strings.TrimSpace(raw); s != "" {
		return s
	}
	return model.NewID()
}

func (s *Service) resolveEventTime(dateStr string) (time.Time, error) {
	trimmed := strings.TrimSpace(dateStr)
	if trimmed == "" || trimmed == s.todayLocalDate() {
		return s.nowUTC(), nil
	}
	parsed, err := model.ParseCalendarDate(trimmed)
	if err != nil {
		return time.Time{}, err
	}
	return time.Date(parsed.Year(), parsed.Month(), parsed.Day(), 12, 0, 0, 0, time.Local).UTC(), nil
}

const selectApplicationColumns = `SELECT id, company_name, position_name, applied_date, stage, lifecycle, outcome, closure_reason, closed_at, application_url, channel, notes, CASE WHEN stage = 'offer' OR outcome IN ('offer_accepted', 'offer_declined') THEN 1 ELSE 0 END AS reached_offer, created_at, updated_at, deleted_at FROM job_applications`

func scanApplication(sc interface{ Scan(...any) error }) (model.JobApplication, error) {
	var app model.JobApplication
	var closedAtRaw, deletedAtRaw sql.NullString
	var createdAtRaw, updatedAtRaw string
	var reachedOfferInt int
	err := sc.Scan(&app.ID, &app.CompanyName, &app.PositionName, &app.AppliedDate,
		&app.Stage, &app.Lifecycle, &app.Outcome, &app.ClosureReason, &closedAtRaw,
		&app.ApplicationURL, &app.Channel, &app.Notes, &reachedOfferInt,
		&createdAtRaw, &updatedAtRaw, &deletedAtRaw)
	if err != nil {
		return model.JobApplication{}, err
	}
	app.ReachedOffer = reachedOfferInt != 0
	if app.CreatedAt, err = model.ParseTimestamp(createdAtRaw); err == nil {
		if app.UpdatedAt, err = model.ParseTimestamp(updatedAtRaw); err == nil {
			if app.ClosedAt, err = store.ParseOptionalTime(closedAtRaw); err == nil {
				app.DeletedAt, err = store.ParseOptionalTime(deletedAtRaw)
			}
		}
	}
	return app, err
}

func scanEvent(sc interface{ Scan(...any) error }) (model.JobApplicationEvent, error) {
	var ev model.JobApplicationEvent
	var occurredRaw, createdRaw string
	err := sc.Scan(&ev.ID, &ev.ApplicationID, &ev.EventType, &ev.FromStage, &ev.ToStage,
		&ev.Outcome, &ev.Reason, &ev.Note, &occurredRaw, &createdRaw)
	if err == nil {
		if ev.OccurredAt, err = model.ParseTimestamp(occurredRaw); err == nil {
			ev.CreatedAt, err = model.ParseTimestamp(createdRaw)
		}
	}
	return ev, err
}

func getApplicationTx(ctx context.Context, tx *sql.Tx, id string) (model.JobApplication, error) {
	app, err := scanApplication(tx.QueryRowContext(ctx, selectApplicationColumns+` WHERE id = ? AND deleted_at IS NULL`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return model.JobApplication{}, model.ErrNotFound
	}
	return app, err
}

func findEventByIDTx(ctx context.Context, tx *sql.Tx, appID, eventID string) (model.JobApplicationEvent, bool, error) {
	if eventID == "" {
		return model.JobApplicationEvent{}, false, nil
	}
	ev, err := scanEvent(tx.QueryRowContext(ctx, `SELECT id, application_id, event_type, from_stage, to_stage, outcome, reason, note, occurred_at, created_at FROM job_application_events WHERE id = ? AND application_id = ?`, eventID, appID))
	if errors.Is(err, sql.ErrNoRows) {
		return model.JobApplicationEvent{}, false, nil
	}
	return ev, err == nil, err
}

func insertEventTx(ctx context.Context, tx *sql.Tx, ev model.JobApplicationEvent, occurredTS, createdTS string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO job_application_events(id, application_id, event_type, from_stage, to_stage, outcome, reason, note, occurred_at, created_at) VALUES(?,?,?,?,?,?,?,?,?,?)`,
		ev.ID, ev.ApplicationID, ev.EventType, ev.FromStage, ev.ToStage, ev.Outcome, ev.Reason, ev.Note, occurredTS, createdTS)
	return err
}

func touchApplicationTx(ctx context.Context, tx *sql.Tx, id, nowTS string) error {
	_, err := tx.ExecContext(ctx, `UPDATE job_applications SET updated_at = ? WHERE id = ? AND deleted_at IS NULL`, nowTS, id)
	return err
}

func (s *Service) trashExec(ctx context.Context, id, query string, args ...any) error {
	return s.s.Write(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, query, args...)
		if err != nil {
			return err
		}
		if count, err := res.RowsAffected(); err != nil || count > 0 {
			return err
		}
		var exists bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM job_applications WHERE id = ?)`, id).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return model.ErrConflict
		}
		return model.ErrNotFound
	})
}

func (s *Service) Delete(ctx context.Context, id string) error {
	nowTS := s.timestamp()
	return s.trashExec(ctx, id, `UPDATE job_applications SET deleted_at = ?, updated_at = ? WHERE id = ? AND deleted_at IS NULL`, nowTS, nowTS, id)
}

func (s *Service) Restore(ctx context.Context, id string) error {
	return s.trashExec(ctx, id, `UPDATE job_applications SET deleted_at = NULL, updated_at = ? WHERE id = ? AND deleted_at IS NOT NULL`, s.timestamp(), id)
}

func (s *Service) ListTrash(ctx context.Context) ([]model.TrashItem, error) {
	return s.s.ListTrash(ctx, TrashQuery)
}

func (s *Service) PermanentlyDelete(ctx context.Context, id string) error {
	return s.trashExec(ctx, id, `DELETE FROM job_applications WHERE id = ? AND deleted_at IS NOT NULL`, id)
}

func (s *Service) ClearTrash(ctx context.Context) error {
	return s.s.Write(ctx, func(tx *sql.Tx) error { return ClearTrashTx(ctx, tx) })
}

func ClearTrashTx(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `DELETE FROM job_applications WHERE deleted_at IS NOT NULL`)
	return err
}
