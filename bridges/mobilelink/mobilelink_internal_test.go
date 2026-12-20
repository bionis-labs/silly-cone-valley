//go:build !android

package mobilelink

import (
	"context"
	"errors"
	"maps"
	"net"
	"slices"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/mobile"
	"github.com/bionis-labs/silly-cone-valley/drivers/sshtunnel"
	"github.com/bionis-labs/silly-cone-valley/usecases/connect"
)

const secretToken = "TOKEN-xyz"

type fakePins struct {
	pinned map[domain.HostID]string
	pinErr error
	saved  []string
}

func (f *fakePins) PinnedKey(_ context.Context, id domain.HostID) (string, bool) {
	pin, ok := f.pinned[id]
	return pin, ok
}

func (f *fakePins) Pin(_ context.Context, id domain.HostID, pin string) error {
	if f.pinErr != nil {
		return f.pinErr
	}
	f.pinned[id] = pin
	f.saved = append(f.saved, pin)
	return nil
}

func mobileHost(t *testing.T) domain.SavedHost {
	t.Helper()
	return namedHost(t, "Home Mac", "home.example")
}

func namedHost(t *testing.T, name, address string) domain.SavedHost {
	t.Helper()
	free, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	port := free.Addr().(*net.TCPAddr).Port
	require.NoError(t, free.Close())
	h, err := domain.ParseSavedHost(name, address, 22, "alex", port)
	require.NoError(t, err)
	return h
}

func TestMobileSigner_ADERSignatureBecomesOneTheSSHVerifierAccepts(t *testing.T) {
	vault := mobile.NewFakeVault()
	signer, err := newVaultSigner(t.Context(), vault)
	require.NoError(t, err)

	signature, err := signer.Sign(t.Context(), []byte("session data"))

	require.NoError(t, err)
	require.NoError(t, signer.Public().Verify([]byte("session data"), signature))
	require.Error(t, signer.Public().Verify([]byte("other data"), signature))
	require.Equal(t, "ecdsa-sha2-nistp256", signer.Public().Type())
}

type failingSignVault struct {
	mobile.Vault
	err error
}

func (v failingSignVault) Sign(context.Context, []byte) ([]byte, error) { return nil, v.err }

func TestMobileSigner_AVaultFailureComesBackUnchanged(t *testing.T) {
	failure := errors.New("The phone's key vault failed: key gone")
	signer, err := newVaultSigner(t.Context(), mobile.NewFakeVault())
	require.NoError(t, err)
	signer.vault = failingSignVault{Vault: signer.vault, err: failure}

	_, err = signer.Sign(t.Context(), []byte("data"))

	require.Equal(t, failure, err)
}

func TestMobileSigner_AVaultThatCannotGiveItsKeyFailsBeforeAnyDial(t *testing.T) {
	_, err := newVaultSigner(t.Context(), brokenVault{})
	require.ErrorContains(t, err, "no key")
}

type brokenVault struct{ mobile.Vault }

func (brokenVault) PublicKeyLine(context.Context) (string, error) { return "", errors.New("no key") }

func TestMobileKnownHosts_TheSavedPinIsReturnedForThisHostOnly(t *testing.T) {
	host := mobileHost(t)
	pins := &fakePins{pinned: map[domain.HostID]string{host.ID(): "ecdsa-sha2-nistp256 SHA256:abc"}}
	known := &hostPins{ctx: t.Context(), pins: pins, host: host}

	pin, ok := known.Fingerprint("home.example:22")
	require.True(t, ok)
	require.Equal(t, "ecdsa-sha2-nistp256 SHA256:abc", pin)
	_, ok = known.Fingerprint("other.example:22")
	require.False(t, ok)
}

func TestMobileKnownHosts_AFirstUsePinIsSavedThroughThePinStore(t *testing.T) {
	host := mobileHost(t)
	pins := &fakePins{pinned: map[domain.HostID]string{}}
	known := &hostPins{ctx: t.Context(), pins: pins, host: host}

	require.NoError(t, known.Remember("home.example:22", "ecdsa-sha2-nistp256 SHA256:abc"))

	require.Equal(t, "ecdsa-sha2-nistp256 SHA256:abc", pins.pinned[host.ID()])
}

func TestMobileKnownHosts_APinThatCannotBeSavedRefusesTheConnection(t *testing.T) {
	host := mobileHost(t)
	pins := &fakePins{pinned: map[domain.HostID]string{}, pinErr: errors.New("disk full")}
	known := &hostPins{ctx: t.Context(), pins: pins, host: host}

	require.ErrorContains(t, known.Remember("home.example:22", "ecdsa-sha2-nistp256 SHA256:abc"), "disk full")
	require.Error(t, known.Remember("other.example:22", "ecdsa-sha2-nistp256 SHA256:abc"))
	require.Empty(t, pins.pinned)
}

