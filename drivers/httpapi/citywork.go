package httpapi

import (
	"net/http"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type citySiteDTO struct {
	Path    string `json:"path"`
	Change  string `json:"change"`
	Phase   string `json:"phase"`
	Size    int64  `json:"size"`
	Task    string `json:"task"`
	Goal    string `json:"goal"`
	Persona string `json:"persona"`
}

type cityWorkRootDTO struct {
	ID        string        `json:"id"`
	Commit    string        `json:"commit"`
	Truncated bool          `json:"truncated"`
	Sites     []citySiteDTO `json:"sites"`
}

type cityWorkDTO struct {
	Project string            `json:"project"`
	Roots   []cityWorkRootDTO `json:"roots"`
}

func siteChange(kind domain.ChangeKind) string {
	if kind == domain.ChangeModified {
		return "changed"
	}
	return string(kind)
}

func (s *Server) cityWorkSnapshot(w http.ResponseWriter, r *http.Request) {
	project := domain.ProjectID(r.URL.Query().Get("project"))
	roots, err := s.opts.City.WorkOf(r.Context(), project)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := cityWorkDTO{Project: project.String(), Roots: make([]cityWorkRootDTO, 0, len(roots))}
	for _, root := range roots {
		dto := cityWorkRootDTO{ID: root.Root.String(), Commit: root.Commit, Truncated: root.Truncated, Sites: make([]citySiteDTO, 0, len(root.Sites))}
		for _, site := range root.Sites {
			dto.Sites = append(dto.Sites, citySiteDTO{Path: site.Path, Change: siteChange(site.Kind), Phase: string(site.Phase), Size: site.Size, Task: site.Task.String(), Goal: site.Goal.String(), Persona: site.Persona.String()})
		}
		out.Roots = append(out.Roots, dto)
	}
	writeJSON(w, http.StatusOK, out)
}
