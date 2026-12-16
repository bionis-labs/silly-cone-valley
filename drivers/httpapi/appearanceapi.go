package httpapi

import "context"

type appearanceSetPayload struct {
	Primary string `json:"primary"`
	Accent  string `json:"accent"`
}

var appearanceCommands = map[string]commandSpec{
	"appearance.set": spec(`{"primary": "#rrggbb", "accent": "#rrggbb"}`, bound((*Server).setAppearance)),
}

func (s *Server) setAppearance(ctx context.Context, p appearanceSetPayload) (any, error) {
	colours, err := s.opts.Appearance.Set(ctx, p.Primary, p.Accent)
	if err != nil {
		return nil, err
	}
	return appearanceSetPayload{Primary: colours.Primary(), Accent: colours.Accent()}, nil
}
