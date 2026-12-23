package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
)

func (s *Store) Snapshot(ctx context.Context) (roster.Snapshot, error) {
	tx, err := s.readers.BeginTx(ctx, nil)
	if err != nil {
		return roster.Snapshot{}, fmt.Errorf("sqlite: snapshot: begin: %w", err)
	}
	defer tx.Rollback()
	everyone, err := listPersonas(ctx, tx)
	if err != nil {
		return roster.Snapshot{}, err
	}
	var asOf uint64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(seq), 0) FROM events`).Scan(&asOf); err != nil {
		return roster.Snapshot{}, fmt.Errorf("sqlite: snapshot: read sequence: %w", err)
	}
	snap := roster.Snapshot{AsOf: asOf}
	snap.Everyone = everyone
	for _, p := range everyone {
		if p.Dismissed() {
			snap.Dismissed = append(snap.Dismissed, p)
		} else {
			snap.Personas = append(snap.Personas, p)
		}
	}
	return snap, nil
}

const personaColumns = `name, role, brief, look, title, desk_props, conversation, queue, suggestions, dismissed_at, desk, model_tier, notes_off, notes_ask, own_setup, model_name, going_home, host_swap, runtime, chrome, role_change`

type rowScanner interface{ Scan(dest ...any) error }

func scanPersona(row rowScanner, id string) (domain.Persona, error) {
	var name, role, brief, look, title, deskProps, conversation, queue, suggestions, dismissedAt, desk, modelTier, modelName, hostSwap, runtime, chrome, roleChange string
	var notesOff, notesAsk, ownSetup, goingHome bool
	if err := row.Scan(&name, &role, &brief, &look, &title, &deskProps, &conversation, &queue, &suggestions, &dismissedAt, &desk, &modelTier, &notesOff, &notesAsk, &ownSetup, &modelName, &goingHome, &hostSwap, &runtime, &chrome, &roleChange); err != nil {
		return domain.Persona{}, err
	}
	return decodePersona(id, name, role, brief, look, title, deskProps, conversation, queue, suggestions, dismissedAt, desk, modelTier, modelName, notesOff, notesAsk, ownSetup, goingHome, hostSwap, runtime, chrome, roleChange)
}

func listPersonas(ctx context.Context, tx *sql.Tx) ([]domain.Persona, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id, `+personaColumns+` FROM personas ORDER BY position`)
	if err != nil {
		return nil, fmt.Errorf("sqlite: snapshot: list personas: %w", err)
	}
	defer rows.Close()
	var personas []domain.Persona
	for rows.Next() {
		var id, name, role, brief, look, title, deskProps, conversation, queue, suggestions, dismissedAt, desk, modelTier, modelName, hostSwap, runtime, chrome, roleChange string
		var notesOff, notesAsk, ownSetup, goingHome bool
		if err := rows.Scan(&id, &name, &role, &brief, &look, &title, &deskProps, &conversation, &queue, &suggestions, &dismissedAt, &desk, &modelTier, &notesOff, &notesAsk, &ownSetup, &modelName, &goingHome, &hostSwap, &runtime, &chrome, &roleChange); err != nil {
			return nil, fmt.Errorf("sqlite: snapshot: scan persona: %w", err)
		}
		p, err := decodePersona(id, name, role, brief, look, title, deskProps, conversation, queue, suggestions, dismissedAt, desk, modelTier, modelName, notesOff, notesAsk, ownSetup, goingHome, hostSwap, runtime, chrome, roleChange)
		if err != nil {
			return nil, err
		}
		personas = append(personas, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sqlite: snapshot: list personas: %w", err)
	}
	return personas, nil
}

func (s *Store) Get(ctx context.Context, id domain.PersonaID) (domain.Persona, error) {
	p, err := scanPersona(s.readers.QueryRowContext(ctx, `SELECT `+personaColumns+` FROM personas WHERE id = ?`, id.String()), id.String())
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Persona{}, domain.NotFound("persona", id)
	}
	if err != nil {
		return domain.Persona{}, fmt.Errorf("sqlite: get persona: %w", err)
	}
	return p, nil
}

func (s *Store) UpdatePersona(ctx context.Context, id domain.PersonaID, change func(domain.Persona) (domain.Persona, []domain.Event, error)) (domain.Persona, error) {
	var result domain.Persona
	err := s.commitWorkLate(ctx, "update persona", func(tx *sql.Tx) (bool, []domain.Event, error) {
		current, err := readPersona(ctx, tx, id)
		if err != nil {
			return false, nil, err
		}
		next, events, err := change(current)
		if err != nil {
			result = current
			return false, nil, err
		}
		result = next
		return true, events, upsertPersona(ctx, tx, next)
	})
	return result, err
}

func readPersona(ctx context.Context, tx *sql.Tx, id domain.PersonaID) (domain.Persona, error) {
	p, err := scanPersona(tx.QueryRowContext(ctx, `SELECT `+personaColumns+` FROM personas WHERE id = ?`, id.String()), id.String())
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Persona{}, domain.NotFound("persona", id)
	}
	if err != nil {
		return domain.Persona{}, fmt.Errorf("sqlite: update persona: read: %w", err)
	}
	return p, nil
}

