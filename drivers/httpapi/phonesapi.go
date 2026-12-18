package httpapi

import (
	"context"
	"net/http"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type phoneAuthorizedDTO struct {
	Added bool `json:"added"`
}

type phoneHostDTO struct {
	Port    int    `json:"port"`
	Command string `json:"command"`
}

type pairedPhoneDTO struct {
	Fingerprint string `json:"fingerprint"`
	Comment     string `json:"comment"`
}

type phoneRemovedDTO struct {
	Removed int `json:"removed"`
}

type phoneRemovePayload struct {
	Fingerprint string `json:"fingerprint"`
}

var phoneCommands = map[string]commandSpec{
	"phone.remove": spec(`{"fingerprint": "SHA256:..."}`, bound((*Server).removePhone)),
}

func (s *Server) phoneHostSnapshot(w http.ResponseWriter, _ *http.Request) {
	host := s.opts.Phones.Host()
	writeJSON(w, http.StatusOK, phoneHostDTO{Port: host.Port, Command: host.Command})
}

func (s *Server) pairedPhonesSnapshot(w http.ResponseWriter, r *http.Request) {
	paired, err := s.opts.Phones.Paired(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	phones := make([]pairedPhoneDTO, 0, len(paired))
	for _, phone := range paired {
		phones = append(phones, pairedPhoneDTO{Fingerprint: phone.Fingerprint, Comment: phone.Comment})
	}
	writeJSON(w, http.StatusOK, struct {
		Phones []pairedPhoneDTO `json:"phones"`
	}{phones})
}

func (s *Server) removePhone(ctx context.Context, p phoneRemovePayload) (any, error) {
	removed, err := s.opts.Phones.Remove(context.WithoutCancel(ctx), p.Fingerprint)
	if err != nil {
		return nil, err
	}
	return phoneRemovedDTO{Removed: removed}, nil
}

func (s *Server) phoneRemovalFacts(ctx context.Context, req commandRequest) (domain.GuardFacts, domain.ConfirmFacts, error) {
	p, err := payloadOf[phoneRemovePayload](req)
	if err != nil {
		return domain.GuardFacts{}, domain.ConfirmFacts{}, err
	}
	lines, err := s.opts.Phones.RemovalLines(ctx, p.Fingerprint)
	if err != nil {
		return domain.GuardFacts{}, domain.ConfirmFacts{}, err
	}
	return domain.GuardFacts{}, domain.ConfirmFacts{Line: lines}, nil
}
