package sqlite

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"fmt"
	"slices"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/asks"
)

const askColumns = `id, kind, persona_id, run_id, task_id, goal_id, room_id, asked_in, body, why, blocking, decide_by, asked_at, state, answer, answered_at, delivered_run_id, delivered_route, delivered_at, to_role, answered_by, handed_to, handed_run_id, handed_at`

type askBodyJSON struct {
	Questions []askItemJSON `json:"questions,omitzero"`
	Title     string        `json:"title,omitzero"`
	Plan      string        `json:"plan,omitzero"`
}

type askItemJSON struct {
	Header      string          `json:"header"`
	Question    string          `json:"question"`
	Options     []askOptionJSON `json:"options"`
	Recommended []string        `json:"recommended"`
	MultiSelect bool            `json:"multi_select"`
}

type askOptionJSON struct {
	Label       string `json:"label"`
	Description string `json:"description"`
	Preview     string `json:"preview,omitzero"`
}

type askPickJSON struct {
	Picked []string `json:"picked"`
	Other  string   `json:"other"`
}

type askAnswerJSON struct {
	Answers   []askPickJSON `json:"answers,omitzero"`
	Verdict   string        `json:"verdict,omitzero"`
	Note      string        `json:"note,omitzero"`
	Withdrawn string        `json:"withdrawn_by,omitzero"`
}

func askBodyOf(b domain.AskBody) askBodyJSON {
	out := askBodyJSON{Title: b.Title, Plan: b.Plan}
	for _, item := range b.Items {
		j := askItemJSON{Header: item.Header, Question: item.Question, Recommended: slices.Clone(item.Recommended), MultiSelect: item.MultiSelect}
		for _, o := range item.Options {
			j.Options = append(j.Options, askOptionJSON(o))
		}
		out.Questions = append(out.Questions, j)
	}
	return out
}

func (b askBodyJSON) domain() domain.AskBody {
	out := domain.AskBody{Title: b.Title, Plan: b.Plan}
	for _, item := range b.Questions {
		d := domain.AskItem{Header: item.Header, Question: item.Question, Recommended: item.Recommended, MultiSelect: item.MultiSelect}
		for _, o := range item.Options {
			d.Options = append(d.Options, domain.AskOption(o))
		}
		out.Items = append(out.Items, d)
	}
	return out
}

func askPicksOf(picks []domain.AskPick) []askPickJSON {
	var out []askPickJSON
	for _, p := range picks {
		out = append(out, askPickJSON{Picked: slices.Clone(p.Picked), Other: p.Other})
	}
	return out
}

func askPicksFrom(picks []askPickJSON) []domain.AskPick {
	var out []domain.AskPick
	for _, p := range picks {
		pick := domain.AskPick{Other: p.Other}
		if len(p.Picked) > 0 {
			pick.Picked = p.Picked
		}
		out = append(out, pick)
	}
	return out
}

func deliveryState(a domain.Ask) string {
	switch {
	case a.Delivered():
		return "delivered"
	case a.AwaitsDelivery():
		return "pending"
	}
	return "none"
}

