package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

type laneDTO struct {
	Paused    bool    `json:"paused"`
	Reason    string  `json:"reason"`
	ResumesAt *string `json:"resumes_at"`
	Detail    string  `json:"detail"`
}

type windowDTO struct {
	Kind        string   `json:"kind"`
	Status      string   `json:"status"`
	Utilization *float64 `json:"utilization"`
	ResetsAt    *string  `json:"resets_at"`
	SeenAt      string   `json:"seen_at"`
}

type personaUsageDTO struct {
	PersonaID  string `json:"persona_id"`
	Runs       int    `json:"runs"`
	Turns      int    `json:"turns"`
	Input      int    `json:"input_tokens"`
	Output     int    `json:"output_tokens"`
	CacheRead  int    `json:"cache_read_tokens"`
	CacheWrite int    `json:"cache_write_tokens"`
	Context    int    `json:"context_tokens"`
}

type roomsUsageDTO struct {
	Opened     int `json:"opened"`
	Decided    int `json:"decided"`
	ToYou      int `json:"to_you"`
	Closed     int `json:"closed"`
	Runs       int `json:"runs"`
	Turns      int `json:"turns"`
	Input      int `json:"input_tokens"`
	Output     int `json:"output_tokens"`
	CacheRead  int `json:"cache_read_tokens"`
	CacheWrite int `json:"cache_write_tokens"`
}

type usageResponse struct {
	AsOfSeq  uint64            `json:"as_of_seq"`
	Lane     laneDTO           `json:"lane"`
	Windows  []windowDTO       `json:"windows"`
	Chip     bool              `json:"chip"`
	Limits   int               `json:"limits"`
	Personas []personaUsageDTO `json:"personas"`
	Rooms    roomsUsageDTO     `json:"rooms"`
}

func instant(t time.Time) *string {
	if t.IsZero() {
		return nil
	}
	formatted := t.UTC().Format(time.RFC3339Nano)
	return &formatted
}

func toLaneDTO(l run.LaneView) laneDTO {
	return laneDTO{Paused: l.Paused, Reason: string(l.Reason), ResumesAt: instant(l.ResumesAt), Detail: l.Detail}
}

func (s *Server) holdLane(context.Context, none) (any, error) {
	s.opts.Run.HoldLane()
	return toLaneDTO(s.opts.Run.Lane()), nil
}

func (s *Server) resumeLane(ctx context.Context, _ none) (any, error) {
	if err := s.opts.Run.ResumeLane(ctx); err != nil {
		return nil, err
	}
	return toLaneDTO(s.opts.Run.Lane()), nil
}

func toWindowDTO(win run.WindowView) windowDTO {
	dto := windowDTO{Kind: win.Kind, Status: win.Status, ResetsAt: instant(win.ResetsAt), SeenAt: win.SeenAt.UTC().Format(time.RFC3339Nano)}
	if !win.NoUtilization {
		dto.Utilization = &win.Utilization
	}
	return dto
}

func (s *Server) usageSnapshot(w http.ResponseWriter, r *http.Request) {
	usage, err := s.opts.Run.Usage(r.Context(), time.Time{})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := usageResponse{AsOfSeq: usage.AsOf, Lane: toLaneDTO(usage.Lane), Windows: []windowDTO{}, Chip: usage.Chip, Limits: usage.Limits, Personas: []personaUsageDTO{}}
	for _, win := range usage.Windows {
		out.Windows = append(out.Windows, toWindowDTO(win))
	}
	for _, p := range usage.Personas {
		out.Personas = append(out.Personas, personaUsageDTO{PersonaID: p.PersonaID, Runs: p.Runs, Turns: p.Turns, Input: p.Input, Output: p.Output, CacheRead: p.CacheRead, CacheWrite: p.CacheWrite, Context: p.Context})
	}
	rooms, err := s.opts.Room.Usage(r.Context(), time.Time{})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out.Rooms = roomsUsageDTO{
		Opened: rooms.Opened, Decided: rooms.Decided, ToYou: rooms.ToYou, Closed: rooms.Closed, Runs: rooms.Runs, Turns: rooms.Turns,
		Input: rooms.Input, Output: rooms.Output, CacheRead: rooms.CacheRead, CacheWrite: rooms.CacheWrite,
	}
	writeJSON(w, http.StatusOK, out)
}
