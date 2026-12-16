package httpapi

import (
	"net/http"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type monitorLineDTO struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
}

type monitorFileDTO struct {
	Path    string           `json:"path"`
	Added   int              `json:"added"`
	Removed int              `json:"removed"`
	Lines   []monitorLineDTO `json:"lines"`
}

type monitorRootDTO struct {
	Root   string           `json:"root"`
	Branch string           `json:"branch"`
	Files  []monitorFileDTO `json:"files"`
}

type monitorDTO struct {
	PersonaID string           `json:"persona_id"`
	TaskID    string           `json:"task_id"`
	Roots     []monitorRootDTO `json:"roots"`
	More      bool             `json:"more"`
}

func (s *Server) monitorSnapshot(w http.ResponseWriter, r *http.Request) {
	persona, err := domain.ParsePersonaID(r.URL.Query().Get("persona"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	view, err := s.opts.Monitor.Read(r.Context(), persona)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := monitorDTO{PersonaID: persona.String(), TaskID: view.Task.String(), Roots: make([]monitorRootDTO, 0, len(view.Roots)), More: view.More}
	for _, root := range view.Roots {
		dto := monitorRootDTO{Root: root.Root.String(), Branch: root.Branch, Files: make([]monitorFileDTO, 0, len(root.Files))}
		for _, f := range root.Files {
			file := monitorFileDTO{Path: f.Path, Added: f.Added, Removed: f.Removed, Lines: make([]monitorLineDTO, 0, len(f.Lines))}
			for _, l := range f.Lines {
				file.Lines = append(file.Lines, monitorLineDTO{Kind: string(l.Kind), Text: l.Text})
			}
			dto.Files = append(dto.Files, file)
		}
		out.Roots = append(out.Roots, dto)
	}
	writeJSON(w, http.StatusOK, out)
}
