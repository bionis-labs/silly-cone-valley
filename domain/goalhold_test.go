package domain_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func erlich(t *testing.T) domain.Name {
	t.Helper()
	name, err := domain.ParseName("Erlich")
	require.NoError(t, err)
	return name
}

func qualifying() domain.AutoApprovalVerdict {
	return domain.AutoApproval(domain.AutoApprovalCase{Floor: domain.Cast(), Plan: codeItems(1, "S"), Settings: domain.DefaultAutoApproval()})
}

func refused() domain.AutoApprovalVerdict {
	return domain.AutoApproval(domain.AutoApprovalCase{Floor: domain.Cast(), Plan: codeItems(1, "S"), Settings: domain.DefaultAutoApproval(), FirstPlan: true})
}

func heldGoal(t *testing.T) domain.Goal {
	t.Helper()
	goal, events, err := goalIn(t, domain.GoalStateProposed).CheckAutoApproval(qualifying(), at)
	require.NoError(t, err)
	require.Equal(t, []domain.Event{domain.GoalAutoApprovalHeld{GoalScope: domain.GoalScope{GoalID: goalID(t)}, Until: at.Add(30 * time.Second), At: at}}, events)
	return goal
}

func TestAutoApprovalEventNamesAreStable(t *testing.T) {
	require.Equal(t, "goal.auto_approval_held", domain.GoalAutoApprovalHeld{}.EventName())
	require.Equal(t, "goal.auto_approval_stopped", domain.GoalAutoApprovalStopped{}.EventName())
	require.Equal(t, "project.auto_approval_set", domain.ProjectAutoApprovalSet{}.EventName())
}

func TestGoal_AQualifyingPlanIsHeldForThirtySecondsFromTheCheckByDefault(t *testing.T) {
	goal := heldGoal(t)

	require.True(t, goal.Held())
	require.Equal(t, at.Add(30*time.Second), goal.HeldUntil())
	require.Equal(t, 30*time.Second, domain.DefaultAutoApproval().Hold())
	require.True(t, goal.AutoApprovalCheck().Qualifies())
	require.Equal(t, domain.GoalStateProposed, goal.State())
}

func TestGoal_AQualifyingPlanIsHeldForTheHoldItsProjectSetAndAHoldOfNoneEndsAtTheCheck(t *testing.T) {
	for seconds, until := range map[int]time.Time{300: at.Add(5 * time.Minute), 0: at} {
		settings, err := domain.ParseAutoApprovalSettings(domain.AutoApprovalSettingsInput{On: true, MaxItems: 4, MaxSize: "M", Kinds: []string{"code"}, HoldSeconds: seconds})
		require.NoError(t, err)
		verdict := domain.AutoApproval(domain.AutoApprovalCase{Floor: domain.Cast(), Plan: codeItems(1, "S"), Settings: settings})

		goal, events, err := goalIn(t, domain.GoalStateProposed).CheckAutoApproval(verdict, at)

		require.NoError(t, err)
		require.True(t, goal.Held())
		require.Equal(t, until, goal.HeldUntil())
		require.Equal(t, []domain.Event{domain.GoalAutoApprovalHeld{GoalScope: domain.GoalScope{GoalID: goalID(t)}, Until: until, At: at}}, events)
		_, _, err = goal.ApproveHeld(goalTaskIDs(t), erlich(t), until)
		require.NoError(t, err, "the hold ends at its time")
	}
}

func TestGoal_APlanThatDoesNotQualifyKeepsTheReasonAndProducesNoEvent(t *testing.T) {
	goal, events, err := goalIn(t, domain.GoalStateProposed).CheckAutoApproval(refused(), at)

	require.NoError(t, err)
	require.Empty(t, events)
	require.False(t, goal.Held())
	require.True(t, goal.AutoApprovalCheck().Checked())
	require.Contains(t, goal.AutoApprovalCheck().Reason(), "first plan")
	require.Equal(t, at, goal.AutoApprovalCheckedAt(), "the check keeps its time, so the latest check of a project can be found")
}

