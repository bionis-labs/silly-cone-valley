package httpapi

import (
	"bytes"
	"net/http"
	"net/url"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/city"
)

type cityRootDTO struct {
	ID        string  `json:"id"`
	Kind      string  `json:"kind"`
	Path      string  `json:"path"`
	Branch    string  `json:"branch"`
	Files     [][]any `json:"files"`
	Truncated bool    `json:"truncated"`
	Failed    string  `json:"failed,omitempty"`
}

type cityDTO struct {
	Project   string        `json:"project"`
	Name      string        `json:"name"`
	Days      int           `json:"days"`
	ScannedAt time.Time     `json:"scanned_at"`
	Roots     []cityRootDTO `json:"roots"`
}

func (s *Server) citySnapshot(w http.ResponseWriter, r *http.Request) {
	city, err := s.opts.City.Of(r.Context(), domain.ProjectID(r.URL.Query().Get("project")))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := cityDTO{Project: city.Project.String(), Name: city.Name, Days: city.Days, ScannedAt: city.ScannedAt, Roots: make([]cityRootDTO, 0, len(city.Roots))}
	for _, root := range city.Roots {
		dto := cityRootDTO{ID: root.ID.String(), Kind: string(root.Kind), Path: root.Path, Branch: root.Branch, Files: make([][]any, 0, len(root.Files)), Truncated: root.Truncated, Failed: root.Failed}
		for _, file := range root.Files {
			dto.Files = append(dto.Files, []any{file.Path, file.Size, file.Churn})
		}
		out.Roots = append(out.Roots, dto)
	}
	writeJSON(w, http.StatusOK, out)
}

type cityFileDTO struct {
	Name  string `json:"name"`
	Kind  string `json:"kind"`
	Media string `json:"media"`
	Size  int    `json:"size"`
	Table bool   `json:"table"`
	URL   string `json:"url"`
}

func (s *Server) cityFileOf(w http.ResponseWriter, r *http.Request) (city.FileView, bool) {
	query := r.URL.Query()
	file, err := s.opts.City.File(r.Context(), domain.ProjectID(query.Get("project")), query.Get("root"), query.Get("path"))
	if err != nil {
		s.fail(w, r, err)
		return city.FileView{}, false
	}
	return file, true
}

func (s *Server) cityFileSnapshot(w http.ResponseWriter, r *http.Request) {
	file, ok := s.cityFileOf(w, r)
	if !ok {
		return
	}
	query := r.URL.Query()
	address := "/city/file?" + url.Values{"project": {query.Get("project")}, "root": {query.Get("root")}, "path": {query.Get("path")}}.Encode()
	writeJSON(w, http.StatusOK, cityFileDTO{Name: file.Name, Kind: file.Kind, Media: file.Media, Size: file.Size, Table: file.Table, URL: address})
}

func (s *Server) cityFileContent(w http.ResponseWriter, r *http.Request) {
	file, ok := s.cityFileOf(w, r)
	if !ok {
		return
	}
	query := r.URL.Query()
	headers := shareHeadersFor(domain.SharedFile{Kind: domain.ShareKind(file.Kind), Media: file.Media}, query.Get("frame") == "1", query.Get("download") == "1")
	if file.Kind == city.KindPDF {
		headers = shareHeaders{ContentType: file.Media, Security: "frame-ancestors 'self'", Attachment: query.Get("download") == "1"}
	}
	headers.apply(w, file.Name)
	http.ServeContent(w, r, "", file.ModTime, bytes.NewReader(file.Data))
}
