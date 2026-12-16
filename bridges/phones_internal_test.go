package bridges

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/phones"
)

const (
	appScvd     = "/Applications/Silly-Cone Valley.app/Contents/MacOS/scvd"
	phoneKeyRaw = "ecdsa-sha2-nistp256 AAAAE2VjZHNhLXNoYTItbmlzdHAyNTYAAAAIbmlzdHAyNTYAAABBBEPGh9H9fhA37NaHq5yFzjMhA6dYWmevWIT/D2oL1Xjz+YYREQ0xmDF3YT4gZ2LNaWgquYYea8jrM4l6b0BrSS4= alex-phone"
)

func phoneConfig(t *testing.T, env map[string]string) config.Config {
	t.Helper()
	env["HOME"] = "/home/u"
	cfg, err := config.Load(envOf(env))
	require.NoError(t, err)
	return cfg
}

func TestPhoneHost_IsEmptyUntilTheEngineListens(t *testing.T) {
	host := newPhoneHost(phoneConfig(t, map[string]string{}))

	require.Equal(t, phones.Host{}, host.Host())
}

func TestPhoneHost_TheDefaultRootNeedsNoRootInTheCommand(t *testing.T) {
	host := newPhoneHost(phoneConfig(t, map[string]string{}))

	require.NoError(t, host.listen(52000, appScvd))

	require.Equal(t, phones.Host{Port: 52000, Command: "/usr/bin/env '" + appScvd + "' open"}, host.Host())
}

func TestPhoneHost_ARootTheOwnerSetIsCarriedInTheCommand(t *testing.T) {
	host := newPhoneHost(phoneConfig(t, map[string]string{"SCV_ROOT": "/data/my scv"}))

	require.NoError(t, host.listen(52001, appScvd))

	require.Equal(t, phones.Host{Port: 52001, Command: "/usr/bin/env SCV_ROOT='/data/my scv' '" + appScvd + "' open"}, host.Host())
}

func TestPhoneHost_ACommandItBuildsIsOneTheDomainAcceptsInALine(t *testing.T) {
	key, err := domain.ParsePhoneKey(phoneKeyRaw)
	require.NoError(t, err)
	for name, env := range map[string]map[string]string{"default root": {}, "set root": {"SCV_ROOT": "/data/my scv"}} {
		host := newPhoneHost(phoneConfig(t, env))
		require.NoError(t, host.listen(52002, appScvd), name)
		got := host.Host()

		line, err := domain.AuthorizedLine(key, got.Port, got.Command)

		require.NoError(t, err, name)
		require.Contains(t, line, `command="`+got.Command+`"`, name)
	}
}

func TestPhoneHost_APathOrRootWithASingleQuoteIsRefusedAndTheHostStaysEmpty(t *testing.T) {
	quotedPath := newPhoneHost(phoneConfig(t, map[string]string{}))
	quotedRoot := newPhoneHost(phoneConfig(t, map[string]string{"SCV_ROOT": "/data/o'brien"}))

	pathErr := quotedPath.listen(52003, "/Users/o'brien/scvd")
	rootErr := quotedRoot.listen(52003, appScvd)

	require.ErrorContains(t, pathErr, "single quote")
	require.ErrorContains(t, rootErr, "single quote")
	require.Equal(t, phones.Host{}, quotedPath.Host())
	require.Equal(t, phones.Host{}, quotedRoot.Host())
}

func TestPhoneHost_ARelativeBinaryPathIsRefused(t *testing.T) {
	host := newPhoneHost(phoneConfig(t, map[string]string{}))

	require.ErrorContains(t, host.listen(52004, "scvd"), "absolute")
	require.Equal(t, phones.Host{}, host.Host())
}
