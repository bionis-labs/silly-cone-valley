package sqlite

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"fmt"
	"strings"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
	"github.com/bionis-labs/silly-cone-valley/usecases/room"
)

const roomColumns = `id, state, kind, task_id, other_task_id, goal_id, project_id, attempt, parties, moderator, topic, facts, said, failed,
	decision, decision_rationale, decided_by, decided_at, decision_replaces, record_id, ending, closed_by, opened_at, ended_at, conversed`

var roomPlaceholders = strings.TrimSuffix(strings.Repeat("?, ", 25), ", ")

type roomStatementRow struct {
	Turn      int      `json:"turn"`
	Part      string   `json:"part"`
	Persona   string   `json:"persona_id"`
	Run       string   `json:"run_id"`
	Round     int      `json:"round"`
	Stance    string   `json:"stance"`
	Text      string   `json:"text"`
	Rationale string   `json:"rationale"`
	Refs      []string `json:"refs,omitempty"`
	At        string   `json:"at"`
}

func (s *Store) OpenRoom(ctx context.Context, r domain.Room, events ...domain.Event) (domain.Room, bool, error) {
	snap := r.Snapshot()
	args, err := roomValues(snap)
	if err != nil {
		return domain.Room{}, false, err
	}
	inserted := false
	err = s.commitWork(ctx, "open room", func(tx *sql.Tx) (bool, error) {
		result, err := tx.ExecContext(ctx, `
			INSERT INTO rooms(position, `+roomColumns+`)
			VALUES((SELECT COALESCE(MAX(position), 0) + 1 FROM rooms), `+roomPlaceholders+`)
			ON CONFLICT(id) DO NOTHING`, args...)
		if err != nil {
			return false, wrap("open room", err)
		}
		n, err := result.RowsAffected()
		inserted = n > 0
		return inserted, wrap("open room", err)
	}, events)
	if err != nil {
		return domain.Room{}, false, err
	}
	if inserted {
		return r, true, nil
	}
	existing, err := s.GetRoom(ctx, r.ID())
	return existing, false, err
}

func roomValues(snap domain.RoomSnapshot) ([]any, error) {
	said := make([]roomStatementRow, len(snap.Said))
	for i, st := range snap.Said {
		said[i] = roomStatementRow{
			Turn: st.Turn, Part: string(st.Part), Persona: st.Persona.String(), Run: st.Run.String(), Round: st.Round, Stance: string(st.Stance),
			Text: st.Text, Rationale: st.Rationale, Refs: orNil(st.Refs), At: timeText(st.At),
		}
	}
	saidText, err := json.Marshal(said)
	if err != nil {
		return nil, wrap("save room: encode the transcript", err)
	}
	failedText, err := json.Marshal(snap.Failed)
	if err != nil {
		return nil, wrap("save room: encode the failed turns", err)
	}
	parties, err := json.Marshal([]string{snap.Parties[0].String(), snap.Parties[1].String()})
	if err != nil {
		return nil, wrap("save room: encode the parties", err)
	}
	t, d := snap.Trigger, snap.Decision
	return []any{
		snap.ID.String(), string(snap.State), string(t.Kind), t.TaskID.String(), t.OtherTaskID.String(), t.GoalID.String(), string(t.ProjectID), t.Attempt,
		string(parties), snap.Moderator.String(), snap.Topic.String(), snap.Facts.String(), string(saidText), string(failedText),
		d.Text, d.Rationale, string(d.By), timeText(d.At), d.Replaces, d.Record, snap.Ending, string(snap.ClosedBy), timeText(snap.OpenedAt), timeText(snap.EndedAt), snap.Conversed,
	}, nil
}

