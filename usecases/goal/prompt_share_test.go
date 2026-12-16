package goal_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
)

func TestBuildHostPrompt_TellsAPlannerInARepositoryItMayShowAHandoutWithOwnerShare(t *testing.T) {
	prompt := goal.BuildHostPrompt(newGoal(t, "Add Version()"), "Demo", nil, goal.RepoSummary{}, fullFloor(t), nil, nil)

	require.Contains(t, prompt, "show it with "+domain.GatewayToolPrefix+"owner_share; it is a handout and is never part of the plan")
}
