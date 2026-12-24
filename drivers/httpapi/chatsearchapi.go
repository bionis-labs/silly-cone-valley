package httpapi

import (
	"net/http"
	"strconv"

	"github.com/bionis-labs/silly-cone-valley/usecases/chatsearch"
)

type snippetPartDTO struct {
	Text  string `json:"text"`
	Match bool   `json:"match"`
}

type chatResultDTO struct {
	Seq     uint64           `json:"seq"`
	At      *string          `json:"at"`
	Kind    string           `json:"kind"`
	Persona string           `json:"persona"`
	Run     string           `json:"run"`
	Room    string           `json:"room"`
	Role    string           `json:"role"`
	Snippet []snippetPartDTO `json:"snippet"`
}

type chatSearchResponse struct {
	Results []chatResultDTO `json:"results"`
	Next    string          `json:"next,omitempty"`
}

func (s *Server) chatSearchSnapshot(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	var before uint64
	if raw := query.Get("before"); raw != "" {
		parsed, err := strconv.ParseUint(raw, 10, 63)
		if err != nil || parsed == 0 {
			s.problem(w, http.StatusBadRequest, "invalid", "before is not a cursor this search gave out")
			return
		}
		before = parsed
	}
	page, err := s.opts.Search.Search(r.Context(), chatsearch.Query{Text: query.Get("q"), Persona: query.Get("persona"), Before: before})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toChatSearchResponse(page))
}

func toChatSearchResponse(page chatsearch.Page) chatSearchResponse {
	out := chatSearchResponse{Results: []chatResultDTO{}}
	if page.Next != 0 {
		out.Next = strconv.FormatUint(page.Next, 10)
	}
	for _, result := range page.Results {
		dto := chatResultDTO{Seq: result.Seq, At: instant(result.At), Kind: result.Kind, Persona: result.Persona.String(), Run: result.Run.String(), Room: result.Room.String(), Role: result.Role, Snippet: []snippetPartDTO{}}
		for _, part := range result.Snippet {
			dto.Snippet = append(dto.Snippet, snippetPartDTO{Text: part.Text, Match: part.Match})
		}
		out.Results = append(out.Results, dto)
	}
	return out
}
