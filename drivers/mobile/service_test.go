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
	hosts         []domain.SavedHost
	listErr       error
	connectErr    error
	pairCode      string
	pairBeginErr  error
	pairOutcome   domain.PairOutcome
	pairFinishErr error
	vault         *FakeVault
	events        *[]string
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

func (f *fakeConnector) PairAgain(ctx context.Context) error {
	return f.vault.Reset(ctx)
}

func (f *fakeConnector) PairBegin(_ context.Context, id domain.HostID) (string, error) {
	*f.events = append(*f.events, "pair begin "+id.String())
	return f.pairCode, f.pairBeginErr
}

func (f *fakeConnector) PairFinish(_ context.Context, match bool) (domain.PairOutcome, error) {
	*f.events = append(*f.events, fmt.Sprintf("pair finish %t", match))
	return f.pairOutcome, f.pairFinishErr
}

func (f *fakeConnector) PairCancel() { *f.events = append(*f.events, "pair cancel") }

func (f *fakeConnector) DisconnectAll() { *f.events = append(*f.events, "down all") }

type fakeNavigator struct {
	err     error
	calls   []string
	bridge  []bool
	events  *[]string
	offered [][]RemoteChoice
	current []string
}

func (n *fakeNavigator) Remotes(choices []RemoteChoice, current string) error {
	*n.events = append(*n.events, "remotes")
	n.offered = append(n.offered, choices)
	n.current = append(n.current, current)
	return nil
}

func (n *fakeNavigator) Reconnecting(string) error { return nil }

func (n *fakeNavigator) Reconnected() error { return nil }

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
	keeper := NewKeeper(context.Background(), connector, nav, startPage)
	return world{connector: connector, nav: nav, vault: vault, events: events, service: NewService(connector, nav, vault, keeper)}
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
	require.Equal(t, []string{"connect", "remotes", "navigate"}, *w.events)
}

func TestService_ConnectHandsTheAppEverySavedRemoteAndWhichOneIsOpen(t *testing.T) {
	w := newWorld()
	home := w.add(t, "Home Mac", "home.example")
	work := w.add(t, "Work Mac", "work.example")

	require.NoError(t, w.service.Connect(work.ID))

	require.Equal(t, [][]RemoteChoice{{{ID: home.ID, Name: "Home Mac"}, {ID: work.ID, Name: "Work Mac"}}}, w.nav.offered)
	require.Equal(t, []string{work.ID}, w.nav.current)
}

func TestService_AConnectorRefusalHandsTheAppNoRemotes(t *testing.T) {
	w := newWorld()
	home := w.add(t, "Home Mac", "home.example")
	w.connector.connectErr = domain.ErrEngineNotRunning

	require.Error(t, w.service.Connect(home.ID))

	require.Empty(t, w.nav.offered)
}

func TestService_AConnectorRefusalNavigatesNowhereAndKeepsItsSentence(t *testing.T) {
	w := newWorld()
	home := w.add(t, "Home Mac", "home.example")
	w.connector.connectErr = domain.ErrEngineNotRunning

	err := w.service.Connect(home.ID)

	require.ErrorIs(t, err, domain.ErrEngineNotRunning)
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
	line, err := w.vault.PublicKeyLine(t.Context())
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(line, "ecdsa-sha2-nistp256 "))

	w.nav.err = errors.New(pageURL)
	var seen []string
	seen = append(seen, fmt.Sprintf("%+v", home), fmt.Sprintf("%+v", w.service.Hosts()))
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

func TestService_PairAgainMakesANewKeyWithoutAWindowAndKeepsTheHostsAndTheLockWindow(t *testing.T) {
	w := newWorld()
	w.add(t, "Home Mac", "home.example")
	require.NoError(t, w.service.SetLockWindow(3600))
	before, err := w.vault.PublicKeyLine(t.Context())
	require.NoError(t, err)

	require.NoError(t, w.service.PairAgain())

	after, err := w.vault.PublicKeyLine(t.Context())
	require.NoError(t, err)
	require.NotEqual(t, before, after)
	require.Len(t, w.service.Hosts(), 1)
	seconds, err := w.service.LockWindow()
	require.NoError(t, err)
	require.Equal(t, 3600, seconds)
}

func TestService_TheLockWindowStartsAtEightHoursAndTheChosenOneIsKeptWithoutANewKey(t *testing.T) {
	w := newWorld()
	seconds, err := w.service.LockWindow()
	require.NoError(t, err)
	require.Equal(t, 8*3600, seconds)
	before, err := w.vault.PublicKeyLine(t.Context())
	require.NoError(t, err)

	for _, chosen := range []int{0, 3600, 24 * 3600, 7 * 24 * 3600} {
		require.NoError(t, w.service.SetLockWindow(chosen))
		seconds, err = w.service.LockWindow()
		require.NoError(t, err)
		require.Equal(t, chosen, seconds)
	}

	after, err := w.vault.PublicKeyLine(t.Context())
	require.NoError(t, err)
	require.Equal(t, before, after)
}

