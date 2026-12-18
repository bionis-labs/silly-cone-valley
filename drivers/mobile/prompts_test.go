package mobile

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func signatureReply(der []byte) string {
	return `{"ok":true,"value":"` + base64.StdEncoding.EncodeToString(der) + `"}`
}

func TestPromptRegistry_CompleteReachesTheWaiterOnce(t *testing.T) {
	t.Parallel()
	var registry promptRegistry
	id, results := registry.open()

	require.True(t, registry.complete(id, signatureReply([]byte{1, 2, 3})))
	require.False(t, registry.complete(id, signatureReply([]byte{9})))

	got := <-results
	require.NoError(t, got.err)
	require.Equal(t, []byte{1, 2, 3}, got.der)
}

func TestPromptRegistry_AnUnknownIdIsIgnored(t *testing.T) {
	t.Parallel()
	var registry promptRegistry
	require.False(t, registry.complete("p99", signatureReply([]byte{1})))
}

func TestPromptRegistry_ClosedIdsAreForgottenAndIdsAreFresh(t *testing.T) {
	t.Parallel()
	var registry promptRegistry
	first, _ := registry.open()
	second, _ := registry.open()
	require.NotEqual(t, first, second)

	registry.close(first)

	require.False(t, registry.complete(first, signatureReply([]byte{1})))
	require.True(t, registry.complete(second, signatureReply([]byte{1})))
}

func TestPromptRegistry_TwoPromptsAnswersGoToTheirOwnWaiters(t *testing.T) {
	t.Parallel()
	var registry promptRegistry
	first, firstResults := registry.open()
	second, secondResults := registry.open()

	registry.complete(second, signatureReply([]byte{2}))
	registry.complete(first, signatureReply([]byte{1}))

	require.Equal(t, []byte{1}, (<-firstResults).der)
	require.Equal(t, []byte{2}, (<-secondResults).der)
}

func TestDecodeSignature_MapsTheJavaAnswersToTheDomainErrors(t *testing.T) {
	t.Parallel()
	_, err := decodeSignature(`{"ok":false,"error":"cancelled","message":"x"}`)
	require.ErrorIs(t, err, domain.ErrUserCancelled)

	_, err = decodeSignature(`{"ok":false,"error":"interrupted","message":"x"}`)
	require.ErrorIs(t, err, domain.ErrPromptInterrupted)
	require.NotErrorIs(t, err, domain.ErrUserCancelled)

	_, err = decodeSignature(`{"ok":false,"error":"invalidated","message":"x"}`)
	require.ErrorIs(t, err, domain.ErrKeyInvalidated)

	_, err = decodeSignature(`{"ok":false,"error":"failed","message":"Too many attempts."}`)
	require.ErrorContains(t, err, "Too many attempts.")
	require.NotErrorIs(t, err, domain.ErrUserCancelled)

	_, err = decodeSignature(`{"ok":false,"error":"failed","message":"no \ud83d\ude00 key"}`)
	require.ErrorContains(t, err, "no \U0001F600 key")

	_, err = decodeSignature(`not json`)
	require.Error(t, err)

	_, err = decodeSignature(`{"ok":true,"value":""}`)
	require.Error(t, err)

	_, err = decodeSignature(`{"ok":true,"value":"***"}`)
	require.Error(t, err)
}

func TestDecodeReply_ReturnsTheValue(t *testing.T) {
	t.Parallel()
	value, err := decodeReply(`{"ok":true,"value":"false"}`)
	require.NoError(t, err)
	require.Equal(t, "false", value)
}

func TestDecodeReply_NoFingerprintSetUpGivesAPlainSentence(t *testing.T) {
	t.Parallel()
	_, err := decodeReply(`{"ok":false,"error":"not_enrolled","message":"No fingerprint or face unlock is set up."}`)
	require.EqualError(t, err, "Set up a fingerprint or face unlock on this phone, then try again.")
}

func TestPairingLineFromSPKI_MatchesTheLineOfTheSameKey(t *testing.T) {
	t.Parallel()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	require.NoError(t, err)

	fromSPKI, err := pairingLineFromSPKI(der)
	require.NoError(t, err)
	direct, err := pairingLine(&key.PublicKey)
	require.NoError(t, err)

	require.Equal(t, direct, fromSPKI)
	parsed, err := domain.ParsePhoneKey(fromSPKI)
	require.NoError(t, err)
	require.Equal(t, "scv-phone", parsed.Comment())
}

func TestPairingLineFromSPKI_RefusesWhatIsNotAnECDSAKey(t *testing.T) {
	t.Parallel()
	_, err := pairingLineFromSPKI([]byte("junk"))
	require.Error(t, err)
}
