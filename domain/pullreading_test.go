package domain_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestParsePullReviewVerdict_AcceptsTheThreeVerdictsOnly(t *testing.T) {
	for _, ok := range []string{"comment", "approve", "request_changes"} {
		verdict, err := domain.ParsePullReviewVerdict(ok)
		require.NoError(t, err)
		require.Equal(t, ok, string(verdict))
	}
	for _, bad := range []string{"", "approved", "APPROVE", "--approve", "request-changes"} {
		_, err := domain.ParsePullReviewVerdict(bad)
		require.ErrorIs(t, err, domain.ErrInvalid, bad)
	}
}

func TestParsePullReviewBody_OnlyAnApprovalMayBeEmptyAndTheTextIsCapped(t *testing.T) {
	body, err := domain.ParsePullReviewBody(domain.PullReviewApprove, "  \n")
	require.NoError(t, err)
	require.Empty(t, body)
	for _, verdict := range []domain.PullReviewVerdict{domain.PullReviewComment, domain.PullReviewRequestChanges} {
		_, err := domain.ParsePullReviewBody(verdict, " \t")
		require.ErrorIs(t, err, domain.ErrInvalid)
	}
	_, err = domain.ParsePullReviewBody(domain.PullReviewComment, strings.Repeat("é", domain.MaxPullReviewRunes))
	require.NoError(t, err)
	_, err = domain.ParsePullReviewBody(domain.PullReviewComment, strings.Repeat("é", domain.MaxPullReviewRunes+1))
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestPullReading_TextSaysWhoWroteWhatAndWhetherTheChecksAreGreen(t *testing.T) {
	reading := domain.PullReading{
		Address: "https://github.com/o/r/pull/7", Title: "Fix login", Body: "", Author: "zed", State: domain.PullOpen, Draft: true, Base: "main", Head: "fix/login",
		Checks:   []domain.PullCheck{{Name: "lint", Result: "success"}, {Name: "test", Result: "failure"}},
		Decision: domain.DecisionChangesRequested,
		Opinions: []domain.PullOpinion{{Author: "amy", State: "CHANGES_REQUESTED", Body: "Please add a test."}},
		Diff:     "diff --git a/x b/x",
	}

	text := reading.Text()

	for _, want := range []string{"Title: Fix login", "Author: zed", "State: open (draft)", "Branches: fix/login into main", "Checks: 1 of 2 are not green", "- test: failure",
		"decision changes_requested", "- amy: CHANGES_REQUESTED: Please add a test.", "Description:\n(none)", "Diff:\ndiff --git a/x b/x"} {
		require.Contains(t, text, want)
	}
}

func TestPullReading_TextWithoutChecksOrReviewsSaysSo(t *testing.T) {
	text := domain.PullReading{Address: "a", State: domain.PullMerged, Checks: []domain.PullCheck{{Name: "lint", Result: "skipped"}}}.Text()

	require.Contains(t, text, "Checks: all 1 green")
	require.Contains(t, text, "Reviews: none yet")
	require.NotContains(t, domain.PullReading{}.Text(), "green")
	require.Contains(t, domain.PullReading{}.Text(), "Checks: none reported")
}
