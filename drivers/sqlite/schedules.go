package sqlite

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"fmt"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/schedules"
)

func (s *Store) Schedules(ctx context.Context) (schedules.Snapshot, error) {
	tx, err := s.readers.BeginTx(ctx, nil)
	if err != nil {
		return schedules.Snapshot{}, fmt.Errorf("sqlite: schedules: begin: %w", err)
	}
	defer tx.Rollback()
	var snap schedules.Snapshot
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(seq), 0) FROM events`).Scan(&snap.AsOf); err != nil {
		return schedules.Snapshot{}, fmt.Errorf("sqlite: schedules: read sequence: %w", err)
	}
	snap.Schedules, err = querySchedules(ctx, tx, ``)
	return snap, err
}

func (s *Store) GetSchedule(ctx context.Context, id domain.ScheduleID) (domain.Schedule, error) {
	return oneSchedule(ctx, s.readers, id)
}

func (s *Store) SaveSchedule(ctx context.Context, schedule domain.Schedule, events ...domain.Event) error {
	return s.commitWork(ctx, "save a schedule", func(tx *sql.Tx) (bool, error) {
		return true, upsertSchedule(ctx, tx, schedule)
	}, events)
}

func (s *Store) UpdateSchedule(ctx context.Context, id domain.ScheduleID, change func(domain.Schedule) (domain.Schedule, []domain.Event, error)) (domain.Schedule, error) {
	var result domain.Schedule
	err := s.commitWorkLate(ctx, "update a schedule", func(tx *sql.Tx) (bool, []domain.Event, error) {
		current, err := oneSchedule(ctx, tx, id)
		if err != nil {
			return false, nil, err
		}
		next, events, err := change(current)
		if err != nil {
			result = current
			return false, nil, err
		}
		result = next
		return true, events, upsertSchedule(ctx, tx, next)
	})
	return result, err
}

func (s *Store) RemoveSchedule(ctx context.Context, id domain.ScheduleID, events ...domain.Event) error {
	return s.commitWork(ctx, "remove a schedule", func(tx *sql.Tx) (bool, error) {
		found, err := exists(ctx, tx, "schedules", id.String())
		if err != nil {
			return false, wrap("remove a schedule: find it", err)
		}
		if !found {
			return false, domain.NotFound("schedule", id)
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM schedules WHERE id = ?`, id.String())
		return true, wrap("remove a schedule", err)
	}, events)
}

func upsertSchedule(ctx context.Context, tx *sql.Tx, schedule domain.Schedule) error {
	snap := schedule.Snapshot()
	definition, err := json.Marshal(scheduleDefinitionPayloadOf(snap.Definition))
	if err != nil {
		return wrap("save a schedule: encode its definition", err)
	}
	progress, err := json.Marshal(scheduleProgressPayloadOf(snap.Progress))
	if err != nil {
		return wrap("save a schedule: encode its progress", err)
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO schedules(id, position, made_by, enabled, definition, progress)
		VALUES(?, (SELECT COALESCE(MAX(position), 0) + 1 FROM schedules), ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET made_by = excluded.made_by, enabled = excluded.enabled, definition = excluded.definition, progress = excluded.progress`,
		snap.ID.String(), string(snap.MadeBy), snap.On, string(definition), string(progress))
	return wrap("save a schedule", err)
}

func oneSchedule(ctx context.Context, q querier, id domain.ScheduleID) (domain.Schedule, error) {
	found, err := querySchedules(ctx, q, `WHERE id = ?`, id.String())
	if err != nil {
		return domain.Schedule{}, err
	}
	if len(found) == 0 {
		return domain.Schedule{}, domain.NotFound("schedule", id)
	}
	return found[0], nil
}

func querySchedules(ctx context.Context, q querier, where string, args ...any) ([]domain.Schedule, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, made_by, enabled, definition, progress FROM schedules `+where+` ORDER BY position`, args...)
	if err != nil {
		return nil, fmt.Errorf("sqlite: query schedules: %w", err)
	}
	defer rows.Close()
	var out []domain.Schedule
	for rows.Next() {
		var id, madeBy, definition, progress string
		var on bool
		if err := rows.Scan(&id, &madeBy, &on, &definition, &progress); err != nil {
			return nil, fmt.Errorf("sqlite: scan schedule: %w", err)
		}
		schedule, err := restoreScheduleRow(id, madeBy, on, definition, progress)
		if err != nil {
			return nil, fmt.Errorf("sqlite: decode schedule %q: %w", id, err)
		}
		out = append(out, schedule)
	}
	return out, rows.Err()
}

func restoreScheduleRow(id, madeBy string, on bool, definition, progress string) (domain.Schedule, error) {
	var defined scheduleDefinitionPayload
	if err := json.Unmarshal([]byte(definition), &defined); err != nil {
		return domain.Schedule{}, err
	}
	var reached scheduleProgressPayload
	if err := json.Unmarshal([]byte(progress), &reached); err != nil {
		return domain.Schedule{}, err
	}
	state, err := reached.progress()
	if err != nil {
		return domain.Schedule{}, err
	}
	return domain.RestoreSchedule(domain.ScheduleSnapshot{ID: domain.ScheduleID(id), Definition: defined.input(), MadeBy: domain.ScheduleMaker(madeBy), On: on, Progress: state})
}
