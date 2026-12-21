package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type needSnoozedPayload struct {
	Key   string `json:"key"`
	Until string `json:"until"`
}

type needWokenPayload struct {
	Key string `json:"key"`
}

func (s *Store) Snoozes(ctx context.Context) (domain.Snoozes, error) {
	rows, err := s.readers.QueryContext(ctx, `SELECT key, until FROM snoozes`)
	if err != nil {
		return domain.Snoozes{}, fmt.Errorf("sqlite: snoozes: query: %w", err)
	}
	defer rows.Close()
	until := map[string]time.Time{}
	for rows.Next() {
		var key, raw string
		if err := rows.Scan(&key, &raw); err != nil {
			return domain.Snoozes{}, fmt.Errorf("sqlite: snoozes: scan: %w", err)
		}
		at, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			return domain.Snoozes{}, fmt.Errorf("sqlite: decode the snooze of %q: %w", key, err)
		}
		until[key] = at.UTC()
	}
	if err := rows.Err(); err != nil {
		return domain.Snoozes{}, fmt.Errorf("sqlite: snoozes: read: %w", err)
	}
	return domain.RestoreSnoozes(until), nil
}

func (s *Store) SaveSnoozes(ctx context.Context, snoozes domain.Snoozes, events ...domain.Event) error {
	return s.commitWork(ctx, "save the snoozes", func(tx *sql.Tx) (bool, error) {
		if _, err := tx.ExecContext(ctx, `DELETE FROM snoozes`); err != nil {
			return false, wrap("save the snoozes", err)
		}
		for key, until := range snoozes.Rows() {
			if _, err := tx.ExecContext(ctx, `INSERT INTO snoozes(key, until) VALUES(?, ?)`, key, until.UTC().Format(time.RFC3339Nano)); err != nil {
				return false, wrap("save the snoozes", err)
			}
		}
		return true, nil
	}, events)
}

func encodeSnoozeEvent(e domain.Event) (any, bool) {
	switch e := e.(type) {
	case domain.NeedSnoozed:
		return needSnoozedPayload{Key: e.Key, Until: e.Until.UTC().Format(time.RFC3339Nano)}, true
	case domain.NeedWoken:
		return needWokenPayload{Key: e.Key}, true
	}
	return nil, false
}

func decodeSnoozeEvent(eventType, payload string, at time.Time) (domain.Event, bool, error) {
	switch eventType {
	case "need.snoozed":
		p, err := decodePayload[needSnoozedPayload](payload)
		if err != nil {
			return nil, true, err
		}
		until, err := time.Parse(time.RFC3339Nano, p.Until)
		if err != nil {
			return nil, true, fmt.Errorf("sqlite: decode need.snoozed: parse until: %w", err)
		}
		return domain.NeedSnoozed{Key: p.Key, Until: until.UTC(), At: at}, true, nil
	case "need.woken":
		p, err := decodePayload[needWokenPayload](payload)
		if err != nil {
			return nil, true, err
		}
		return domain.NeedWoken{Key: p.Key, At: at}, true, nil
	}
	return nil, false, nil
}
