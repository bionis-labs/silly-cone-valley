package httpapi

import (
	"context"
	"net/http"
	"strconv"

	"github.com/bionis-labs/silly-cone-valley/usecases/thread"
)

type threadSendPayload struct {
	PersonaID string `json:"persona_id"`
	Text      string `json:"text"`
}

type personaRef struct {
	PersonaID string `json:"persona_id"`
}

type sentDTO struct {
	MessageID  string `json:"message_id"`
	RunID      string `json:"run_id"`
	Queued     bool   `json:"queued"`
	DuringTurn bool   `json:"during_turn"`
}

type threadItemDTO struct {
	Kind      string       `json:"kind"`
	Seq       uint64       `json:"seq"`
	At        *string      `json:"at"`
	RunID     string       `json:"run_id"`
	MessageID string       `json:"message_id"`
	Text      string       `json:"text"`
	Goal      *goalDTO     `json:"goal"`
	Task      *taskCardDTO `json:"task"`
	Room      *roomCardDTO `json:"room"`
	Ask       *askCardDTO  `json:"ask"`
	Share     *shareDTO    `json:"share"`

	Schedule *scheduleCardDTO   `json:"schedule,omitzero"`
	Notice   *scheduleNoticeDTO `json:"notice,omitzero"`
}

type scheduleNoticeDTO struct {
	Name string `json:"name"`
	Read string `json:"read,omitempty"`
}

type scheduleCardDTO struct {
	ID      string       `json:"id"`
	Name    string       `json:"name"`
	Change  string       `json:"change"`
	Was     string       `json:"was,omitempty"`
	Current *scheduleDTO `json:"current"`
}

func scheduleCardDTOOf(card thread.ScheduleCard) *scheduleCardDTO {
	dto := &scheduleCardDTO{ID: card.ScheduleID.String(), Name: card.Name, Change: string(card.Change), Was: card.Was}
	if card.Current != nil {
		dto.Current = new(scheduleDTOOf(*card.Current))
		dto.Name = dto.Current.Name
	}
	return dto
}

type askCardDTO struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Title string `json:"title"`
	State string `json:"state"`
	To    string `json:"to,omitzero"`
	From  string `json:"from,omitzero"`
}

type roomCardDTO struct {
	ID       string `json:"id"`
	Topic    string `json:"topic"`
	Role     string `json:"role"`
	State    string `json:"state"`
	Decision string `json:"decision"`
	TaskID   string `json:"task_id"`
	GoalID   string `json:"goal_id"`
}

type taskCardDTO struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	State    string `json:"state"`
	GoalID   string `json:"goal_id"`
	Attempts int    `json:"attempts"`
	Verdict  string `json:"review_verdict"`
	Kind     string `json:"kind"`
}

type suggestionDTO struct {
	ID        string  `json:"id"`
	Brief     string  `json:"brief"`
	At        *string `json:"at"`
	From      string  `json:"from,omitempty"`
	ProjectID string  `json:"project_id,omitempty"`
}

type suggestionPayload struct {
	PersonaID    string `json:"persona_id"`
	SuggestionID string `json:"suggestion_id"`
	ProjectID    string `json:"project_id"`
}

type suggestionDismissPayload struct {
	PersonaID    string `json:"persona_id"`
	SuggestionID string `json:"suggestion_id"`
}

type threadResponse struct {
	PersonaID     string              `json:"persona_id"`
	Role          string              `json:"role"`
	Conversation  string              `json:"conversation"`
	Live          bool                `json:"live"`
	LiveRunID     string              `json:"live_run_id"`
	Chat          bool                `json:"chat"`
	TakesMessages bool                `json:"takes_messages"`
	TurnRunning   bool                `json:"turn_running"`
	Background    []backgroundWorkDTO `json:"background"`
	ContextTokens int                 `json:"context_tokens"`
	ContextWindow int                 `json:"context_window"`
	Items         []threadItemDTO     `json:"items"`
	Suggestions   []suggestionDTO     `json:"suggestions"`
	Next          string              `json:"next,omitempty"`
	FromSeq       uint64              `json:"from_seq"`
}

