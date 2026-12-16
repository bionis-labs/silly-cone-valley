package sshtunnel_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/ssh"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/sshtunnel"
)

type keySigner struct {
	key     *ecdsa.PrivateKey
	pub     ssh.PublicKey
	onSign  func(ctx context.Context) error
	entered chan struct{}
}

func newKeySigner(t *testing.T, key *ecdsa.PrivateKey, onSign func(ctx context.Context) error) *keySigner {
	t.Helper()
	pub, err := ssh.NewPublicKey(&key.PublicKey)
	require.NoError(t, err)
	return &keySigner{key: key, pub: pub, onSign: onSign, entered: make(chan struct{}, 1)}
}

func (k *keySigner) Public() ssh.PublicKey { return k.pub }

func (k *keySigner) Sign(ctx context.Context, data []byte) (*ssh.Signature, error) {
	select {
	case k.entered <- struct{}{}:
	default:
	}
	if k.onSign != nil {
		if err := k.onSign(ctx); err != nil {
			return nil, err
		}
	}
	digest := sha256.Sum256(data)
	der, err := ecdsa.SignASN1(rand.Reader, k.key, digest[:])
	if err != nil {
		return nil, err
	}
	return sshtunnel.ECDSASignatureFromDER(k.pub, der)
}

type memoryHosts struct {
	mu        sync.Mutex
	known     map[string]string
	remembers []string
	reads     int
}

func newMemoryHosts(known map[string]string) *memoryHosts {
	if known == nil {
		known = map[string]string{}
	}
	return &memoryHosts{known: known}
}

func (m *memoryHosts) Fingerprint(host string) (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.reads++
	fingerprint, ok := m.known[host]
	return fingerprint, ok
}

func (m *memoryHosts) Remember(host, fingerprint string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.known[host] = fingerprint
	m.remembers = append(m.remembers, host)
	return nil
}

func TestDial_RemembersTheHostKeyOnFirstUse(t *testing.T) {
	server := startServer(t, func(command string) (string, uint32) { return "hello " + command, 0 })
	hosts := newMemoryHosts(nil)

	client, err := sshtunnel.Dial(t.Context(), server.addr, "alex", newKeySigner(t, server.clientEC, nil), hosts)
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })

	require.Equal(t, map[string]string{server.addr: pinText(server.hostPub)}, hosts.known)
	require.Equal(t, []string{server.addr}, hosts.remembers)

	session, err := client.SSH().NewSession()
	require.NoError(t, err)
	defer session.Close()
	out, err := session.Output("world")
	require.NoError(t, err)
	require.Equal(t, "hello world", string(out))
}

func TestDial_AcceptsTheSameHostKeyAgainWithoutRememberingAgain(t *testing.T) {
	server := startServer(t, nil)
	hosts := newMemoryHosts(map[string]string{server.addr: pinText(server.hostPub)})

	client, err := sshtunnel.Dial(t.Context(), server.addr, "alex", newKeySigner(t, server.clientEC, nil), hosts)
	require.NoError(t, err)
	require.NoError(t, client.Close())
	require.Empty(t, hosts.remembers)
}

func TestDial_RefusesAChangedHostKeyWithAPlainSentence(t *testing.T) {
	server := startServer(t, nil)
	other := newKeySigner(t, newECDSAKey(t), nil)
	pinned := pinText(other.Public())
	hosts := newMemoryHosts(map[string]string{server.addr: pinned})
	signer := newKeySigner(t, server.clientEC, nil)

	client, err := sshtunnel.Dial(t.Context(), server.addr, "alex", signer, hosts)
	require.Nil(t, client)
	require.Empty(t, signer.entered)
	require.ErrorIs(t, err, domain.ErrHostKeyChanged)
	require.Contains(t, err.Error(), server.addr)
	require.Equal(t, pinned, hosts.known[server.addr])
	require.Empty(t, hosts.remembers)
}

func TestDial_ASignerThatReturnsErrUserCancelledEndsTheAttemptAtOnce(t *testing.T) {
	server := startServer(t, nil)
	signer := newKeySigner(t, server.clientEC, func(context.Context) error { return domain.ErrUserCancelled })

	started := time.Now()
	client, err := sshtunnel.Dial(t.Context(), server.addr, "alex", signer, newMemoryHosts(nil))
	require.Nil(t, client)
	require.ErrorIs(t, err, domain.ErrUserCancelled)
	require.Less(t, time.Since(started), 5*time.Second)
}

