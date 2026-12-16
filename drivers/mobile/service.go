package mobile

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const connectLimit = 2 * time.Minute

var errShuttingDown = errors.New("The app is closing.")

var errNavigate = errors.New("The app could not open the Mac's page.")

type Connector interface {
	List(ctx context.Context) ([]domain.SavedHost, error)
	AddHost(ctx context.Context, name, host string, port int, user string) (domain.SavedHost, error)
	RemoveHost(ctx context.Context, id domain.HostID) error
	Connect(ctx context.Context, id domain.HostID) (string, error)
	PairingKey(ctx context.Context) (string, error)
	PairAgain(ctx context.Context) error
	DisconnectAll()
}

type HostView struct {
	ID      string
	Name    string
	Address string
	User    string
	Pinned  bool
}

type Service struct {
	connector Connector
	nav       Navigator
	vault     Vault
	lifetime  context.Context
	stop      context.CancelCauseFunc
}

func NewService(connector Connector, nav Navigator, vault Vault) *Service {
	lifetime, stop := context.WithCancelCause(context.Background())
	return &Service{connector: connector, nav: nav, vault: vault, lifetime: lifetime, stop: stop}
}

func (s *Service) ServiceShutdown() error {
	s.stop(errShuttingDown)
	s.connector.DisconnectAll()
	return nil
}

func (s *Service) Hosts() []HostView {
	saved, err := s.connector.List(s.lifetime)
	if err != nil {
		slog.Warn("mobile: the saved hosts could not be listed", "error", err)
		return []HostView{}
	}
	views := make([]HostView, 0, len(saved))
	for _, h := range saved {
		views = append(views, viewOf(h))
	}
	return views
}

func (s *Service) AddHost(name, host string, port int, user string) (HostView, error) {
	added, err := s.connector.AddHost(s.lifetime, name, host, port, user)
	if err != nil {
		return HostView{}, err
	}
	return viewOf(added), nil
}

func (s *Service) RemoveHost(id string) error {
	return s.connector.RemoveHost(s.lifetime, domain.HostID(id))
}

func (s *Service) PairingKey() (string, error) { return s.connector.PairingKey(s.lifetime) }

func (s *Service) PairAgain() error {
	ctx, cancel := context.WithTimeout(s.lifetime, connectLimit)
	defer cancel()
	return s.connector.PairAgain(ctx)
}

func (s *Service) Connect(id string) error {
	ctx, cancel := context.WithTimeout(s.lifetime, connectLimit)
	defer cancel()
	pageURL, err := s.connector.Connect(ctx, domain.HostID(id))
	if err != nil {
		return err
	}
	if s.nav.Navigate(pageURL, false) != nil {
		return errNavigate
	}
	return nil
}

func (s *Service) KeyInvalidated() bool { return s.vault.Invalidated(s.lifetime) }

func viewOf(h domain.SavedHost) HostView {
	return HostView{ID: h.ID().String(), Name: h.Name(), Address: h.Address(), User: h.User(), Pinned: h.HostKey() != ""}
}
