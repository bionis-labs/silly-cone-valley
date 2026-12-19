package integrate_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type fakePulls struct {
	phase   string
	err     error
	readied []string
	merged  []string
}

func (f *fakePulls) PullRequestPhase(context.Context, string) (string, error) { return f.phase, f.err }

func (f *fakePulls) MarkPullRequestReady(_ context.Context, address string) error {
	f.readied = append(f.readied, address)
	return f.err
}

func (f *fakePulls) MergePullRequest(_ context.Context, address string) error {
	f.merged = append(f.merged, address)
	return f.err
}

func TestShip_ToTheLocalStageKeepsTheBranchAndPushesNothing(t *testing.T) {
	r := newRig(t)
	goal := r.readyGoal(t)

	got, err := r.svc.Ship(t.Context(), goal.ID(), domain.StageLocal)

	require.NoError(t, err)
	require.Equal(t, domain.GoalStateShipped, got.Goal.State())
	require.Empty(t, r.lander.reqs)
	landing := got.Goal.Landings()[0].Landing
	require.Equal(t, goal.Branch(), landing.Branch())
	require.Equal(t, domain.StageLocal, landing.Stage(domain.PullPhaseDraft))
}

func TestShip_ToThePushedStageAsksTheLanderForAPushOnly(t *testing.T) {
	r := newRig(t)
	goal := r.readyGoal(t)

	got, err := r.svc.Ship(t.Context(), goal.ID(), domain.StagePushed)

	require.NoError(t, err)
	require.Len(t, r.lander.reqs, 1)
	require.Equal(t, domain.StagePushed, r.lander.reqs[0].Stage)
	require.Equal(t, domain.StagePushed, got.Goal.Landings()[0].Landing.Stage(domain.PullPhaseDraft))
}

func TestShip_AGoalKeptLocalCanSkipStraightToAnOpenPullRequestAndTheEnginePushesForIt(t *testing.T) {
	r := newRig(t)
	goal := r.readyGoal(t)
	_, err := r.svc.Ship(t.Context(), goal.ID(), domain.StageLocal)
	require.NoError(t, err)
	r.svc.WithPullRequests(&fakePulls{phase: "open"})

	got, err := r.svc.Ship(t.Context(), goal.ID(), domain.StageOpenPR)

	require.NoError(t, err)
	require.Len(t, r.lander.reqs, 1)
	require.Equal(t, domain.StageOpenPR, r.lander.reqs[0].Stage)
	require.Equal(t, r.git.tip(goal.ID()).Commit(), r.lander.reqs[0].Commit)
	require.Equal(t, "https://github.com/o/r/pull/9", got.Goal.Landings()[0].Landing.PullRequest())
	require.Equal(t, domain.GoalStateShipped, r.goal(t, goalUID).State())
}

func TestShip_ADraftBecomesOpenThroughTheHostWithoutAnotherPush(t *testing.T) {
	r := newRig(t)
	goal := r.readyGoal(t)
	pulls := &fakePulls{phase: "draft"}
	r.svc.WithPullRequests(pulls)
	_, err := r.svc.Ship(t.Context(), goal.ID(), domain.StageDraftPR)
	require.NoError(t, err)
	require.Len(t, r.lander.reqs, 1)

	_, err = r.svc.Ship(t.Context(), goal.ID(), domain.StageOpenPR)

	require.NoError(t, err)
	require.Len(t, r.lander.reqs, 1)
	require.Equal(t, []string{"https://github.com/o/r/pull/9"}, pulls.readied)
	require.Empty(t, pulls.merged)
}

func TestShip_MergeFromAPushedBranchOpensThePullRequestFirstAndThenMerges(t *testing.T) {
	r := newRig(t)
	goal := r.readyGoal(t)
	pulls := &fakePulls{phase: "open"}
	r.svc.WithPullRequests(pulls)
	_, err := r.svc.Ship(t.Context(), goal.ID(), domain.StagePushed)
	require.NoError(t, err)

	_, err = r.svc.Ship(t.Context(), goal.ID(), domain.StageMerged)

	require.NoError(t, err)
	require.Len(t, r.lander.reqs, 2)
	require.Equal(t, domain.StageOpenPR, r.lander.reqs[1].Stage)
	require.Equal(t, []string{"https://github.com/o/r/pull/9"}, pulls.merged)
}

func TestShip_AStageAlreadyReachedChangesNothing(t *testing.T) {
	r := newRig(t)
	goal := r.readyGoal(t)
	pulls := &fakePulls{phase: "open"}
	r.svc.WithPullRequests(pulls)
	_, err := r.svc.Ship(t.Context(), goal.ID(), domain.StageOpenPR)
	require.NoError(t, err)

	_, err = r.svc.Ship(t.Context(), goal.ID(), domain.StageDraftPR)

	require.NoError(t, err)
	require.Len(t, r.lander.reqs, 1)
	require.Empty(t, pulls.readied)
	require.Empty(t, pulls.merged)
}

func TestShip_AMergeThatTheHostRefusesLeavesTheRecordedStageAlone(t *testing.T) {
	r := newRig(t)
	goal := r.readyGoal(t)
	pulls := &fakePulls{phase: "open"}
	r.svc.WithPullRequests(pulls)
	_, err := r.svc.Ship(t.Context(), goal.ID(), domain.StageOpenPR)
	require.NoError(t, err)
	pulls.err = errors.New("not mergeable")

	_, err = r.svc.Ship(t.Context(), goal.ID(), domain.StageMerged)

	require.ErrorContains(t, err, "not mergeable")
	require.Equal(t, domain.StageOpenPR, r.goal(t, goalUID).Landings()[0].Landing.Stage(domain.PullPhaseOpen))
}