func TestDial_ASignerThatReturnsTheKeyOrPromptSentencesGetsThemBackUnwrapped(t *testing.T) {
	for _, sentinel := range []error{domain.ErrKeyInvalidated, domain.ErrPromptTimedOut, domain.ErrPromptInterrupted} {
		server := startServer(t, nil)
		signer := newKeySigner(t, server.clientEC, func(context.Context) error { return sentinel })

		client, err := sshtunnel.Dial(t.Context(), server.addr, "alex", signer, newMemoryHosts(nil))

		require.Nil(t, client)
		require.ErrorIs(t, err, sentinel)
		require.NotContains(t, err.Error(), "handshake failed")
		require.NotContains(t, err.Error(), "could not connect")
	}
}

func TestDial_ASignerThatBlocksEndsWhenTheContextIsCancelled(t *testing.T) {
	server := startServer(t, nil)
	signer := newKeySigner(t, server.clientEC, func(ctx context.Context) error {
		<-ctx.Done()
		return domain.ErrUserCancelled
	})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	result := make(chan error, 1)
	go func() {
		_, err := sshtunnel.Dial(ctx, server.addr, "alex", signer, newMemoryHosts(nil))
		result <- err
	}()
	<-signer.entered
	cancel()

	select {
	case err := <-result:
		require.ErrorIs(t, err, domain.ErrUserCancelled)
	case <-time.After(5 * time.Second):
		t.Fatal("Dial did not return after the context was cancelled")
	}
}

func TestDial_TimesOutAfterTenSecondsWithoutAnAnswer(t *testing.T) {
	addr := startSilentListener(t)
	signer := newKeySigner(t, newECDSAKey(t), nil)

	started := time.Now()
	client, err := sshtunnel.Dial(t.Context(), addr, "alex", signer, newMemoryHosts(nil), sshtunnel.WithConnectTimeout(200*time.Millisecond))
	require.Nil(t, client)
	require.Error(t, err)
	require.Contains(t, err.Error(), addr)
	require.Contains(t, err.Error(), "did not answer within 1 second")
	require.Less(t, time.Since(started), 5*time.Second)
}

func TestDial_TheConnectTimeoutDoesNotCutTheFingerprintPrompt(t *testing.T) {
	server := startServer(t, nil)
	signer := newKeySigner(t, server.clientEC, func(ctx context.Context) error {
		select {
		case <-time.After(500 * time.Millisecond):
			return nil
		case <-ctx.Done():
			return domain.ErrUserCancelled
		}
	})

	client, err := sshtunnel.Dial(t.Context(), server.addr, "alex", signer, newMemoryHosts(nil), sshtunnel.WithConnectTimeout(150*time.Millisecond))
	require.NoError(t, err)
	require.NoError(t, client.Close())
}

func TestDial_TheAuthTimeoutEndsAPromptThatNeverAnswers(t *testing.T) {
	server := startServer(t, nil)
	signer := newKeySigner(t, server.clientEC, func(ctx context.Context) error {
		<-ctx.Done()
		return domain.ErrUserCancelled
	})

	client, err := sshtunnel.Dial(t.Context(), server.addr, "alex", signer, newMemoryHosts(nil), sshtunnel.WithAuthTimeout(300*time.Millisecond))
	require.Nil(t, client)
	require.Error(t, err)
	require.NotErrorIs(t, err, domain.ErrUserCancelled)
	require.Contains(t, err.Error(), "did not finish signing in within 1 second")
}

func TestDial_AcceptsADNSNameAndAPortOtherThan22(t *testing.T) {
	server := startServer(t, nil)
	_, port, err := net.SplitHostPort(server.addr)
	require.NoError(t, err)
	require.NotEqual(t, strconv.Itoa(22), port)
	addr := net.JoinHostPort("localhost", port)
	hosts := newMemoryHosts(nil)

	client, err := sshtunnel.Dial(t.Context(), addr, "alex", newKeySigner(t, server.clientEC, nil), hosts)
	require.NoError(t, err)
	require.NoError(t, client.Close())
	require.Equal(t, pinText(server.hostPub), hosts.known[addr])
}

