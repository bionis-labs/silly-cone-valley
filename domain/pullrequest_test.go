package domain_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestShippedPullRequest_OnlyAShippedGoalWithAPullRequestInThatRootIsAskedAbout(t *testing.T) {
	compareOnly, err := domain.ParseLanding(goalIn(t, domain.GoalStateReadyToShip).Branch(), true, "", "https://github.com/o/r/compare/main...x")
	require.NoError(t, err)
	withoutPullRequest, _, err := goalIn(t, domain.GoalStateReadyToShip).Ship(inRepo(compareOnly), at)
	require.NoError(t, err)
	cases := []struct {
		name string
		goal domain.Goal
		root domain.RootID
		want string
	}{
		{"shipped with a pull request", goalIn(t, domain.GoalStateShipped), "repo", "https://github.com/o/r/pull/2"},
		{"shipped, asked about another root", goalIn(t, domain.GoalStateShipped), "other", ""},
		{"shipped with only a compare address", withoutPullRequest, "repo", ""},
		{"ready to ship", goalIn(t, domain.GoalStateReadyToShip), "repo", ""},
		{"running", goalIn(t, domain.GoalStateRunning), "repo", ""},
		{"cancelled", goalIn(t, domain.GoalStateCancelled), "repo", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			address, ask := c.goal.ShippedPullRequest(c.root)
			require.Equal(t, c.want, address)
			require.Equal(t, c.want != "", ask)
		})
	}
}

func TestParsePullRequest_OnlyAMergedPullRequestWithAHeadCommitRetiresABranch(t *testing.T) {
	cases := []struct {
		name, state, head string
		merged, refused   bool
	}{
		{"merged", "MERGED", commitA, true, false},
		{"open", "OPEN", commitA, false, false},
		{"closed without a merge", "CLOSED", commitA, false, false},
		{"a state gh never gives", "DRAFT", commitA, false, true},
		{"lower case", "merged", commitA, false, true},
		{"no state", "", commitA, false, true},
		{"no head", "MERGED", "", false, true},
		{"a short head", "MERGED", "a1a1a1a", false, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			pr, err := domain.ParsePullRequest(c.state, c.head)
			if c.refused {
				require.Error(t, err)
				require.False(t, pr.Merged())
				return
			}
			require.NoError(t, err)
			require.Equal(t, c.merged, pr.Merged())
			require.Equal(t, commitA, pr.Head().String())
		})
	}
}
