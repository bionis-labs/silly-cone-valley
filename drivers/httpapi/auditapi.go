package httpapi

import (
	"context"
	"time"
)

type auditDTO struct {
	OK          bool      `json:"ok"`
	Events      uint64    `json:"events"`
	FirstBadSeq uint64    `json:"first_bad_seq,omitzero"`
	Reason      string    `json:"reason,omitzero"`
	CheckedAt   time.Time `json:"checked_at"`
}

func (s *Server) verifyLog(ctx context.Context, _ none) (any, error) {
	result, err := s.opts.Audit.Verify(ctx)
	if err != nil {
		return nil, err
	}
	return auditDTO{OK: result.OK, Events: result.Events, FirstBadSeq: result.FirstBadSeq, Reason: string(result.Reason), CheckedAt: result.CheckedAt}, nil
}
