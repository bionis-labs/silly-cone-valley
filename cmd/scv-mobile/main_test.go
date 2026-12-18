//go:build !android

package main

import (
	"context"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/mobile"
)

type recordedNavigator struct{ urls []string }

func (n *recordedNavigator) Navigate(url string, _ bool) error {
	n.urls = append(n.urls, url)
	return nil
}

func TestWire_TheServiceSavesHostsAndShowsThePhonesKey(t *testing.T) {
	t.Parallel()
	service := wire(platform{dir: t.TempDir(), vault: mobile.NewFakeVault(), nav: &recordedNavigator{}})

	require.Empty(t, service.Hosts())
	added, err := service.AddHost("Home Mac", "home.test", 22, "alex")
	require.NoError(t, err)
	require.Equal(t, "home.test:22", added.Address)
	require.Equal(t, []mobile.HostView{added}, service.Hosts())

	key, err := service.PairingKey()
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(key, "ecdsa-sha2-nistp256 ") && strings.HasSuffix(key, " scv-phone"), "the key line is the pairing line")
	require.False(t, service.KeyInvalidated())
	require.NoError(t, service.RemoveHost(added.ID))
	require.Empty(t, service.Hosts())
}

func TestWire_AHostThePageNamesIsSavedForTheNextStart(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	first := wire(platform{dir: dir, vault: mobile.NewFakeVault(), nav: &recordedNavigator{}})
	_, err := first.AddHost("Home Mac", "home.test", 22, "alex")
	require.NoError(t, err)

	second := wire(platform{dir: dir, vault: mobile.NewFakeVault(), nav: &recordedNavigator{}})
	require.Len(t, second.Hosts(), 1)
}

func TestLatePins_RefuseUntilTheServiceIsSet(t *testing.T) {
	t.Parallel()
	pins := &latePins{}
	_, pinned := pins.PinnedKey(context.Background(), "aa")
	require.False(t, pinned)
	require.ErrorIs(t, pins.Pin(context.Background(), "aa", "ssh-ed25519 SHA256:x"), errNotReady)
}

func TestDroppedURL_NamesTheHostInTheFragment(t *testing.T) {
	t.Parallel()
	require.Equal(t, "https://wails.localhost/#dropped=0a1b2c", droppedURL("0a1b2c"))
	require.Equal(t, "https://wails.localhost/#dropped=a%2Fb%23c", droppedURL("a/b#c"))
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(data)
}

func constant(t *testing.T, source, name string) string {
	t.Helper()
	match := regexp.MustCompile(`export const ` + name + ` = "([^"]*)";`).FindStringSubmatch(source)
	require.NotNilf(t, match, "%s is not a constant of the page", name)
	return match[1]
}

func TestThePageAgreesWithTheGoSideOnTheNamesItMatches(t *testing.T) {
	t.Parallel()
	api := read(t, "frontend/src/api.ts")
	service := reflect.TypeFor[mobile.Service]()
	require.Equal(t, service.PkgPath()+"."+service.Name(), constant(t, api, "SERVICE"))
	for _, method := range []string{"Hosts", "AddHost", "RemoveHost", "Connect", "PairBegin", "PairFinish", "PairCancel", "PairingKey", "PairAgain", "KeyInvalidated"} {
		_, bound := reflect.TypeFor[*mobile.Service]().MethodByName(method)
		require.Truef(t, bound, "%s is not a method of the service", method)
		require.Contains(t, api, `"`+method+`"`)
	}

	page := read(t, "frontend/src/connections.ts")
	require.True(t, strings.HasPrefix(domain.ErrKeyNotAuthorized.Error(), constant(t, page, "KEY_NOT_ACCEPTED")))
	require.True(t, strings.HasPrefix(domain.ErrKeyInvalidated.Error(), constant(t, page, "KEY_INVALIDATED")))
}
