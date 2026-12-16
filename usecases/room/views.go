package room

import (
	"context"
	"slices"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type PartyView struct {
	ID   string
	Name string
	Role string
}

type StatementView struct {
	Turn      int
	Part      string
	Persona   string
	Name      string
	Run       string
	Round     int
	Stance    string
	Text      string
	Rationale string
	Refs      []string
	At        time.Time
}

type DecisionView struct {
	Text      string
	Rationale string
	By        string
	At        time.Time
	Record    string
	Replaces  string
}

type RoomView struct {
	ID        string
	State     string
	Kind      string
	Task      string
	Other     string
	Goal      string
	Project   string
	Attempt   int
	Parties   [2]PartyView
	Moderator PartyView
	Topic     string
	Facts     string
	Conversed bool
	Said      []StatementView
	Decision  *DecisionView
	Ending    string
	ClosedBy  string
	Hold      string
	Waiting   string
	TurnRun   string
	OpenedAt  time.Time
	EndedAt   time.Time
}

type List struct {
	AsOf  uint64
	Rooms []RoomView
}

func partyOf(people crowd, id domain.PersonaID) PartyView {
	p, found := people.byID[id]
	if !found {
		return PartyView{ID: id.String(), Name: id.String()}
	}
	return PartyView{ID: id.String(), Name: p.Name().String(), Role: string(p.Role())}
}

func (s *Service) viewOf(r domain.Room, people crowd) RoomView {
	t := r.Trigger()
	view := RoomView{
		ID: r.ID().String(), State: string(r.State()), Kind: string(t.Kind), Task: t.TaskID.String(), Other: t.OtherTaskID.String(), Goal: t.GoalID.String(), Project: t.ProjectID.String(),
		Attempt: t.Attempt, Parties: [2]PartyView{partyOf(people, r.Parties()[0]), partyOf(people, r.Parties()[1])}, Moderator: partyOf(people, r.Moderator()),
		Topic: r.Topic().String(), Facts: r.Facts().String(), Conversed: r.Conversed(), Said: []StatementView{}, Ending: r.Ending(), ClosedBy: string(r.ClosedBy()),
		OpenedAt: r.OpenedAt(), EndedAt: r.EndedAt(),
	}
	for _, said := range r.Said() {
		view.Said = append(view.Said, StatementView{
			Turn: said.Turn, Part: string(said.Part), Persona: said.Persona.String(), Name: partyOf(people, said.Persona).Name, Run: said.Run.String(), Round: said.Round,
			Stance: string(said.Stance), Text: said.Text, Rationale: said.Rationale, Refs: said.Refs, At: said.At,
		})
	}
	if d := r.Decision(); d.Text != "" {
		view.Decision = &DecisionView{Text: d.Text, Rationale: d.Rationale, By: string(d.By), At: d.At, Record: d.Record, Replaces: d.Replaces}
	}
	if r.State().Live() {
		waiting, turnRun := s.waitingOf(r.ID())
		view.Waiting, view.TurnRun = waiting, turnRun.String()
	}
	return view
}

type TaskDecision struct {
	With      string
	Text      string
	Rationale string
}

func (s *Service) Find(ctx context.Context, f Filter) (Snapshot, error) { return s.repo.Rooms(ctx, f) }

func (s *Service) Turning(id domain.RoomID) bool {
	_, turnRun := s.waitingOf(id)
	return turnRun != ""
}

func (s *Service) TaskDecisions(ctx context.Context, task domain.TaskID) ([]TaskDecision, error) {
	found, err := s.repo.Rooms(ctx, Filter{Task: task, States: []domain.RoomState{domain.RoomStateDecided}})
	if err != nil {
		return nil, err
	}
	people, err := s.people(ctx)
	if err != nil {
		return nil, err
	}
	rooms := found.Rooms
	slices.SortStableFunc(rooms, func(a, b domain.Room) int { return b.Decision().At.Compare(a.Decision().At) })
	out := make([]TaskDecision, len(rooms))
	for i, r := range rooms {
		d := r.Decision()
		out[i] = TaskDecision{With: counterpartOf(people, r), Text: d.Text, Rationale: d.Rationale}
	}
	return out, nil
}

func counterpartOf(people crowd, r domain.Room) string {
	role := people.byID[r.Parties()[1]].Role()
	switch role {
	case domain.RoleReviewer:
		return "the reviewer"
	case "":
		return "another persona"
	}
	return "another " + string(role)
}
