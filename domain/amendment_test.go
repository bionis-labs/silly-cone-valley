package domain_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

var openStates = map[domain.PlanKey]domain.TaskState{"api": domain.TaskStateActive, "docs": domain.TaskStateReady}

func amendmentOf(t *testing.T, plan domain.Plan, states map[domain.PlanKey]domain.TaskState, in domain.AmendmentInput) domain.Amendment {
	t.Helper()
	a, err := domain.ParseAmendment(plan, states, in)
	require.NoError(t, err)
	return a
}

func TestParseAmendment_AcceptsNewTasksThatWaitForTasksOfTheGoalOrEachOther(t *testing.T) {
	a := amendmentOf(t, goodPlan(t), openStates, domain.AmendmentInput{
		Reason: "The cache needs a warm-up.", Add: []domain.PlanItemInput{planItem("warm", "api"), planItem("check", "warm")},
	})

	require.Equal(t, "The cache needs a warm-up.", a.Reason())
	require.Equal(t, []string{"warm", "check"}, itemKeys(a.Added()))
	require.Equal(t, []string{"api"}, keysOf(a.Added()[0].DependsOn()))
	require.Empty(t, a.Dropped())
}

func itemKeys(items []domain.PlanItem) []string {
	keys := make([]domain.PlanKey, len(items))
	for i, item := range items {
		keys[i] = item.Key()
	}
	return keysOf(keys)
}

func TestParseAmendment_NeedsAReasonAndAChange(t *testing.T) {
	_, err := domain.ParseAmendment(goodPlan(t), openStates, domain.AmendmentInput{Add: []domain.PlanItemInput{planItem("warm")}})
	require.ErrorIs(t, err, domain.ErrInvalid)

	_, err = domain.ParseAmendment(goodPlan(t), openStates, domain.AmendmentInput{Reason: "Why not."})
	require.ErrorIs(t, err, domain.ErrInvalid)
	require.ErrorContains(t, err, "changes nothing")
}

func TestParseAmendment_AKeyOfTheGoalCannotBeUsedAgain(t *testing.T) {
	_, err := domain.ParseAmendment(goodPlan(t), openStates, domain.AmendmentInput{Reason: "Again.", Add: []domain.PlanItemInput{planItem("api")}})

	require.ErrorIs(t, err, domain.ErrInvalid)
	require.ErrorContains(t, err, "used by an earlier item")
}

func TestParseAmendment_NewTasksFollowTheRulesOfAPlan(t *testing.T) {
	loop := domain.AmendmentInput{Reason: "A cycle.", Add: []domain.PlanItemInput{planItem("a", "b"), planItem("b", "a")}}
	_, err := domain.ParseAmendment(goodPlan(t), openStates, loop)
	require.ErrorContains(t, err, "dependency cycle")

	unknown := domain.AmendmentInput{Reason: "Nowhere.", Add: []domain.PlanItemInput{planItem("a", "ghost")}}
	_, err = domain.ParseAmendment(goodPlan(t), openStates, unknown)
	require.ErrorContains(t, err, "not an item of this plan")

	unreviewed := planItem("a")
	unreviewed.Review = domain.ReviewChoiceInput{}
	_, err = domain.ParseAmendment(goodPlan(t), openStates, domain.AmendmentInput{Reason: "No review.", Add: []domain.PlanItemInput{unreviewed}})
	require.ErrorContains(t, err, "needs a level")
}

func TestParseAmendment_AddsThirtyTasksAtATimeAndAGoalGrowsToTwoHundred(t *testing.T) {
	extra := func(from, count int) []domain.PlanItemInput {
		var add []domain.PlanItemInput
		for i := range count {
			add = append(add, planItem(fmt.Sprintf("extra-%d", from+i)))
		}
		return add
	}
	plan := goodPlan(t)

	_, err := domain.ParseAmendment(plan, openStates, domain.AmendmentInput{Reason: "Many.", Add: extra(0, 30)})
	require.NoError(t, err)
	_, err = domain.ParseAmendment(plan, openStates, domain.AmendmentInput{Reason: "Too many.", Add: extra(0, 31)})
	require.ErrorContains(t, err, "at most 30")

	g := goalIn(t, domain.GoalStateRunning)
	for from := 0; from < 180; from += 30 {
		added := amendmentOf(t, g.Plan(), openStates, domain.AmendmentInput{Reason: "More.", Add: extra(from, 30)})
		var ids []domain.TaskID
		for i := range 30 {
			ids = append(ids, newTaskIDs(t, fmt.Sprintf("5b1c2b3a-1d4e-4f50-8a9b-%012d", from+i))...)
		}
		g, _, err = g.Amend(added, ids, at)
		require.NoError(t, err)
	}
	restored, err := domain.RestoreGoal(g.Snapshot())
	require.NoError(t, err)
	require.Len(t, restored.Plan().Items(), 182)
	_, err = domain.ParseAmendment(g.Plan(), openStates, domain.AmendmentInput{Reason: "Too many.", Add: extra(180, 19)})
	require.ErrorContains(t, err, "at most 200")
}

