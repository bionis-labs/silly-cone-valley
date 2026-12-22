package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type notifySetPayload struct {
	Disabled []string `json:"disabled"`
	Quiet    string   `json:"quiet"`
}

type notifyDTO struct {
	Kinds    []string `json:"kinds"`
	Disabled []string `json:"disabled"`
	Quiet    string   `json:"quiet"`
}

var notifyCommands = map[string]commandSpec{
	"notify.set": spec(notifySetShape(), bound((*Server).setNotify)),
}

func notifySetShape() string {
	kinds := make([]string, len(domain.NeedKinds))
	for i, kind := range domain.NeedKinds {
		kinds[i] = string(kind)
	}
	return fmt.Sprintf(`{"disabled": ["%s"], "quiet": "HH:MM-HH:MM" or ""}`, strings.Join(kinds, "|"))
}

func (s *Server) setNotify(ctx context.Context, p notifySetPayload) (any, error) {
	prefs, err := s.opts.NotifyPrefs.Set(ctx, p.Disabled, p.Quiet)
	if err != nil {
		return nil, err
	}
	return notifyOf(prefs), nil
}

func (s *Server) notifySnapshot(w http.ResponseWriter, r *http.Request) {
	prefs, err := s.opts.NotifyPrefs.Get(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, notifyOf(prefs))
}

func notifyOf(prefs domain.NotifyPrefs) notifyDTO {
	kinds := make([]string, 0, len(domain.NeedKinds))
	for _, kind := range domain.NeedKinds {
		kinds = append(kinds, string(kind))
	}
	disabled := make([]string, 0, len(prefs.Disabled()))
	for _, kind := range prefs.Disabled() {
		disabled = append(disabled, string(kind))
	}
	return notifyDTO{Kinds: kinds, Disabled: disabled, Quiet: prefs.Quiet().String()}
}
