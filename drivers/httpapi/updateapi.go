package httpapi

import (
	"context"
	"net/http"

	"github.com/bionis-labs/silly-cone-valley/usecases/update"
)

type updateDTO struct {
	Current   string `json:"current"`
	Latest    string `json:"latest"`
	Available bool   `json:"available"`
	Phase     string `json:"phase"`
	Failure   string `json:"failure"`
}

var updateCommands = map[string]commandSpec{
	"update.install": spec(`{}`, bound((*Server).installUpdate)),
}

func toUpdateDTO(status update.Status) updateDTO {
	return updateDTO{Current: status.Current, Latest: status.Latest, Available: status.Available, Phase: string(status.Phase), Failure: status.Failure}
}

func (s *Server) installUpdate(ctx context.Context, _ none) (any, error) {
	status, err := s.opts.Update.Upgrade(ctx)
	if err != nil {
		return nil, err
	}
	return toUpdateDTO(status), nil
}

func (s *Server) updateSnapshot(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, toUpdateDTO(s.opts.Update.Status(r.Context())))
}
