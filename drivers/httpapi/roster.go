package httpapi

import (
	"context"
	"net/http"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
)

type helloResponse struct {
	EngineVersion string   `json:"engine_version"`
	Protocol      string   `json:"protocol"`
	Capabilities  []string `json:"capabilities"`
}

type personaDTO struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Role        string          `json:"role"`
	Custom      bool            `json:"custom"`
	Desk        *string         `json:"desk"`
	Look        *lookDTO        `json:"look,omitzero"`
	JobTitle    string          `json:"title,omitempty"`
	DeskProps   []string        `json:"props,omitempty"`
	OwnSetup    bool            `json:"own_setup"`
	Runtime     string          `json:"runtime"`
	GoingHome   bool            `json:"going_home,omitzero"`
	HostSwap    *hostSwapDTO    `json:"host_swap,omitzero"`
	NextRole    string          `json:"next_role,omitempty"`
	Suggestions []suggestionDTO `json:"suggestions,omitempty"`
	Progress    *progressDTO    `json:"progress"`
}

type hostSwapDTO struct {
	OldHostRole string `json:"old_host_role"`
}

type hirableDTO struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Role      string   `json:"role"`
	Dismissed bool     `json:"dismissed"`
	Look      *lookDTO `json:"look,omitzero"`
	JobTitle  string   `json:"title,omitempty"`
	DeskProps []string `json:"props,omitempty"`
}

type personaDetailDTO struct {
	Dismissed bool     `json:"dismissed"`
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Role      string   `json:"role"`
	Custom    bool     `json:"custom"`
	Desk      *string  `json:"desk"`
	Brief     string   `json:"brief"`
	Look      *lookDTO `json:"look,omitzero"`
	JobTitle  string   `json:"title,omitempty"`
	DeskProps []string `json:"props,omitempty"`

	ModelTier      *string  `json:"model_tier"`
	ModelName      *string  `json:"model_name"`
	Model          modelDTO `json:"model"`
	NotesEnabled   bool     `json:"notes_enabled"`
	NotesMode      string   `json:"notes_mode"`
	NotesProposals bool     `json:"notes_proposals"`
	OwnSetup       bool     `json:"own_setup"`
	Chrome         *string  `json:"chrome"`
	ChromeEveryone bool     `json:"chrome_everyone"`
	Runtime        string   `json:"runtime"`

	Progress *progressDTO `json:"progress"`
}

type modelDTO struct {
	Effective string `json:"effective"`
	Source    string `json:"source"`
	Setting   string `json:"setting"`
}

func dtoOf(p roster.PersonaView) personaDTO {
	return personaDTO{ID: p.ID, Name: p.Name, Role: p.Role, Custom: p.Custom, Desk: deskRef(domain.DeskID(p.Desk)), Look: lookDTOOf(p.Look), JobTitle: p.JobTitle, DeskProps: p.DeskProps, OwnSetup: p.OwnSetup, Runtime: p.Runtime, GoingHome: p.GoingHome, HostSwap: hostSwapOf(p), NextRole: p.NextRole, Suggestions: suggestionsOf(p.Suggestions)}
}

func suggestionsOf(waiting []domain.GoalSuggestion) []suggestionDTO {
	var out []suggestionDTO
	for _, g := range waiting {
		out = append(out, suggestionDTO{ID: g.ID.String(), Brief: g.Brief.String(), At: instant(g.At), From: g.From.String(), ProjectID: string(g.Project)})
	}
	return out
}

func hostSwapOf(p roster.PersonaView) *hostSwapDTO {
	if p.HostSwapRole == "" {
		return nil
	}
	return &hostSwapDTO{OldHostRole: p.HostSwapRole}
}

func (s *Server) detailOf(ctx context.Context, p roster.PersonaView) personaDetailDTO {
	tier, _ := domain.RestoreModelTier(p.ModelTier)
	name := domain.RestoreModelName(p.ModelName)
	effective := domain.ResolveModel(name, tier, domain.Role(p.Role), s.opts.Settings.Live().Models)
	if source := s.opts.Runtimes[domain.RuntimeKind(p.Runtime)]; source.Resolve != nil {
		resolved := source.Resolve(ctx, name, tier)
		effective = domain.EffectiveModel{Model: resolved, Source: domain.ModelFromDefault}
		if resolved != "" {
			effective.Source = domain.ModelFromPersona
		}
	}
	return personaDetailDTO{
		Dismissed: p.Dismissed, ID: p.ID, Name: p.Name, Role: p.Role, Custom: p.Custom, Desk: deskRef(domain.DeskID(p.Desk)), Brief: p.Brief, Look: lookDTOOf(p.Look), JobTitle: p.JobTitle, DeskProps: p.DeskProps,
		ModelTier: tierRef(tier), ModelName: modelRef(name), Model: modelDTO{Effective: effective.Model, Source: string(effective.Source), Setting: effective.Setting.SettingKey()}, NotesEnabled: p.NotesEnabled, NotesMode: p.NotesMode, NotesProposals: p.NotesProposals, OwnSetup: p.OwnSetup, Runtime: p.Runtime,
		Chrome: chromeRef(domain.ChromeChoice(p.Chrome)), ChromeEveryone: s.opts.Settings.Live().Chrome,
	}
}

func (s *Server) personaSnapshot(w http.ResponseWriter, r *http.Request) {
	view, err := s.opts.Roster.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	detail := s.detailOf(r.Context(), view)
	detail.Progress = progressDTOOf(s.personaLists(r.Context())[domain.PersonaID(view.ID)])
	writeJSON(w, http.StatusOK, detail)
}

type rosterSnapshotResponse struct {
	AsOfSeq  uint64       `json:"as_of_seq"`
	Personas []personaDTO `json:"personas"`
	Hirable  []hirableDTO `json:"hirable"`
}

func (s *Server) hello(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, helloResponse{EngineVersion: Version, Protocol: Protocol, Capabilities: capabilityNames()})
}

func (s *Server) rosterSnapshot(w http.ResponseWriter, r *http.Request) {
	view, err := s.opts.Roster.List(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	lists := s.personaLists(r.Context())
	personas := make([]personaDTO, 0, len(view.Personas))
	for _, p := range view.Personas {
		dto := dtoOf(p)
		dto.Progress = progressDTOOf(lists[domain.PersonaID(p.ID)])
		personas = append(personas, dto)
	}
	hirable := make([]hirableDTO, 0, len(view.Hirable))
	for _, h := range view.Hirable {
		hirable = append(hirable, hirableDTO{ID: h.ID, Name: h.Name, Role: h.Role, Dismissed: h.Dismissed, Look: lookDTOOf(h.Look), JobTitle: h.JobTitle, DeskProps: h.DeskProps})
	}
	writeJSON(w, http.StatusOK, rosterSnapshotResponse{AsOfSeq: view.AsOf, Personas: personas, Hirable: hirable})
}