func TestMobileLink_TakingDownAnUnknownHostOrEveryHostOfAnEmptyLinkChangesNothing(t *testing.T) {
	link := NewMobileLink(mobile.NewFakeVault(), &fakePins{}, nil)
	link.Down("nope")
	link.DownAll()
	require.Empty(t, link.sessions)
}

func TestMobileLink_ConnectingToAnotherMacClosesTheFirstTunnelAndItsDropIsSilent(t *testing.T) {
	var drops []domain.HostID
	link := NewMobileLink(brokenVault{}, &fakePins{}, func(id domain.HostID) { drops = append(drops, id) })
	home, office := mobileHost(t), namedHost(t, "Office Mac", "office.example")
	_, err := link.Up(t.Context(), home)
	require.ErrorContains(t, err, "no key")
	first := link.sessions[home.ID()]

	_, err = link.Up(t.Context(), office)

	require.ErrorContains(t, err, "no key")
	require.Equal(t, []domain.HostID{office.ID()}, slices.Collect(maps.Keys(link.sessions)))
	_, err = first.Up(t.Context())
	require.ErrorIs(t, err, sshtunnel.ErrSessionClosed)
	link.dropped(home.ID(), first)
	require.Empty(t, drops)
	link.dropped(office.ID(), link.sessions[office.ID()])
	require.Equal(t, []domain.HostID{office.ID()}, drops)
	link.DownAll()
}

func TestMobileLink_DownAllClosesEveryTunnelAndFreesItsPort(t *testing.T) {
	link := NewMobileLink(brokenVault{}, &fakePins{}, nil)
	home := mobileHost(t)
	_, err := link.Up(t.Context(), home)
	require.ErrorContains(t, err, "no key")
	session := link.sessions[home.ID()]

	link.DownAll()

	require.Empty(t, link.sessions)
	_, err = session.Up(t.Context())
	require.ErrorIs(t, err, sshtunnel.ErrSessionClosed)
	listener, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(home.ProxyPort())))
	require.NoError(t, err)
	require.NoError(t, listener.Close())
}

func TestMobileLink_AKeyThatCannotBeReadStopsBeforeAnyDialAndDownForgetsTheSession(t *testing.T) {
	link := NewMobileLink(brokenVault{}, &fakePins{}, nil)
	host := mobileHost(t)

	_, err := link.Up(t.Context(), host)

	require.ErrorContains(t, err, "no key")
	require.Len(t, link.sessions, 1)
	link.Down(host.ID())
	require.Empty(t, link.sessions)
	listener, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(host.ProxyPort())))
	require.NoError(t, err)
	require.NoError(t, listener.Close())
}

func TestMobileLink_OneSessionIsKeptPerHost(t *testing.T) {
	link := NewMobileLink(mobile.NewFakeVault(), &fakePins{}, func(domain.HostID) {})
	host := mobileHost(t)

	first := link.session(host)
	require.Same(t, first, link.session(host))
	require.NotSame(t, first, link.session(namedHost(t, "Office Mac", "office.example")))
}

func TestMobilePage_TheEnginePageIsTheMobilePageAndTheTokenStaysInTheFragment(t *testing.T) {
	page, err := mobilePage("http://127.0.0.1:41000/#t=" + secretToken)
	require.NoError(t, err)
	require.Equal(t, "http://127.0.0.1:41000/mobile.html#t="+secretToken, page)
}

func TestMobilePage_AnAddressItCannotReadIsRefusedWithoutEchoingIt(t *testing.T) {
	_, err := mobilePage("http://127.0.0.1:41000%zz/#t=" + secretToken)
	require.EqualError(t, err, "The connection gave an address the app does not understand.")
}

func TestMobileConnector_PairAgainOnTheRealServiceMakesANewKeyAndKeepsTheHosts(t *testing.T) {
	file := mobile.NewHostFile(t.TempDir())
	vault := mobile.NewFakeVault()
	service := connect.New(file, NewMobileLink(vault, &fakePins{}, nil), NewPairingVault(vault), NewPairer())
	connector := NewMobileConnector(service, file)
	_, err := connector.AddHost(t.Context(), "Home Mac", "home.example", 22, "alex")
	require.NoError(t, err)
	before, err := vault.PublicKeyLine(t.Context())
	require.NoError(t, err)

	require.NoError(t, connector.PairAgain(t.Context()))

	after, err := vault.PublicKeyLine(t.Context())
	require.NoError(t, err)
	require.NotEqual(t, before, after)
	listed, err := connector.List(t.Context())
	require.NoError(t, err)
	require.Len(t, listed, 1)
}
