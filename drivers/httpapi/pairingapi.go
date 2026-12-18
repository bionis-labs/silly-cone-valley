package httpapi

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/pairing"
	"github.com/bionis-labs/silly-cone-valley/usecases/phones"
)

const pairingCardCloseWithin = 10 * time.Second

type pairAllowPayload struct {
	Session string `json:"session"`
	Code    string `json:"code"`
	Port    int    `json:"port"`
	Command string `json:"command"`
}

type phonePairingDTO struct {
	State    string `json:"state"`
	Session  string `json:"session"`
	Code     string `json:"code"`
	Port     int    `json:"port"`
	Deadline string `json:"deadline"`
	Reason   string `json:"reason"`
	Peer     string `json:"peer"`
}

var pairingCommands = map[string]commandSpec{
	"phone.pair_start":  spec(`{}`, bound((*Server).startPairing)),
	"phone.pair_cancel": spec(`{}`, bound((*Server).cancelPairing)),
	"phone.pair_allow":  spec(`{"session": "...", "code": "123456", "port": 0, "command": "/usr/bin/env '/path/scvd' open"}`, bound((*Server).allowPairing)),
}

func toPhonePairingDTO(s pairing.Snapshot) phonePairingDTO {
	return phonePairingDTO{State: string(s.State), Session: s.Session, Code: s.Code, Port: s.Port, Deadline: stamp(s.Deadline), Reason: s.Reason, Peer: s.Peer}
}

func (p pairAllowPayload) input() phones.Input { return phones.Input{Port: p.Port, Command: p.Command} }

func (s *Server) startPairing(ctx context.Context, _ none) (any, error) {
	snap, err := s.opts.Pairing.Start(ctx)
	if err != nil {
		return nil, err
	}
	return toPhonePairingDTO(snap), nil
}

func (s *Server) cancelPairing(context.Context, none) (any, error) {
	s.opts.Pairing.Cancel()
	return toPhonePairingDTO(s.opts.Pairing.Snapshot()), nil
}

func (s *Server) allowPairing(ctx context.Context, p pairAllowPayload) (any, error) {
	result, err := s.opts.Pairing.Allow(ctx, p.Session, p.Code, p.input())
	if err != nil {
		return nil, err
	}
	return phoneAuthorizedDTO{Added: result.Added}, nil
}

func (s *Server) pairingFacts(req commandRequest) (domain.GuardFacts, domain.ConfirmFacts, error) {
	p, err := payloadOf[pairAllowPayload](req)
	if err != nil {
		return domain.GuardFacts{}, domain.ConfirmFacts{}, err
	}
	line, err := s.opts.Pairing.Line(p.Session, p.Code, p.input())
	if err != nil {
		return domain.GuardFacts{}, domain.ConfirmFacts{}, err
	}
	return domain.GuardFacts{}, domain.ConfirmFacts{Line: line, Code: p.Code}, nil
}

func (s *Server) pairingSnapshot(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, toPhonePairingDTO(s.opts.Pairing.Snapshot()))
}

func (s *Server) closePairingCards(session string) {
	ctx, cancel := context.WithTimeout(context.Background(), pairingCardCloseWithin)
	defer cancel()
	err := s.opts.Confirmations.Shut(ctx, func(c domain.Confirmation) bool {
		var payload pairAllowPayload
		return c.Command == "phone.pair_allow" && json.Unmarshal([]byte(c.Payload), &payload) == nil && payload.Session == session
	}, pairing.ClosedBeforeDeciding)
	if err != nil {
		s.opts.Logger.Warn("httpapi: a pairing card could not be closed with its session", "error", err)
	}
}
