package mobile

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	connectLimit   = 2 * time.Minute
	pairBeginLimit = 30 * time.Second
)

var errShuttingDown = errors.New("The app is closing.")

const pairKeyReplaced = "This Mac's saved host key was replaced with the one it showed."

var pairStatusSentences = map[domain.PairStatus]string{
	domain.PairAdded:    "Added. Tap Connect.",
	domain.PairAlready:  "This phone was already added. Tap Connect.",
	domain.PairDeclined: "Your Mac declined this phone. Nothing was added.",
	domain.PairFailed:   "The Mac could not add this phone's key. Try pairing again.",
	domain.PairExpired:  "The pairing window on the Mac ended before it added this phone. Pair again.",
	domain.PairNoAnswer: "The Mac did not answer, so this phone may not be added yet. Try pairing again.",
	domain.PairNoMatch:  "Nothing was added. Pairing stopped.",
}

var errNavigate = errors.New("The app could not open the Mac's page.")

type Connector interface {
	List(ctx context.Context) ([]domain.SavedHost, error)
	AddHost(ctx context.Context, name, host string, port int, user string) (domain.SavedHost, error)
	RemoveHost(ctx context.Context, id domain.HostID) error
	Connect(ctx context.Context, id domain.HostID) (string, error)
	PairAgain(ctx context.Context) error
	PairBegin(ctx context.Context, id domain.HostID) (string, error)
	PairFinish(ctx context.Context, match bool) (domain.PairOutcome, error)
	PairCancel()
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
	keeper    *Keeper
	lifetime  context.Context
	stop      context.CancelCauseFunc
}

func NewService(connector Connector, nav Navigator, vault Vault, keeper *Keeper) *Service {
	lifetime, stop := context.WithCancelCause(context.Background())
	return &Service{connector: connector, nav: nav, vault: vault, keeper: keeper, lifetime: lifetime, stop: stop}
}

func (s *Service) ServiceShutdown() error {
	s.stop(errShuttingDown)
	s.keeper.Closed()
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
	s.keeper.Closed()
	return s.connector.RemoveHost(s.lifetime, domain.HostID(id))
}

func (s *Service) PairAgain() error {
	s.keeper.Closed()
	ctx, cancel := context.WithTimeout(s.lifetime, connectLimit)
	defer cancel()
	return s.connector.PairAgain(ctx)
}

func (s *Service) PairBegin(id string) (string, error) {
	ctx, cancel := context.WithTimeout(s.lifetime, pairBeginLimit)
	defer cancel()
	return s.connector.PairBegin(ctx, domain.HostID(id))
}

func (s *Service) PairFinish(match bool) (string, error) {
	outcome, err := s.connector.PairFinish(s.lifetime, match)
	if err != nil {
		return "", err
	}
	return pairSentence(outcome), nil
}

func (s *Service) PairCancel() { s.connector.PairCancel() }

func (s *Service) Connect(id string) error {
	ctx, cancel := context.WithTimeout(s.lifetime, connectLimit)
	defer cancel()
	pageURL, err := s.connector.Connect(ctx, domain.HostID(id))
	if err != nil {
		return err
	}
	name := s.offerRemotes(id)
	if s.nav.Navigate(pageURL, false) != nil {
		return errNavigate
	}
	s.keeper.Opened(domain.HostID(id), name, pageURL)
	return nil
}

func (s *Service) offerRemotes(current string) string {
	saved, err := s.connector.List(s.lifetime)
	if err != nil {
		slog.Warn("mobile: the remotes for the quick switch could not be listed", "error", err)
		return ""
	}
	choices := make([]RemoteChoice, 0, len(saved))
	name := ""
	for _, h := range saved {
		choices = append(choices, RemoteChoice{ID: h.ID().String(), Name: h.Name()})
		if h.ID().String() == current {
			name = h.Name()
		}
	}
	if err := s.nav.Remotes(choices, current); err != nil {
		slog.Warn("mobile: the remotes for the quick switch were not handed to the app", "error", err)
	}
	return name
}

func (s *Service) LockWindow() (int, error) {
	window, err := s.vault.LockWindow(s.lifetime)
	if err != nil {
		return 0, err
	}
	return window.Seconds(), nil
}

func (s *Service) SetLockWindow(seconds int) error {
	window, err := domain.ParseLockWindow(seconds)
	if err != nil {
		return err
	}
	return s.vault.SetLockWindow(s.lifetime, window)
}

func pairSentence(outcome domain.PairOutcome) string {
	sentence := pairStatusSentences[outcome.Status]
	if outcome.PinReplaced {
		sentence += " " + pairKeyReplaced
	}
	return sentence
}

func viewOf(h domain.SavedHost) HostView {
	return HostView{ID: h.ID().String(), Name: h.Name(), Address: h.Address(), User: h.User(), Pinned: h.HostKey() != ""}
}
