package sshtunnel

import (
	"crypto/ed25519"
	"crypto/rand"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/ssh"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type countingHosts struct {
	known     map[string]string
	remembers int
}

func (c *countingHosts) Fingerprint(host string) (string, bool) {
	fingerprint, ok := c.known[host]
	return fingerprint, ok
}

func (c *countingHosts) Remember(host, fingerprint string) error {
	c.remembers++
	c.known[host] = fingerprint
	return nil
}

func newKey(t *testing.T) ssh.PublicKey {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	key, err := ssh.NewPublicKey(pub)
	require.NoError(t, err)
	return key
}

func TestPinCallback_SavesTheHostOnceAndComparesEveryLaterKeyExchange(t *testing.T) {
	hosts := &countingHosts{known: map[string]string{}}
	hostPin := newPin(hosts, "mac.local:22")
	key := newKey(t)

	require.NoError(t, hostPin.callback("mac.local:22", nil, key))
	require.NoError(t, hostPin.callback("mac.local:22", nil, key))
	require.Equal(t, 1, hosts.remembers)

	hosts.known = map[string]string{}
	require.ErrorIs(t, hostPin.callback("mac.local:22", nil, newKey(t)), domain.ErrHostKeyChanged)
	require.Equal(t, 1, hosts.remembers)
}

func TestPinAlgorithms_FollowTheStoredKeyType(t *testing.T) {
	cases := map[string][]string{
		"":                             {ssh.KeyAlgoECDSA256, ssh.KeyAlgoED25519, ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256},
		"SHA256:oldformat":             {ssh.KeyAlgoECDSA256, ssh.KeyAlgoED25519, ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256},
		"ssh-ed25519 SHA256:x":         {ssh.KeyAlgoED25519},
		"ecdsa-sha2-nistp256 SHA256:x": {ssh.KeyAlgoECDSA256},
		"ssh-rsa SHA256:x":             {ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256},
	}
	for stored, want := range cases {
		hosts := &countingHosts{known: map[string]string{}}
		if stored != "" {
			hosts.known["h:1"] = stored
		}
		require.Equal(t, want, newPin(hosts, "h:1").algorithms(), stored)
	}
}

func TestPlainDuration_SaysMinutesAndSecondsInWords(t *testing.T) {
	require.Equal(t, "10 seconds", plainDuration(10*time.Second))
	require.Equal(t, "1 minute 30 seconds", plainDuration(90*time.Second))
	require.Equal(t, "1 minute", plainDuration(time.Minute))
	require.Equal(t, "1 second", plainDuration(200*time.Millisecond))
}