func updateRoom(ctx context.Context, tx *sql.Tx, r domain.Room) error {
	args, err := roomValues(r.Snapshot())
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
		UPDATE rooms SET state = ?2, said = ?13, failed = ?14, decision = ?15, decision_rationale = ?16, decided_by = ?17, decided_at = ?18,
			decision_replaces = ?19, record_id = ?20, ending = ?21, closed_by = ?22, ended_at = ?24
		WHERE id = ?1`, args...)
	return wrap("save room", err)
}

func (s *Store) UpdateRoom(ctx context.Context, id domain.RoomID, change func(domain.Room) (domain.Room, []domain.Event, error)) (domain.Room, error) {
	var result domain.Room
	err := s.commitWorkLate(ctx, "update room", func(tx *sql.Tx) (bool, []domain.Event, error) {
		rooms, err := queryRooms(ctx, tx, `WHERE id = ?`, id.String())
		if err != nil {
			return false, nil, err
		}
		if len(rooms) == 0 {
			return false, nil, domain.NotFound("room", id)
		}
		next, produced, err := change(rooms[0])
		if err == nil && next.ID() != id {
			err = fmt.Errorf("%w: an update cannot change which room it is", domain.ErrConflict)
		}
		if err != nil {
			result = rooms[0]
			return false, nil, err
		}
		result = next
		return true, produced, updateRoom(ctx, tx, next)
	})
	return result, err
}

func (s *Store) GetRoom(ctx context.Context, id domain.RoomID) (domain.Room, error) {
	rooms, err := queryRooms(ctx, s.readers, `WHERE id = ?`, id.String())
	if err != nil {
		return domain.Room{}, err
	}
	if len(rooms) == 0 {
		return domain.Room{}, domain.NotFound("room", id)
	}
	return rooms[0], nil
}

func (s *Store) Rooms(ctx context.Context, f room.Filter) (room.Snapshot, error) {
	var clauses []string
	var args []any
	if f.Task != "" {
		clauses, args = append(clauses, "task_id = ?"), append(args, f.Task.String())
	}
	if f.Goal != "" {
		clauses, args = append(clauses, "goal_id = ?"), append(args, f.Goal.String())
	}
	if f.Conversed {
		clauses = append(clauses, "conversed = 1")
	}
	if len(f.States) > 0 {
		marks := strings.TrimSuffix(strings.Repeat("?, ", len(f.States)), ", ")
		clauses = append(clauses, "state IN ("+marks+")")
		for _, state := range f.States {
			args = append(args, string(state))
		}
	}
	where := ""
	if len(clauses) > 0 {
		where = "WHERE " + strings.Join(clauses, " AND ")
	}
	tx, err := s.readers.BeginTx(ctx, nil)
	if err != nil {
		return room.Snapshot{}, fmt.Errorf("sqlite: rooms: begin: %w", err)
	}
	defer tx.Rollback()
	rooms, err := queryRooms(ctx, tx, where, args...)
	if err != nil {
		return room.Snapshot{}, err
	}
	var asOf uint64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(seq), 0) FROM events`).Scan(&asOf); err != nil {
		return room.Snapshot{}, fmt.Errorf("sqlite: rooms: read sequence: %w", err)
	}
	return room.Snapshot{AsOf: asOf, Rooms: rooms}, nil
}

func (s *Store) RoomHistory(ctx context.Context, id domain.RoomID, after uint64, limit int) ([]feed.Entry, error) {
	if limit <= 0 {
		return nil, nil
	}
	rows, err := s.readers.QueryContext(ctx,
		`SELECT seq, type, v, at, payload FROM events WHERE room_id = ? AND seq > ? ORDER BY seq LIMIT ?`, id.String(), after, limit)
	if err != nil {
		return nil, fmt.Errorf("sqlite: room history: query: %w", err)
	}
	defer rows.Close()
	entries, err := scanEntries(rows)
	if err != nil {
		return nil, fmt.Errorf("sqlite: room history: %w", err)
	}
	return entries, nil
}