func (s *Store) UpdatePersonas(ctx context.Context, ids []domain.PersonaID, change func([]domain.Persona) ([]domain.Persona, []domain.Event, error)) ([]domain.Persona, error) {
	var result []domain.Persona
	err := s.commitWorkLate(ctx, "update personas", func(tx *sql.Tx) (bool, []domain.Event, error) {
		current := make([]domain.Persona, 0, len(ids))
		for _, id := range ids {
			p, err := readPersona(ctx, tx, id)
			if err != nil {
				return false, nil, err
			}
			current = append(current, p)
		}
		next, events, err := change(current)
		if err != nil {
			result = current
			return false, nil, err
		}
		result = next
		for _, p := range next {
			if slices.Contains(ids, p.ID()) {
				continue
			}
			var existing bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM personas WHERE id = ?)`, p.ID().String()).Scan(&existing); err != nil {
				return false, nil, fmt.Errorf("sqlite: update personas: look for %s: %w", p.ID(), err)
			}
			if existing {
				return false, nil, fmt.Errorf("sqlite: %s exists and was not read, so it cannot be overwritten: %w", p.ID(), domain.ErrConflict)
			}
		}
		for _, p := range next {
			if _, err := tx.ExecContext(ctx, `UPDATE personas SET desk = '' WHERE id = ?`, p.ID().String()); err != nil {
				return false, nil, fmt.Errorf("sqlite: update personas: release desk: %w", err)
			}
		}
		for _, p := range next {
			if err := upsertPersona(ctx, tx, p); err != nil {
				return false, nil, err
			}
		}
		return true, events, nil
	})
	return result, err
}

func (s *Store) Save(ctx context.Context, p domain.Persona, events ...domain.Event) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	entries, err := s.commit(ctx, p, events)
	if err != nil {
		return err
	}
	s.subs.publish(entries)
	return nil
}

func (s *Store) commit(ctx context.Context, p domain.Persona, events []domain.Event) ([]feed.Entry, error) {
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("sqlite: save: begin: %w", err)
	}
	defer tx.Rollback()
	if err := upsertPersona(ctx, tx, p); err != nil {
		return nil, err
	}
	entries, err := appendEvents(ctx, tx, events)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("sqlite: save: commit: %w", err)
	}
	return entries, nil
}

func upsertPersona(ctx context.Context, tx *sql.Tx, p domain.Persona) error {
	queue, err := encodeQueue(p.Queued())
	if err != nil {
		return fmt.Errorf("sqlite: save: encode queue: %w", err)
	}
	suggestions, err := encodeSuggestions(p.Suggestions())
	if err != nil {
		return fmt.Errorf("sqlite: save: encode suggestions: %w", err)
	}
	look, err := encodeLook(p.Look())
	if err != nil {
		return fmt.Errorf("sqlite: save: encode look: %w", err)
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO personas(id, name, role, brief, look, title, desk_props, conversation, queue, suggestions, dismissed_at, desk, model_tier, notes_off, notes_ask, own_setup, model_name, going_home, host_swap, runtime, chrome, role_change, position)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, (SELECT COALESCE(MAX(position), 0) + 1 FROM personas))
		ON CONFLICT(id) DO UPDATE SET name = excluded.name, role = excluded.role, brief = excluded.brief, look = excluded.look, title = excluded.title, desk_props = excluded.desk_props, conversation = excluded.conversation, queue = excluded.queue, suggestions = excluded.suggestions, dismissed_at = excluded.dismissed_at, desk = excluded.desk, model_tier = excluded.model_tier, notes_off = excluded.notes_off, notes_ask = excluded.notes_ask, own_setup = excluded.own_setup, model_name = excluded.model_name, going_home = excluded.going_home, host_swap = excluded.host_swap, runtime = excluded.runtime, chrome = excluded.chrome, role_change = excluded.role_change`,
		p.ID().String(), p.Name().String(), p.Role().String(), p.Brief().String(), look, p.JobTitle().String(), encodeDeskProps(p.DeskProps()), p.Conversation().String(), queue, suggestions, dismissedAtText(p), p.Desk().String(), p.ModelTier().String(), !p.NotesEnabled(), p.NotesProposed(), p.OwnSetup(), p.ModelName().String(), p.GoingHome(), hostSwapText(p), string(p.Runtime()), string(p.Chrome()), roleChangeText(p))
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed: personas.desk") {
			return fmt.Errorf("sqlite: save: another persona holds the desk of %s: %w", p.ID(), domain.ErrConflict)
		}
		return fmt.Errorf("sqlite: save: upsert persona: %w", err)
	}
	return nil
}

func roleChangeText(p domain.Persona) string {
	role, _ := p.RoleChange()
	return role.String()
}

func hostSwapText(p domain.Persona) string {
	role, _ := p.HostSwap()
	return role.String()
}

func dismissedAtText(p domain.Persona) string {
	if !p.Dismissed() {
		return ""
	}
	return p.DismissedAt().UTC().Format(time.RFC3339Nano)
}

func (s *Store) Seed(ctx context.Context, personas []domain.Persona, events ...domain.Event) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("sqlite: seed: begin: %w", err)
	}
	defer tx.Rollback()
	for _, p := range personas {
		if err := upsertPersona(ctx, tx, p); err != nil {
			return err
		}
	}
	entries, err := appendEvents(ctx, tx, events)
	if err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("sqlite: seed: commit: %w", err)
	}
	s.subs.publish(entries)
	return nil
}
