package httpapi

import (
	"context"
	"net/http"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/phones"
)

type phoneAuthorizePayload struct {
	PublicKey string `json:"public_key"`
	Port      int    `json:"port"`
	Command   string `json:"command"`
}

type phoneAuthorizedDTO struct {
	Added bool `json:"added"`
}

type phoneHostDTO struct {
	Port    int    `json:"port"`
	Command string `json:"command"`
}

var phoneCommands = map[string]commandSpec{
	"phone.authorize_key": spec(`{"public_key": "ecdsa-sha2-nistp256 AAAA... name", "port": 0, "command": "/usr/bin/env '/path/scvd' open"}`, bound((*Server).authorizePhone)),
}

func inputOf(p phoneAuthorizePayload) phones.Input {
	return phones.Input{PublicKey: p.PublicKey, Port: p.Port, Command: p.Command}
}

func (s *Server) authorizePhone(ctx context.Context, p phoneAuthorizePayload) (any, error) {
	result, err := s.opts.Phones.Authorize(ctx, inputOf(p))
	if err != nil {
		return nil, err
	}
	return phoneAuthorizedDTO{Added: result.Added}, nil
}

func (s *Server) phoneFacts(req commandRequest) (domain.GuardFacts, domain.ConfirmFacts, error) {
	p, err := payloadOf[phoneAuthorizePayload](req)
	if err != nil {
		return domain.GuardFacts{}, domain.ConfirmFacts{}, err
	}
	line, err := s.opts.Phones.Line(inputOf(p))
	if err != nil {
		return domain.GuardFacts{}, domain.ConfirmFacts{}, err
	}
	return domain.GuardFacts{}, domain.ConfirmFacts{Line: line}, nil
}

func (s *Server) phoneHostSnapshot(w http.ResponseWriter, _ *http.Request) {
	host := s.opts.Phones.Host()
	writeJSON(w, http.StatusOK, phoneHostDTO{Port: host.Port, Command: host.Command})
}
