package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/idempotency"
)

func (s *Store) Lookup(ctx context.Context, key string) (idempotency.Entry, bool, error) {
	var result, digest []byte
	err := s.readers.QueryRowContext(ctx, `SELECT result, digest FROM commands WHERE key = ?`, key).Scan(&result, &digest)
	if errors.Is(err, sql.ErrNoRows) {
		return idempotency.Entry{}, false, nil
	}
	if err != nil {
		return idempotency.Entry{}, false, fmt.Errorf("sqlite: lookup command: %w", err)
	}
	entry := idempotency.Entry{Result: result}
	copy(entry.Digest[:], digest)
	return entry, true, nil
}

func (s *Store) Record(ctx context.Context, key string, digest domain.ArgsDigest, result []byte) error {
	_, err := s.writer.ExecContext(ctx, `
		INSERT INTO commands(key, result, digest) VALUES(?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET result = excluded.result, digest = excluded.digest`,
		key, result, digest[:])
	if err != nil {
		return fmt.Errorf("sqlite: record command: %w", err)
	}
	return nil
}
