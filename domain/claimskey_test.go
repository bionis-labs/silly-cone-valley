package domain_test

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func keyBoard(t *testing.T) []domain.Task {
	t.Helper()
	return []domain.Task{
		scopedTask(t, claimsTaskA, projectUID, "src/**", "docs/*.md"),
		scopedTask(t, claimsTaskB, projectUID, "lib/x.go"),
	}
}

func TestClaimsKeyOf_ChangesWhenAnyInputOfTheComparisonChanges(t *testing.T) {
	base := domain.ClaimsKeyOf(keyBoard(t))
	second := keyBoard(t)[1]
	first := keyBoard(t)[0]
	cases := map[string][]domain.Task{
		"a pattern text":            {scopedTask(t, claimsTaskA, projectUID, "src/**", "docs/*.mdx"), second},
		"the pattern order":         {scopedTask(t, claimsTaskA, projectUID, "docs/*.md", "src/**"), second},
		"a pattern added":           {scopedTask(t, claimsTaskA, projectUID, "src/**", "docs/*.md", "cmd/**"), second},
		"a pattern removed":         {scopedTask(t, claimsTaskA, projectUID, "src/**"), second},
		"a pattern repeated":        {scopedTask(t, claimsTaskA, projectUID, "src/**", "docs/*.md", "docs/*.md"), second},
		"the project of a task":     {first, scopedTask(t, claimsTaskB, claimsOther, "lib/x.go")},
		"the id of a task":          {first, scopedTask(t, claimsTaskC, projectUID, "lib/x.go")},
		"a task opened":             {first, second, scopedTask(t, claimsTaskC, projectUID, "cmd/**")},
		"a task gone":               {first},
		"a task cancelled":          {first, walkTask(t, second, domain.TaskStateCancelled)},
		"a task done":               {first, walkTask(t, goalTaskWithScope(t, claimsTaskB, "lib/x.go"), domain.TaskStateDone)},
		"where a pattern ends":      {scopedTask(t, claimsTaskA, projectUID, "src/**", "docs/*.m", "d"), second},
		"which task owns a pattern": {scopedTask(t, claimsTaskA, projectUID, "src/**"), scopedTask(t, claimsTaskB, projectUID, "docs/*.md", "lib/x.go")},
	}
	for name, board := range cases {
		t.Run(name, func(t *testing.T) {
			require.NotEqual(t, base, domain.ClaimsKeyOf(board))
		})
	}
}

func TestClaimsKeyOf_TextThatLooksLikeTheNextFieldCannotForgeAnotherBoard(t *testing.T) {
	cases := map[string][2][]domain.Task{
		"a pattern split in two": {
			{scopedTask(t, claimsTaskA, projectUID, "src/ab", "c")},
			{scopedTask(t, claimsTaskA, projectUID, "src/a", "bc")},
		},
		"patterns that spell out the next task": {
			{scopedTask(t, claimsTaskA, projectUID, "p", claimsTaskB, claimsOther, "q")},
			{scopedTask(t, claimsTaskA, projectUID, "p"), scopedTask(t, claimsTaskB, claimsOther, "q")},
		},
	}
	for name, boards := range cases {
		t.Run(name, func(t *testing.T) {
			require.NotEqual(t, domain.ClaimsKeyOf(boards[0]), domain.ClaimsKeyOf(boards[1]))
		})
	}
}

func TestClaimsKeyOf_IgnoresWhatTheComparisonNeverReads(t *testing.T) {
	board := keyBoard(t)
	base := domain.ClaimsKeyOf(board)
	research, _, err := domain.CreateGoalTask(taskID(t), projectOf(t), goalID(t), nil, domain.RoleResearcher, domain.KindResearch, domain.SizeS, 0, scopedContract(t, "internal/**"), at)
	require.NoError(t, err)
	with := func(extra domain.Task) []domain.Task { return append(slices.Clone(board), extra) }

	require.Equal(t, base, domain.ClaimsKeyOf([]domain.Task{board[1], board[0]}), "the order of the input")
	require.Equal(t, base, domain.ClaimsKeyOf(with(research)), "a research task")
	require.Equal(t, base, domain.ClaimsKeyOf(with(scopedTask(t, claimsTaskC, projectUID))), "a task with no scope")
	require.Equal(t, base, domain.ClaimsKeyOf(with(walkTask(t, scopedTask(t, claimsTaskC, projectUID, "cmd/**"), domain.TaskStateCancelled))), "a cancelled task")
	ready := goalTaskWithScope(t, claimsTaskA, "src/**", "docs/*.md")
	active := walkTask(t, ready, domain.TaskStateActive)
	require.Equal(t, domain.ClaimsKeyOf([]domain.Task{ready, board[1]}), domain.ClaimsKeyOf([]domain.Task{active, board[1]}), "a task that starts keeps its claim")
}
