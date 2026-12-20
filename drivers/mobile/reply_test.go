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

func TestDecodeSignature_ReadsTheSignatureAndTurnsFailuresIntoSentences(t *testing.T) {
	t.Parallel()
	der, err := decodeSignature(signatureReply([]byte{1, 2, 3}))
	require.NoError(t, err)
	require.Equal(t, []byte{1, 2, 3}, der)

	_, err = decodeSignature(`{"ok":false,"error":"failed","message":"Key not found."}`)
	require.ErrorContains(t, err, "Key not found.")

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

func TestDecodeReply_AnyFailureNamesTheVaultsMessage(t *testing.T) {
	t.Parallel()
	_, err := decodeReply(`{"ok":false,"error":"cancelled","message":"gone"}`)
	require.EqualError(t, err, "The phone's key vault failed: gone")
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
