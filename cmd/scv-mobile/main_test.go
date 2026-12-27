//go:build !android

package main

import (
	"context"
	"os"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/mobile"
)

type recordedNavigator struct{ urls []string }

func (n *recordedNavigator) Remotes([]mobile.RemoteChoice, string) error { return nil }

func (n *recordedNavigator) Reconnecting(string) error { return nil }

func (n *recordedNavigator) Reconnected() error { return nil }

func (n *recordedNavigator) Navigate(url string, _ bool) error {
	n.urls = append(n.urls, url)
	return nil
}

func TestWire_TheServiceSavesHosts(t *testing.T) {
	t.Parallel()
	service, _ := wire(platform{dir: t.TempDir(), vault: mobile.NewFakeVault(), nav: &recordedNavigator{}})

	require.Empty(t, service.Hosts())
	added, err := service.AddHost("Home Mac", "home.test", 22, "alex")
	require.NoError(t, err)
	require.Equal(t, "home.test:22", added.Address)
	require.Equal(t, []mobile.HostView{added}, service.Hosts())

	require.NoError(t, service.RemoveHost(added.ID))
	require.Empty(t, service.Hosts())
}

func TestWire_AHostThePageNamesIsSavedForTheNextStart(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	first, _ := wire(platform{dir: dir, vault: mobile.NewFakeVault(), nav: &recordedNavigator{}})
	_, err := first.AddHost("Home Mac", "home.test", 22, "alex")
	require.NoError(t, err)

	second, _ := wire(platform{dir: dir, vault: mobile.NewFakeVault(), nav: &recordedNavigator{}})
	require.Len(t, second.Hosts(), 1)
}

func TestLatePins_RefuseUntilTheServiceIsSet(t *testing.T) {
	t.Parallel()
	pins := &latePins{}
	_, pinned := pins.PinnedKey(context.Background(), "aa")
	require.False(t, pinned)
	require.ErrorIs(t, pins.Pin(context.Background(), "aa", "ssh-ed25519 SHA256:x"), errNotReady)
}

func TestStartURL_IsTheShellPageWithNoNoticeInIt(t *testing.T) {
	t.Parallel()
	require.Equal(t, "https://wails.localhost/", startURL)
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
	for _, method := range []string{"Hosts", "AddHost", "RemoveHost", "Connect", "PairBegin", "PairFinish", "PairCancel", "PairAgain", "LockWindow", "SetLockWindow"} {
		_, bound := reflect.TypeFor[*mobile.Service]().MethodByName(method)
		require.Truef(t, bound, "%s is not a method of the service", method)
		require.Contains(t, api, `"`+method+`"`)
	}

	page := read(t, "../../frontend/src/views/remoteconnections.ts")
	require.True(t, strings.HasPrefix(domain.ErrKeyNotAuthorized.Error(), constant(t, page, "KEY_NOT_ACCEPTED")))
}

func TestTheJavaVaultAsksForTheFingerprintAsOftenAsTheGoSideDefaults(t *testing.T) {
	t.Parallel()
	java := read(t, "android/KeyVault.java")
	match := regexp.MustCompile(`DEFAULT_WINDOW = (\d+);`).FindStringSubmatch(java)
	require.NotNil(t, match, "KeyVault.java has no DEFAULT_WINDOW")
	require.Equal(t, strconv.Itoa(domain.DefaultLockWindow.Seconds()), match[1])
}

func TestTheJavaVaultNeverAsksForAFingerprintToSign(t *testing.T) {
	t.Parallel()
	java := read(t, "android/KeyVault.java")
	require.Contains(t, java, "setUserAuthenticationRequired(false)")
	require.NotContains(t, java, "CryptoObject")
}

func TestTheGoSideCallsOnlyMethodsTheJavaVaultHas(t *testing.T) {
	t.Parallel()
	java := read(t, "android/KeyVault.java")
	goSide := read(t, "../../drivers/mobile/vault_android.go")
	calls := regexp.MustCompile(`(?:callJava\(|callReady\(|askJava\(ctx, )"(\w+)"`).FindAllStringSubmatch(goSide, -1)
	require.NotEmpty(t, calls)
	for _, call := range calls {
		require.Contains(t, java, "public String "+call[1]+"(", call[1])
	}
}

func TestTheVaultsPageBridgesTakeNoTextFromThePage(t *testing.T) {
	t.Parallel()
	java := read(t, "android/KeyVault.java")
	bridge := regexp.MustCompile(`@JavascriptInterface\s+public (\w+) (\w+)\(([^)]*)\)`).FindAllStringSubmatch(java, -1)
	require.Len(t, bridge, 2)
	require.Equal(t, []string{"void", "pick", ""}, bridge[0][1:])
	require.Equal(t, []string{"void", "light", "boolean on"}, bridge[1][1:])
}

func TestBackAsksThePageForTheNameThePageAnswersTo(t *testing.T) {
	t.Parallel()
	java := read(t, "android/KeyVault.java")
	asked := regexp.MustCompile(`ASK_PAGE_BACK = "window\.(\w+) \? window\.(\w+)\(\) : false"`).FindStringSubmatch(java)
	require.NotNil(t, asked, "KeyVault.java does not ask the page about Back")
	require.Equal(t, asked[1], asked[2])
	require.Contains(t, read(t, "../../frontend/src/phoneback.ts"), "target."+asked[1]+" = () =>")
	require.Contains(t, java, "Press back again to see your Remotes")
}

func TestTheFileSaverTakesOnlyTheEnginesSharedFiles(t *testing.T) {
	t.Parallel()
	saver := read(t, "android/FileSaver.java")
	require.Contains(t, saver, `SHARED = "/shared/"`)
	require.Contains(t, saver, "if (!KeyVault.fromEngine(uri) || path == null || !path.startsWith(SHARED)) {")
	require.Contains(t, saver, "setInstanceFollowRedirects(false)")
	require.NotContains(t, saver, "addJavascriptInterface")
	require.Contains(t, read(t, "android/KeyVault.java"), "FileSaver.install(activity, webView);")
}