func TestDial_RefusesASignerThatIsNotAnECDSAP256Key(t *testing.T) {
	server := startServer(t, nil)
	_, err := sshtunnel.Dial(t.Context(), server.addr, "alex", wrongKindSigner{}, newMemoryHosts(nil))
	require.Error(t, err)
	var invalid *domain.ValidationError
	require.True(t, errors.As(err, &invalid))
}

type wrongKindSigner struct{}

func (wrongKindSigner) Public() ssh.PublicKey {
	return wrongKindKey{}
}

func (wrongKindSigner) Sign(context.Context, []byte) (*ssh.Signature, error) { return nil, nil }

type wrongKindKey struct{}

func (wrongKindKey) Type() string                        { return ssh.KeyAlgoED25519 }
func (wrongKindKey) Marshal() []byte                     { return nil }
func (wrongKindKey) Verify([]byte, *ssh.Signature) error { return nil }

func TestDial_ConnectsEveryTimeWithThePinnedKeyTypeWhenTheHostHasTwoKeys(t *testing.T) {
	ed25519Host := newED25519Signer(t)
	server := startServerWith(t, serverOptions{hostKeys: []ssh.Signer{newECDSASigner(t), ed25519Host}})
	hosts := newMemoryHosts(map[string]string{server.addr: pinText(ed25519Host.PublicKey())})

	for range 5 {
		client, err := sshtunnel.Dial(t.Context(), server.addr, "alex", newKeySigner(t, server.clientEC, nil), hosts)
		require.NoError(t, err)
		require.NoError(t, client.Close())
	}
	require.Empty(t, hosts.remembers)
}

func TestDial_APinnedKeyTypeTheHostNoLongerHasIsAChangedHostKey(t *testing.T) {
	server := startServerWith(t, serverOptions{hostKeys: []ssh.Signer{newED25519Signer(t)}})
	hosts := newMemoryHosts(map[string]string{server.addr: pinText(newKeySigner(t, newECDSAKey(t), nil).Public())})

	client, err := sshtunnel.Dial(t.Context(), server.addr, "alex", newKeySigner(t, server.clientEC, nil), hosts)
	require.Nil(t, client)
	require.ErrorIs(t, err, domain.ErrHostKeyChanged)
	require.Contains(t, err.Error(), server.addr)
}

func TestDial_AKeyTheHostDoesNotAcceptIsNotAuthorized(t *testing.T) {
	server := startServerWith(t, serverOptions{rejectClient: true})
	signer := newKeySigner(t, server.clientEC, nil)

	client, err := sshtunnel.Dial(t.Context(), server.addr, "alex", signer, newMemoryHosts(nil))
	require.Nil(t, client)
	require.ErrorIs(t, err, domain.ErrKeyNotAuthorized)
	require.Contains(t, err.Error(), server.addr)
	require.Contains(t, err.Error(), "user alex")
}

func TestDial_AHostWithNoKeyTypeWeOfferIsNotAChangedHostKey(t *testing.T) {
	server := startServerWith(t, serverOptions{hostKeys: []ssh.Signer{newECDSAP384Signer(t)}})

	client, err := sshtunnel.Dial(t.Context(), server.addr, "alex", newKeySigner(t, server.clientEC, nil), newMemoryHosts(nil))
	require.Nil(t, client)
	require.NotErrorIs(t, err, domain.ErrHostKeyChanged)
	require.Contains(t, err.Error(), "could not connect")
}

func TestDial_AKeyExchangeAfterTheFirstOneDoesNotSaveTheHostAgain(t *testing.T) {
	server := startServerWith(t, serverOptions{rekeyAfter: 256, exec: func(string) (string, uint32) {
		return strings.Repeat("x", 64*1024), 0
	}})
	hosts := newMemoryHosts(nil)

	client, err := sshtunnel.Dial(t.Context(), server.addr, "alex", newKeySigner(t, server.clientEC, nil), hosts)
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })
	session, err := client.SSH().NewSession()
	require.NoError(t, err)
	defer session.Close()
	out, err := session.Output("big")
	require.NoError(t, err)
	require.Len(t, out, 64*1024)

	require.Equal(t, []string{server.addr}, hosts.remembers)
	require.Equal(t, 1, hosts.reads)
}
