package httpapi

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"net/http"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type weatherSetPayload struct {
	Place jsontext.Value `json:"place"`
}

type weatherPlaceDTO struct {
	Place string `json:"place"`
}

type weatherOutsideDTO struct {
	Kind  string `json:"kind"`
	Temp  int    `json:"temp_c"`
	Place string `json:"place"`
}

type weatherDTO struct {
	Set     bool               `json:"set"`
	Place   string             `json:"place"`
	Outside *weatherOutsideDTO `json:"outside"`
}

var weatherCommands = map[string]commandSpec{
	"weather.set": spec(`{"place": "a city or \"latitude, longitude\", or null to turn it off (the key is needed)"}`, bound((*Server).setWeather)),
}

func (s *Server) setWeather(ctx context.Context, p weatherSetPayload) (any, error) {
	var text string
	switch trimmed := bytes.TrimSpace(p.Place); {
	case len(trimmed) == 0:
		return nil, &domain.ValidationError{Field: "place", Reason: "Send a city or coordinates, or null to turn the weather off."}
	case string(trimmed) != "null":
		if err := json.Unmarshal(trimmed, &text); err != nil || text == "" {
			return nil, &domain.ValidationError{Field: "place", Reason: "The place must be a non-empty text, or null."}
		}
	}
	place, err := s.opts.Weather.Set(ctx, text)
	if err != nil {
		return nil, err
	}
	return weatherPlaceDTO{Place: place}, nil
}

func (s *Server) weatherSnapshot(w http.ResponseWriter, r *http.Request) {
	report, err := s.opts.Weather.Outside(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := weatherDTO{Set: report.Set, Place: report.Place}
	if report.Outside != nil {
		out.Outside = &weatherOutsideDTO{Kind: string(report.Outside.Kind), Temp: report.Outside.Celsius, Place: report.Outside.Place}
	}
	writeJSON(w, http.StatusOK, out)
}
