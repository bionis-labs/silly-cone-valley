package domain_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const hostAnswer = "The limiter lives in `internal/limit`, and its threshold is read from `LIMIT_RPS`."

func answeredGoal(t *testing.T) domain.Goal {
	t.Helper()
	g, events, err := mustGoal(t).Reply("  "+hostAnswer+"\n", at)
	require.NoError(t, err)
	require.Equal(t, []domain.Event{domain.GoalReplied{GoalScope: domain.GoalScope{GoalID: goalID(t)}, Answer: hostAnswer, At: at}}, events)
	return g
}

func TestGoalReply_AnAnswerKeepsTheGoalPlanningAndWaitingForTheOwnerWithNoHostRun(t *testing.T) {
	g := answeredGoal(t)

	require.Equal(t, domain.GoalStatePlanning, g.State())
	require.Equal(t, hostAnswer, g.Answer())
	require.True(t, g.Answered())
	require.False(t, g.HostPlans(), "nobody plans a goal the host answered until the owner asks for a plan")
	require.Empty(t, g.Problem())
	restored, err := domain.RestoreGoal(g.Snapshot())
	require.NoError(t, err)
	require.Equal(t, g, restored)
}

func TestGoalReply_PlanItKeepsTheAnswerPlansTheGoalAndRefusesASecondAnswer(t *testing.T) {
	g, events, err := answeredGoal(t).Replan(at)
	require.NoError(t, err)
	require.Equal(t, []domain.Event{domain.GoalReplanning{GoalScope: domain.GoalScope{GoalID: goalID(t)}, At: at}}, events)

	require.Equal(t, hostAnswer, g.Answer())
	require.True(t, g.PlanAsked())
	require.False(t, g.Answered())
	require.True(t, g.HostPlans())
	require.False(t, g.Repliable())
	_, events, err = g.Reply("Another answer.", at)
	require.ErrorIs(t, err, domain.ErrConflict)
	require.ErrorContains(t, err, "the owner read your answer and asked for a plan")
	require.Empty(t, events)
	proposed, _, err := g.Propose(goodPlan(t), at)
	require.NoError(t, err)
	require.Equal(t, hostAnswer, proposed.Answer())
	restored, err := domain.RestoreGoal(proposed.Snapshot())
	require.NoError(t, err)
	require.Equal(t, proposed, restored)
}

func TestGoalReply_OnlyAGoalThatIsPlanningWithNoPlanAndNoAnswerCanBeAnswered(t *testing.T) {
	proposed := goalIn(t, domain.GoalStateProposed)
	sentBack, _, err := proposed.SendBack("Fewer tasks.", at)
	require.NoError(t, err)
	refusals := map[string]domain.Goal{
		"proposed": proposed, "running": goalIn(t, domain.GoalStateRunning), "cancelled": goalIn(t, domain.GoalStateCancelled),
		"sent back with a plan": sentBack, "answered already": answeredGoal(t),
	}
	for name, g := range refusals {
		t.Run(name, func(t *testing.T) {
			require.False(t, g.Repliable())
			_, events, err := g.Reply(hostAnswer, at)
			require.ErrorIs(t, err, domain.ErrConflict)
			require.Empty(t, events)
		})
	}
	require.True(t, mustGoal(t).Repliable())
}

func TestGoalReply_AnAnswerIsOneTo20000Characters(t *testing.T) {
	for _, bad := range []string{"", "   \n", strings.Repeat("x", 20001), "a\x00b"} {
		_, _, err := mustGoal(t).Reply(bad, at)
		require.ErrorIs(t, err, domain.ErrInvalid)
	}
	g, _, err := mustGoal(t).Reply(strings.Repeat("é", 20000), at)
	require.NoError(t, err)
	require.Len(t, []rune(g.Answer()), 20000)
}

func TestGoalReply_AnAnsweredGoalCannotBeGivenAPlanButCanBeClosedAndKeepsItsAnswer(t *testing.T) {
	_, _, err := answeredGoal(t).Propose(goodPlan(t), at)
	require.ErrorIs(t, err, domain.ErrConflict)

	closed, _, err := answeredGoal(t).Cancel(at)
	require.NoError(t, err)
	require.Equal(t, hostAnswer, closed.Answer())
	_, err = domain.RestoreGoal(closed.Snapshot())
	require.NoError(t, err)
}

func TestGoalReply_AStoredGoalIsRefusedWhenItsAnswerBreaksTheRules(t *testing.T) {
	stored := answeredGoal(t).Snapshot()
	for name, change := range map[string]func(*domain.GoalSnapshot){
		"a plan asked for with no answer": func(s *domain.GoalSnapshot) { s.Reply, s.PlanAsked = "", true },
		"an answer that is not trimmed":   func(s *domain.GoalSnapshot) { s.Reply = " x" },
		"an answer over the limit":        func(s *domain.GoalSnapshot) { s.Reply = strings.Repeat("x", 20001) },
		"an answered goal with a plan":    func(s *domain.GoalSnapshot) { s.Plan = goodPlan(t).Input() },
	} {
		t.Run(name, func(t *testing.T) {
			s := stored
			change(&s)
			_, err := domain.RestoreGoal(s)
			require.ErrorIs(t, err, domain.ErrInvalid)
		})
	}
}

func TestGoalReply_AnAnsweredGoalIsAPlanNeedThatEndsWhenTheOwnerAsksForAPlan(t *testing.T) {
	needs := domain.NeedsOf(domain.NeedFacts{Goals: []domain.NeedGoalFact{
		{ID: "g1", State: "planning", Answered: true},
		{ID: "g2", State: "planning"},
		{ID: "g3", State: "cancelled", Answered: true},
	}})

	require.Equal(t, []domain.Need{{Key: "goal:g1:answered", Kind: domain.NeedPlan, Detail: "The host answered a goal instead of planning it.", Href: "#/goals/g1"}}, needs)
}