func TestGoal_APlanIsCheckedOnceAndOnlyWhileProposedAndOnlyWithAVerdictOfTheRule(t *testing.T) {
	_, _, err := heldGoal(t).CheckAutoApproval(qualifying(), at)
	require.ErrorIs(t, err, domain.ErrConflict)
	_, _, err = goalIn(t, domain.GoalStatePlanning).CheckAutoApproval(qualifying(), at)
	require.ErrorIs(t, err, domain.ErrConflict)
	_, _, err = goalIn(t, domain.GoalStateRunning).CheckAutoApproval(qualifying(), at)
	require.ErrorIs(t, err, domain.ErrConflict)
	_, _, err = goalIn(t, domain.GoalStateProposed).CheckAutoApproval(domain.AutoApprovalVerdict{}, at)
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestGoal_TheHeldPlanIsApprovedByTheEngineOnlyOnceTheHoldEnds(t *testing.T) {
	goal := heldGoal(t)

	_, events, err := goal.ApproveHeld(goalTaskIDs(t), erlich(t), at.Add(30*time.Second-time.Nanosecond))
	require.ErrorIs(t, err, domain.ErrConflict)
	require.Empty(t, events)

	approved, events, err := goal.ApproveHeld(goalTaskIDs(t), erlich(t), at.Add(30*time.Second))
	require.NoError(t, err)
	note := "Approved automatically by Erlich: 2 items, sizes M M, rule: project auto-approval"
	require.Equal(t, []domain.Event{domain.GoalApproved{GoalScope: domain.GoalScope{GoalID: goalID(t)}, TaskIDs: goalTaskIDs(t), By: domain.ApprovedByEngine, Note: note, At: at.Add(30 * time.Second)}}, events)
	require.Equal(t, domain.GoalStateRunning, approved.State())
	require.Equal(t, domain.ApprovedByEngine, approved.ApprovedBy())
	require.Equal(t, note, approved.ApprovalNote())
	require.False(t, approved.Held())

	_, _, err = approved.ApproveHeld(goalTaskIDs(t), erlich(t), at.Add(time.Hour))
	require.ErrorIs(t, err, domain.ErrConflict, "it fires once")
}

func TestGoal_OnlyAHeldPlanIsApprovedByTheEngine(t *testing.T) {
	_, _, err := goalIn(t, domain.GoalStateProposed).ApproveHeld(goalTaskIDs(t), erlich(t), at.Add(time.Hour))
	require.ErrorIs(t, err, domain.ErrConflict)
	_, _, err = heldGoal(t).ApproveHeld(goalTaskIDs(t), domain.Name{}, at.Add(time.Hour))
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestGoal_StoppingTheHoldReturnsThePlanToTheOwnerAndTheEngineCanNoLongerApproveIt(t *testing.T) {
	stopped, events, err := heldGoal(t).StopHold(at.Add(time.Minute))

	require.NoError(t, err)
	require.Equal(t, []domain.Event{domain.GoalAutoApprovalStopped{GoalScope: domain.GoalScope{GoalID: goalID(t)}, At: at.Add(time.Minute)}}, events)
	require.False(t, stopped.Held())
	require.Equal(t, domain.GoalStateProposed, stopped.State())
	_, _, err = stopped.ApproveHeld(goalTaskIDs(t), erlich(t), at.Add(time.Hour))
	require.ErrorIs(t, err, domain.ErrConflict)

	again, events, err := stopped.StopHold(at.Add(time.Minute))
	require.NoError(t, err, "a second stop changes nothing")
	require.Empty(t, events)
	require.Equal(t, stopped, again)

	owner, _, err := stopped.Approve(goalTaskIDs(t), at)
	require.NoError(t, err)
	require.Equal(t, domain.ApprovedByOwner, owner.ApprovedBy())
}

func TestGoal_StoppingAfterTheApprovalIsAConflict(t *testing.T) {
	_, _, err := goalIn(t, domain.GoalStateRunning).StopHold(at)

	require.ErrorIs(t, err, domain.ErrConflict)
}

func TestGoal_ApprovingSendingBackOrCancellingDuringTheHoldEndsIt(t *testing.T) {
	for name, move := range map[string]func(domain.Goal) (domain.Goal, []domain.Event, error){
		"approve":   func(g domain.Goal) (domain.Goal, []domain.Event, error) { return g.Approve(goalTaskIDs(t), at) },
		"send back": func(g domain.Goal) (domain.Goal, []domain.Event, error) { return g.SendBack("smaller", at) },
		"cancel":    func(g domain.Goal) (domain.Goal, []domain.Event, error) { return g.Cancel(at) },
	} {
		t.Run(name, func(t *testing.T) {
			moved, events, err := move(heldGoal(t))

			require.NoError(t, err)
			require.Len(t, events, 1)
			require.False(t, moved.Held())
			_, err = domain.RestoreGoal(moved.Snapshot())
			require.NoError(t, err)
		})
	}
}

func TestGoal_TheOwnersApprovalIsRecordedAsTheOwnersWithNoNote(t *testing.T) {
	approved, events, err := heldGoal(t).Approve(goalTaskIDs(t), at)

	require.NoError(t, err)
	require.Equal(t, domain.ApprovedByOwner, events[0].(domain.GoalApproved).By)
	require.Empty(t, events[0].(domain.GoalApproved).Note)
	require.Equal(t, domain.ApprovedByOwner, approved.ApprovedBy())
	require.Empty(t, approved.ApprovalNote())
}

func TestGoal_ANewProposalForgetsTheLastCheckAndPlansAgainSaysWhetherAPlanWasSentBack(t *testing.T) {
	checked, _, err := goalIn(t, domain.GoalStateProposed).CheckAutoApproval(refused(), at)
	require.NoError(t, err)
	sentBack, _, err := checked.SendBack("smaller", at)
	require.NoError(t, err)
	require.True(t, sentBack.PlansAgain())
	require.False(t, mustGoal(t).PlansAgain())
	failed, _, err := mustGoal(t).PlanFailed("no answer", at)
	require.NoError(t, err)
	require.False(t, failed.PlansAgain(), "a retry after a failure had no plan to change")

	again, _, err := sentBack.Propose(goodPlan(t), at)

	require.NoError(t, err)
	require.False(t, again.AutoApprovalCheck().Checked())
	require.True(t, again.AutoApprovalCheckedAt().IsZero())
}

func TestRestoreGoal_TheAutoApprovalFactsSurviveASnapshot(t *testing.T) {
	approved, _, err := heldGoal(t).ApproveHeld(goalTaskIDs(t), erlich(t), at.Add(time.Hour))
	require.NoError(t, err)
	checked, _, err := goalIn(t, domain.GoalStateProposed).CheckAutoApproval(refused(), at)
	require.NoError(t, err)
	stopped, _, err := heldGoal(t).StopHold(at)
	require.NoError(t, err)

	for name, goal := range map[string]domain.Goal{"held": heldGoal(t), "approved by the engine": approved, "refused": checked, "stopped": stopped} {
		t.Run(name, func(t *testing.T) {
			restored, err := domain.RestoreGoal(goal.Snapshot())

			require.NoError(t, err)
			require.Equal(t, goal, restored)
		})
	}
}

func TestRestoreGoal_RefusesAutoApprovalFactsNoSequenceCouldMake(t *testing.T) {
	cases := map[string]struct {
		goal   func(*testing.T) domain.Goal
		mutate func(*domain.GoalSnapshot)
	}{
		"a reason without a check":     {heldGoal, func(s *domain.GoalSnapshot) { s.AutoChecked, s.AutoReason = false, "why" }},
		"a check without a plan":       {mustGoal, func(s *domain.GoalSnapshot) { s.AutoChecked = true }},
		"a check time without a check": {func(t *testing.T) domain.Goal { return goalIn(t, domain.GoalStateProposed) }, func(s *domain.GoalSnapshot) { s.AutoCheckAt = at }},
		"a hold on a refused plan":     {heldGoal, func(s *domain.GoalSnapshot) { s.AutoReason = "why" }},
		"a hold while running":         {func(t *testing.T) domain.Goal { return goalIn(t, domain.GoalStateRunning) }, func(s *domain.GoalSnapshot) { s.HeldUntil = at }},
		"an unknown approver":          {func(t *testing.T) domain.Goal { return goalIn(t, domain.GoalStateRunning) }, func(s *domain.GoalSnapshot) { s.ApprovedBy = "bot" }},
		"an approver with no tasks":    {heldGoal, func(s *domain.GoalSnapshot) { s.ApprovedBy = domain.ApprovedByOwner }},
		"an engine approval no note":   {func(t *testing.T) domain.Goal { return goalIn(t, domain.GoalStateRunning) }, func(s *domain.GoalSnapshot) { s.ApprovedBy = domain.ApprovedByEngine }},
		"an owner approval with notes": {func(t *testing.T) domain.Goal { return goalIn(t, domain.GoalStateRunning) }, func(s *domain.GoalSnapshot) { s.ApprovalNote = "x" }},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			s := c.goal(t).Snapshot()
			c.mutate(&s)

			_, err := domain.RestoreGoal(s)

			require.ErrorIs(t, err, domain.ErrInvalid)
		})
	}
}

