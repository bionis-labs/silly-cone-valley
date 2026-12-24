package e2e_test

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestChatSearchWalk_AMessageSentToAPersonaIsFoundAfterARestart(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("builds and runs the engine")
	}
	root, home := newRoot(t)
	e := startEngine(t, root, home)
	id := e.startRun("erlich", "where is the zeppelin")
	e.turnsReach(id, 1)
	require.NoError(t, e.terminate())

	e = startEngine(t, root, home)
	var found struct {
		Results []struct {
			Persona string `json:"persona"`
			Run     string `json:"run"`
			Role    string `json:"role"`
		} `json:"results"`
	}
	e.get("/api/v1/snapshot/chat-search?q=zeppel&persona=erlich", &found)

	require.NotEmpty(t, found.Results)
	oldest := found.Results[len(found.Results)-1]
	require.Equal(t, []string{"erlich", id, "owner"}, []string{oldest.Persona, oldest.Run, oldest.Role})
}
