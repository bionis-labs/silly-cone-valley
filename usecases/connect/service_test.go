package connect_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/connect"
)

const (
	blob     = "AAAAE2VjZHNhLXNoYTItbmlzdHAyNTYAAAAIbmlzdHAyNTYAAABBBEPGh9H9fhA37NaHq5yFzjMhA6dYWmevWIT/D2oL1Xjz+YYREQ0xmDF3YT4gZ2LNaWgquYYea8jrM4l6b0BrSS4="
	keyLine  = "ecdsa-sha2-nistp256 " + blob + " scv-phone"
	pin      = "ssh-ed25519 SHA256:abcdef"
	pageURL  = "http://127.0.0.1:41000/"
	firstTry = 41000
)

type fakeHosts struct {
	mu      sync.Mutex
	hosts   []domain.SavedHost
	saveErr error
	keepErr error
	events  *[]string
}

func (f *fakeHosts) List(context.Context) ([]domain.SavedHost, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]domain.SavedHost(nil), f.hosts...), nil
}

func (f *fakeHosts) Save(_ context.Context, h domain.SavedHost) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.saveErr != nil {
		return f.saveErr
	}
	for i, existing := range f.hosts {
		if existing.ID() == h.ID() {
			f.hosts[i] = h
			return nil
		}
	}
	f.hosts = append(f.hosts, h)
	return nil
}

func (f *fakeHosts) KeepOrSetPin(_ context.Context, id domain.HostID, offered []string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.keepErr != nil {
		return false, f.keepErr
	}
	for i, h := range f.hosts {
		if h.ID() == id {
			kept, replaced := domain.PairPinKept(h.HostKey(), offered)
			f.hosts[i] = h.WithHostKey(kept)
			return replaced, nil
		}
	}
	return false, domain.NotFound("saved host", id)
}

func (f *fakeHosts) Remove(_ context.Context, id domain.HostID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.events != nil {
		*f.events = append(*f.events, "remove")
	}
	kept := f.hosts[:0:0]
	for _, h := range f.hosts {
		if h.ID() != id {
			kept = append(kept, h)
		}
	}
	f.hosts = kept
	return nil
}

type fakeLink struct {
	upCalls []domain.SavedHost
	err     error
	events  *[]string
}

func (f *fakeLink) Up(_ context.Context, h domain.SavedHost) (string, error) {
	f.upCalls = append(f.upCalls, h)
	return pageURL, f.err
}

func (f *fakeLink) Down(id domain.HostID) { *f.events = append(*f.events, "down "+id.String()) }

func (f *fakeLink) DownAll() { *f.events = append(*f.events, "down all") }

type fakeVault struct {
	key      string
	keyErr   error
	resetErr error
	events   *[]string
}

func (f *fakeVault) PublicKey(context.Context) (string, error) { return f.key, f.keyErr }

func (f *fakeVault) Reset(_ context.Context, window domain.KeyWindow) error {
	*f.events = append(*f.events, fmt.Sprintf("vault reset %ds", window.Seconds()))
	return f.resetErr
}

type world struct {
	hosts  *fakeHosts
	link   *fakeLink
	vault  *fakeVault
	pairer *fakePairer
	events *[]string
	svc    *connect.Service
}

func newWorld() world {
	events := &[]string{}
	w := world{hosts: &fakeHosts{events: events}, link: &fakeLink{events: events}, vault: &fakeVault{key: keyLine, events: events}, pairer: newFakePairer(), events: events}
	w.svc = connect.New(w.hosts, w.link, w.vault, w.pairer)
	return w
}

func (w world) add(t *testing.T, name, host string) domain.SavedHost {
	t.Helper()
	saved, err := w.svc.AddHost(t.Context(), name, host, 22, "alex")
	require.NoError(t, err)
	return saved
}

func TestAddHost_TwoHostsGetTwoPortsFromFortyOneThousandAndKeepThemAfterAReload(t *testing.T) {
	w := newWorld()
	first := w.add(t, "Home Mac", "home.example")
	second := w.add(t, "Office Mac", "office.example")
	require.Equal(t, firstTry, first.ProxyPort())
	require.Equal(t, firstTry+1, second.ProxyPort())

	reloaded := connect.New(w.hosts, w.link, w.vault, w.pairer)
	third, err := reloaded.AddHost(t.Context(), "Lab Mac", "lab.example", 22, "alex")
	require.NoError(t, err)
	require.Equal(t, firstTry+2, third.ProxyPort())
	listed, err := w.hosts.List(t.Context())
	require.NoError(t, err)
	ports := map[domain.HostID]int{}
	for _, h := range listed {
		ports[h.ID()] = h.ProxyPort()
	}
	require.Equal(t, map[domain.HostID]int{first.ID(): firstTry, second.ID(): firstTry + 1, third.ID(): firstTry + 2}, ports)
}

func TestAddHost_ARemovedHostsPortMayBeReusedLater(t *testing.T) {
	w := newWorld()
	first := w.add(t, "Home Mac", "home.example")
	w.add(t, "Office Mac", "office.example")
	require.NoError(t, w.svc.RemoveHost(t.Context(), first.ID()))
	again := w.add(t, "Lab Mac", "lab.example")
	require.Equal(t, firstTry, again.ProxyPort())
}

