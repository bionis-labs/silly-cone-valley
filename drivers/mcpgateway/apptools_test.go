package mcpgateway_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type stubApp struct {
	stubProjects
	pages   []string
	changes []string
	body    string
	refuse  error
}

func (d *stubApp) AppPages() []string { return []string{"team", "persona"} }

func (d *stubApp) AppCommands() []string { return []string{"persona.hire"} }

func (d *stubApp) ReadApp(_ context.Context, page, id string) ([]byte, error) {
	d.pages = append(d.pages, page+":"+id)
	return []byte(d.body), d.refuse
}

func (d *stubApp) ChangeApp(_ context.Context, command string, payload []byte) ([]byte, error) {
	d.changes = append(d.changes, command+string(payload))
	return []byte(d.body), d.refuse
}

func appRig(t *testing.T) (*stubApp, func(tool, args string) (string, bool)) {
	t.Helper()
	box, client, _ := toolboxRig(t)
	desk := &stubApp{body: `{"accepted":true}`}
	box.WithApp(desk)
	access, err := box.OpenPersona(t.Context(), "run-chat", &keeperPersona{})
	require.NoError(t, err)
	token := tokenOf(t, access)
	other, err := box.OpenPersona(t.Context(), "run-other", &keeperPersona{persona: "dinesh"})
	require.NoError(t, err)
	for _, name := range toolNames(t, client, tokenOf(t, other)) {
		require.False(t, strings.HasPrefix(name, "app_"), "only the host's own chat has %s", name)
	}
	return desk, func(tool, args string) (string, bool) {
		_, body := call(client, token, tool, args)
		result := body["result"].(map[string]any)
		failed, _ := result["isError"].(bool)
		return result["content"].([]any)[0].(map[string]any)["text"].(string), failed
	}
}

func TestAppTools_ReadAPageAndRunACommand(t *testing.T) {
	desk, use := appRig(t)

	text, failed := use("app_read", `{"page":"persona","id":"dinesh"}`)
	require.False(t, failed)
	require.Equal(t, desk.body, text)
	_, failed = use("app_change", `{"command":"persona.hire","payload":{"persona_id":"dinesh"}}`)
	require.False(t, failed)

	require.Equal(t, []string{"persona:dinesh"}, desk.pages)
	require.Equal(t, []string{`persona.hire{"persona_id":"dinesh"}`}, desk.changes)
}

func TestAppTools_OnlyTheOwnersOwnMessageChangesTheAppAndOnlyWhileTheyAreTheHost(t *testing.T) {
	desk, use := appRig(t)
	const hire = `{"command":"persona.hire","payload":{"persona_id":"dinesh"}}`
	desk.notAsked = true
	text, failed := use("app_change", hire)
	require.True(t, failed)
	require.Contains(t, text, "did not start with the owner's own message")
	_, failed = use("app_read", `{"page":"team"}`)
	require.False(t, failed)

	desk.notAsked, desk.demoted = false, true
	for tool, args := range map[string]string{"app_change": hire, "app_read": `{"page":"team"}`} {
		text, failed := use(tool, args)
		require.True(t, failed, tool)
		require.Contains(t, text, "you are no longer the host")
	}
	require.Empty(t, desk.changes)
}

func TestAppTools_SayWhyAndCutAVeryLongPage(t *testing.T) {
	desk, use := appRig(t)
	desk.refuse = fmt.Errorf("%w: the office is full", domain.ErrInvalid)
	text, failed := use("app_change", `{"command":"persona.hire","payload":{}}`)
	require.True(t, failed)
	require.Contains(t, text, "the office is full")

	desk.refuse, desk.body = nil, strings.Repeat("é", 40_000)
	text, failed = use("app_read", `{"page":"team"}`)
	require.False(t, failed)
	require.Less(t, len(text), 61_000)
	require.Contains(t, text, "left out because it is long")
	require.NotContains(t, text, "\uFFFD")
}
