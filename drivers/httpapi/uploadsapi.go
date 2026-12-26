package httpapi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"unicode"
)

const maxUpload = 512 << 20

type Uploader interface {
	Save(ctx context.Context, name string, body io.Reader) (string, error)
}

type uploadedDTO struct {
	Path string `json:"path"`
}

func uploadName(name string) bool {
	base := filepath.Base(name)
	return strings.TrimSpace(name) != "" && !strings.ContainsFunc(name, unicode.IsControl) && base != "." && base != ".." && base != string(filepath.Separator)
}

func (s *Server) upload(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	if s.opts.Uploads == nil || !uploadName(name) {
		s.problem(w, http.StatusBadRequest, "invalid", "an upload needs a file name")
		return
	}
	if r.ContentLength > maxUpload {
		s.tooLarge(w)
		return
	}
	path, err := s.opts.Uploads.Save(r.Context(), name, http.MaxBytesReader(w, r.Body, maxUpload))
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		s.tooLarge(w)
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, uploadedDTO{Path: path})
}

func (s *Server) tooLarge(w http.ResponseWriter) {
	s.problem(w, http.StatusRequestEntityTooLarge, "too_large", "a file may be at most 512 MB")
}
