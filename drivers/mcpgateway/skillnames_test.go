package mcpgateway_test

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/usecases/room"
)

var toolLike = regexp.MustCompile("`((?:owner|work|task|plan|review|research|web|records|memory|knowledge|room|commit|goal|schedule|schedules|project|projects|app)_[a-z_]+)`")

func TestShippedSkills_EveryGatewayToolTheyNameExists(t *testing.T) {
	box, client, builder := toolboxRig(t)
	box.WithAsks(&stubAsker{})
	box.WithKnowledge(&stubKnowledge{})
	box.WithProgress(&stubKeeper{})
	box.WithShares(&stubSharer{})
	builder.inputs = true
	_, _, researcher := researchRig(t)
	researcher.inputs = true

	var served []string
	collect := func(token string) { served = append(served, toolNames(t, client, token)...) }
	access, err := box.Open(t.Context(), "run-build", builder)
	require.NoError(t, err)
	collect(tokenOf(t, access))
	access, err = box.OpenHost(t.Context(), "run-host", &stubHost{})
	require.NoError(t, err)
	collect(tokenOf(t, access))
	access, err = box.OpenPersona(t.Context(), "run-persona", &stubPersona{})
	require.NoError(t, err)
	collect(tokenOf(t, access))
	box.WithSchedules(newStubDesk())
	box.WithProjects(&stubProjects{})
	box.WithApp(&stubApp{})
	access, err = box.OpenPersona(t.Context(), "run-host-chat", &keeperPersona{})
	require.NoError(t, err)
	collect(tokenOf(t, access))
	access, err = box.OpenReview(t.Context(), "run-review", &stubReviewer{})
	require.NoError(t, err)
	collect(tokenOf(t, access))
	access, err = box.OpenResearch(t.Context(), "run-research", researcher)
	require.NoError(t, err)
	collect(tokenOf(t, access))
	access, err = box.OpenResearchReview(t.Context(), "run-research-review", &stubResearchReviewer{inputs: true})
	require.NoError(t, err)
	collect(tokenOf(t, access))
	access, err = box.OpenRoomTurn(t.Context(), "run-say", room.ToolSay, &stubRoom{}, true)
	require.NoError(t, err)
	collect(tokenOf(t, access))
	access, err = box.OpenRoomTurn(t.Context(), "run-moderate", room.ToolModerate, &stubRoom{}, false)
	require.NoError(t, err)
	collect(tokenOf(t, access))

	files, err := filepath.Glob("../skillfs/skills/*/SKILL.md")
	require.NoError(t, err)
	require.NotEmpty(t, files)
	for _, file := range files {
		text, err := os.ReadFile(file)
		require.NoError(t, err)
		for _, match := range toolLike.FindAllStringSubmatch(string(text), -1) {
			require.True(t, slices.Contains(served, match[1]), "%s names %s, which no run is given", file, match[1])
		}
	}
}
