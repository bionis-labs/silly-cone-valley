package httpapi

import (
	"context"
	"net/http"
)

type appearanceSetPayload struct {
	Primary string `json:"primary"`
	Accent  string `json:"accent"`
	Theme   string `json:"theme"`
}

var appearanceCommands = map[string]commandSpec{
	"appearance.set": spec(`{"primary": "#rrggbb", "accent": "#rrggbb", "theme": "system|night|daylight"}`, bound((*Server).setAppearance)),
}

type appearanceDTO struct {
	Set bool `json:"set"`
	appearanceSetPayload
}

func (s *Server) setAppearance(ctx context.Context, p appearanceSetPayload) (any, error) {
	colours, err := s.opts.Appearance.Set(ctx, p.Primary, p.Accent, p.Theme)
	if err != nil {
		return nil, err
	}
	return appearanceSetPayload{Primary: colours.Primary(), Accent: colours.Accent(), Theme: colours.Theme()}, nil
}

func (s *Server) appearanceSnapshot(w http.ResponseWriter, r *http.Request) {
	colours, found, err := s.opts.Appearance.Colours(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !found {
		writeJSON(w, http.StatusOK, appearanceDTO{})
		return
	}
	writeJSON(w, http.StatusOK, appearanceDTO{Set: true, appearanceSetPayload: appearanceSetPayload{Primary: colours.Primary(), Accent: colours.Accent(), Theme: colours.Theme()}})
}