func TestParseAmendment_OnlyATaskThatHasNotStartedCanBeDropped(t *testing.T) {
	for state, dropped := range map[domain.TaskState]bool{
		domain.TaskStateReady: true, domain.TaskStateDraft: true, domain.TaskStateDeferred: true, domain.TaskStateFrozen: true,
		domain.TaskStateActive: false, domain.TaskStateVerifying: false, domain.TaskStateChangesRequested: false, domain.TaskStateVerified: false,
		domain.TaskStateDone: false, domain.TaskStateCancelled: false,
	} {
		_, err := domain.ParseAmendment(goodPlan(t), map[domain.PlanKey]domain.TaskState{"api": domain.TaskStateDone, "docs": state}, domain.AmendmentInput{Reason: "Not needed.", Drop: []string{"docs"}})

		if dropped {
			require.NoError(t, err, state)
			continue
		}
		require.ErrorIs(t, err, domain.ErrInvalid, state)
		require.ErrorContains(t, err, "only a task that has not started can be dropped", state)
	}
}

func TestParseAmendment_ADropNamesATaskOfTheGoalOnce(t *testing.T) {
	_, err := domain.ParseAmendment(goodPlan(t), openStates, domain.AmendmentInput{Reason: "Ghost.", Drop: []string{"ghost"}})
	require.ErrorContains(t, err, "is not a task of this goal")

	_, err = domain.ParseAmendment(goodPlan(t), openStates, domain.AmendmentInput{Reason: "Twice.", Drop: []string{"docs", "docs"}})
	require.ErrorContains(t, err, "twice")
}

func TestParseAmendment_ATaskThatOthersWaitForIsDroppedTogetherWithThem(t *testing.T) {
	ready := map[domain.PlanKey]domain.TaskState{"api": domain.TaskStateReady, "docs": domain.TaskStateReady}

	_, err := domain.ParseAmendment(goodPlan(t), ready, domain.AmendmentInput{Reason: "Skip api.", Drop: []string{"api"}})
	require.ErrorContains(t, err, `waits for "api"`)

	a, err := domain.ParseAmendment(goodPlan(t), ready, domain.AmendmentInput{Reason: "Skip both.", Drop: []string{"api", "docs"}})
	require.NoError(t, err)
	require.Equal(t, []string{"api", "docs"}, keysOf(a.Dropped()))
}

func TestParseAmendment_ACancelledDependentDoesNotHoldItsDependencyBack(t *testing.T) {
	states := map[domain.PlanKey]domain.TaskState{"api": domain.TaskStateReady, "docs": domain.TaskStateCancelled}

	_, err := domain.ParseAmendment(goodPlan(t), states, domain.AmendmentInput{Reason: "Skip api.", Drop: []string{"api"}})

	require.NoError(t, err)
}

func TestParseAmendment_NewTasksNeverWaitForATaskThatNeverFinishes(t *testing.T) {
	ready := map[domain.PlanKey]domain.TaskState{"api": domain.TaskStateReady, "docs": domain.TaskStateCancelled}

	_, err := domain.ParseAmendment(goodPlan(t), ready, domain.AmendmentInput{Reason: "After docs.", Add: []domain.PlanItemInput{planItem("after", "docs")}})
	require.ErrorContains(t, err, "never finishes")

	_, err = domain.ParseAmendment(goodPlan(t), ready, domain.AmendmentInput{Reason: "After a drop.", Drop: []string{"api"}, Add: []domain.PlanItemInput{planItem("after", "api")}})
	require.ErrorContains(t, err, "never finishes")
}

func TestParseAmendment_ABriefReplacesTheBriefAndKeepsItsLimit(t *testing.T) {
	a := amendmentOf(t, goodPlan(t), openStates, domain.AmendmentInput{Reason: "Wider.", Brief: "  Add /version and /health.  "})
	brief, changed := a.Brief()
	require.True(t, changed)
	require.Equal(t, "Add /version and /health.", brief.String())

	_, err := domain.ParseAmendment(goodPlan(t), openStates, domain.AmendmentInput{Reason: "Huge.", Brief: string(make([]byte, 4001))})
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestAmendment_RoundsTripThroughItsInput(t *testing.T) {
	a := amendmentOf(t, goodPlan(t), openStates, domain.AmendmentInput{Reason: "Both.", Brief: "New brief.", Add: []domain.PlanItemInput{planItem("warm", "api")}, Drop: []string{"docs"}})

	again, err := domain.ParseAmendment(goodPlan(t), openStates, a.Input())

	require.NoError(t, err)
	require.Equal(t, a, again)
}

func TestAmendmentApproval_ChecksOnlyWhatTheChangeAdds(t *testing.T) {
	three, err := domain.ParseAutoApprovalSettings(domain.AutoApprovalSettingsInput{On: true, MaxItems: 2, MaxSize: "M", Kinds: []string{"code"}})
	require.NoError(t, err)
	small := amendmentOf(t, goodPlan(t), openStates, domain.AmendmentInput{Reason: "One more.", Add: []domain.PlanItemInput{planItem("warm")}})
	wide := amendmentOf(t, goodPlan(t), openStates, domain.AmendmentInput{Reason: "Three more.", Add: []domain.PlanItemInput{planItem("a"), planItem("b"), planItem("c")}})
	dropOnly := amendmentOf(t, goodPlan(t), openStates, domain.AmendmentInput{Reason: "Skip docs.", Drop: []string{"docs"}})

	require.True(t, domain.AmendmentApproval(small.Added(), three, domain.Cast()).Qualifies())
	require.True(t, domain.AmendmentApproval(dropOnly.Added(), three, domain.Cast()).Qualifies())
	refusal := domain.AmendmentApproval(wide.Added(), three, domain.Cast())
	require.False(t, refusal.Qualifies())
	require.Equal(t, "The change has 3 items; this project allows up to 2", refusal.Reason())
	off := domain.AmendmentApproval(small.Added(), domain.AutoApprovalSettings{}, domain.Cast())
	require.Equal(t, "Auto-approval is off for this project", off.Reason())
}