func TestAddHost_RefusesWhatTheDomainRefuses(t *testing.T) {
	w := newWorld()
	_, err := w.svc.AddHost(t.Context(), "Home Mac", "-oProxyCommand=x", 22, "alex")
	require.ErrorIs(t, err, domain.ErrInvalid)
	_, err = w.svc.AddHost(t.Context(), "Home Mac", "home.example", 22, "-V")
	require.ErrorIs(t, err, domain.ErrInvalid)
	require.Empty(t, w.hosts.hosts)
}

func TestAddHost_RefusesTheSameUserHostAndPortTwice(t *testing.T) {
	w := newWorld()
	w.add(t, "Home Mac", "home.example")
	_, err := w.svc.AddHost(t.Context(), "Other name", "HOME.example", 22, "alex")
	require.ErrorIs(t, err, domain.ErrConflict)
	require.Len(t, w.hosts.hosts, 1)
	other, err := w.svc.AddHost(t.Context(), "Other port", "home.example", 2222, "alex")
	require.NoError(t, err)
	require.Equal(t, firstTry+1, other.ProxyPort())
}

func TestAddHost_WhenNoProxyPortIsFreeItSaysSoAndSavesNothing(t *testing.T) {
	w := newWorld()
	for p := 41000; p <= 65535; p++ {
		w.hosts.hosts = append(w.hosts.hosts, domain.RestoreSavedHost("h", fmt.Sprintf("h%d.example", p), 22, "alex", p, ""))
	}
	before := len(w.hosts.hosts)
	_, err := w.svc.AddHost(t.Context(), "Home Mac", "home.example", 22, "alex")
	require.Error(t, err)
	require.Len(t, w.hosts.hosts, before)
}

func TestAddHost_ASaveErrorIsReturned(t *testing.T) {
	w := newWorld()
	w.hosts.saveErr = errors.New("disk full")
	_, err := w.svc.AddHost(t.Context(), "Home Mac", "home.example", 22, "alex")
	require.ErrorContains(t, err, "disk full")
}

func TestAddHost_TwentyConcurrentAddsNeverShareAPort(t *testing.T) {
	w := newWorld()
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Go(func() {
			_, err := w.svc.AddHost(t.Context(), fmt.Sprintf("Mac %d", i), fmt.Sprintf("mac%d.example", i), 22, "alex")
			require.NoError(t, err)
		})
	}
	wg.Wait()
	seen := map[int]bool{}
	for _, h := range w.hosts.hosts {
		require.False(t, seen[h.ProxyPort()])
		seen[h.ProxyPort()] = true
	}
	require.Len(t, seen, 20)
}

func TestConnect_ReturnsThePageAddressOfTheLink(t *testing.T) {
	w := newWorld()
	saved := w.add(t, "Home Mac", "home.example")
	url, err := w.svc.Connect(t.Context(), saved.ID())
	require.NoError(t, err)
	require.Equal(t, pageURL, url)
	require.Equal(t, []domain.SavedHost{saved}, w.link.upCalls)
}

func TestConnect_AnUnknownHostIsRefusedWithoutDialling(t *testing.T) {
	w := newWorld()
	_, err := w.svc.Connect(t.Context(), "nope")
	require.ErrorIs(t, err, domain.ErrNotFound)
	require.Empty(t, w.link.upCalls)
}

func TestConnect_PassesTheSevenSentinelsUnchanged(t *testing.T) {
	for _, sentinel := range []error{domain.ErrUserCancelled, domain.ErrHostKeyChanged, domain.ErrKeyNotAuthorized, domain.ErrEngineNotRunning, domain.ErrKeyInvalidated, domain.ErrPromptTimedOut, domain.ErrPromptInterrupted} {
		w := newWorld()
		saved := w.add(t, "Home Mac", "home.example")
		w.link.err = fmt.Errorf("dial: %w", sentinel)
		_, err := w.svc.Connect(t.Context(), saved.ID())
		require.ErrorIs(t, err, sentinel)
		require.Equal(t, w.link.err, err)
	}
}

func TestConnect_WrapsAnyOtherLinkErrorWithTheHostsName(t *testing.T) {
	w := newWorld()
	saved := w.add(t, "Home Mac", "home.example")
	cause := errors.New("connection refused")
	w.link.err = cause
	_, err := w.svc.Connect(t.Context(), saved.ID())
	require.EqualError(t, err, "Could not connect to Home Mac: connection refused")
	require.ErrorIs(t, err, cause)
}

func TestConnect_ChecksTheStoredHostAgainBeforeAnyDial(t *testing.T) {
	for _, c := range []struct{ name, host, user string }{
		{"flag-like host", "-oProxyCommand=x", "alex"},
		{"flag-like user", "home.example", "-V"},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld()
			edited := domain.RestoreSavedHost("Home Mac", c.host, 22, c.user, firstTry, "")
			w.hosts.hosts = []domain.SavedHost{edited}
			_, err := w.svc.Connect(t.Context(), edited.ID())
			require.ErrorIs(t, err, domain.ErrInvalid)
			require.Empty(t, w.link.upCalls)
		})
	}
}

