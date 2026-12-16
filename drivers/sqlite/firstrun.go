package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func (s *Store) FirstRun(ctx context.Context) (domain.FirstRun, error) {
	var state string
	err := s.readers.QueryRowContext(ctx, `SELECT state FROM first_run WHERE id = 1`).Scan(&state)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.FirstRun{}, nil
	}
	if err != nil {
		return domain.FirstRun{}, fmt.Errorf("sqlite: first run: query: %w", err)
	}
	f, err := domain.RestoreFirstRun(state)
	if err != nil {
		return domain.FirstRun{}, fmt.Errorf("sqlite: decode first run: %w", err)
	}
	return f, nil
}

func (s *Store) SaveFirstRun(ctx context.Context, f domain.FirstRun, events ...domain.Event) error {
	if !f.Closed() {
		return fmt.Errorf("%w: only a closed first run can be saved", domain.ErrInvalid)
	}
	return s.commitWork(ctx, "save first run", func(tx *sql.Tx) (bool, error) {
		result, err := tx.ExecContext(ctx, `INSERT INTO first_run(id, state) VALUES(1, ?) ON CONFLICT(id) DO NOTHING`, string(f.State()))
		if err != nil {
			return false, wrap("save first run", err)
		}
		inserted, err := result.RowsAffected()
		return inserted > 0, wrap("save first run", err)
	}, events)
}
