package connect

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	firstProxyPort = 41000
	lastProxyPort  = 65535
	pairingComment = "scv-phone"
)

type Hosts interface {
	List(ctx context.Context) ([]domain.SavedHost, error)
	Save(ctx context.Context, h domain.SavedHost) error
	Remove(ctx context.Context, id domain.HostID) error
	KeepOrSetPin(ctx context.Context, id domain.HostID, offered []string) (replaced bool, err error)
}

type Link interface {
	Up(ctx context.Context, h domain.SavedHost) (pageURL string, err error)
	Down(h domain.HostID)
	DownAll()
}

type Vault interface {
	PublicKey(ctx context.Context) (line string, err error)
	Reset(ctx context.Context, window domain.KeyWindow) error
}

type Service struct {
	hosts  Hosts
	link   Link
	vault  Vault
	pairer Pairer
	mu     sync.Mutex
	pairMu sync.Mutex
	pair   *pairSession
}

func New(hosts Hosts, link Link, vault Vault, pairer Pairer) *Service {
	return &Service{hosts: hosts, link: link, vault: vault, pairer: pairer}
}

func (s *Service) AddHost(ctx context.Context, name, host string, port int, user string) (domain.SavedHost, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	saved, err := s.hosts.List(ctx)
	if err != nil {
		return domain.SavedHost{}, err
	}
	proxyPort, ok := freeProxyPort(saved)
	if !ok {
		return domain.SavedHost{}, &domain.ConflictError{Reason: "Every proxy port from 41000 to 65535 is taken by a saved host. Remove one first."}
	}
	added, err := domain.ParseSavedHost(name, host, port, user, proxyPort)
	if err != nil {
		return domain.SavedHost{}, err
	}
	for _, existing := range saved {
		if existing.ID() == added.ID() {
			return domain.SavedHost{}, &domain.ConflictError{Reason: "This user, host and port is already saved as " + existing.Name() + "."}
		}
	}
	if err := s.hosts.Save(ctx, added); err != nil {
		return domain.SavedHost{}, err
	}
	return added, nil
}

func (s *Service) RemoveHost(ctx context.Context, id domain.HostID) error {
	s.abandonPairOf(id)
	s.link.Down(id)
	return s.hosts.Remove(ctx, id)
}

func (s *Service) Connect(ctx context.Context, id domain.HostID) (string, error) {
	stored, err := s.find(ctx, id)
	if err != nil {
		return "", err
	}
	host, err := domain.ParseSavedHost(stored.Name(), stored.Host(), stored.Port(), stored.User(), stored.ProxyPort())
	if err != nil {
		return "", err
	}
	pageURL, err := s.link.Up(ctx, host)
	if err != nil {
		return "", connectFault(host, err)
	}
	return pageURL, nil
}

func (s *Service) DisconnectAll() {
	s.PairCancel()
	s.link.DownAll()
}

func (s *Service) PinnedKey(ctx context.Context, id domain.HostID) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	h, err := s.find(ctx, id)
	if err != nil || h.HostKey() == "" {
		return "", false
	}
	return h.HostKey(), true
}

func (s *Service) Pin(ctx context.Context, id domain.HostID, pin string) error {
	if pin == "" {
		return &domain.ValidationError{Field: "host key", Reason: "A host key to pin is required."}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	h, err := s.find(ctx, id)
	if err != nil {
		return err
	}
	switch h.HostKey() {
	case pin:
		return nil
	case "":
		return s.hosts.Save(ctx, h.WithHostKey(pin))
	}
	return domain.ErrHostKeyChanged
}

func (s *Service) PairingKey(ctx context.Context) (string, error) {
	line, err := s.vault.PublicKey(ctx)
	if err != nil {
		return "", err
	}
	key, err := domain.ParsePhoneKey(line)
	if err != nil {
		return "", err
	}
	if key.Comment() != pairingComment {
		return "", &domain.ValidationError{Field: "key", Reason: "The phone's key does not carry the " + pairingComment + " name, so it is not shown."}
	}
	return line, nil
}

func (s *Service) PairAgain(ctx context.Context, window domain.KeyWindow) error {
	s.PairCancel()
	s.link.DownAll()
	return s.vault.Reset(ctx, window)
}

func (s *Service) find(ctx context.Context, id domain.HostID) (domain.SavedHost, error) {
	saved, err := s.hosts.List(ctx)
	if err != nil {
		return domain.SavedHost{}, err
	}
	for _, h := range saved {
		if h.ID() == id {
			return h, nil
		}
	}
	return domain.SavedHost{}, domain.NotFound("saved host", id)
}

func freeProxyPort(saved []domain.SavedHost) (int, bool) {
	used := make(map[int]bool, len(saved))
	for _, h := range saved {
		used[h.ProxyPort()] = true
	}
	for p := firstProxyPort; p <= lastProxyPort; p++ {
		if !used[p] {
			return p, true
		}
	}
	return 0, false
}

func connectFault(h domain.SavedHost, err error) error {
	for _, sentinel := range []error{domain.ErrUserCancelled, domain.ErrHostKeyChanged, domain.ErrKeyNotAuthorized, domain.ErrEngineNotRunning, domain.ErrKeyInvalidated, domain.ErrPromptTimedOut, domain.ErrPromptInterrupted} {
		if errors.Is(err, sentinel) {
			return err
		}
	}
	return fmt.Errorf("Could not connect to %s: %w", h.Name(), err)
}
