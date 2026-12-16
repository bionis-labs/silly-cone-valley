package domain_test

import (
	"encoding/json"
	"errors"
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type savedHostCase struct {
	Case      string `json:"case"`
	Name      string `json:"name"`
	Host      string `json:"host"`
	Port      int    `json:"port"`
	User      string `json:"user"`
	ProxyPort int    `json:"proxy_port"`
	Refused   string `json:"refused"`
	Address   string `json:"address"`
	ID        string `json:"id"`
}

func TestSavedHost_GoldenCases(t *testing.T) {
	raw, err := os.ReadFile("testdata/saved_hosts.json")
	require.NoError(t, err)
	var cases []savedHostCase
	require.NoError(t, json.Unmarshal(raw, &cases))
	require.Greater(t, len(cases), 10)
	accepted, refused := 0, 0
	for _, c := range cases {
		t.Run(c.Case, func(t *testing.T) {
			host, err := domain.ParseSavedHost(c.Name, c.Host, c.Port, c.User, c.ProxyPort)
			if c.Refused != "" {
				refused++
				var ve *domain.ValidationError
				require.ErrorAs(t, err, &ve)
				require.Equal(t, c.Refused, ve.Error())
				require.ErrorIs(t, err, domain.ErrInvalid)
				return
			}
			accepted++
			require.NoError(t, err)
			require.Equal(t, c.Name, host.Name())
			require.Equal(t, c.Address, host.Address())
			require.Equal(t, c.User, host.User())
			require.Equal(t, c.Port, host.Port())
			require.NotEmpty(t, host.Host())
			require.Equal(t, c.ProxyPort, host.ProxyPort())
			require.Equal(t, domain.HostID(c.ID), host.ID())
			require.Empty(t, host.HostKey())
		})
	}
	require.Greater(t, accepted, 3)
	require.Greater(t, refused, 3)
}

func TestSavedHost_WithHostKeyReturnsACopy(t *testing.T) {
	host, err := domain.ParseSavedHost("Home Mac", "alex.host.net", 2222, "alex", 8443)
	require.NoError(t, err)
	keyed := host.WithHostKey("SHA256:abc")
	require.Equal(t, "SHA256:abc", keyed.HostKey())
	require.Empty(t, host.HostKey())
	require.Equal(t, host.ID(), keyed.ID())
}

func TestRestoreSavedHost_ReadsStoredValuesByShapeAndNeverFails(t *testing.T) {
	cases := []struct {
		name, host, user, key string
		port, proxy           int
	}{
		{"Home Mac", "alex.host.net", "alex", "SHA256:abc", 2222, 8443},
		{"", "", "", "", 0, 0},
		{"bad\u0007name\u200b", "HOST With Spaces/path", "a b", "", -1, 99999},
		{"2001:db8::1", "2001:db8::1", "alex", "", 22, 8443},
	}
	for _, c := range cases {
		host := domain.RestoreSavedHost(c.name, c.host, c.port, c.user, c.proxy, c.key)
		require.NotEmpty(t, host.ID())
		require.Equal(t, c.key, host.HostKey())
		require.Equal(t, c.user, host.User())
		require.Equal(t, c.proxy, host.ProxyPort())
	}
	good := domain.RestoreSavedHost("Home Mac", "ALEX.host.net", 2222, "alex", 8443, "SHA256:abc")
	parsed, err := domain.ParseSavedHost("Home Mac", "alex.host.net", 2222, "alex", 8443)
	require.NoError(t, err)
	require.Equal(t, parsed.WithHostKey("SHA256:abc"), good)
	require.Equal(t, "Home Mac", good.Name())
	require.Equal(t, "alex.host.net", good.Host())
	require.Equal(t, 2222, good.Port())
	require.Equal(t, "Homename", domain.RestoreSavedHost("Home\u0007\u200bname", "h.example", 22, "u", 8443, "").Name())
}

func TestErrHostKeyChanged_SaysWhatToDo(t *testing.T) {
	require.EqualError(t, domain.ErrHostKeyChanged, "The host key changed since you first connected, so nothing connected. Remove the saved host and add it again only if you know the host was reinstalled.")
}

func TestErrKeyNotAuthorized_NamesNoCause(t *testing.T) {
	require.EqualError(t, domain.ErrKeyNotAuthorized, "The host did not accept this phone's key, so nothing connected. Check the user name in the saved host, and that the phone was added in the desktop app's Settings, Phone section.")
}

func TestErrUserCancelled_SaysNothingConnected(t *testing.T) {
	require.EqualError(t, domain.ErrUserCancelled, "You cancelled the sign-in, so nothing connected.")
	require.True(t, errors.Is(domain.ErrUserCancelled, domain.ErrUserCancelled))
}

func TestErrKeyInvalidated_SaysToPairAgain(t *testing.T) {
	require.EqualError(t, domain.ErrKeyInvalidated, "The phone's fingerprints or face unlock changed, so the key no longer works. Pair this phone again from the connections page.")
}

func TestErrPromptInterrupted_SaysNothingConnectedAndIsNotTheOwnersCancel(t *testing.T) {
	require.EqualError(t, domain.ErrPromptInterrupted, "The sign-in closed before you confirmed it, so nothing connected.")
	require.NotErrorIs(t, domain.ErrPromptInterrupted, domain.ErrUserCancelled)
}

func TestErrPromptTimedOut_SaysNothingConnected(t *testing.T) {
	require.EqualError(t, domain.ErrPromptTimedOut, "The sign-in timed out before you confirmed it, so nothing connected.")
	require.NotErrorIs(t, domain.ErrPromptTimedOut, domain.ErrUserCancelled)
}
