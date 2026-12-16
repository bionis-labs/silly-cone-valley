//go:build !android

package mobile

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	token   = "TOKEN-xyz"
	pageURL = "http://127.0.0.1:41000/mobile.html#t=" + token
)

type fakeConnector struct {
	hosts      []domain.SavedHost
	listErr    error
	connectErr error
	vault      *FakeVault
	events     *[]string
}

func (f *fakeConnector) List(context.Context) ([]domain.SavedHost, error) {
	return append([]domain.SavedHost(nil), f.hosts...), f.listErr
}

func (f *fakeConnector) AddHost(_ context.Context, name, host string, port int, user string) (domain.SavedHost, error) {
	added, err := domain.ParseSavedHost(name, host, port, user, 41000+len(f.hosts))
	if err != nil {
		return domain.SavedHost{}, err
	}
	f.hosts = append(f.hosts, added)
	return added, nil
}

func (f *fakeConnector) RemoveHost(context.Context, domain.HostID) error { return nil }

func (f *fakeConnector) Connect(context.Context, domain.HostID) (string, error) {
	*f.events = append(*f.events, "connect")
	if f.connectErr != nil {
		return "", f.connectErr
	}
	return pageURL, nil
}

func (f *fakeConnector) PairingKey(ctx context.Context) (string, error) {
	return f.vault.PublicKeyLine(ctx)
}

func (f *fakeConnector) PairAgain(ctx context.Context) error { return f.vault.Reset(ctx) }

func (f *fakeConnector) DisconnectAll() { *f.events = append(*f.events, "down all") }

type fakeNavigator struct {
	err    error
	calls  []string
	bridge []bool
	events *[]string
}

func (n *fakeNavigator) Navigate(url string, bridges bool) error {
	*n.events = append(*n.events, "navigate")
	n.calls = append(n.calls, url)
	n.bridge = append(n.bridge, bridges)
	return n.err
}

type world struct {
	connector *fakeConnector
	nav       *fakeNavigator
	vault     *FakeVault
	events    *[]string
	service   *Service
}

func newWorld() world {
	events := &[]string{}
	vault := NewFakeVault()
	connector := &fakeConnector{vault: vault, events: events}
	nav := &fakeNavigator{events: events}
	return world{connector: connector, nav: nav, vault: vault, events: events, service: NewService(connector, nav, vault)}
}

func (w world) add(t *testing.T, name, host string) HostView {
	t.Helper()
	view, err := w.service.AddHost(name, host, 22, "alex")
	require.NoError(t, err)
	return view
}

func TestService_ConnectNavigatesWithoutBridgesOnceAndOnlyAfterTheConnectorAnswered(t *testing.T) {
	w := newWorld()
	home := w.add(t, "Home Mac", "home.example")

	require.NoError(t, w.service.Connect(home.ID))

	require.Equal(t, []string{pageURL}, w.nav.calls)
	require.Equal(t, []bool{false}, w.nav.bridge)
	require.Equal(t, []string{"connect", "navigate"}, *w.events)
}

func TestService_AConnectorRefusalNavigatesNowhereAndKeepsItsSentence(t *testing.T) {
	w := newWorld()
	home := w.add(t, "Home Mac", "home.example")
	w.connector.connectErr = domain.ErrUserCancelled

	err := w.service.Connect(home.ID)

	require.ErrorIs(t, err, domain.ErrUserCancelled)
	require.Empty(t, w.nav.calls)
}

func TestService_ANavigationFailureIsAPlainSentenceWithoutTheAddress(t *testing.T) {
	w := newWorld()
	home := w.add(t, "Home Mac", "home.example")
	w.nav.err = fmt.Errorf("loadUrl %s: boom", pageURL)

	err := w.service.Connect(home.ID)

	require.EqualError(t, err, "The app could not open the Mac's page.")
	require.NotContains(t, err.Error(), token)
	require.NotContains(t, err.Error(), "127.0.0.1")
}

func TestService_NoResultOrErrorTheCallerSeesCarriesTheAddressTheTokenOrAKey(t *testing.T) {
	w := newWorld()
	home := w.add(t, "Home Mac", "home.example")
	line, err := w.service.PairingKey()
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(line, "ecdsa-sha2-nistp256 "))

	w.nav.err = errors.New(pageURL)
	var seen []string
	seen = append(seen, fmt.Sprintf("%+v", home), fmt.Sprintf("%+v", w.service.Hosts()), fmt.Sprintf("%+v", w.service.KeyInvalidated()))
	seen = append(seen, w.service.Connect(home.ID).Error())
	_, err = w.service.AddHost("Bad", "-oProxyCommand=x", 22, "alex")
	seen = append(seen, err.Error())

	secret := w.vault.key.D.Text(16)
	for _, text := range seen {
		require.NotContains(t, text, token)
		require.NotContains(t, text, "127.0.0.1")
		require.NotContains(t, text, secret)
	}
}

func TestService_HostsShowAPinOnlyOnceTheHostKeyIsSaved(t *testing.T) {
	w := newWorld()
	w.add(t, "Home Mac", "home.example")
	require.False(t, w.service.Hosts()[0].Pinned)

	w.connector.hosts[0] = w.connector.hosts[0].WithHostKey("ecdsa-sha2-nistp256 SHA256:abc")

	views := w.service.Hosts()
	require.Len(t, views, 1)
	require.True(t, views[0].Pinned)
	require.Equal(t, HostView{ID: w.connector.hosts[0].ID().String(), Name: "Home Mac", Address: "home.example:22", User: "alex", Pinned: true}, views[0])
}

func TestService_AListFailureShowsAnEmptyListNotAnError(t *testing.T) {
	w := newWorld()
	w.connector.listErr = errors.New("disk")
	require.Empty(t, w.service.Hosts())
	require.NotNil(t, w.service.Hosts())
}

func TestService_PairAgainAfterAnInvalidatedKeyMakesANewKeyAndKeepsTheHosts(t *testing.T) {
	w := newWorld()
	w.add(t, "Home Mac", "home.example")
	before, err := w.service.PairingKey()
	require.NoError(t, err)
	w.vault.SetMode(FakeInvalidates)
	require.True(t, w.service.KeyInvalidated())

	require.NoError(t, w.service.PairAgain())

	require.False(t, w.service.KeyInvalidated())
	after, err := w.service.PairingKey()
	require.NoError(t, err)
	require.NotEqual(t, before, after)
	require.Len(t, w.service.Hosts(), 1)
}

func TestService_RemoveGoesToTheConnector(t *testing.T) {
	w := newWorld()
	home := w.add(t, "Home Mac", "home.example")
	require.NoError(t, w.service.RemoveHost(home.ID))
}

func TestService_ShutdownBringsEveryTunnelDownAndCancelsTheContextOfLaterCalls(t *testing.T) {
	w := newWorld()
	require.NoError(t, w.service.ServiceShutdown())
	require.Equal(t, []string{"down all"}, *w.events)
	require.ErrorIs(t, w.service.lifetime.Err(), context.Canceled)
	require.Equal(t, errShuttingDown, context.Cause(w.service.lifetime))
}
