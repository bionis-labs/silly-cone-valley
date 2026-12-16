package httpapi

import (
	"context"
	"encoding/json/jsontext"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type ownerDTO struct {
	Look *lookDTO `json:"look"`
}

type setOwnerLookPayload struct {
	Look jsontext.Value `json:"look"`
}

var ownerCommands = map[string]commandSpec{
	"owner.set_look": spec(`{"look": {"skin": "#rrggbb", "hair": "#rrggbb", "style": "...", "shirt": "#rrggbb"} or null for the plain look (the key is needed)}`, bound((*Server).setOwnerLook)),
}

func (s *Server) setOwnerLook(ctx context.Context, p setOwnerLookPayload) (any, error) {
	parts, err := lookPartsOf(p.Look)
	if err != nil {
		return nil, err
	}
	look, err := s.opts.Owner.ChangeLook(ctx, parts)
	if err != nil {
		return nil, err
	}
	return ownerDTO{Look: lookDTOOf(look)}, nil
}

func ownerEventData(e domain.Event) (any, bool) {
	set, ok := e.(domain.OwnerLookSet)
	if !ok {
		return nil, false
	}
	return ownerDTO{Look: lookDTOOf(set.Look)}, true
}