func mustProject(t *testing.T) domain.Project {
	t.Helper()
	id, err := domain.ParseProjectID(projectUID)
	require.NoError(t, err)
	name, err := domain.ParseName("Silly-Cone Valley")
	require.NoError(t, err)
	repo, err := domain.ParseRepository("/data/repo")
	require.NoError(t, err)
	base, err := domain.ParseBranch("main")
	require.NoError(t, err)
	p, _ := domain.AddProject(id, name, domain.NewRepositoryRoot(domain.RootIDOf(repo), repo, base), at)
	return p
}

func TestProject_StartsWithAutoApprovalOnAtTheDefaultsAndChangesItWithOneEvent(t *testing.T) {
	project := mustProject(t)
	require.Equal(t, domain.DefaultAutoApproval(), project.AutoApproval())

	off := settings(t, false, 6, "L", "research")
	changed, events := project.SetAutoApproval(off, at)

	require.Equal(t, off, changed.AutoApproval())
	require.Equal(t, []domain.Event{domain.ProjectAutoApprovalSet{ProjectID: project.ID(), Settings: domain.AutoApprovalSettingsInput{On: false, MaxItems: 6, MaxSize: "L", Kinds: []string{"research"}}, At: at}}, events)
	require.Equal(t, changed, domain.RestoreProject(changed.Snapshot()))

	same, events := changed.SetAutoApproval(settings(t, false, 6, "L", "research"), at)
	require.Empty(t, events, "the same settings again change nothing")
	require.Equal(t, changed, same)
}