func (s *Server) sendToThread(ctx context.Context, p threadSendPayload) (any, error) {
	sent, err := s.opts.Thread.Send(ctx, p.PersonaID, p.Text)
	if err != nil {
		return nil, err
	}
	return sentDTO{MessageID: sent.MessageID, RunID: sent.RunID, Queued: sent.Queued, DuringTurn: sent.DuringTurn}, nil
}

func (s *Server) acceptSuggestion(ctx context.Context, p suggestionPayload) (any, error) {
	view, err := s.opts.Suggestions.Accept(ctx, p.PersonaID, p.SuggestionID, p.ProjectID)
	if err != nil {
		return nil, err
	}
	return toGoalDTO(view), nil
}

func (s *Server) dismissSuggestion(ctx context.Context, p suggestionDismissPayload) (any, error) {
	return none{}, s.opts.Suggestions.Dismiss(ctx, p.PersonaID, p.SuggestionID)
}

func (s *Server) newConversation(ctx context.Context, p personaRef) (any, error) {
	return none{}, s.opts.Run.NewConversation(ctx, p.PersonaID)
}

func (s *Server) threadSnapshot(w http.ResponseWriter, r *http.Request) {
	cursor, err := thread.ParseCursor(r.URL.Query().Get("before"))
	if err != nil {
		s.problem(w, http.StatusBadRequest, "invalid", "before is not a cursor this thread gave out")
		return
	}
	limit := 0
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if limit, err = strconv.Atoi(raw); err != nil || limit < 0 {
			s.problem(w, http.StatusBadRequest, "invalid", "limit must be a number")
			return
		}
	}
	view, err := s.opts.Thread.ThreadPage(r.Context(), r.PathValue("id"), thread.Page{Before: cursor, Runs: limit})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toThreadResponse(view))
}

func toThreadResponse(v thread.View) threadResponse {
	out := threadResponse{PersonaID: v.Persona, Role: v.Role, Conversation: v.Conversation, Live: v.Live, LiveRunID: v.LiveRun, Chat: v.Chat, TakesMessages: v.TakesMessages, TurnRunning: v.TurnRunning, Background: backgroundDTOs(v.Background), ContextTokens: v.Context, ContextWindow: v.Window, Items: []threadItemDTO{}, Suggestions: []suggestionDTO{}, Next: v.Next.String(), FromSeq: v.Floor}
	for _, item := range v.Items {
		dto := threadItemDTO{Kind: item.Kind, Seq: item.Seq, At: instant(item.At), RunID: item.Run, MessageID: item.MessageID, Text: item.Text}
		if item.Goal != nil {
			goal := toGoalDTO(*item.Goal)
			dto.Goal = &goal
		}
		if item.Task != nil {
			card := item.Task
			dto.Task = &taskCardDTO{ID: card.Task, Title: card.Title, State: card.State, GoalID: card.Goal, Attempts: card.Attempts, Verdict: card.Verdict, Kind: card.Kind}
		}
		if item.Room != nil {
			card := item.Room
			dto.Room = &roomCardDTO{ID: card.Room, Topic: card.Topic, Role: card.Role, State: card.State, Decision: card.Decision, TaskID: card.Task, GoalID: card.Goal}
		}
		if item.Ask != nil {
			dto.Ask = &askCardDTO{ID: item.Ask.Ask, Kind: item.Ask.Kind, Title: item.Ask.Title, State: item.Ask.State, To: item.Ask.To, From: item.Ask.From}
		}
		if item.Share != nil {
			card := shareDTOOf(item.Share.Share)
			dto.Share = &card
		}
		if item.Schedule != nil {
			dto.Schedule = scheduleCardDTOOf(*item.Schedule)
		}
		if item.Notice != nil {
			dto.Notice = &scheduleNoticeDTO{Name: item.Notice.Name, Read: item.Notice.Read}
		}
		out.Items = append(out.Items, dto)
	}
	for _, g := range v.Suggestions {
		out.Suggestions = append(out.Suggestions, suggestionDTO{ID: g.ID, Brief: g.Brief, At: instant(g.At), From: g.From, ProjectID: g.Project})
	}
	return out
}
