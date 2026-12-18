package phones

import (
	"context"
	"sync"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	engineMovedReason = "The engine's address changed, nothing was written."
	noHostReason      = "This engine cannot pair phones; the engine log says why."
)

type Host struct {
	Port    int
	Command string
}

type Store interface {
	Append(ctx context.Context, line, blob string) (bool, error)
}

type HostFacts interface {
	Host() Host
}

type Service struct {
	store  Store
	host   HostFacts
	append sync.Mutex
}

func New(store Store, host HostFacts) *Service { return &Service{store: store, host: host} }

type Input struct {
	PublicKey string
	Port      int
	Command   string
}

type Result struct {
	Added bool
}

func (s *Service) Host() Host { return s.host.Host() }

func (s *Service) Line(in Input) (string, error) {
	line, _, err := s.render(in)
	return line, err
}

func (s *Service) Authorize(ctx context.Context, in Input) (Result, error) {
	line, key, err := s.render(in)
	if err != nil {
		return Result{}, err
	}
	s.append.Lock()
	defer s.append.Unlock()
	added, err := s.store.Append(ctx, line, key.Blob())
	if err != nil {
		return Result{}, err
	}
	return Result{Added: added}, nil
}

func (s *Service) render(in Input) (string, domain.PhoneKey, error) {
	key, err := domain.ParsePhoneKey(in.PublicKey)
	if err != nil {
		return "", domain.PhoneKey{}, err
	}
	host := s.host.Host()
	if host == (Host{}) {
		return "", domain.PhoneKey{}, &domain.ConflictError{Reason: noHostReason}
	}
	if host != (Host{Port: in.Port, Command: in.Command}) {
		return "", domain.PhoneKey{}, &domain.ConflictError{Reason: engineMovedReason}
	}
	line, err := domain.AuthorizedLine(key, in.Port, in.Command)
	if err != nil {
		return "", domain.PhoneKey{}, err
	}
	return line, key, nil
}
