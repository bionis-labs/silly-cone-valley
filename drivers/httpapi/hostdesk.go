package httpapi

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

var hostCommands = []string{
	"persona.add", "persona.hire", "persona.dismiss", "persona.make_host", "persona.set_role", "persona.cancel_pending",
	"persona.rename", "persona.set_brief", "persona.set_look", "persona.set_title", "persona.set_props", "persona.set_desk", "persona.swap_desks",
	"persona.set_model", "persona.set_memory", "persona.set_runtime", "team.set_runtime",
	"persona.set_skill", "skill.preview", "skill.install", "skill.remove", "skill.copy_global", "skill.preview_recommended", "skill.install_recommended",
	"owner.set_look", "weather.set", "notify.set",
}

const hostCommandsPage = "commands"

var hostPages = map[string]func(*Server, http.ResponseWriter, *http.Request){
	hostCommandsPage: hostCommandsSnapshot,
	"choices":        hostChoicesSnapshot,
	"team":           (*Server).rosterSnapshot,
	"persona":        (*Server).personaSnapshot,
	"models":         (*Server).modelsSnapshot,
	"skills":         (*Server).hostSkillsSnapshot,
	"catalogue":      (*Server).hostCatalogueSnapshot,
	"skill":          (*Server).skillSnapshot,
	"notifications":  (*Server).notifySnapshot,
	"weather":        (*Server).weatherSnapshot,
	"settings":       (*Server).settingsSnapshot,
	"usage":          (*Server).usageSnapshot,
}

type HostDesk struct{ server *Server }

func NewHostDesk(opts Options) HostDesk {
	if opts.Logger == nil {
		opts.Logger = slog.New(slog.DiscardHandler)
	}
	return HostDesk{server: &Server{opts: opts}}
}

func HostCommands() []string { return slices.Clone(hostCommands) }

func HostPages() []string { return slices.Sorted(maps.Keys(hostPages)) }

func (d HostDesk) Change(ctx context.Context, name string, payload []byte) ([]byte, error) {
	if !slices.Contains(hostCommands, name) {
		return nil, fmt.Errorf("%w: %q is not something the host can change", domain.ErrInvalid, name)
	}
	return d.answer(ctx, "", func(w http.ResponseWriter, r *http.Request) {
		do, err := d.server.commandFor(commandRequest{Type: name, Payload: jsontext.Value(payload)})
		if err != nil {
			d.server.fail(w, r, err)
			return
		}
		body, err := do.run(r.Context())
		if err != nil {
			d.server.fail(w, r, err)
			return
		}
		writeCommandBody(w, body, false)
	})
}

func (d HostDesk) Read(ctx context.Context, page, id string) ([]byte, error) {
	show, known := hostPages[page]
	if !known {
		return nil, fmt.Errorf("%w: page is one of %s", domain.ErrInvalid, strings.Join(HostPages(), ", "))
	}
	if id == "" && (page == "persona" || page == "skill") {
		return nil, &domain.ValidationError{Field: "id", Reason: "this page needs an id"}
	}
	return d.answer(ctx, id, func(w http.ResponseWriter, r *http.Request) { show(d.server, w, r) })
}

func (d HostDesk) answer(ctx context.Context, id string, show http.HandlerFunc) ([]byte, error) {
	req := (&http.Request{Method: http.MethodGet, URL: &url.URL{Path: "/", RawQuery: url.Values{"runtime": {cmp.Or(id, string(domain.RuntimeClaude))}}.Encode()}, Header: http.Header{}}).WithContext(ctx)
	req.SetPathValue("id", id)
	answer := &pageAnswer{header: http.Header{}, status: http.StatusOK}
	show(answer, req)
	if answer.status == http.StatusOK {
		return answer.body.Bytes(), nil
	}
	var said errorBody
	if err := json.Unmarshal(answer.body.Bytes(), &said); err != nil {
		return nil, fmt.Errorf("httpapi: the app answered %d with no reason: %w", answer.status, err)
	}
	return nil, fmt.Errorf("%w: %s", domain.ErrInvalid, said.Error.Message)
}

type pageAnswer struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (a *pageAnswer) Header() http.Header { return a.header }

func (a *pageAnswer) WriteHeader(status int) { a.status = status }

func (a *pageAnswer) Write(data []byte) (int, error) { return a.body.Write(data) }

func hostCommandsSnapshot(_ *Server, w http.ResponseWriter, _ *http.Request) {
	shapes := map[string]string{}
	for _, name := range hostCommands {
		shapes[name] = allCommands()[name].shape
	}
	writeJSON(w, http.StatusOK, shapes)
}

func hostChoicesSnapshot(_ *Server, w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"role": domain.Roles(), "desk": domain.Desks(), "props": domain.DeskPropList(),
		"look.style": domain.LookStyles(), "look.outfit": domain.LookOutfits(), "look.pattern": domain.LookPatterns(), "look.bottom": domain.LookBottoms(),
		"look.hair_split and look.beard_split": domain.LookSplits(), "look.acc": domain.LookAccessories(),
		"look colours, each #rrggbb": []string{"skin", "hair", "hair2", "shirt", "accent", "under", "pants", "shoes", "frame", "beard", "beard2"},
	})
}

type hostSkillDTO struct {
	ID          string   `json:"id"`
	Description string   `json:"description"`
	Source      string   `json:"source"`
	OnFor       []string `json:"on_for"`
}

type hostCatalogueDTO struct {
	Name        string `json:"catalogue"`
	Description string `json:"description"`
}

const hostSkillWords = 120

func (s *Server) hostSkillsSnapshot(w http.ResponseWriter, r *http.Request) {
	snap, err := s.opts.Skills.Snapshot(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	installed := []hostSkillDTO{}
	for _, view := range snap.Skills {
		skill := skillOf(view)
		installed = append(installed, hostSkillDTO{ID: skill.ID, Description: shortWords(skill.Description), Source: skill.Source, OnFor: skill.EnabledFor})
	}
	writeJSON(w, http.StatusOK, map[string]any{"installed": installed})
}

func (s *Server) hostCatalogueSnapshot(w http.ResponseWriter, r *http.Request) {
	snap, err := s.opts.Skills.Snapshot(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	offered := []hostCatalogueDTO{}
	for _, view := range snap.Catalogue {
		if !view.Installed {
			offered = append(offered, hostCatalogueDTO{Name: view.Ref.Name().String(), Description: shortWords(view.Description)})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"can_install": offered})
}

func shortWords(text string) string {
	if letters := []rune(text); len(letters) > hostSkillWords {
		return string(letters[:hostSkillWords]) + "…"
	}
	return text
}
