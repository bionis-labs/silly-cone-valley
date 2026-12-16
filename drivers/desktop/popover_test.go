package desktop

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestTrayClickFor_ClosesWhatIsOpenAndDoesNotReopenWhatTheClickJustClosed(t *testing.T) {
	require.Equal(t, trayClose, trayClickFor(true, time.Hour))
	require.Equal(t, traySkip, trayClickFor(false, 50*time.Millisecond), "the click that took focus away hid it already")
	require.Equal(t, trayOpen, trayClickFor(false, time.Minute))
}

func TestMiniURL_SwapsThePageAndKeepsTheShellMarkAndTheLaunchToken(t *testing.T) {
	require.Equal(t, "http://127.0.0.1:4100/mini.html?shell=1#t=abc", miniURL("http://127.0.0.1:4100/?shell=1#t=abc"))
	require.Equal(t, "http://127.0.0.1:4100/mini.html?shell=1", miniURL("http://127.0.0.1:4100/?shell=1"))
}

func TestParseMiniMessage_AcceptsOnlyAHideOrAnAppRoute(t *testing.T) {
	hide, ok := parseMiniMessage("scv:hide")
	require.True(t, ok)
	require.True(t, hide.hide)
	open, ok := parseMiniMessage("scv:open #/team/erlich")
	require.True(t, ok)
	require.Equal(t, "#/team/erlich", open.href)
	for _, bad := range []string{"", "scv:open ", "scv:open http://example.com", "scv:open #/a b", "scv:open //evil", "wails:x", "scv:open #/" + string(make([]byte, 300))} {
		_, ok := parseMiniMessage(bad)
		require.False(t, ok, bad)
	}
}

func TestParseMiniMessage_ASizeIsClampedAndNeedsTwoNumbers(t *testing.T) {
	size, ok := parseMiniMessage("scv:size 412 300")
	require.True(t, ok)
	require.True(t, size.resize)
	require.Equal(t, 412, size.width)
	require.Equal(t, 300, size.height)
	huge, ok := parseMiniMessage("scv:size 99999 1")
	require.True(t, ok)
	require.Equal(t, maxWidth, huge.width)
	require.Equal(t, minSide, huge.height)
	for _, bad := range []string{"scv:size ", "scv:size 300", "scv:size a b", "scv:size 300 300 9"} {
		_, ok := parseMiniMessage(bad)
		require.False(t, ok, bad)
	}
}

func TestFromEngine_AcceptsOnlyThePageOfTheEngineTheWindowShows(t *testing.T) {
	here := "http://127.0.0.1:4100/?shell=1#/floor"
	require.True(t, fromEngine(here, "http://127.0.0.1:4100"))
	require.False(t, fromEngine(here, "http://127.0.0.1:41000"))
	require.False(t, fromEngine(here, "http://evil.example"))
	require.False(t, fromEngine(here, ""))
}
