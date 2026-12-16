package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"slices"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/proposals"
)

const proposalColumns = `id, persona_id, run_id, title, body, proposed_at, state, decided_at, record_id, reason`

func (s *Store) AddProposal(ctx context.Context, p domain.NoteProposal, events ...domain.Event) (int, error) {
	snap := p.Snapshot()
	waiting := 0
	err := s.commitWork(ctx, "add note proposal", func(tx *sql.Tx) (bool, error) {
		taken, err := exists(ctx, tx, "note_proposals", snap.ID.String())
		if err != nil {
			return false, wrap("add note proposal", err)
		}
		if taken {
			return false, fmt.Errorf("%w: the proposal already exists", domain.ErrConflict)
		}
		var own, total int
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(persona_id = ?), 0), COUNT(*) FROM note_proposals WHERE state = 'pending'`, snap.Persona.String()).Scan(&own, &total); err != nil {
			return false, wrap("add note proposal", err)
		}
		if err := domain.CheckProposalRoom(own, total); err != nil {
			return false, err
		}
		_, err = tx.ExecContext(ctx, `
			INSERT INTO note_proposals(position, `+proposalColumns+`)
			VALUES((SELECT COALESCE(MAX(position), 0) + 1 FROM note_proposals), ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			snap.ID.String(), snap.Persona.String(), snap.Run.String(), snap.Title, snap.Text, timeText(snap.ProposedAt), string(snap.State), timeText(snap.DecidedAt), snap.Record.String(), snap.Reason)
		if err != nil {
			return false, wrap("add note proposal", err)
		}
		waiting = own + 1
		return true, nil
	}, events)
	return waiting, err
}

func (s *Store) UpdateProposal(ctx context.Context, id domain.ProposalID, change func(domain.NoteProposal) (domain.NoteProposal, []domain.Event, error)) (domain.NoteProposal, error) {
	var result domain.NoteProposal
	err := s.commitWorkLate(ctx, "update note proposal", func(tx *sql.Tx) (bool, []domain.Event, error) {
		found, err := queryProposals(ctx, tx, `WHERE id = ?`, id.String())
		if err != nil {
			return false, nil, err
		}
		if len(found) == 0 {
			return false, nil, domain.NotFound("note proposal", id)
		}
		next, produced, err := change(found[0])
		if err == nil && next.ID() != id {
			err = fmt.Errorf("%w: an update cannot change which proposal it is", domain.ErrConflict)
		}
		if err != nil {
			result = found[0]
			return false, nil, err
		}
		result = next
		snap := next.Snapshot()
		_, err = tx.ExecContext(ctx, `UPDATE note_proposals SET state = ?, decided_at = ?, record_id = ?, reason = ? WHERE id = ?`,
			string(snap.State), timeText(snap.DecidedAt), snap.Record.String(), snap.Reason, id.String())
		return true, produced, wrap("update note proposal", err)
	})
	return result, err
}

func (s *Store) GetProposal(ctx context.Context, id domain.ProposalID) (domain.NoteProposal, error) {
	found, err := queryProposals(ctx, s.readers, `WHERE id = ?`, id.String())
	if err != nil {
		return domain.NoteProposal{}, err
	}
	if len(found) == 0 {
		return domain.NoteProposal{}, domain.NotFound("note proposal", id)
	}
	return found[0], nil
}

func (s *Store) Proposals(ctx context.Context, decided int) (proposals.Snapshot, error) {
	tx, err := s.readers.BeginTx(ctx, nil)
	if err != nil {
		return proposals.Snapshot{}, wrap("note proposals: begin", err)
	}
	defer tx.Rollback()
	pending, err := queryProposals(ctx, tx, `WHERE state = 'pending' ORDER BY position`)
	if err != nil {
		return proposals.Snapshot{}, err
	}
	recent, err := queryProposals(ctx, tx, `WHERE state != 'pending' ORDER BY position DESC LIMIT ?`, decided)
	if err != nil {
		return proposals.Snapshot{}, err
	}
	slices.Reverse(recent)
	var asOf uint64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(seq), 0) FROM events`).Scan(&asOf); err != nil {
		return proposals.Snapshot{}, wrap("note proposals: read sequence", err)
	}
	return proposals.Snapshot{AsOf: asOf, Proposals: append(pending, recent...)}, nil
}

func queryProposals(ctx context.Context, q querier, where string, args ...any) ([]domain.NoteProposal, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+proposalColumns+` FROM note_proposals `+where, args...)
	if err != nil {
		return nil, wrap("note proposals: query", err)
	}
	defer rows.Close()
	var out []domain.NoteProposal
	for rows.Next() {
		var id, persona, run, title, body, proposedAt, state, decidedAt, record, reason string
		if err := rows.Scan(&id, &persona, &run, &title, &body, &proposedAt, &state, &decidedAt, &record, &reason); err != nil {
			return nil, wrap("note proposals: scan", err)
		}
		proposed, err := parseTimeText(proposedAt)
		if err != nil {
			return nil, wrap("note proposals: decode the proposal time", err)
		}
		decided, err := parseTimeText(decidedAt)
		if err != nil {
			return nil, wrap("note proposals: decode the decision time", err)
		}
		p, err := domain.RestoreNoteProposal(domain.NoteProposalSnapshot{
			ID: domain.ProposalID(id), Persona: domain.PersonaID(persona), Run: domain.RunID(run), Title: title, Text: body, ProposedAt: proposed,
			State: domain.ProposalState(state), DecidedAt: decided, Record: domain.RecordID(record), Reason: reason,
		})
		if err != nil {
			return nil, fmt.Errorf("sqlite: decode note proposal %q: %w", id, err)
		}
		out = append(out, p)
	}
	return out, wrap("note proposals: rows", rows.Err())
}