func (s *Store) AddAsk(ctx context.Context, a domain.Ask, events ...domain.Event) error {
	snap := a.Snapshot()
	body, err := json.Marshal(askBodyOf(snap.Body))
	if err != nil {
		return wrap("add ask: encode the body", err)
	}
	return s.commitWork(ctx, "add ask", func(tx *sql.Tx) (bool, error) {
		taken, err := exists(ctx, tx, "asks", snap.ID.String())
		if err != nil {
			return false, wrap("add ask", err)
		}
		if taken {
			return false, fmt.Errorf("%w: the question already exists", domain.ErrConflict)
		}
		o := snap.Origin
		_, err = tx.ExecContext(ctx, `
			INSERT INTO asks(position, id, kind, persona_id, run_id, task_id, goal_id, room_id, asked_in, body, why, blocking, decide_by, asked_at, state, delivery, to_role)
			VALUES(0, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			snap.ID.String(), string(snap.Kind), o.Persona.String(), o.Run.String(), o.Task.String(), o.Goal.String(), o.Room.String(), string(o.In),
			string(body), snap.Why, snap.Blocking, timeText(snap.DecideBy), timeText(snap.AskedAt), string(snap.State), deliveryState(a), string(snap.To))
		return true, wrap("add ask", err)
	}, events)
}

func (s *Store) UpdateAsk(ctx context.Context, id domain.AskID, change func(domain.Ask) (domain.Ask, []domain.Event, error)) (domain.Ask, error) {
	var result domain.Ask
	err := s.commitWorkLate(ctx, "update ask", func(tx *sql.Tx) (bool, []domain.Event, error) {
		found, err := queryAsks(ctx, tx, `WHERE id = ?`, id.String())
		if err != nil {
			return false, nil, err
		}
		if len(found) == 0 {
			return false, nil, domain.NotFound("question", id)
		}
		next, produced, err := change(found[0])
		if err == nil && next.ID() != id {
			err = fmt.Errorf("%w: an update cannot change which question it is", domain.ErrConflict)
		}
		if err != nil {
			result = found[0]
			return false, nil, err
		}
		result = next
		snap := next.Snapshot()
		answer := ""
		if snap.State != domain.AskStateOpen {
			raw, err := json.Marshal(askAnswerJSON{Answers: askPicksOf(snap.Answer.Picks), Verdict: string(snap.Answer.Verdict), Note: snap.Answer.Note, Withdrawn: snap.Withdrawn.String()})
			if err != nil {
				return false, nil, wrap("update ask: encode the answer", err)
			}
			answer = string(raw)
		}
		_, err = tx.ExecContext(ctx, `UPDATE asks SET state = ?, answer = ?, answered_at = ?, delivery = ?, delivered_run_id = ?, delivered_route = ?, delivered_at = ?, answered_by = ?, handed_to = ?, handed_run_id = ?, handed_at = ? WHERE id = ?`,
			string(snap.State), answer, timeText(snap.ClosedAt), deliveryState(next), snap.Delivery.Run.String(), string(snap.Delivery.Route), timeText(snap.Delivery.At),
			snap.AnsweredBy.String(), snap.Handed.Persona.String(), snap.Handed.Run.String(), timeText(snap.Handed.At), id.String())
		return true, produced, wrap("update ask", err)
	})
	return result, err
}

func (s *Store) GetAsk(ctx context.Context, id domain.AskID) (domain.Ask, error) {
	found, err := queryAsks(ctx, s.readers, `WHERE id = ?`, id.String())
	if err != nil {
		return domain.Ask{}, err
	}
	if len(found) == 0 {
		return domain.Ask{}, domain.NotFound("question", id)
	}
	return found[0], nil
}

func (s *Store) Asks(ctx context.Context, closed int) (asks.Snapshot, error) {
	tx, err := s.readers.BeginTx(ctx, nil)
	if err != nil {
		return asks.Snapshot{}, wrap("asks: begin", err)
	}
	defer tx.Rollback()
	open, err := queryAsks(ctx, tx, `WHERE state = 'open' ORDER BY position`)
	if err != nil {
		return asks.Snapshot{}, err
	}
	// shortcut: sorts every closed ask on each read, add an index on the close time when asks number in the hundreds of thousands
	recent, err := queryAsks(ctx, tx, `WHERE state != 'open' ORDER BY rtrim(answered_at, 'Z') DESC, position DESC LIMIT ?`, closed)
	if err != nil {
		return asks.Snapshot{}, err
	}
	var asOf uint64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(seq), 0) FROM events`).Scan(&asOf); err != nil {
		return asks.Snapshot{}, wrap("asks: read sequence", err)
	}
	return asks.Snapshot{AsOf: asOf, Open: open, Closed: recent}, nil
}

func (s *Store) Undelivered(ctx context.Context) ([]domain.Ask, error) {
	return queryAsks(ctx, s.readers, `WHERE delivery = 'pending' ORDER BY position`)
}

func (s *Store) AskedBy(ctx context.Context, persona domain.PersonaID) ([]asks.Asked, error) {
	return queryAsked(ctx, s.readers, `position`, `WHERE persona_id = ? ORDER BY position`, persona.String())
}

func (s *Store) HandedTo(ctx context.Context, persona domain.PersonaID) ([]asks.Asked, error) {
	return queryAsked(ctx, s.readers, `handed_position`, `WHERE handed_to = ? ORDER BY handed_position`, persona.String())
}

func queryAsks(ctx context.Context, q querier, where string, args ...any) ([]domain.Ask, error) {
	asked, err := queryAsked(ctx, q, `position`, where, args...)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Ask, 0, len(asked))
	for _, a := range asked {
		out = append(out, a.Ask)
	}
	return out, nil
}

func queryAsked(ctx context.Context, q querier, seq, where string, args ...any) ([]asks.Asked, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+seq+`, `+askColumns+` FROM asks `+where, args...)
	if err != nil {
		return nil, wrap("asks: query", err)
	}
	defer rows.Close()
	var out []asks.Asked
	for rows.Next() {
		var position uint64
		var r askRow
		if err := rows.Scan(&position, &r.id, &r.kind, &r.persona, &r.run, &r.task, &r.goal, &r.room, &r.in, &r.body, &r.why, &r.blocking, &r.decideBy, &r.askedAt, &r.state, &r.answer, &r.answeredAt,
			&r.deliveredRun, &r.route, &r.deliveredAt, &r.to, &r.answeredBy, &r.handedTo, &r.handedRun, &r.handedAt); err != nil {
			return nil, wrap("asks: scan", err)
		}
		a, err := restoreAskRow(r)
		if err != nil {
			return nil, fmt.Errorf("sqlite: decode question %q: %w", r.id, err)
		}
		out = append(out, asks.Asked{Seq: position, Ask: a})
	}
	return out, wrap("asks: rows", rows.Err())
}

