package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
)

func appendEvents(ctx context.Context, tx *sql.Tx, events []domain.Event) ([]feed.Entry, error) {
	if len(events) == 0 {
		return nil, nil
	}
	prev, err := lastHash(ctx, tx)
	if err != nil {
		return nil, err
	}
	entries := make([]feed.Entry, 0, len(events))
	for _, e := range events {
		r, err := encodeEvent(e)
		if err != nil {
			return nil, err
		}
		hash := chainHash(prev, r)
		result, err := tx.ExecContext(ctx,
			`INSERT INTO events(type, v, at, payload, prev_hash, hash, run_id, task_id, goal_id, room_id) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			r.eventType, r.version, r.at, r.payload, prev, hash, sql.NullString{String: r.runID, Valid: r.runID != ""}, sql.NullString{String: r.taskID, Valid: r.taskID != ""}, sql.NullString{String: r.goalID, Valid: r.goalID != ""}, sql.NullString{String: r.roomID, Valid: r.roomID != ""})
		if err != nil {
			return nil, fmt.Errorf("sqlite: save: append %s: %w", r.eventType, err)
		}
		seq, err := result.LastInsertId()
		if err != nil {
			return nil, fmt.Errorf("sqlite: save: read sequence: %w", err)
		}
		if err := stampStateSince(ctx, tx, e); err != nil {
			return nil, err
		}
		if err := stampGoalStateSince(ctx, tx, e); err != nil {
			return nil, err
		}
		if err := stampAsked(ctx, tx, e, seq); err != nil {
			return nil, err
		}
		if err := stampShared(ctx, tx, e, seq); err != nil {
			return nil, err
		}
		if err := stampProgress(ctx, tx, e); err != nil {
			return nil, err
		}
		entries = append(entries, feed.Entry{Seq: uint64(seq), Event: e})
		prev = hash
	}
	return entries, nil
}

func stampStateSince(ctx context.Context, tx *sql.Tx, e domain.Event) error {
	id, scoped := domain.TaskOf(e)
	if _, changes := domain.StateAfter(e); !scoped || !changes {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `UPDATE tasks SET state_since = ? WHERE id = ?`, e.OccurredAt().UTC().Format(time.RFC3339Nano), id.String()); err != nil {
		return fmt.Errorf("sqlite: save: stamp the state of task %s: %w", id, err)
	}
	return nil
}

func stampGoalStateSince(ctx context.Context, tx *sql.Tx, e domain.Event) error {
	state, changes := domain.GoalStateAfter(e)
	id, scoped := domain.GoalOf(e)
	if !scoped || !changes {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `UPDATE goals SET state_since = ?, since_state = ? WHERE id = ? AND since_state <> ?`, e.OccurredAt().UTC().Format(time.RFC3339Nano), string(state), id.String(), string(state)); err != nil {
		return fmt.Errorf("sqlite: save: stamp the state of goal %s: %w", id, err)
	}
	return nil
}

func lastHash(ctx context.Context, tx *sql.Tx) ([]byte, error) {
	var hash []byte
	err := tx.QueryRowContext(ctx, `SELECT hash FROM events ORDER BY seq DESC LIMIT 1`).Scan(&hash)
	if errors.Is(err, sql.ErrNoRows) {
		return genesisHash, nil
	}
	if err != nil {
		return nil, fmt.Errorf("sqlite: save: read last hash: %w", err)
	}
	return hash, nil
}

func (s *Store) After(ctx context.Context, seq uint64, limit int) ([]feed.Entry, error) {
	if limit <= 0 {
		return nil, nil
	}
	rows, err := s.readers.QueryContext(ctx,
		`SELECT seq, type, v, at, payload FROM events WHERE seq > ? ORDER BY seq LIMIT ?`, seq, limit)
	if err != nil {
		return nil, fmt.Errorf("sqlite: after: query: %w", err)
	}
	defer rows.Close()
	entries, err := scanEntries(rows)
	if err != nil {
		return nil, fmt.Errorf("sqlite: after: %w", err)
	}
	return entries, nil
}

func scanEntries(rows *sql.Rows) ([]feed.Entry, error) {
	var entries []feed.Entry
	for rows.Next() {
		var (
			entrySeq uint64
			r        record
		)
		if err := rows.Scan(&entrySeq, &r.eventType, &r.version, &r.at, &r.payload); err != nil {
			return nil, fmt.Errorf("scan seq %d: %w", entrySeq, err)
		}
		event, err := decodeEvent(r)
		if err != nil {
			return nil, fmt.Errorf("seq %d: %w", entrySeq, err)
		}
		entries = append(entries, feed.Entry{Seq: entrySeq, Event: event})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read: %w", err)
	}
	return entries, nil
}

func (s *Store) Subscribe(ctx context.Context) (<-chan feed.Entry, error) {
	return s.subs.add(ctx), nil
}
