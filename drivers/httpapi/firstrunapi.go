package httpapi

import (
	"context"

	"github.com/bionis-labs/silly-cone-valley/usecases/firstrun"
)

type firstRunDTO struct {
	State string `json:"state"`
}

type firstRunClose struct {
	How string `json:"how"`
}

func toFirstRunDTO(v firstrun.View) firstRunDTO { return firstRunDTO{State: v.State} }

func (s *Server) closeFirstRun(ctx context.Context, p firstRunClose) (any, error) {
	view, err := s.opts.FirstRun.Close(ctx, p.How)
	if err != nil {
		return nil, err
	}
	return toFirstRunDTO(view), nil
}
