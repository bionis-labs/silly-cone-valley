package domain_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const pullAddress = "https://github.com/o/r/pull/12"

func pullTarget(t *testing.T) domain.PullTarget {
	t.Helper()
	target, err := domain.ParsePullTarget(pullAddress, "feature/login", "repo")
	require.NoError(t, err)
	return target
}

func pullGoal(t *testing.T) domain.Goal {
	t.Helper()
	base, err := domain.ParseGitHash(commitA)
	require.NoError(t, err)
	brief, err := domain.ParseBrief("Fix the login test.")
	require.NoError(t, err)
	goal, events, err := domain.SubmitGoalOnPullRequest(goalID(t), "p", brief, []domain.RootCommit{{Root: "repo", Commit: base}, {Root: "docs", Commit: base}}, pullTarget(t), at, nil)
	require.NoError(t, err)
	require.Equal(t, pullTarget(t), events[0].(domain.GoalSubmitted).PullTarget)
	return goal
}

func readyPullGoal(t *testing.T) domain.Goal {
	t.Helper()
	goal, ev, err := pullGoal(t).Propose(goodPlan(t), at)
	goal = advanceGoal(t, goal, ev, err)
	goal, ev, err = goal.Approve(goalTaskIDs(t), at)
	goal = advanceGoal(t, goal, ev, err)
	goal, ev, err = goal.Finish(allDone, at)
	return advanceGoal(t, goal, ev, err)
}

func TestParsePullAddress_OnlyAPullRequestOnGitHub(t *testing.T) {
	ref, err := domain.ParsePullAddress(pullAddress)
	require.NoError(t, err)
	require.Equal(t, domain.PullRef{Repo: "o/r", Number: 12}, ref)
	for _, bad := range []string{"", "-h", "http://github.com/o/r/pull/1", "https://github.com/o/r/issues/1", "https://github.com/o/r/pull/1/files", "https://evil.example/o/r/pull/1", "https://github.com/o/r/pull/0", "https://github.com/o/pull/1"} {
		_, err := domain.ParsePullAddress(bad)
		require.ErrorIs(t, err, domain.ErrInvalid, bad)
	}
}

func TestParsePullTarget_TheBranchNeedsNoScvPrefixButMustBeABranchName(t *testing.T) {
	target, err := domain.ParsePullTarget(pullAddress, "main-fix", "repo")
	require.NoError(t, err)
	require.Equal(t, "main-fix", target.Branch().String())
	require.False(t, target.IsZero())
	require.True(t, domain.PullTarget{}.IsZero())
	for _, bad := range [][3]string{{pullAddress, "bad name", "repo"}, {pullAddress, "", "repo"}, {pullAddress, "x", ""}, {"nope", "x", "repo"}} {
		_, err := domain.ParsePullTarget(bad[0], bad[1], domain.RootID(bad[2]))
		require.ErrorIs(t, err, domain.ErrInvalid, bad)
	}
}

func TestGoal_AGoalOnAPullRequestKeepsItsOwnBranchAndShipsToThePullRequestBranch(t *testing.T) {
	goal := readyPullGoal(t)

	require.Equal(t, pullTarget(t), goal.PullTarget())
	require.Equal(t, "scv/fix-the-login-test", goal.Branch().String())
	require.Equal(t, "feature/login", goal.LandingBranch("repo").String())
	require.Equal(t, goal.Branch(), goal.LandingBranch("docs"))
	require.True(t, mustGoal(t).PullTarget().IsZero())
}

func TestGoal_ShippingOnAPullRequestNeedsItsBranchOnTheTargetRootAndTheGoalBranchOnOthers(t *testing.T) {
	goal := readyPullGoal(t)
	landing := func(root domain.RootID, branch domain.Branch) domain.RootLanding {
		l, err := domain.ParseLanding(branch, true, pullAddress, "")
		require.NoError(t, err)
		return domain.RootLanding{Root: root, Landing: l}
	}

	_, _, err := goal.Ship([]domain.RootLanding{landing("repo", goal.Branch())}, at)
	require.ErrorIs(t, err, domain.ErrInvalid)
	_, _, err = goal.Ship([]domain.RootLanding{landing("docs", goal.PullTarget().Branch())}, at)
	require.ErrorIs(t, err, domain.ErrInvalid)

	shipped, events, err := goal.Ship([]domain.RootLanding{landing("repo", goal.PullTarget().Branch()), landing("docs", goal.Branch())}, at)
	require.NoError(t, err)
	require.Len(t, events, 1)
	restored, err := domain.RestoreGoal(shipped.Snapshot())
	require.NoError(t, err)
	require.Equal(t, shipped, restored)
}

func TestSubmitGoalOnPullRequest_TheRootNeedsABaseCommit(t *testing.T) {
	base, err := domain.ParseGitHash(commitA)
	require.NoError(t, err)
	brief, err := domain.ParseBrief("Fix it.")
	require.NoError(t, err)

	_, _, err = domain.SubmitGoalOnPullRequest(goalID(t), "p", brief, []domain.RootCommit{{Root: "other", Commit: base}}, pullTarget(t), at, nil)

	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestRestoreGoal_ThePullTargetSurvivesASnapshotAndAHalfTargetIsRefused(t *testing.T) {
	goal := pullGoal(t)

	restored, err := domain.RestoreGoal(goal.Snapshot())
	require.NoError(t, err)
	require.Equal(t, goal, restored)

	half := goal.Snapshot()
	half.PullBranch = ""
	_, err = domain.RestoreGoal(half)
	require.ErrorIs(t, err, domain.ErrInvalid)

	foreign := goal.Snapshot()
	foreign.PullRoot = "elsewhere"
	_, err = domain.RestoreGoal(foreign)
	require.ErrorIs(t, err, domain.ErrInvalid)
}
