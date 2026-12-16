package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type ownerLookSetPayload struct {
	Look *lookPayload `json:"look"`
}

func (s *Store) Owner(ctx context.Context) (domain.Owner, error) {
	var raw string
	err := s.readers.QueryRowContext(ctx, `SELECT look FROM owner WHERE id = 1`).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Owner{}, nil
	}
	if err != nil {
		return domain.Owner{}, fmt.Errorf("sqlite: owner: query: %w", err)
	}
	look, err := decodeLook(raw)
	if err != nil {
		return domain.Owner{}, fmt.Errorf("sqlite: decode the owner's look: %w", err)
	}
	return domain.RestoreOwner(look), nil
}

func (s *Store) SaveOwner(ctx context.Context, o domain.Owner, events ...domain.Event) error {
	look, err := encodeLook(o.Look())
	if err != nil {
		return fmt.Errorf("sqlite: encode the owner's look: %w", err)
	}
	return s.commitWork(ctx, "save the owner", func(tx *sql.Tx) (bool, error) {
		_, err := tx.ExecContext(ctx, `INSERT INTO owner(id, look) VALUES(1, ?) ON CONFLICT(id) DO UPDATE SET look = excluded.look`, look)
		return err == nil, wrap("save the owner", err)
	}, events)
}

func encodeOwnerEvent(e domain.Event) (any, bool) {
	set, ok := e.(domain.OwnerLookSet)
	if !ok {
		return nil, false
	}
	return ownerLookSetPayload{Look: lookPayloadOf(set.Look)}, true
}

func decodeOwnerEvent(eventType, payload string, at time.Time) (domain.Event, bool, error) {
	if eventType != "owner.look_set" {
		return nil, false, nil
	}
	p, err := decodePayload[ownerLookSetPayload](payload)
	if err != nil {
		return nil, true, err
	}
	look, err := p.Look.look()
	if err != nil {
		return nil, true, err
	}
	return domain.OwnerLookSet{Look: look, At: at}, true, nil
}
