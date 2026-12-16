package mcpgateway_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

type switchedPersona struct {
	stubPersona
	notes bool
}

func (p *switchedPersona) NotesEnabled(context.Context) bool { return p.notes }

func TestPersonaTools_ARunOfAPersonaWhoseNotesAreOffIsNotOfferedMemorySaveAndNeverIssuedItsName(t *testing.T) {
	box, client, _ := toolboxRig(t)

	access, err := box.OpenPersona(t.Context(), "run-1", &switchedPersona{notes: false})

	require.NoError(t, err)
	require.Equal(t, []string{"commit_read", "goal_suggest", "memory_recall"}, toolNames(t, client, tokenOf(t, access)))
	require.ElementsMatch(t, []string{"mcp__scv__commit_read", "mcp__scv__goal_suggest", "mcp__scv__memory_recall"}, access.Tools)
}

func TestPersonaTools_ARunOfAPersonaWhoseNotesAreOnKeepsMemorySave(t *testing.T) {
	box, client, _ := toolboxRig(t)

	access, err := box.OpenPersona(t.Context(), "run-1", &switchedPersona{notes: true})

	require.NoError(t, err)
	require.Contains(t, toolNames(t, client, tokenOf(t, access)), "memory_save")
}
