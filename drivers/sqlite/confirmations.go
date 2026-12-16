package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/confirmations"
)

const confirmationColumns = `id, idem_key, command, payload, args_digest, text, persona_id, approval_id, requested_at, state, decided_at, outcome, reason, finished_at`

const byKey = `idem_key = ? OR id = (SELECT confirmation_id FROM confirmation_keys WHERE idem_key = ?)`

func (s *Store) ParkConfirmation(ctx context.Context, c domain.Confirmation, events ...domain.Event) (domain.Confirmation, error) {
	result := c
	err := s.commitWorkLate(ctx, "park a confirmation", func(tx *sql.Tx) (bool, []domain.Event, error) {
		held, err := queryConfirmations(ctx, tx, `WHERE `+byKey, c.Key, c.Key)
		if err != nil || len(held) > 0 {
			if err == nil {
				result = held[0]
			}
			return false, nil, err
		}
		same, err := queryConfirmations(ctx, tx, `WHERE state = 'open' AND command = ? AND args_digest = ? ORDER BY position LIMIT 1`, c.Command, c.Digest.String())
		if err != nil {
			return false, nil, err
		}
		if len(same) > 0 {
			result = same[0]
			_, err = tx.ExecContext(ctx, `INSERT INTO confirmation_keys(idem_key, confirmation_id) VALUES(?, ?)`, c.Key, result.ID.String())
			return true, nil, wrap("bind a key to a confirmation", err)
		}
		_, err = tx.ExecContext(ctx, `
			INSERT INTO confirmations(position, `+confirmationColumns+`)
			VALUES((SELECT COALESCE(MAX(position), 0) + 1 FROM confirmations), ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			c.ID.String(), c.Key, c.Command, c.Payload, c.Digest.String(), c.Text, c.Persona.String(), string(c.Approval), timeText(c.RequestedAt),
			string(c.State), timeText(c.DecidedAt), string(c.Outcome), c.Reason, timeText(c.FinishedAt))
		return true, events, wrap("park a confirmation", err)
	})
	return result, err
}

func (s *Store) UpdateConfirmation(ctx context.Context, id domain.ConfirmationID, change func(domain.Confirmation) (domain.Confirmation, []domain.Event, error)) (domain.Confirmation, error) {
	var result domain.Confirmation
	err := s.commitWorkLate(ctx, "update a confirmation", func(tx *sql.Tx) (bool, []domain.Event, error) {
		found, err := queryConfirmations(ctx, tx, `WHERE id = ?`, id.String())
		if err != nil {
			return false, nil, err
		}
		if len(found) == 0 {
			return false, nil, domain.NotFound("confirmation", id)
		}
		result = found[0]
		next, produced, err := change(found[0])
		if err == nil && next.ID != id {
			err = fmt.Errorf("%w: an update cannot change which confirmation it is", domain.ErrConflict)
		}
		if err != nil || len(produced) == 0 {
			return false, nil, err
		}
		result = next
		_, err = tx.ExecContext(ctx, `UPDATE confirmations SET state = ?, decided_at = ?, outcome = ?, reason = ?, finished_at = ? WHERE id = ?`,
			string(next.State), timeText(next.DecidedAt), string(next.Outcome), next.Reason, timeText(next.FinishedAt), id.String())
		return true, produced, wrap("update a confirmation", err)
	})
	return result, err
}

func (s *Store) GetConfirmation(ctx context.Context, id domain.ConfirmationID) (domain.Confirmation, error) {
	found, err := queryConfirmations(ctx, s.readers, `WHERE id = ?`, id.String())
	if err != nil {
		return domain.Confirmation{}, err
	}
	if len(found) == 0 {
		return domain.Confirmation{}, domain.NotFound("confirmation", id)
	}
	return found[0], nil
}

func (s *Store) ConfirmationByKey(ctx context.Context, key string) (domain.Confirmation, bool, error) {
	found, err := queryConfirmations(ctx, s.readers, `WHERE `+byKey, key, key)
	if err != nil || len(found) == 0 {
		return domain.Confirmation{}, false, err
	}
	return found[0], true, nil
}

func (s *Store) Confirmations(ctx context.Context, settled int) (confirmations.Snapshot, error) {
	tx, err := s.readers.BeginTx(ctx, nil)
	if err != nil {
		return confirmations.Snapshot{}, wrap("confirmations: begin", err)
	}
	defer tx.Rollback()
	live, err := queryConfirmations(ctx, tx, `WHERE state = 'open' OR (state = 'allowed' AND outcome = '') ORDER BY position`)
	if err != nil {
		return confirmations.Snapshot{}, err
	}
	done, err := queryConfirmations(ctx, tx, `WHERE state != 'open' AND NOT (state = 'allowed' AND outcome = '') ORDER BY position DESC LIMIT ?`, settled)
	if err != nil {
		return confirmations.Snapshot{}, err
	}
	var asOf uint64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(seq), 0) FROM events`).Scan(&asOf); err != nil {
		return confirmations.Snapshot{}, wrap("confirmations: read sequence", err)
	}
	return confirmations.Snapshot{AsOf: asOf, Live: live, Settled: done}, nil
}

func queryConfirmations(ctx context.Context, q querier, where string, args ...any) ([]domain.Confirmation, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+confirmationColumns+` FROM confirmations `+where, args...)
	if err != nil {
		return nil, wrap("confirmations: query", err)
	}
	defer rows.Close()
	var out []domain.Confirmation
	for rows.Next() {
		var c domain.Confirmation
		var id, digest, persona, approval, requested, state, decided, outcome, finished string
		if err := rows.Scan(&id, &c.Key, &c.Command, &c.Payload, &digest, &c.Text, &persona, &approval, &requested, &state, &decided, &outcome, &c.Reason, &finished); err != nil {
			return nil, wrap("confirmations: scan", err)
		}
		c.ID, c.Persona, c.Approval = domain.ConfirmationID(id), domain.PersonaID(persona), domain.ApprovalID(approval)
		c.State, c.Outcome = domain.ConfirmationState(state), domain.ConfirmationOutcome(outcome)
		if c.Digest, err = domain.ParseArgsDigest(digest); err != nil {
			return nil, fmt.Errorf("sqlite: decode confirmation %q: %w", id, err)
		}
		for _, t := range []struct {
			text string
			into *time.Time
		}{{requested, &c.RequestedAt}, {decided, &c.DecidedAt}, {finished, &c.FinishedAt}} {
			if *t.into, err = parseTimeText(t.text); err != nil {
				return nil, fmt.Errorf("sqlite: decode confirmation %q: %w", id, err)
			}
		}
		out = append(out, c)
	}
	return out, wrap("confirmations: rows", rows.Err())
}

type confirmationRequestedPayload struct {
	ConfirmationID string `json:"confirmation_id"`
	Command        string `json:"command"`
	Payload        string `json:"payload"`
	ArgsDigest     string `json:"args_digest"`
	Text           string `json:"text"`
	PersonaID      string `json:"persona_id"`
	ApprovalID     string `json:"approval_id"`
}

type confirmationDecidedPayload struct {
	ConfirmationID string `json:"confirmation_id"`
	Decision       string `json:"decision"`
}

type confirmationFinishedPayload struct {
	ConfirmationID string `json:"confirmation_id"`
	Outcome        string `json:"outcome"`
	Reason         string `json:"reason"`
}

func encodeConfirmationEvent(e domain.Event) (any, bool) {
	switch e := e.(type) {
	case domain.ConfirmationRequested:
		return confirmationRequestedPayload{e.ConfirmationID.String(), e.Command, e.Payload, e.ArgsDigest.String(), e.Text, e.PersonaID.String(), string(e.ApprovalID)}, true
	case domain.ConfirmationDecided:
		return confirmationDecidedPayload{e.ConfirmationID.String(), string(e.Decision)}, true
	case domain.ConfirmationFinished:
		return confirmationFinishedPayload{e.ConfirmationID.String(), string(e.Outcome), e.Reason}, true
	}
	return nil, false
}

var confirmationDecoders = map[string]decoder{
	"confirmation.requested": decodeConfirmationRequested,
	"confirmation.decided":   decodeConfirmationDecided,
	"confirmation.finished":  decodeConfirmationFinished,
}

func decodeConfirmationEvent(eventType, payload string, at time.Time) (domain.Event, bool, error) {
	decode, known := confirmationDecoders[eventType]
	if !known {
		return nil, false, nil
	}
	event, err := decode(payload, at)
	return event, true, err
}

func decodeConfirmationRequested(payload string, at time.Time) (domain.Event, error) {
	p, err := decodePayload[confirmationRequestedPayload](payload)
	if err != nil {
		return nil, err
	}
	digest, err := domain.ParseArgsDigest(p.ArgsDigest)
	if err != nil {
		return nil, err
	}
	return domain.ConfirmationRequested{
		ConfirmationID: domain.ConfirmationID(p.ConfirmationID), Command: p.Command, Payload: p.Payload, ArgsDigest: digest, Text: p.Text,
		PersonaID: domain.PersonaID(p.PersonaID), ApprovalID: domain.ApprovalID(p.ApprovalID), At: at,
	}, nil
}

func decodeConfirmationDecided(payload string, at time.Time) (domain.Event, error) {
	p, err := decodePayload[confirmationDecidedPayload](payload)
	if err != nil {
		return nil, err
	}
	decision, err := domain.ParseConfirmationDecision(p.Decision)
	if err != nil {
		return nil, err
	}
	return domain.ConfirmationDecided{ConfirmationID: domain.ConfirmationID(p.ConfirmationID), Decision: decision, At: at}, nil
}

func decodeConfirmationFinished(payload string, at time.Time) (domain.Event, error) {
	p, err := decodePayload[confirmationFinishedPayload](payload)
	if err != nil {
		return nil, err
	}
	return domain.ConfirmationFinished{ConfirmationID: domain.ConfirmationID(p.ConfirmationID), Outcome: domain.ConfirmationOutcome(p.Outcome), Reason: p.Reason, At: at}, nil
}
