package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func (s *Store) NoteSchedule(ctx context.Context, note domain.ScheduleNote) error {
	return s.commitWork(ctx, "note a schedule", func(tx *sql.Tx) (bool, error) {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO schedule_notes(schedule_id, persona_id, run_id, seq, change, name, was, at)
			VALUES(?, ?, ?, (SELECT COALESCE(MAX(seq), 0) FROM events), ?, ?, ?, ?)
			ON CONFLICT(schedule_id) DO UPDATE SET persona_id = excluded.persona_id, run_id = excluded.run_id, seq = excluded.seq, change = excluded.change, name = excluded.name, was = excluded.was, at = excluded.at`,
			note.ScheduleID.String(), note.Persona.String(), note.Run.String(), string(note.Change), note.Name, note.Was, note.At.UTC().Format(time.RFC3339Nano))
		return true, wrap("note a schedule", err)
	}, nil)
}

func (s *Store) ScheduleNotes(ctx context.Context, persona domain.PersonaID) ([]domain.ScheduleCard, error) {
	rows, err := s.readers.QueryContext(ctx, `SELECT schedule_id, run_id, seq, change, name, was, at FROM schedule_notes WHERE persona_id = ? ORDER BY seq, schedule_id`, persona.String())
	if err != nil {
		return nil, fmt.Errorf("sqlite: query schedule notes: %w", err)
	}
	defer rows.Close()
	var out []domain.ScheduleCard
	for rows.Next() {
		var id, run, change, at string
		card := domain.ScheduleCard{Persona: persona}
		if err := rows.Scan(&id, &run, &card.Seq, &change, &card.Name, &card.Was, &at); err != nil {
			return nil, fmt.Errorf("sqlite: scan schedule note: %w", err)
		}
		if card.At, err = time.Parse(time.RFC3339Nano, at); err != nil {
			return nil, fmt.Errorf("sqlite: decode schedule note %q: %w", id, err)
		}
		card.ScheduleID, card.Run, card.Change = domain.ScheduleID(id), domain.RunID(run), domain.ScheduleChange(change)
		out = append(out, card)
	}
	return out, rows.Err()
}
