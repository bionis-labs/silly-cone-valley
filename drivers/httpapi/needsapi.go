package httpapi

import (
	"cmp"
	"context"
	"net/http"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/room"
)

type needDTO struct {
	Key    string `json:"key"`
	Kind   string `json:"kind"`
	Detail string `json:"detail"`
	Href   string `json:"href"`
	Card   string `json:"card,omitempty"`
}

type needsResponse struct {
	AsOfSeq uint64    `json:"as_of_seq"`
	Needs   []needDTO `json:"needs"`
}

func (s *Server) needsSnapshot(w http.ResponseWriter, r *http.Request) {
	needs, asOf, err := s.needsAsOf(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := needsResponse{AsOfSeq: asOf, Needs: []needDTO{}}
	for _, need := range needs {
		out.Needs = append(out.Needs, needDTO{Key: need.Key, Kind: string(need.Kind), Detail: need.Detail, Href: need.Href, Card: need.Card})
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) Needs(ctx context.Context) ([]domain.Need, error) {
	needs, _, err := s.needsAsOf(ctx)
	return needs, err
}

func NeedsOf(opts Options) func(ctx context.Context) ([]domain.Need, error) {
	return (&Server{opts: opts}).Needs
}

func UnfilteredNeedsOf(opts Options) func(ctx context.Context) ([]domain.Need, error) {
	server := &Server{opts: opts}
	return func(ctx context.Context) ([]domain.Need, error) {
		needs, _, err := server.allNeeds(ctx)
		return needs, err
	}
}

func (s *Server) needsAsOf(ctx context.Context) ([]domain.Need, uint64, error) {
	needs, asOf, err := s.allNeeds(ctx)
	if err != nil {
		return nil, 0, err
	}
	visible, err := s.opts.Snoozes.Visible(ctx, needs)
	return visible, asOf, err
}

func (s *Server) allNeeds(ctx context.Context) ([]domain.Need, uint64, error) {
	facts, asOf, err := s.needFacts(ctx)
	if err != nil {
		return nil, 0, err
	}
	return domain.NeedsOf(facts), asOf, nil
}

func (s *Server) needFacts(ctx context.Context) (domain.NeedFacts, uint64, error) {
	desk, err := s.opts.Run.Snapshot(ctx)
	if err != nil {
		return domain.NeedFacts{}, 0, err
	}
	deskWire := deskResponse{AsOfSeq: desk.AsOf, LanePaused: desk.LanePaused, Lane: toLaneDTO(desk.Lane), Runtimes: s.runtimesNow()}
	for _, v := range desk.Runs {
		deskWire.Runs = append(deskWire.Runs, toRunDTO(v))
	}
	board, err := s.opts.Task.Board(ctx)
	if err != nil {
		return domain.NeedFacts{}, 0, err
	}
	waiting, hires := s.waits(ctx)
	boardWire := boardResponse{Hires: hireDTOs(hires)}
	for _, t := range board.Tasks {
		dto := toTaskDTO(t)
		dto.Waiting, dto.WaitingNeedsYou = waiting[t.ID].Text, waiting[t.ID].NeedsYou
		boardWire.Tasks = append(boardWire.Tasks, dto)
	}
	goals, err := s.opts.Goal.List(ctx)
	if err != nil {
		return domain.NeedFacts{}, 0, err
	}
	goalsWire := goalsResponse{}
	for _, v := range goals.Goals {
		goalsWire.Goals = append(goalsWire.Goals, toGoalDTO(v))
	}
	rooms, err := s.opts.Room.Rooms(ctx, room.Filter{})
	if err != nil {
		return domain.NeedFacts{}, 0, err
	}
	roomsWire := roomsResponse{}
	for _, v := range rooms.Rooms {
		roomsWire.Rooms = append(roomsWire.Rooms, toRoomDTO(v))
	}
	roster, err := s.opts.Roster.List(ctx)
	if err != nil {
		return domain.NeedFacts{}, 0, err
	}
	rosterWire := rosterSnapshotResponse{}
	for _, p := range roster.Personas {
		rosterWire.Personas = append(rosterWire.Personas, dtoOf(p))
	}
	asksWire, err := s.asksWire(ctx)
	if err != nil {
		return domain.NeedFacts{}, 0, err
	}
	confirmed, err := s.opts.Confirmations.List(ctx)
	if err != nil {
		return domain.NeedFacts{}, 0, err
	}
	confirmWire := confirmationsDTO{}
	for _, c := range confirmed.Open {
		confirmWire.Open = append(confirmWire.Open, toConfirmationDTO(c))
	}
	proposed, err := s.opts.Proposals.ListProposals(ctx)
	if err != nil {
		return domain.NeedFacts{}, 0, err
	}
	notesWire := proposalsSnapshotDTO{}
	for _, v := range proposed.Views {
		notesWire.Proposals = append(notesWire.Proposals, proposalOf(v))
	}
	facts := needFactsOf(deskWire, boardWire, goalsWire, roomsWire, rosterWire, asksWire, confirmWire, notesWire)
	for _, event := range s.opts.PullWatch.Fresh() {
		facts.GitHub = append(facts.GitHub, domain.NeedGitHubFact{Key: event.Key(), Line: event.Line, Address: event.Address})
	}
	facts.Done = s.opts.Finished.Fresh()
	facts.Brief = s.opts.Finished.FreshBriefs()
	return facts, desk.AsOf, nil
}

func needFactsOf(desk deskResponse, board boardResponse, goals goalsResponse, rooms roomsResponse, roster rosterSnapshotResponse, asks asksResponse, confirms confirmationsDTO, notes proposalsSnapshotDTO) domain.NeedFacts {
	names := make(map[string]string, len(roster.Personas))
	facts := domain.NeedFacts{Lane: domain.NeedLaneFact{Paused: desk.Lane.Paused, Reason: desk.Lane.Reason}}
	used := map[string]bool{}
	for _, persona := range roster.Personas {
		names[persona.ID] = persona.Name
		used[cmp.Or(persona.Runtime, string(domain.RuntimeClaude))] = true
		for _, suggestion := range persona.Suggestions {
			facts.Suggestions = append(facts.Suggestions, suggestion.ID)
		}
	}
	for _, kind := range domain.RuntimeKinds {
		if desk.Runtimes[string(kind)].Blocked && used[string(kind)] {
			facts.BlockedRuntimes = append(facts.BlockedRuntimes, kind)
		}
	}
	for _, run := range desk.Runs {
		for _, approval := range run.Approvals {
			expires, _ := time.Parse(time.RFC3339Nano, approval.ExpiresAt)
			facts.Approvals = append(facts.Approvals, domain.NeedApprovalFact{ID: approval.ID, Persona: names[run.PersonaID], Plain: domain.CardIsPlain(domain.ApprovalCause(approval.Reason), approval.Tool, []byte(approval.Input)), ExpiresAt: expires})
		}
	}
	for _, c := range confirms.Open {
		facts.Confirmations = append(facts.Confirmations, domain.NeedConfirmationFact{ID: c.ID, Persona: names[c.PersonaID], Card: c.ApprovalID, Command: c.Command})
	}
	for _, ask := range asks.Open {
		fact := domain.NeedAskFact{ID: ask.ID, Kind: ask.Kind, Persona: names[ask.PersonaID], Blocking: ask.Blocking}
		if ask.Colleague != nil {
			fact.To, fact.Hire = ask.Colleague.Role, ask.Colleague.Waits == waitsForHire
		}
		facts.Asks = append(facts.Asks, fact)
	}
	for _, task := range board.Tasks {
		facts.Tasks = append(facts.Tasks, domain.NeedTaskFact{ID: task.ID, State: task.State, GoalID: task.GoalID, Attention: task.Attention, WaitingNeedsYou: task.WaitingNeedsYou, Attempts: task.Attempts})
	}
	for _, hire := range board.Hires {
		facts.HireRoles = append(facts.HireRoles, hire.Role)
	}
	for _, goal := range goals.Goals {
		fact := domain.NeedGoalFact{ID: goal.ID, State: goal.State, Problem: goal.Problem, Answered: goal.Answered, Held: goal.Auto.HeldUntil != nil && *goal.Auto.HeldUntil != "", Amendment: goal.Amendment != nil}
		for _, task := range goal.Tasks {
			fact.TaskIDs = append(fact.TaskIDs, task.TaskID)
		}
		facts.Goals = append(facts.Goals, fact)
	}
	for _, note := range notes.Proposals {
		if note.State == string(domain.ProposalPending) {
			facts.Notes = append(facts.Notes, domain.NeedNoteFact{ID: note.ID, Persona: names[note.PersonaID]})
		}
	}
	for _, room := range rooms.Rooms {
		facts.Rooms = append(facts.Rooms, domain.NeedRoomFact{ID: room.ID, State: room.State, TaskID: room.TaskID, Attempt: room.Attempt})
	}
	return facts
}
