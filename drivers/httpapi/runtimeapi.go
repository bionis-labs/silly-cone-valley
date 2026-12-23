package httpapi

import (
	"context"
	"net/http"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/cliupdate"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/runtimecheck"
)

type RuntimeSource struct {
	Check   *runtimecheck.Service
	Models  run.ModelLister
	Updated func() cliupdate.Status
	Resolve func(ctx context.Context, name domain.Model, tier domain.ModelTier) string
}

type runtimeDTO struct {
	Kind    string `json:"kind"`
	State   string `json:"state"`
	Blocked bool   `json:"blocked"`
	Found   string `json:"found"`
	Minimum string `json:"minimum"`
	Tested  string `json:"tested"`
	Path    string `json:"path"`
	Printed string `json:"printed"`

	UpdatedAt     *string `json:"updated_at"`
	UpdateFailure string  `json:"update_failure"`
}

func toRuntimeDTO(c domain.RuntimeCheck) runtimeDTO {
	return runtimeDTO{Kind: string(c.Kind()), State: string(c.State()), Blocked: c.Blocks(), Found: c.Found(), Minimum: c.Minimum(), Tested: c.Tested(), Path: c.Binary(), Printed: c.Printed()}
}

func (s *Server) runtimeNow(kind domain.RuntimeKind) (runtimeDTO, bool) {
	source, ok := s.opts.Runtimes[kind]
	if !ok || source.Check == nil {
		return runtimeDTO{}, false
	}
	dto := toRuntimeDTO(source.Check.Latest())
	if source.Updated != nil {
		updated := source.Updated()
		dto.UpdatedAt, dto.UpdateFailure = instant(updated.At), updated.Failure
	}
	return dto, true
}

func (s *Server) runtimesNow() map[string]runtimeDTO {
	out := make(map[string]runtimeDTO, len(s.opts.Runtimes))
	for _, kind := range domain.RuntimeKinds {
		if dto, ok := s.runtimeNow(kind); ok {
			out[string(kind)] = dto
		}
	}
	return out
}

type runtimeCheckPayload struct {
	Kind string `json:"kind"`
}

func (s *Server) checkRuntime(ctx context.Context, p runtimeCheckPayload) (any, error) {
	kind := domain.RuntimeClaude
	if p.Kind != "" {
		parsed, err := domain.ParseRuntimeKind(p.Kind)
		if err != nil {
			return nil, err
		}
		kind = parsed
	}
	if source, ok := s.opts.Runtimes[kind]; ok && source.Check != nil {
		source.Check.Check(context.WithoutCancel(ctx))
	}
	dto, _ := s.runtimeNow(kind)
	return dto, nil
}

type modelDTOOf struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Description   string   `json:"description"`
	Default       bool     `json:"default"`
	Efforts       []string `json:"efforts"`
	DefaultEffort string   `json:"default_effort"`
}

type modelsDTO struct {
	Models []modelDTOOf `json:"models"`
	Error  string       `json:"error"`
}

func (s *Server) modelsSnapshot(w http.ResponseWriter, r *http.Request) {
	out := modelsDTO{Models: []modelDTOOf{}}
	kind, err := domain.ParseRuntimeKind(r.URL.Query().Get("runtime"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if source := s.opts.Runtimes[kind]; source.Models != nil {
		models, err := source.Models.Models(r.Context())
		if err != nil {
			out.Error = kind.Label() + " did not list its models. " + err.Error()
		}
		for _, m := range models {
			out.Models = append(out.Models, modelDTOOf{ID: m.ID, Name: m.Name, Description: m.Description, Default: m.Default, Efforts: m.Efforts, DefaultEffort: m.DefaultEffort})
		}
	}
	writeJSON(w, http.StatusOK, out)
}
