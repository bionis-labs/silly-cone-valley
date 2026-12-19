package domain_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestParseDeliveryTarget_AcceptsTheFourStopsAndRefusesMergedAndStrangers(t *testing.T) {
	for _, raw := range []string{"local", "pushed", "draft_pr", "open_pr"} {
		stage, err := domain.ParseDeliveryTarget(raw)
		require.NoError(t, err, raw)
		require.Equal(t, domain.DeliveryStage(raw), stage)
	}
	for _, raw := range []string{"merged", "", "push", "Draft_PR"} {
		_, err := domain.ParseDeliveryTarget(raw)
		require.ErrorIs(t, err, domain.ErrInvalid, raw)
	}
	merged, err := domain.ParseDeliveryStage("merged")
	require.NoError(t, err)
	require.Equal(t, domain.StageMerged, merged)
}

func TestDeliveryStage_ReachesAndCapsInTheOrderOfTheLadder(t *testing.T) {
	require.Equal(t, []domain.DeliveryStage{domain.StageLocal, domain.StagePushed, domain.StageDraftPR, domain.StageOpenPR, domain.StageMerged}, domain.DeliveryStages())
	require.True(t, domain.StageOpenPR.Reaches(domain.StageDraftPR))
	require.True(t, domain.StageDraftPR.Reaches(domain.StageDraftPR))
	require.False(t, domain.StagePushed.Reaches(domain.StageDraftPR))
	require.Equal(t, domain.StagePushed, domain.StagePushed.CappedAt(domain.StageOpenPR), "pushed is below open_pr, whatever the letters sort to")
	require.Equal(t, domain.StageOpenPR, domain.StageMerged.CappedAt(domain.StageOpenPR))
	require.False(t, domain.StagePushed.HasPullRequest())
	require.True(t, domain.StageDraftPR.HasPullRequest())
	require.Equal(t, domain.StageDraftPR, domain.DefaultDeliveryTarget)
}

func TestLanding_StageComesFromThePullRequestPhaseThenFromThePush(t *testing.T) {
	branch, err := domain.ParseBranch("scv/x")
	require.NoError(t, err)
	local := domain.LocalLanding(branch)
	pushed, err := domain.ParseLanding(branch, true, "", "")
	require.NoError(t, err)
	pull, err := domain.ParseLanding(branch, true, "https://github.com/o/r/pull/1", "")
	require.NoError(t, err)

	require.Equal(t, domain.StageLocal, local.Stage(""))
	require.Equal(t, domain.StagePushed, pushed.Stage(""))
	require.Equal(t, domain.StageDraftPR, pull.Stage(""), "an unknown phase reads as a draft")
	require.Equal(t, domain.StageDraftPR, pull.Stage(domain.PullPhaseDraft))
	require.Equal(t, domain.StageOpenPR, pull.Stage(domain.PullPhaseOpen))
	require.Equal(t, domain.StageMerged, pull.Stage(domain.PullPhaseMerged))
	require.Equal(t, domain.StagePushed, pull.Stage(domain.PullPhaseClosed), "a closed pull request leaves the branch pushed")
	require.True(t, pull.Pushed(), "a pull request address means the branch is on the remote")
	require.False(t, local.Pushed())
}