func TestService_AnUnknownLockWindowIsRefusedAndChangesNothing(t *testing.T) {
	w := newWorld()

	err := w.service.SetLockWindow(90)

	require.ErrorIs(t, err, domain.ErrInvalid)
	seconds, err := w.service.LockWindow()
	require.NoError(t, err)
	require.Equal(t, 8*3600, seconds)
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

func TestService_PairBeginGivesTheNumberOfTheNamedHost(t *testing.T) {
	w := newWorld()
	home := w.add(t, "Home Mac", "home.example")
	w.connector.pairCode = "482913"

	code, err := w.service.PairBegin(home.ID)

	require.NoError(t, err)
	require.Equal(t, "482913", code)
	require.Equal(t, []string{"pair begin " + home.ID}, *w.events)
}

func TestService_PairBeginKeepsTheConnectorsSentence(t *testing.T) {
	w := newWorld()
	w.connector.pairBeginErr = errors.New("Another device is pairing with this Mac.")

	_, err := w.service.PairBegin("aa11")

	require.EqualError(t, err, "Another device is pairing with this Mac.")
}

func TestService_PairFinishSaysOneSentenceForEveryOutcome(t *testing.T) {
	for name, c := range map[string]struct {
		outcome domain.PairOutcome
		want    string
	}{
		"added":            {domain.PairOutcome{Status: domain.PairAdded}, "Added. Tap Connect."},
		"added, key moved": {domain.PairOutcome{Status: domain.PairAdded, PinReplaced: true}, "Added. Tap Connect. This Mac's saved host key was replaced with the one it showed."},
		"already":          {domain.PairOutcome{Status: domain.PairAlready}, "This phone was already added. Tap Connect."},
		"declined":         {domain.PairOutcome{Status: domain.PairDeclined}, "Your Mac declined this phone. Nothing was added."},
		"failed":           {domain.PairOutcome{Status: domain.PairFailed}, "The Mac could not add this phone's key. Try pairing again."},
		"expired":          {domain.PairOutcome{Status: domain.PairExpired}, "The pairing window on the Mac ended before it added this phone. Pair again."},
		"no answer":        {domain.PairOutcome{Status: domain.PairNoAnswer}, "The Mac did not answer, so this phone may not be added yet. Try pairing again."},
		"no answer, moved": {domain.PairOutcome{Status: domain.PairNoAnswer, PinReplaced: true}, "The Mac did not answer, so this phone may not be added yet. Try pairing again. This Mac's saved host key was replaced with the one it showed."},
		"no match":         {domain.PairOutcome{Status: domain.PairNoMatch}, "Nothing was added. Pairing stopped."},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			w.connector.pairOutcome = c.outcome

			sentence, err := w.service.PairFinish(true)

			require.NoError(t, err)
			require.Equal(t, c.want, sentence)
		})
	}
}

func TestService_PairFinishPassesTheAnswerAndAnErrorSentence(t *testing.T) {
	w := newWorld()
	w.connector.pairFinishErr = errors.New("No pairing is waiting for your answer.")

	sentence, err := w.service.PairFinish(false)

	require.EqualError(t, err, "No pairing is waiting for your answer.")
	require.Empty(t, sentence)
	require.Equal(t, []string{"pair finish false"}, *w.events)
}

func TestService_PairCancelAndShutdownEndAnOpenPairing(t *testing.T) {
	w := newWorld()
	w.service.PairCancel()
	require.NoError(t, w.service.ServiceShutdown())
	require.Equal(t, []string{"pair cancel", "down all"}, *w.events)
}

func TestService_AConnectedHostIsReconnectedAfterADropAndAClosedOneIsNot(t *testing.T) {
	w := newWorld()
	home := w.add(t, "Home Mac", "home.example")
	require.NoError(t, w.service.Connect(home.ID))
	*w.events = nil

	w.service.keeper.Dropped(domain.HostID(home.ID))
	w.service.keeper.running.Wait()
	require.Equal(t, []string{"connect"}, *w.events)

	require.NoError(t, w.service.RemoveHost(home.ID))
	*w.events = nil
	w.service.keeper.Dropped(domain.HostID(home.ID))
	w.service.keeper.running.Wait()
	require.Empty(t, *w.events)
}
