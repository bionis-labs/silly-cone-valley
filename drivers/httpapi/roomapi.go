package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/room"
)

type roomPartyDTO struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
}

type roomStatementDTO struct {
	Turn      int      `json:"turn"`
	Part      string   `json:"part"`
	PersonaID string   `json:"persona_id"`
	Name      string   `json:"name"`
	RunID     string   `json:"run_id"`
	Round     int      `json:"round"`
	Stance    string   `json:"stance"`
	Text      string   `json:"text"`
	Rationale string   `json:"rationale"`
	Refs      []string `json:"refs"`
	At        string   `json:"at"`
}

type roomDecisionDTO struct {
	Text      string `json:"text"`
	Rationale string `json:"rationale"`
	By        string `json:"by"`
	At        string `json:"at"`
	Record    string `json:"record"`
	Replaces  string `json:"replaces"`
}

type roomDTO struct {
	ID          string         `json:"id"`
	State       string         `json:"state"`
	Kind        string         `json:"kind"`
	TaskID      string         `json:"task_id"`
	OtherTaskID string         `json:"other_task_id"`
	GoalID      string         `json:"goal_id"`
	ProjectID   string         `json:"project_id"`
	Attempt     int            `json:"attempt"`
	Parties     []roomPartyDTO `json:"parties"`
	Moderator   roomPartyDTO   `json:"moderator"`
	Topic       string         `json:"topic"`
	Conversed   bool           `json:"conversed"`
	Statements  int            `json:"statements"`
	Ending      string         `json:"ending"`
	ClosedBy    string         `json:"closed_by"`
	Hold        string         `json:"hold"`
	Waiting     string         `json:"waiting"`
	TurnRunID   string         `json:"turn_run_id"`
	OpenedAt    string         `json:"opened_at"`
	EndedAt     *string        `json:"ended_at"`
}

type roomDetailDTO struct {
	roomDTO
	Facts    string             `json:"facts"`
	Said     []roomStatementDTO `json:"said"`
	Decision *roomDecisionDTO   `json:"decision"`
}

type roomsResponse struct {
	AsOfSeq uint64    `json:"as_of_seq"`
	Rooms   []roomDTO `json:"rooms"`
}

func roomTime(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

func toRoomParty(p room.PartyView) roomPartyDTO { return roomPartyDTO(p) }

func toRoomDTO(v room.RoomView) roomDTO {
	dto := roomDTO{
		ID: v.ID, State: v.State, Kind: v.Kind, TaskID: v.Task, OtherTaskID: v.Other, GoalID: v.Goal, ProjectID: v.Project, Attempt: v.Attempt,
		Parties: []roomPartyDTO{toRoomParty(v.Parties[0]), toRoomParty(v.Parties[1])}, Moderator: toRoomParty(v.Moderator), Topic: v.Topic,
		Conversed: v.Conversed, Statements: len(v.Said), Ending: v.Ending, ClosedBy: v.ClosedBy, Hold: v.Hold, Waiting: v.Waiting, TurnRunID: v.TurnRun,
		OpenedAt: roomTime(v.OpenedAt),
	}
	if !v.EndedAt.IsZero() {
		dto.EndedAt = new(roomTime(v.EndedAt))
	}
	return dto
}

func toRoomDetail(v room.RoomView) roomDetailDTO {
	dto := roomDetailDTO{roomDTO: toRoomDTO(v), Facts: v.Facts, Said: []roomStatementDTO{}}
	for _, s := range v.Said {
		dto.Said = append(dto.Said, roomStatementDTO{
			Turn: s.Turn, Part: s.Part, PersonaID: s.Persona, Name: s.Name, RunID: s.Run, Round: s.Round, Stance: s.Stance, Text: s.Text, Rationale: s.Rationale,
			Refs: nonNil(s.Refs), At: roomTime(s.At),
		})
	}
	if d := v.Decision; d != nil {
		dto.Decision = &roomDecisionDTO{Text: d.Text, Rationale: d.Rationale, By: d.By, At: roomTime(d.At), Record: d.Record, Replaces: d.Replaces}
	}
	return dto
}

type roomOpenPayload struct {
	PersonaIDs []string `json:"persona_ids"`
	Topic      string   `json:"topic"`
}

type roomRef struct {
	RoomID string `json:"room_id"`
}

type roomPostPayload struct {
	RoomID string `json:"room_id"`
	Text   string `json:"text"`
}

type roomDecidePayload struct {
	RoomID   string `json:"room_id"`
	Decision string `json:"decision"`
}

var roomCommands = map[string]commandSpec{
	"room.open":   spec(`{"persona_ids": ["...", "..."], "topic": "..."}`, bound((*Server).openRoom)),
	"room.post":   spec(`{"room_id": "...", "text": "..."}`, bound((*Server).postInRoom)),
	"room.decide": spec(`{"room_id": "...", "decision": "..."}`, bound((*Server).decideRoom)),
	"room.close":  spec(`{"room_id": "..."}`, bound((*Server).closeRoom)),
}

func (s *Server) openRoom(ctx context.Context, p roomOpenPayload) (any, error) {
	view, err := s.opts.Room.Open(ctx, room.OpenInput{PersonaIDs: p.PersonaIDs, Topic: p.Topic})
	if err != nil {
		return nil, err
	}
	return toRoomDetail(view), nil
}

func (s *Server) postInRoom(ctx context.Context, p roomPostPayload) (any, error) {
	view, err := s.opts.Room.Post(ctx, p.RoomID, p.Text)
	if err != nil {
		return nil, err
	}
	return toRoomDetail(view), nil
}

func (s *Server) decideRoom(ctx context.Context, p roomDecidePayload) (any, error) {
	view, err := s.opts.Room.Decide(ctx, p.RoomID, p.Decision)
	if err != nil {
		return nil, err
	}
	return toRoomDetail(view), nil
}

func (s *Server) closeRoom(ctx context.Context, p roomRef) (any, error) {
	view, err := s.opts.Room.Close(ctx, p.RoomID)
	if err != nil {
		return nil, err
	}
	return toRoomDetail(view), nil
}

func roomFilterOf(r *http.Request) (room.Filter, error) {
	var f room.Filter
	query := r.URL.Query()
	if raw := query.Get("task"); raw != "" {
		id, err := domain.ParseTaskID(raw)
		if err != nil {
			return f, err
		}
		f.Task = id
	}
	if raw := query.Get("goal"); raw != "" {
		id, err := domain.ParseGoalID(raw)
		if err != nil {
			return f, err
		}
		f.Goal = id
	}
	for _, raw := range query["state"] {
		state, err := domain.ParseRoomState(raw)
		if err != nil {
			return f, err
		}
		f.States = append(f.States, state)
	}
	return f, nil
}

func (s *Server) roomsSnapshot(w http.ResponseWriter, r *http.Request) {
	filter, err := roomFilterOf(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	list, err := s.opts.Room.Rooms(r.Context(), filter)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := roomsResponse{AsOfSeq: list.AsOf, Rooms: []roomDTO{}}
	for _, v := range list.Rooms {
		out.Rooms = append(out.Rooms, toRoomDTO(v))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) roomSnapshot(w http.ResponseWriter, r *http.Request) {
	view, err := s.opts.Room.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toRoomDetail(view))
}
