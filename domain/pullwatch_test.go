package domain_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const me = "zhad"

func sight(edit func(*domain.PullSight)) domain.PullSight {
	s := domain.PullSight{
		Ref: domain.PullRef{Repo: "bionis-labs/scv", Number: 7}, Title: "Add the thing", Address: "https://github.com/bionis-labs/scv/pull/7",
		Author: me, State: domain.PullOpen, Checks: domain.ChecksPassing,
	}
	if edit != nil {
		edit(&s)
	}
	return s
}

func kinds(events []domain.PullEvent) []domain.PullEventKind {
	var out []domain.PullEventKind
	for _, e := range events {
		out = append(out, e.Kind)
	}
	return out
}

func TestDiffPull_AWatchedPullThatDidNotChangeSaysNothing(t *testing.T) {
	t.Parallel()
	prev := sight(nil)
	require.Empty(t, domain.DiffPull(&prev, sight(nil), me))
}

func TestDiffPull_WhatHappensToMyOwnPull(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		edit func(*domain.PullSight)
		want []domain.PullEventKind
	}{
		"a new comment from someone else": {func(s *domain.PullSight) { s.Talk, s.LastVoice = 1, "dani" }, []domain.PullEventKind{domain.EventCommented}},
		"my own comment":                  {func(s *domain.PullSight) { s.Talk, s.LastVoice = 1, me }, nil},
		"a bot comment":                   {func(s *domain.PullSight) { s.Talk, s.LastVoice = 1, "codecov[bot]" }, nil},
		"changes requested":               {func(s *domain.PullSight) { s.Decision, s.LastVoice = domain.DecisionChangesRequested, "dani" }, []domain.PullEventKind{domain.EventChangesAsked}},
		"approved":                        {func(s *domain.PullSight) { s.Decision, s.LastVoice = domain.DecisionApproved, "dani" }, []domain.PullEventKind{domain.EventApproved}},
		"the checks turn red":             {func(s *domain.PullSight) { s.Checks = domain.ChecksFailing }, []domain.PullEventKind{domain.EventChecksFailed}},
		"a merge conflict":                {func(s *domain.PullSight) { s.Conflicts = true }, []domain.PullEventKind{domain.EventConflicts}},
		"it is merged":                    {func(s *domain.PullSight) { s.State = domain.PullMerged }, []domain.PullEventKind{domain.EventMerged}},
		"it is closed":                    {func(s *domain.PullSight) { s.State = domain.PullClosed }, []domain.PullEventKind{domain.EventClosed}},
		"the checks start running":        {func(s *domain.PullSight) { s.Checks = domain.ChecksPending }, nil},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			prev := sight(nil)
			require.Equal(t, c.want, kinds(domain.DiffPull(&prev, sight(c.edit), me)))
		})
	}
}

func TestDiffPull_RedChecksThatTurnGreenAreReported(t *testing.T) {
	t.Parallel()
	prev := sight(func(s *domain.PullSight) { s.Checks = domain.ChecksFailing })
	require.Equal(t, []domain.PullEventKind{domain.EventChecksPassed}, kinds(domain.DiffPull(&prev, sight(nil), me)))
}

func TestDiffPull_ASecondRedRunIsNotANewFailure(t *testing.T) {
	t.Parallel()
	prev := sight(func(s *domain.PullSight) { s.Checks = domain.ChecksFailing })
	require.Empty(t, domain.DiffPull(&prev, sight(func(s *domain.PullSight) { s.Checks = domain.ChecksFailing }), me))
}

func TestDiffPull_APullSomeoneElseOpenedAsksForMyReview(t *testing.T) {
	t.Parallel()
	theirs := func(s *domain.PullSight) { s.Author, s.ReviewRequested = "dani", true }
	events := domain.DiffPull(nil, sight(theirs), me)
	require.Equal(t, []domain.PullEventKind{domain.EventReviewRequested}, kinds(events))
	require.Equal(t, "dani", events[0].Actor)
}

func TestDiffPull_AReviewRequestOnAPullAlreadyKnownIsReportedOnce(t *testing.T) {
	t.Parallel()
	known := sight(func(s *domain.PullSight) { s.Author = "dani" })
	asked := sight(func(s *domain.PullSight) { s.Author, s.ReviewRequested = "dani", true })
	require.Equal(t, []domain.PullEventKind{domain.EventReviewRequested}, kinds(domain.DiffPull(&known, asked, me)))
	require.Empty(t, domain.DiffPull(&asked, asked, me))
}

func TestDiffPull_BeingMentionedIsReportedUnlessIAmAlreadyAsked(t *testing.T) {
	t.Parallel()
	mentioned := func(s *domain.PullSight) { s.Author, s.Mentioned = "dani", true }
	require.Equal(t, []domain.PullEventKind{domain.EventMentioned}, kinds(domain.DiffPull(nil, sight(mentioned), me)))
	both := func(s *domain.PullSight) { s.Author, s.Mentioned, s.ReviewRequested = "dani", true, true }
	require.Equal(t, []domain.PullEventKind{domain.EventReviewRequested}, kinds(domain.DiffPull(nil, sight(both), me)))
}

func TestDiffPull_AMyOwnPullAppearingIsNotNews(t *testing.T) {
	t.Parallel()
	require.Empty(t, domain.DiffPull(nil, sight(func(s *domain.PullSight) { s.Mentioned = true }), me))
}

func TestDiffPull_TalkOnAPullIDoNotTakePartInIsNotNews(t *testing.T) {
	t.Parallel()
	prev := sight(func(s *domain.PullSight) { s.Author = "dani" })
	require.Empty(t, domain.DiffPull(&prev, sight(func(s *domain.PullSight) { s.Author, s.Talk, s.LastVoice = "dani", 3, "erlich" }), me))
}

func TestDiffPull_TalkOnAPullIReviewIsNews(t *testing.T) {
	t.Parallel()
	prev := sight(func(s *domain.PullSight) { s.Author, s.ReviewRequested = "dani", true })
	next := sight(func(s *domain.PullSight) { s.Author, s.ReviewRequested, s.Talk, s.LastVoice = "dani", true, 2, "dani" })
	require.Equal(t, []domain.PullEventKind{domain.EventCommented}, kinds(domain.DiffPull(&prev, next, me)))
}

func TestPullEvent_LineNamesWhoDidWhatToWhich(t *testing.T) {
	t.Parallel()
	asked := domain.PullEvent{Kind: domain.EventReviewRequested, Actor: "dani", Pull: sight(nil)}
	require.Equal(t, `dani asked you to review bionis-labs/scv#7 "Add the thing" (https://github.com/bionis-labs/scv/pull/7)`, asked.Line())
	red := domain.PullEvent{Kind: domain.EventChecksFailed, Pull: sight(nil)}
	require.Equal(t, `the checks failed on: bionis-labs/scv#7 "Add the thing" (https://github.com/bionis-labs/scv/pull/7)`, red.Line())
}
