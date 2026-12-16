package goal_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
)

func TestBuildHostPrompt_TheLoadBlockListsEachRoleOnOneLineAndSaysWhenToAskForAnotherPerson(t *testing.T) {
	loads := []domain.RoleLoad{
		{Role: domain.RoleBuilder, People: 3, Busy: 3, Waiting: 4},
		{Role: domain.RoleQA, People: 1, Busy: 0, Waiting: 1},
		{Role: domain.RoleArchitect, Waiting: 2},
	}

	prompt := goal.BuildHostPrompt(newGoal(t, "Add Version()"), "Demo", nil, goal.RepoSummary{}, fullFloor(t), nil, loads)

	block := prompt[strings.Index(prompt, "Current load by role"):strings.Index(prompt, "Who the owner can still hire")]
	require.Equal(t, "Current load by role, across every project (the engine counts it):\n"+
		"- builder: 3 people, 3 busy, 4 tasks waiting for one\n"+
		"- qa: 1 person, 0 busy, 1 task waiting for one\n"+
		"- architect: 0 people, 0 busy, 2 tasks waiting for one\n"+
		"When tasks wait for a role and nobody of that role is idle, the tasks of a new goal for that role queue behind them. The owner may run several projects at once, so when the waiting tasks plus this plan's tasks for a role clearly exceed its people, ask in team_needs for one more person of that role than the floor has, and say why in the reason. The owner decides. Do not shrink the plan to fit the team.\n\n", block)
	require.Less(t, strings.Index(prompt, "Who is on the floor now"), strings.Index(prompt, "Current load by role"), "the load follows the floor list")
	require.Contains(t, prompt, "which is the whole number of people of that role you want with those already on the floor")
}

func TestBuildHostPrompt_WithNothingToSayAboutLoadTheBlockIsLeftOut(t *testing.T) {
	prompt := goal.BuildHostPrompt(newGoal(t, "Add Version()"), "Demo", nil, goal.RepoSummary{}, fullFloor(t), nil, nil)

	require.NotContains(t, prompt, "Current load by role")
	require.NotContains(t, prompt, "queue behind them")
}

func TestBuildHostPrompt_TheLoadBlockIsBoundedWhateverTheNumbers(t *testing.T) {
	var loads []domain.RoleLoad
	for range 40 {
		loads = append(loads, domain.RoleLoad{Role: domain.RoleBuilder, People: 16, Busy: 16, Waiting: 99999})
	}

	prompt := goal.BuildHostPrompt(newGoal(t, "Add Version()"), "Demo", nil, goal.RepoSummary{}, fullFloor(t), nil, loads)

	require.Contains(t, prompt, "- and ")
	require.Less(t, strings.Count(prompt, "tasks waiting for one"), 12)
}