func queryRooms(ctx context.Context, q querier, where string, args ...any) ([]domain.Room, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+roomColumns+` FROM rooms `+where+` ORDER BY position`, args...)
	if err != nil {
		return nil, fmt.Errorf("sqlite: query rooms: %w", err)
	}
	defer rows.Close()
	var out []domain.Room
	for rows.Next() {
		var row roomRow
		if err := rows.Scan(&row.id, &row.state, &row.kind, &row.task, &row.other, &row.goal, &row.project, &row.attempt, &row.parties, &row.moderator,
			&row.topic, &row.facts, &row.said, &row.failed, &row.decision, &row.rationale, &row.decidedBy, &row.decidedAt, &row.replaces, &row.record,
			&row.ending, &row.closedBy, &row.openedAt, &row.endedAt, &row.conversed); err != nil {
			return nil, fmt.Errorf("sqlite: scan room: %w", err)
		}
		r, err := row.restore()
		if err != nil {
			return nil, fmt.Errorf("sqlite: decode room %q: %w", row.id, err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

type roomRow struct {
	id, state, kind, task, other, goal, project string
	attempt                                     int
	parties, moderator, topic, facts            string
	said, failed                                string
	decision, rationale, decidedBy, decidedAt   string
	replaces, record, ending, closedBy          string
	openedAt, endedAt                           string
	conversed                                   bool
}

func (r roomRow) restore() (domain.Room, error) {
	var partyIDs []string
	if err := json.Unmarshal([]byte(r.parties), &partyIDs); err != nil || len(partyIDs) != 2 {
		return domain.Room{}, fmt.Errorf("the parties are not two personas")
	}
	topic, err := domain.ParseRoomTopic(r.topic)
	if err != nil {
		return domain.Room{}, err
	}
	facts, err := domain.ParseRoomFacts(r.facts)
	if err != nil {
		return domain.Room{}, err
	}
	snap := domain.RoomSnapshot{
		ID: domain.RoomID(r.id), Moderator: domain.PersonaID(r.moderator), Topic: topic, Facts: facts, State: domain.RoomState(r.state), Conversed: r.conversed,
		Parties: [2]domain.PersonaID{domain.PersonaID(partyIDs[0]), domain.PersonaID(partyIDs[1])},
		Trigger: domain.RoomTrigger{
			Kind: domain.RoomTriggerKind(r.kind), TaskID: domain.TaskID(r.task), OtherTaskID: domain.TaskID(r.other), GoalID: domain.GoalID(r.goal),
			ProjectID: domain.ProjectID(r.project), Attempt: r.attempt,
		},
		Decision: domain.RoomDecision{Text: r.decision, Rationale: r.rationale, By: domain.RoomActor(r.decidedBy), Record: r.record, Replaces: r.replaces},
		Ending:   r.ending, ClosedBy: domain.RoomActor(r.closedBy),
	}
	if snap.Said, err = r.statements(); err != nil {
		return domain.Room{}, err
	}
	if err := json.Unmarshal([]byte(r.failed), &snap.Failed); err != nil {
		return domain.Room{}, err
	}
	for _, target := range []struct {
		text string
		into *time.Time
	}{{r.decidedAt, &snap.Decision.At}, {r.openedAt, &snap.OpenedAt}, {r.endedAt, &snap.EndedAt}} {
		if *target.into, err = parseTimeText(target.text); err != nil {
			return domain.Room{}, err
		}
	}
	return domain.RestoreRoom(snap)
}

func (r roomRow) statements() ([]domain.RoomStatement, error) {
	var rows []roomStatementRow
	if err := json.Unmarshal([]byte(r.said), &rows); err != nil {
		return nil, err
	}
	var said []domain.RoomStatement
	for _, row := range rows {
		at, err := parseTimeText(row.At)
		if err != nil {
			return nil, err
		}
		said = append(said, domain.RoomStatement{
			Turn: row.Turn, Part: domain.RoomPart(row.Part), Persona: domain.PersonaID(row.Persona), Run: domain.RunID(row.Run), Round: row.Round,
			Stance: domain.RoomStance(row.Stance), Text: row.Text, Rationale: row.Rationale, Refs: orNil(row.Refs), At: at,
		})
	}
	return said, nil
}
