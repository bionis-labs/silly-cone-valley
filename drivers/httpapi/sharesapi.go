package httpapi

import (
	"context"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type shareFileDTO struct {
	N     int    `json:"n"`
	Name  string `json:"name"`
	Kind  string `json:"kind"`
	Media string `json:"media"`
	Size  int    `json:"size"`
	Hash  string `json:"hash"`
	Table bool   `json:"table"`
	URL   string `json:"url"`
	Pair  int    `json:"pair,omitzero"`
	Side  string `json:"side,omitzero"`
	Label string `json:"label,omitzero"`
}

type shareDTO struct {
	ID        string         `json:"id"`
	PersonaID string         `json:"persona_id"`
	RunID     string         `json:"run_id"`
	TaskID    string         `json:"task_id"`
	Title     string         `json:"title"`
	Note      string         `json:"note"`
	CreatedAt string         `json:"created_at"`
	RemovedAt *string        `json:"removed_at"`
	Files     []shareFileDTO `json:"files"`
}

type sharesResponse struct {
	AsOfSeq uint64     `json:"as_of_seq"`
	Shares  []shareDTO `json:"shares"`
}

type shareAddedData struct {
	ShareID   string         `json:"share_id"`
	PersonaID string         `json:"persona_id"`
	RunID     string         `json:"run_id"`
	TaskID    string         `json:"task_id"`
	Title     string         `json:"title"`
	Note      string         `json:"note"`
	Files     []shareFileDTO `json:"files"`
}

type shareRemovedData struct {
	ShareID string `json:"share_id"`
}

type shareRemovePayload struct {
	ShareID string `json:"share_id"`
}

type shareSavePayload struct {
	ShareID string `json:"share_id"`
	N       int    `json:"n"`
}

type shareSavedDTO struct {
	Name string `json:"name"`
}

var shareCommands = map[string]commandSpec{
	"share.remove": spec(`{"share_id": "..."}`, bound((*Server).removeShare)),
	"share.save":   spec(`{"share_id": "...", "n": 1}`, bound((*Server).saveShare)),
}

func shareURL(id domain.ShareID, f domain.SharedFile) string {
	return "/shared/" + id.String() + "/" + strconv.Itoa(f.N) + "/" + url.PathEscape(f.Name)
}

func shareFileDTOsOf(id domain.ShareID, files []domain.SharedFile) []shareFileDTO {
	out := make([]shareFileDTO, 0, len(files))
	for _, f := range files {
		out = append(out, shareFileDTO{N: f.N, Name: f.Name, Kind: string(f.Kind), Media: f.Media, Size: f.Size, Hash: f.Hash, Table: f.Table, URL: shareURL(id, f), Pair: f.Pair, Side: string(f.Side), Label: f.Label})
	}
	return out
}

func shareDTOOf(s domain.Share) shareDTO {
	origin := s.Origin()
	dto := shareDTO{
		ID: s.ID().String(), PersonaID: origin.Persona.String(), RunID: origin.Run.String(), TaskID: origin.Task.String(),
		Title: s.Title(), Note: s.Note(), CreatedAt: s.CreatedAt().UTC().Format(time.RFC3339Nano), Files: shareFileDTOsOf(s.ID(), s.Files()),
	}
	if s.Removed() {
		dto.RemovedAt = optionalStamp(s.RemovedAt())
	}
	return dto
}

func shareEventData(e domain.Event) (any, bool) {
	switch e := e.(type) {
	case domain.ShareAdded:
		return shareAddedData{ShareID: e.ShareID.String(), PersonaID: e.PersonaID.String(), RunID: e.RunID.String(), TaskID: e.TaskID.String(), Title: e.Title, Note: e.Note, Files: shareFileDTOsOf(e.ShareID, e.Files)}, true
	case domain.ShareRemoved:
		return shareRemovedData{ShareID: e.ShareID.String()}, true
	}
	return nil, false
}

func (s *Server) removeShare(ctx context.Context, p shareRemovePayload) (any, error) {
	removed, err := s.opts.Shares.Remove(ctx, p.ShareID)
	if err != nil {
		return nil, err
	}
	return shareDTOOf(removed), nil
}

func (s *Server) saveShare(ctx context.Context, p shareSavePayload) (any, error) {
	name, err := s.opts.Shares.Save(ctx, p.ShareID, strconv.Itoa(p.N))
	if err != nil {
		return nil, err
	}
	return shareSavedDTO{Name: name}, nil
}

func (s *Server) sharesSnapshot(w http.ResponseWriter, r *http.Request) {
	listing, err := s.opts.Shares.List(r.Context(), r.URL.Query().Get("persona"), r.URL.Query().Get("task"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := sharesResponse{AsOfSeq: listing.AsOf, Shares: []shareDTO{}}
	for _, item := range listing.Shares {
		out.Shares = append(out.Shares, shareDTOOf(item.Share))
	}
	writeJSON(w, http.StatusOK, out)
}

const (
	shareSandbox      = "sandbox"
	shareFrameSandbox = "sandbox allow-scripts allow-forms allow-popups allow-modals; frame-ancestors 'self'"
	shareInert        = "default-src 'none'; sandbox"
	shareImageOnly    = "default-src 'none'; img-src 'self'; sandbox"
	shareSVGOnly      = "default-src 'none'; style-src 'unsafe-inline'; sandbox"
)

type shareHeaders struct {
	ContentType string
	Security    string
	Attachment  bool
}

func shareHeadersFor(f domain.SharedFile, frame, download bool) shareHeaders {
	h := shareHeaders{ContentType: "text/plain; charset=utf-8", Security: shareInert, Attachment: download}
	switch f.Kind {
	case domain.ShareKindImage:
		h.ContentType, h.Security = f.Media, shareImageOnly
	case domain.ShareKindSVG:
		h.ContentType, h.Security = f.Media, shareSVGOnly
	case domain.ShareKindHTML:
		if frame && !download {
			h.ContentType, h.Security = "text/html; charset=utf-8", shareFrameSandbox
		}
	case domain.ShareKindFile:
		h.ContentType, h.Attachment = "application/octet-stream", true
	}
	return h
}

func (h shareHeaders) apply(w http.ResponseWriter, name string) {
	header := w.Header()
	header.Set("Content-Type", h.ContentType)
	header.Set("Content-Security-Policy", h.Security)
	header.Set("X-Content-Type-Options", "nosniff")
	if h.Attachment {
		header.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	}
}

func (s *Server) shareContent(w http.ResponseWriter, r *http.Request) {
	content, err := s.opts.Shares.Content(r.Context(), r.PathValue("id"), r.PathValue("n"), r.PathValue("name"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	defer content.Body.Close()
	query := r.URL.Query()
	shareHeadersFor(content.File, query.Get("frame") == "1", query.Get("download") == "1").apply(w, content.File.Name)
	http.ServeContent(w, r, "", content.ModTime, content.Body)
}

func (s *Server) shareReference(w http.ResponseWriter, r *http.Request) {
	picture, err := s.opts.Shares.Reference(r.Context(), r.URL.Query().Get("run"), r.URL.Query().Get("path"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	kind := domain.ShareKindImage
	if picture.Media == "image/svg+xml" {
		kind = domain.ShareKindSVG
	}
	shareHeadersFor(domain.SharedFile{Kind: kind, Media: picture.Media}, false, false).apply(w, "")
	w.Header().Set("Content-Length", strconv.Itoa(len(picture.Data)))
	_, _ = w.Write(picture.Data)
}
