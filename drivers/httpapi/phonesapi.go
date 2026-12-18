package httpapi

import "net/http"

type phoneAuthorizedDTO struct {
	Added bool `json:"added"`
}

type phoneHostDTO struct {
	Port    int    `json:"port"`
	Command string `json:"command"`
}

func (s *Server) phoneHostSnapshot(w http.ResponseWriter, _ *http.Request) {
	host := s.opts.Phones.Host()
	writeJSON(w, http.StatusOK, phoneHostDTO{Port: host.Port, Command: host.Command})
}
