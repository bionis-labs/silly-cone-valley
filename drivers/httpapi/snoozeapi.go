package httpapi

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"
)

type snoozePayload struct {
	Key string `json:"key"`
	For string `json:"for"`
}

type wakePayload struct {
	Key string `json:"key"`
}

type snoozedDTO struct {
	Key   string `json:"key"`
	Until string `json:"until"`
}

type snoozesResponse struct {
	AsOfSeq uint64       `json:"as_of_seq"`
	Snoozes []snoozedDTO `json:"snoozes"`
}

var snoozeCommands = map[string]commandSpec{
	"need.snooze": spec(`{"key": "the key of a need that is waiting", "for": "hour|four_hours|tomorrow"}`, bound((*Server).snoozeNeed)),
	"need.wake":   spec(`{"key": "the key of a snoozed need"}`, bound((*Server).wakeNeed)),
}

func (s *Server) snoozeNeed(ctx context.Context, p snoozePayload) (any, error) {
	until, err := s.opts.Snoozes.Snooze(ctx, p.Key, p.For)
	if err != nil {
		return nil, err
	}
	return snoozedDTO{Key: p.Key, Until: until.Format(time.RFC3339Nano)}, nil
}

func (s *Server) wakeNeed(ctx context.Context, p wakePayload) (any, error) {
	if err := s.opts.Snoozes.Wake(ctx, p.Key); err != nil {
		return nil, err
	}
	return struct{}{}, nil
}

func (s *Server) snoozesSnapshot(w http.ResponseWriter, r *http.Request) {
	desk, err := s.opts.Run.Snapshot(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	active, err := s.opts.Snoozes.Active(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := snoozesResponse{AsOfSeq: desk.AsOf, Snoozes: []snoozedDTO{}}
	for key, until := range active.Rows() {
		out.Snoozes = append(out.Snoozes, snoozedDTO{Key: key, Until: until.UTC().Format(time.RFC3339Nano)})
	}
	slices.SortFunc(out.Snoozes, func(a, b snoozedDTO) int { return strings.Compare(a.Key, b.Key) })
	writeJSON(w, http.StatusOK, out)
}
