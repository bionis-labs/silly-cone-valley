package phones

import (
	"context"
	"strings"
	"sync"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	engineMovedReason = "The engine's address changed, nothing was written."
	noPhoneReason     = "No paired phone has that key."
	noHostReason      = "This engine cannot pair phones; the engine log says why."
)

type Host struct {
	Port    int
	Command string
}

type Store interface {
	Append(ctx context.Context, line, blob string) (bool, error)
	Lines(ctx context.Context) ([]string, error)
	Remove(ctx context.Context, drop func(line string) bool) (int, error)
}

type HostFacts interface {
	Host() Host
}

type Service struct {
	store Store
	host  HostFacts
	write sync.Mutex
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
	s.write.Lock()
	defer s.write.Unlock()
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

func (s *Service) Paired(ctx context.Context) ([]domain.PairedPhone, error) {
	host := s.host.Host()
	if host == (Host{}) {
		return nil, nil
	}
	lines, err := s.store.Lines(ctx)
	if err != nil {
		return nil, err
	}
	var paired []domain.PairedPhone
	for _, line := range lines {
		if phone, ok := domain.PairedPhoneOf(line, host.Command); ok {
			paired = append(paired, phone)
		}
	}
	return paired, nil
}

func (s *Service) RemovalLines(ctx context.Context, fingerprint string) (string, error) {
	host := s.host.Host()
	if host == (Host{}) {
		return "", &domain.ConflictError{Reason: noHostReason}
	}
	lines, err := s.store.Lines(ctx)
	if err != nil {
		return "", err
	}
	var shown []string
	for _, line := range lines {
		if phone, ok := domain.PairedPhoneOf(line, host.Command); ok && phone.Fingerprint == fingerprint {
			shown = append(shown, strings.TrimSpace(line))
		}
	}
	if len(shown) == 0 {
		return "", &domain.ConflictError{Reason: noPhoneReason}
	}
	return strings.Join(shown, "\n"), nil
}

func (s *Service) Remove(ctx context.Context, fingerprint string) (int, error) {
	host := s.host.Host()
	if host == (Host{}) {
		return 0, &domain.ConflictError{Reason: noHostReason}
	}
	s.write.Lock()
	defer s.write.Unlock()
	return s.store.Remove(ctx, func(line string) bool {
		phone, ok := domain.PairedPhoneOf(line, host.Command)
		return ok && phone.Fingerprint == fingerprint
	})
}
