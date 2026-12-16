package sqlite

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"fmt"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type progressItemJSON struct {
	Text  string `json:"text"`
	State string `json:"state"`
}

type progressSetPayload struct {
	PersonaID string             `json:"persona_id"`
	RunID     string             `json:"run_id"`
	TaskID    string             `json:"task_id,omitzero"`
	Items     []progressItemJSON `json:"items"`
}

type progressColumn struct {
	RunID string             `json:"run_id"`
	At    string             `json:"at"`
	Items []progressItemJSON `json:"items"`
}

func progressItemsOf(items []domain.ProgressItem) []progressItemJSON {
	out := make([]progressItemJSON, len(items))
	for i, item := range items {
		out[i] = progressItemJSON{Text: item.Text, State: string(item.State)}
	}
	return out
}

func progressItemsFrom(items []progressItemJSON) []domain.ProgressItem {
	out := make([]domain.ProgressItem, len(items))
	for i, item := range items {
		out[i] = domain.ProgressItem{Text: item.Text, State: domain.ProgressState(item.State)}
	}
	return out
}

func encodeProgressEvent(e domain.Event) (any, bool) {
	set, ok := e.(domain.ProgressSet)
	if !ok {
		return nil, false
	}
	return progressSetPayload{PersonaID: set.PersonaID.String(), RunID: set.RunID.String(), TaskID: set.TaskID.String(), Items: progressItemsOf(set.Items)}, true
}

func decodeProgressEvent(eventType, payload string, at time.Time) (domain.Event, bool, error) {
	if eventType != (domain.ProgressSet{}).EventName() {
		return nil, false, nil
	}
	p, err := decodePayload[progressSetPayload](payload)
	if err != nil {
		return nil, true, err
	}
	persona, err := domain.ParsePersonaID(p.PersonaID)
	if err != nil {
		return nil, true, err
	}
	return domain.ProgressSet{PersonaID: persona, RunID: domain.RunID(p.RunID), TaskID: domain.TaskID(p.TaskID), Items: progressItemsFrom(p.Items), At: at}, true, nil
}

func stampProgress(ctx context.Context, tx *sql.Tx, e domain.Event) error {
	mark, changes := domain.ProgressAfter(e)
	if !changes {
		return nil
	}
	column := ""
	if mark.List.Kept() {
		body, err := json.Marshal(progressColumn{RunID: mark.List.Run.String(), At: mark.List.At.UTC().Format(time.RFC3339Nano), Items: progressItemsOf(mark.List.Items)})
		if err != nil {
			return fmt.Errorf("sqlite: save: encode a checklist: %w", err)
		}
		column = string(body)
	}
	table, id := "personas", mark.Persona.String()
	if mark.Task != "" {
		table, id = "tasks", mark.Task.String()
	}
	if _, err := tx.ExecContext(ctx, `UPDATE `+table+` SET progress = ? WHERE id = ?`, column, id); err != nil {
		return fmt.Errorf("sqlite: save: keep the checklist of %s: %w", id, err)
	}
	return nil
}

func (s *Store) SetProgress(ctx context.Context, set domain.ProgressSet) error {
	return s.commitWork(ctx, "keep a checklist", func(*sql.Tx) (bool, error) { return true, nil }, []domain.Event{set})
}

func (s *Store) PersonaProgress(ctx context.Context) (map[domain.PersonaID]domain.Progress, error) {
	return queryProgress[domain.PersonaID](ctx, s.readers, `SELECT id, progress FROM personas WHERE progress <> ''`)
}

func (s *Store) TasksProgress(ctx context.Context) (map[domain.TaskID]domain.Progress, error) {
	return queryProgress[domain.TaskID](ctx, s.readers, `SELECT id, progress FROM tasks WHERE progress <> ''`)
}

func (s *Store) TaskProgress(ctx context.Context, id domain.TaskID) (domain.Progress, error) {
	lists, err := queryProgress[domain.TaskID](ctx, s.readers, `SELECT id, progress FROM tasks WHERE progress <> '' AND id = ?`, id.String())
	return lists[id], err
}

func queryProgress[ID ~string](ctx context.Context, q querier, query string, args ...any) (map[ID]domain.Progress, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("sqlite: query checklists: %w", err)
	}
	defer rows.Close()
	lists := map[ID]domain.Progress{}
	for rows.Next() {
		var id, body string
		if err := rows.Scan(&id, &body); err != nil {
			return nil, fmt.Errorf("sqlite: scan a checklist: %w", err)
		}
		var column progressColumn
		if err := json.Unmarshal([]byte(body), &column); err != nil {
			return nil, fmt.Errorf("sqlite: decode the checklist of %q: %w", id, err)
		}
		at, err := time.Parse(time.RFC3339Nano, column.At)
		if err != nil {
			return nil, fmt.Errorf("sqlite: decode the checklist time of %q: %w", id, err)
		}
		lists[ID(id)] = domain.Progress{Items: progressItemsFrom(column.Items), Run: domain.RunID(column.RunID), At: at}
	}
	return lists, rows.Err()
}