func stampAsked(ctx context.Context, tx *sql.Tx, e domain.Event, seq int64) error {
	column, id := "", domain.AskID("")
	switch e := e.(type) {
	case domain.AskOpened:
		column, id = "position", e.AskID
	case domain.AskDelivered:
		if e.Route != domain.AskRouteColleague {
			return nil
		}
		column, id = "handed_position", e.AskID
	default:
		return nil
	}
	if _, err := tx.ExecContext(ctx, `UPDATE asks SET `+column+` = ? WHERE id = ?`, seq, id.String()); err != nil {
		return fmt.Errorf("sqlite: save: stamp question %s: %w", id, err)
	}
	return nil
}

type askRow struct {
	id, kind, persona, run, task, goal, room, in, body, why string
	blocking                                                bool
	decideBy, askedAt, state, answer, answeredAt            string
	deliveredRun, route, deliveredAt                        string
	to, answeredBy, handedTo, handedRun, handedAt           string
}

func restoreAskRow(r askRow) (domain.Ask, error) {
	decideBy, err := parseTimeText(r.decideBy)
	if err != nil {
		return domain.Ask{}, err
	}
	askedAt, err := parseTimeText(r.askedAt)
	if err != nil {
		return domain.Ask{}, err
	}
	closedAt, err := parseTimeText(r.answeredAt)
	if err != nil {
		return domain.Ask{}, err
	}
	deliveredAt, err := parseTimeText(r.deliveredAt)
	if err != nil {
		return domain.Ask{}, err
	}
	handedAt, err := parseTimeText(r.handedAt)
	if err != nil {
		return domain.Ask{}, err
	}
	var body askBodyJSON
	if err := json.Unmarshal([]byte(r.body), &body); err != nil {
		return domain.Ask{}, fmt.Errorf("decode the body: %w", err)
	}
	var answer askAnswerJSON
	if r.answer != "" {
		if err := json.Unmarshal([]byte(r.answer), &answer); err != nil {
			return domain.Ask{}, fmt.Errorf("decode the answer: %w", err)
		}
	}
	return domain.RestoreAsk(domain.AskSnapshot{
		ID: domain.AskID(r.id), Kind: domain.AskKind(r.kind), Body: body.domain(), Why: r.why, Blocking: r.blocking, DecideBy: decideBy, AskedAt: askedAt,
		Origin: domain.AskOrigin{Persona: domain.PersonaID(r.persona), Run: domain.RunID(r.run), In: domain.AskedIn(r.in), Task: domain.TaskID(r.task), Goal: domain.GoalID(r.goal), Room: domain.RoomID(r.room)},
		State:  domain.AskState(r.state), Answer: domain.AskAnswer{Picks: askPicksFrom(answer.Answers), Verdict: domain.AskVerdict(answer.Verdict), Note: answer.Note}, ClosedAt: closedAt,
		Delivery: domain.AskDelivery{Run: domain.RunID(r.deliveredRun), Route: domain.AskRoute(r.route), At: deliveredAt}, Withdrawn: domain.RunID(answer.Withdrawn),
		To: domain.Role(r.to), AnsweredBy: domain.PersonaID(r.answeredBy),
		Handed: domain.AskHandOff{Persona: domain.PersonaID(r.handedTo), Run: domain.RunID(r.handedRun), At: handedAt},
	})
}
