package task_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestBoard_TellsForEachProjectWhetherItsLatestCheckedPlanQualifiedAndWhy(t *testing.T) {
	r := newRig(t)
	view := r.project(t)
	id, err := domain.ParseProjectID(view.ID)
	require.NoError(t, err)
	plan, err := domain.ParsePlan(domain.PlanInput{Rationale: "one", Items: []domain.PlanItemInput{{Key: "a", Role: "builder", Size: "S", Contract: domain.ContractInput{Title: "A", Objective: "Do a.", Criteria: []string{"a works"}}, Review: domain.ReviewChoiceInput{Level: "full", Reason: "The test plan asks for the whole review."}}}})
	require.NoError(t, err)
	brief, err := domain.ParseBrief("Add a /version endpoint")
	require.NoError(t, err)
	root, err := domain.ParseGitHash(commitA)
	require.NoError(t, err)
	for i, firstPlan := range []bool{true, false} {
		g, _ := domain.SubmitGoal(domain.GoalID("9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a0"+string(rune('1'+i))), id, brief, []domain.RootCommit{{Root: "repo", Commit: root}}, r.env.now)
		g, _, err = g.Propose(plan, r.env.now)
		require.NoError(t, err)
		verdict := domain.AutoApproval(domain.AutoApprovalCase{Floor: domain.Cast(), Plan: plan.Input(), Settings: domain.DefaultAutoApproval(), FirstPlan: firstPlan})
		g, _, err = g.CheckAutoApproval(verdict, r.env.now)
		require.NoError(t, err)
		require.NoError(t, r.store.SaveGoal(t.Context(), g))
		board, err := r.svc.Board(t.Context())
		require.NoError(t, err)
		check := board.Projects[0].LastCheck
		require.NotNil(t, check)
		require.Equal(t, g.ID().String(), check.GoalID)
		require.Equal(t, !firstPlan, check.Qualified)
		require.Equal(t, !firstPlan, check.Held)
		require.Equal(t, verdict.Reason(), check.Reason)
	}
}

func TestBoard_TheLastCheckIsThePlanCheckedMostRecentlyNotTheLastGoalOnTheBoard(t *testing.T) {
	r := newRig(t)
	view := r.project(t)
	id, err := domain.ParseProjectID(view.ID)
	require.NoError(t, err)
	plan, err := domain.ParsePlan(domain.PlanInput{Rationale: "one", Items: []domain.PlanItemInput{{Key: "a", Role: "builder", Size: "S", Contract: domain.ContractInput{Title: "A", Objective: "Do a.", Criteria: []string{"a works"}}, Review: domain.ReviewChoiceInput{Level: "full", Reason: "The test plan asks for the whole review."}}}})
	require.NoError(t, err)
	root, err := domain.ParseGitHash(commitA)
	require.NoError(t, err)
	proposed := func(uid, text string) domain.Goal {
		brief, err := domain.ParseBrief(text)
		require.NoError(t, err)
		g, _ := domain.SubmitGoal(domain.GoalID(uid), id, brief, []domain.RootCommit{{Root: "repo", Commit: root}}, r.env.now)
		g, _, err = g.Propose(plan, r.env.now)
		require.NoError(t, err)
		require.NoError(t, r.store.SaveGoal(t.Context(), g))
		return g
	}
	checked := func(g domain.Goal, firstPlan bool, at time.Time) {
		verdict := domain.AutoApproval(domain.AutoApprovalCase{Floor: domain.Cast(), Plan: plan.Input(), Settings: domain.DefaultAutoApproval(), FirstPlan: firstPlan})
		g, _, err := g.CheckAutoApproval(verdict, at)
		require.NoError(t, err)
		require.NoError(t, r.store.SaveGoal(t.Context(), g))
	}
	earlier := proposed("9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a01", "Planned again later")
	later := proposed("9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a02", "Added after it")
	checked(later, true, r.env.now)
	checked(earlier, false, r.env.now.Add(time.Minute))

	board, err := r.svc.Board(t.Context())
	require.NoError(t, err)

	stored, err := r.store.Board(t.Context())
	require.NoError(t, err)
	require.Equal(t, later.ID(), stored.Goals[len(stored.Goals)-1].ID(), "the other goal is the last on the board")
	check := board.Projects[0].LastCheck
	require.NotNil(t, check)
	require.Equal(t, earlier.ID().String(), check.GoalID)
	require.Equal(t, "proposed", check.State)
	require.True(t, check.Held)
}
