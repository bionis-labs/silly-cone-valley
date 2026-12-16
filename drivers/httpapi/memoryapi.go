package httpapi

import (
	"net/http"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type noteDTO struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Text    string `json:"text"`
	SavedAt string `json:"saved_at"`
}

type logEntryDTO struct {
	At      string `json:"at"`
	Kind    string `json:"kind"`
	Subject string `json:"subject"`
	Text    string `json:"text"`
}

type memoryResponse struct {
	PersonaID string        `json:"persona_id"`
	Notes     []noteDTO     `json:"notes"`
	Log       []logEntryDTO `json:"log"`
}

func (s *Server) memorySnapshot(w http.ResponseWriter, r *http.Request) {
	id, err := domain.ParsePersonaID(r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	entries, err := s.opts.Memory.Entries(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	notes, err := s.opts.Memory.Notes(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := memoryResponse{PersonaID: id.String(), Notes: []noteDTO{}, Log: []logEntryDTO{}}
	for _, n := range notes {
		out.Notes = append(out.Notes, noteDTO{ID: n.ID, Title: n.Title, Text: n.Text, SavedAt: n.At.UTC().Format(time.RFC3339Nano)})
	}
	for _, e := range entries {
		out.Log = append(out.Log, logEntryDTO{At: e.At.UTC().Format(time.RFC3339Nano), Kind: e.Kind, Subject: e.Subject, Text: e.Text})
	}
	writeJSON(w, http.StatusOK, out)
}
