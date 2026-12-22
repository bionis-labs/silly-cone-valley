package httpapi

import (
	"context"
	"encoding/json/jsontext"
	"net/http"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/settings"
)

type settingEntryDTO struct {
	Group    string `json:"group"`
	Key      string `json:"key"`
	Label    string `json:"label"`
	Value    string `json:"value"`
	Variable string `json:"variable"`
	Source   string `json:"source"`
	Editable bool   `json:"editable"`
	Input    string `json:"input,omitempty"`
}

type settingsResponse struct {
	Entries []settingEntryDTO `json:"entries"`
}

type settingsChangedData struct {
	Key  string  `json:"key"`
	From *string `json:"from"`
	To   *string `json:"to"`
}

func settingsEventData(e domain.Event) (any, bool) {
	change, ok := e.(domain.SettingsChanged)
	if !ok {
		return nil, false
	}
	return settingsChangedData{Key: string(change.Key), From: savedValue(change.From), To: savedValue(change.To)}, true
}

func savedValue(value string) *string {
	if value == "" {
		return nil
	}
	return new(value)
}

type settingsSetPayload struct {
	Key   string         `json:"key"`
	Value jsontext.Value `json:"value"`
}

func liveKeyChoices() string {
	var keys []string
	for _, key := range domain.LiveKeys() {
		keys = append(keys, string(key))
	}
	return strings.Join(keys, "|")
}

var settingsCommands = map[string]commandSpec{
	"settings.set": spec(`{"key": "`+liveKeyChoices()+`", "value": "the value as its variable takes it, or null to use the environment or the default"}`, bound((*Server).setSetting)),
}

func (s *Server) setSetting(ctx context.Context, p settingsSetPayload) (any, error) {
	if len(p.Value) == 0 {
		return nil, &domain.ValidationError{Field: "value", Reason: "Send a value, or null to use the environment or the default."}
	}
	value, err := nullableText(p.Value, "value", "The value must be text, as its variable takes it, or null.")
	if err != nil {
		return nil, err
	}
	entries, err := s.opts.Settings.Set(ctx, p.Key, value)
	if err != nil {
		return nil, err
	}
	s.opts.Logger.InfoContext(ctx, "an engine setting was changed", "key", p.Key, "reset", value == nil)
	return settingsOf(entries), nil
}

func (s *Server) settingsSnapshot(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, settingsOf(s.opts.Settings.Entries()))
}

func settingsOf(entries []settings.Entry) settingsResponse {
	out := settingsResponse{Entries: make([]settingEntryDTO, 0, len(entries))}
	for _, e := range entries {
		out.Entries = append(out.Entries, settingEntryDTO{Group: e.Group, Key: e.Key, Label: e.Label, Value: e.Value, Variable: e.Variable, Source: string(e.Source), Editable: e.Editable, Input: e.Input})
	}
	return out
}
