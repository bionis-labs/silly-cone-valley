package httpapi

import (
	"net/http"

	"github.com/bionis-labs/silly-cone-valley/usecases/folders"
)

type folderDTO struct {
	Name   string `json:"name"`
	Path   string `json:"path"`
	Git    bool   `json:"git"`
	Within string `json:"within,omitempty"`
}

type folderCrumbDTO struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

type foldersDTO struct {
	Path      string           `json:"path"`
	Parent    string           `json:"parent"`
	Home      string           `json:"home"`
	Crumbs    []folderCrumbDTO `json:"crumbs"`
	Git       bool             `json:"git"`
	Branch    string           `json:"branch"`
	Entries   []folderDTO      `json:"entries"`
	More      bool             `json:"more"`
	Found     []folderDTO      `json:"found"`
	FoundMore bool             `json:"found_more"`
}

func toFolderDTOs(entries []folders.Entry) []folderDTO {
	out := make([]folderDTO, 0, len(entries))
	for _, e := range entries {
		out = append(out, folderDTO{Name: e.Name, Path: e.Path, Git: e.Git, Within: e.Within})
	}
	return out
}

func (s *Server) foldersSnapshot(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	view, err := s.opts.Folders.List(r.Context(), folders.Query{Path: q.Get("path"), Text: q.Get("query"), Hidden: q.Get("hidden") == "1"})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := foldersDTO{Path: view.Path, Parent: view.Parent, Home: view.Home, Crumbs: make([]folderCrumbDTO, 0, len(view.Crumbs)), Git: view.Git, Branch: view.Branch, Entries: toFolderDTOs(view.Entries), More: view.More, Found: toFolderDTOs(view.Found), FoundMore: view.FoundMore}
	for _, c := range view.Crumbs {
		out.Crumbs = append(out.Crumbs, folderCrumbDTO{Name: c.Name, Path: c.Path})
	}
	writeJSON(w, http.StatusOK, out)
}