func TestDisconnectAll_GoesToTheLink(t *testing.T) {
	w := newWorld()
	w.svc.DisconnectAll()
	require.Equal(t, []string{"down all"}, *w.events)
}

func TestRemoveHost_BringsTheLinkDownBeforeForgettingTheHost(t *testing.T) {
	w := newWorld()
	saved := w.add(t, "Home Mac", "home.example")
	require.NoError(t, w.svc.RemoveHost(t.Context(), saved.ID()))
	require.Equal(t, []string{"down " + saved.ID().String(), "remove"}, *w.events)
	require.Empty(t, w.hosts.hosts)
}

func TestPinnedKeyAndPin_FirstUseSavesThePinOnTheHost(t *testing.T) {
	w := newWorld()
	saved := w.add(t, "Home Mac", "home.example")
	key, ok := w.svc.PinnedKey(t.Context(), saved.ID())
	require.False(t, ok)
	require.Empty(t, key)

	require.NoError(t, w.svc.Pin(t.Context(), saved.ID(), pin))
	key, ok = w.svc.PinnedKey(t.Context(), saved.ID())
	require.True(t, ok)
	require.Equal(t, pin, key)
	require.Equal(t, saved.ProxyPort(), w.hosts.hosts[0].ProxyPort())

	require.NoError(t, w.svc.Pin(t.Context(), saved.ID(), pin))
}

func TestPin_RefusesAnEmptyPinAnUnknownHostAndADifferentPinOverAnExistingOne(t *testing.T) {
	w := newWorld()
	saved := w.add(t, "Home Mac", "home.example")
	require.ErrorIs(t, w.svc.Pin(t.Context(), saved.ID(), ""), domain.ErrInvalid)
	require.ErrorIs(t, w.svc.Pin(t.Context(), "nope", pin), domain.ErrNotFound)
	require.NoError(t, w.svc.Pin(t.Context(), saved.ID(), pin))
	require.ErrorIs(t, w.svc.Pin(t.Context(), saved.ID(), "ssh-ed25519 SHA256:other"), domain.ErrHostKeyChanged)
	key, _ := w.svc.PinnedKey(t.Context(), saved.ID())
	require.Equal(t, pin, key)
}

func TestPinnedKey_OfAnUnknownHostIsNothing(t *testing.T) {
	key, ok := newWorld().svc.PinnedKey(t.Context(), "nope")
	require.False(t, ok)
	require.Empty(t, key)
}

func TestPairingKey_ReturnsAnScvPhoneP256Line(t *testing.T) {
	w := newWorld()
	line, err := w.svc.PairingKey(t.Context())
	require.NoError(t, err)
	require.Equal(t, keyLine, line)
}

func TestPairingKey_RefusesAnythingElse(t *testing.T) {
	for name, line := range map[string]string{
		"another comment": "ecdsa-sha2-nistp256 " + blob + " alex-phone",
		"no comment":      "ecdsa-sha2-nistp256 " + blob,
		"another type":    "ssh-ed25519 AAAA scv-phone",
		"injected option": `command="x" ecdsa-sha2-nistp256 ` + blob + " scv-phone",
		"two lines":       keyLine + "\n" + keyLine,
		"empty":           "",
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			w.vault.key = line
			got, err := w.svc.PairingKey(t.Context())
			require.Error(t, err)
			require.Empty(t, got)
		})
	}
}

func TestPairingKey_ReturnsTheVaultsError(t *testing.T) {
	w := newWorld()
	w.vault.keyErr = errors.New("keychain locked")
	_, err := w.svc.PairingKey(t.Context())
	require.ErrorContains(t, err, "keychain locked")
}

func TestPairAgain_BringsEveryLinkDownThenResetsTheVaultAndKeepsTheHosts(t *testing.T) {
	w := newWorld()
	first := w.add(t, "Home Mac", "home.example")
	w.add(t, "Office Mac", "office.example")
	require.NoError(t, w.svc.Pin(t.Context(), first.ID(), pin))
	*w.events = nil

	require.NoError(t, w.svc.PairAgain(t.Context(), domain.KeyWindowDay))
	require.Equal(t, []string{"down all", "vault reset 86400s"}, *w.events)
	require.Len(t, w.hosts.hosts, 2)
	key, ok := w.svc.PinnedKey(t.Context(), first.ID())
	require.True(t, ok)
	require.Equal(t, pin, key)
}

func TestPairAgain_ReturnsTheVaultsErrorAndKeepsTheHosts(t *testing.T) {
	w := newWorld()
	w.add(t, "Home Mac", "home.example")
	w.vault.resetErr = errors.New("keychain locked")
	err := w.svc.PairAgain(t.Context(), domain.DefaultKeyWindow)
	require.ErrorContains(t, err, "keychain locked")
	require.Len(t, w.hosts.hosts, 1)
}
