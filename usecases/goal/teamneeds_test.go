package goal_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
)

func withNeeds(needs ...domain.TeamNeedInput) domain.PlanInput {
	plan := validPlan()
	plan.TeamNeeds = needs
	return plan
}

func TestTeamNeeds_ThePlanViewCarriesTheHostsRequestForThePlanCard(t *testing.T) {
	h := newHoldRig(t)
	h.svc.StartHolds()

	view := h.proposedWith(t, withNeeds(domain.TeamNeedInput{Role: "builder", Count: 2, Reason: "Three code tasks, two can run side by side."}))

	got, err := h.svc.Get(t.Context(), view.ID)
	require.NoError(t, err)
	require.Equal(t, []goal.TeamNeedView{{Role: "builder", Count: 2, Reason: "Three code tasks, two can run side by side."}}, got.Plan.TeamNeeds)
	plain := h.proposedWith(t, validPlan())
	again, err := h.svc.Get(t.Context(), plain.ID)
	require.NoError(t, err)
	require.Empty(t, again.Plan.TeamNeeds)
	require.NotNil(t, again.Plan.TeamNeeds, "an empty list on the wire, never a missing one")
}

func TestTeamNeeds_APlanTheFloorCannotStaffNeverAutoApprovesAndSaysWhy(t *testing.T) {
	h := newHoldRig(t)
	h.svc.StartHolds()
	h.approvedEarlier(t)

	view := h.proposedWith(t, withNeeds(domain.TeamNeedInput{Role: "builder", Count: 2, Reason: "Two can run side by side."}))

	g := h.goalState(t, view.ID)
	require.False(t, g.Held())
	require.Equal(t, "The plan asks for 2 builders and the floor has 1; hiring is your call, so the plan waits for you", g.AutoApprovalCheck().Reason())
	require.Equal(t, []string{"goal.submitted", "goal.plan_proposed"}, h.eventNames(t, view.ID))
}

func TestTeamNeeds_ARequestTheFloorAlreadyMeetsStillQualifies(t *testing.T) {
	h := newHoldRig(t)
	h.svc.StartHolds()
	h.approvedEarlier(t)

	view := h.proposedWith(t, withNeeds(domain.TeamNeedInput{Role: "builder", Count: 1, Reason: "One builder is enough."}))

	require.True(t, h.goalState(t, view.ID).Held(), "the floor has the builder asked for")
}

func TestTeamNeeds_ABadRequestIsRejectedWithThePlanAndTheHostTriesAgain(t *testing.T) {
	h := newHoldRig(t)
	h.svc.StartHolds()
	bad := withNeeds(domain.TeamNeedInput{Role: "host", Count: 1, Reason: "A second host."})
	good := withNeeds(domain.TeamNeedInput{Role: "reviewer", Count: 1, Reason: "Someone to read it."})
	h.proposes(bad, good)

	view := h.submit(t)
	h.awaitGoal(t, view.ID, domain.GoalStateProposed)

	got, err := h.svc.Get(t.Context(), view.ID)
	require.NoError(t, err)
	require.Equal(t, []goal.TeamNeedView{{Role: "reviewer", Count: 1, Reason: "Someone to read it."}}, got.Plan.TeamNeeds)
}

func TestTeamNeeds_AnArchitectTaskWithNoArchitectOnTheFloorAsksEvenWithoutARequest(t *testing.T) {
	h := newHoldRig(t)
	h.svc.StartHolds()
	h.approvedEarlier(t)
	plan := validPlan()
	plan.Items[0].Kind, plan.Items[0].Role = "document", "architect"
	plan.Items[0].Contract.Scope = []string{"docs/**"}

	view := h.proposedWith(t, plan)

	g := h.goalState(t, view.ID)
	require.False(t, g.Held())
	require.Equal(t, "The plan has an architect task and nobody on the floor is an architect; hiring is your call, so the plan waits for you", g.AutoApprovalCheck().Reason())
}
