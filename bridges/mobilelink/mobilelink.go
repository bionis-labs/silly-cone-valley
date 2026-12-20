package mobilelink

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"sync"

	"golang.org/x/crypto/ssh"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/mobile"
	"github.com/bionis-labs/silly-cone-valley/drivers/sshtunnel"
	"github.com/bionis-labs/silly-cone-valley/usecases/connect"
)

const mobilePagePath = "/mobile.html"

var errMobileAddress = errors.New("The connection gave an address the app does not understand.")

type PinStore interface {
	PinnedKey(ctx context.Context, id domain.HostID) (string, bool)
	Pin(ctx context.Context, id domain.HostID, pin string) error
}

var (
	_ connect.Link     = (*MobileLink)(nil)
	_ connect.Vault    = pairingVault{}
	_ mobile.Connector = mobileConnector{}
	_ PinStore         = (*connect.Service)(nil)
	_ HostLister       = (*mobile.HostFile)(nil)
)

type HostLister interface {
	List(ctx context.Context) ([]domain.SavedHost, error)
}

type mobileConnector struct {
	*connect.Service
	HostLister
}

func NewMobileConnector(service *connect.Service, hosts HostLister) mobile.Connector {
	return mobileConnector{Service: service, HostLister: hosts}
}

type MobileLink struct {
	vault    mobile.Vault
	pins     PinStore
	onDrop   func(domain.HostID)
	mu       sync.Mutex
	sessions map[domain.HostID]*sshtunnel.Session
}

func NewMobileLink(vault mobile.Vault, pins PinStore, onDrop func(domain.HostID)) *MobileLink {
	return &MobileLink{vault: vault, pins: pins, onDrop: onDrop, sessions: map[domain.HostID]*sshtunnel.Session{}}
}

func NewPairingVault(vault mobile.Vault) connect.Vault { return pairingVault{vault: vault} }

func (l *MobileLink) Up(ctx context.Context, h domain.SavedHost) (string, error) {
	closeAll(l.take(func(id domain.HostID) bool { return id != h.ID() }))
	pageURL, err := l.session(h).Up(ctx)
	if err != nil {
		return "", err
	}
	return mobilePage(pageURL)
}

func (l *MobileLink) Down(id domain.HostID) {
	closeAll(l.take(func(other domain.HostID) bool { return other == id }))
}

func (l *MobileLink) DownAll() {
	closeAll(l.take(func(domain.HostID) bool { return true }))
}

func (l *MobileLink) take(match func(domain.HostID) bool) []*sshtunnel.Session {
	l.mu.Lock()
	defer l.mu.Unlock()
	var taken []*sshtunnel.Session
	for id, session := range l.sessions {
		if match(id) {
			taken = append(taken, session)
			delete(l.sessions, id)
		}
	}
	return taken
}

func closeAll(sessions []*sshtunnel.Session) {
	for _, session := range sessions {
		_ = session.Close()
	}
}

func (l *MobileLink) dropped(id domain.HostID, session *sshtunnel.Session) {
	l.mu.Lock()
	current := l.sessions[id] == session
	l.mu.Unlock()
	if current {
		l.onDrop(id)
	}
}

func (l *MobileLink) session(h domain.SavedHost) *sshtunnel.Session {
	l.mu.Lock()
	defer l.mu.Unlock()
	if session, ok := l.sessions[h.ID()]; ok {
		return session
	}
	session := sshtunnel.NewSession(func(ctx context.Context) (*sshtunnel.Client, error) { return l.dial(ctx, h) }, h.ProxyPort())
	if l.onDrop != nil {
		session.OnDrop(func() { l.dropped(h.ID(), session) })
	}
	l.sessions[h.ID()] = session
	return session
}

func (l *MobileLink) dial(ctx context.Context, h domain.SavedHost) (*sshtunnel.Client, error) {
	if l.vault.Invalidated(ctx) {
		return nil, domain.ErrKeyInvalidated
	}
	signer, err := newVaultSigner(ctx, l.vault, "Connect to "+h.Name())
	if err != nil {
		return nil, err
	}
	return sshtunnel.Dial(ctx, h.Address(), h.User(), signer, &hostPins{ctx: ctx, pins: l.pins, host: h})
}

func mobilePage(sessionURL string) (string, error) {
	u, err := url.Parse(sessionURL)
	if err != nil {
		return "", errMobileAddress
	}
	u.Path = mobilePagePath
	return u.String(), nil
}

type vaultSigner struct {
	vault  mobile.Vault
	reason string
	public ssh.PublicKey
}

func newVaultSigner(ctx context.Context, vault mobile.Vault, reason string) (*vaultSigner, error) {
	line, err := vault.PublicKeyLine(ctx)
	if err != nil {
		return nil, err
	}
	public, _, _, _, err := ssh.ParseAuthorizedKey([]byte(line))
	if err != nil {
		return nil, fmt.Errorf("the phone's key could not be read: %w", err)
	}
	return &vaultSigner{vault: vault, reason: reason, public: public}, nil
}

func (s *vaultSigner) Public() ssh.PublicKey { return s.public }

type signed struct {
	der []byte
	err error
}

func (s *vaultSigner) Sign(ctx context.Context, data []byte) (*ssh.Signature, error) {
	answer := make(chan signed, 1)
	go func() {
		der, err := s.vault.Sign(ctx, data, s.reason)
		answer <- signed{der: der, err: err}
	}()
	select {
	case result := <-answer:
		if result.err != nil {
			return nil, result.err
		}
		return sshtunnel.ECDSASignatureFromDER(s.public, result.der)
	case <-ctx.Done():
		return nil, promptEnd(context.Cause(ctx))
	}
}

func promptEnd(cause error) error {
	switch {
	case errors.Is(cause, domain.ErrUserCancelled):
		return domain.ErrUserCancelled
	case errors.Is(cause, context.DeadlineExceeded):
		return domain.ErrPromptTimedOut
	}
	return cause
}

type hostPins struct {
	ctx  context.Context
	pins PinStore
	host domain.SavedHost
}

func (p *hostPins) Fingerprint(addr string) (string, bool) {
	if addr != p.host.Address() {
		return "", false
	}
	return p.pins.PinnedKey(p.ctx, p.host.ID())
}

func (p *hostPins) Remember(addr, fingerprint string) error {
	if addr != p.host.Address() {
		return fmt.Errorf("%s is not the host this connection was made for", addr)
	}
	err := p.pins.Pin(p.ctx, p.host.ID(), fingerprint)
	if err != nil {
		slog.Warn("mobile: the host key could not be pinned", "host", p.host.ID(), "error", err)
	}
	return err
}

type pairingVault struct{ vault mobile.Vault }

func (v pairingVault) PublicKey(ctx context.Context) (string, error) {
	return v.vault.PublicKeyLine(ctx)
}

func (v pairingVault) Reset(ctx context.Context, window domain.KeyWindow) error {
	return v.vault.Reset(ctx, window)
}
