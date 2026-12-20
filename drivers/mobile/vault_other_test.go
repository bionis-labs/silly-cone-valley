//go:build !android

package mobile

import (
	"context"
	"crypto/ecdsa"
	"crypto/sha256"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/ssh"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func publicKeyOf(t *testing.T, line string) *ecdsa.PublicKey {
	t.Helper()
	parsed, _, _, _, err := ssh.ParseAuthorizedKey([]byte(line))
	require.NoError(t, err)
	crypto, ok := parsed.(ssh.CryptoPublicKey)
	require.True(t, ok)
	key, ok := crypto.CryptoPublicKey().(*ecdsa.PublicKey)
	require.True(t, ok)
	return key
}

func TestFakeVault_TheKeyIsStableAndAPairingLineTheDomainAccepts(t *testing.T) {
	vault := NewFakeVault()
	first, err := vault.PublicKeyLine(t.Context())
	require.NoError(t, err)
	second, err := vault.PublicKeyLine(t.Context())
	require.NoError(t, err)
	require.Equal(t, first, second)
	key, err := domain.ParsePhoneKey(first)
	require.NoError(t, err)
	require.Equal(t, "scv-phone", key.Comment())
}

func TestFakeVault_ASignatureVerifiesWithThePublicKey(t *testing.T) {
	vault := NewFakeVault()
	line, err := vault.PublicKeyLine(t.Context())
	require.NoError(t, err)

	der, err := vault.Sign(t.Context(), []byte("data"), "Connect to Home Mac")

	require.NoError(t, err)
	digest := sha256.Sum256([]byte("data"))
	require.True(t, ecdsa.VerifyASN1(publicKeyOf(t, line), digest[:], der))
	other := sha256.Sum256([]byte("other"))
	require.False(t, ecdsa.VerifyASN1(publicKeyOf(t, line), other[:], der))
}

func TestFakeVault_ResetChangesTheKeyAndClearsAnInvalidatedMode(t *testing.T) {
	vault := NewFakeVault()
	before, err := vault.PublicKeyLine(t.Context())
	require.NoError(t, err)
	vault.SetMode(FakeInvalidates)
	require.True(t, vault.Invalidated(t.Context()))

	require.NoError(t, vault.Reset(t.Context(), domain.DefaultKeyWindow))

	after, err := vault.PublicKeyLine(t.Context())
	require.NoError(t, err)
	require.NotEqual(t, before, after)
	require.False(t, vault.Invalidated(t.Context()))
}

func TestFakeVault_ACancelledPromptAndAnInvalidatedKeyReturnTheirSentences(t *testing.T) {
	vault := NewFakeVault()
	vault.SetMode(FakeCancels)
	_, err := vault.Sign(t.Context(), []byte("data"), "reason")
	require.ErrorIs(t, err, domain.ErrUserCancelled)
	require.False(t, vault.Invalidated(t.Context()))

	vault.SetMode(FakeInvalidates)
	_, err = vault.Sign(t.Context(), []byte("data"), "reason")
	require.ErrorIs(t, err, domain.ErrKeyInvalidated)
}

func TestFakeVault_ACancelledContextStopsASignBeforeItAsksAnything(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := NewFakeVault().Sign(ctx, []byte("data"), "reason")
	require.Error(t, err)
}
