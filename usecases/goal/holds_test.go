package goal_test

import (
	"context"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/internal/fakeclock"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
)

const autoNote = "Approved automatically by erlich: 3 items, sizes S M S, rule: project auto-approval"

type holdRig struct {
	*rig
	hold  *fakeclock.Clock
	seen  *approvals
	calls int
}

func newHoldRig(t *testing.T) *holdRig {
	t.Helper()
	r := newRig(t)
	h := &holdRig{rig: r, hold: fakeclock.New(at)}
	r.svc.WithHoldClock(h.hold)
	h.seen = observe(t, r, nil)
	return h
}

func (h *holdRig) restart(t *testing.T) {
	t.Helper()
	h.svc.Drain()
	h.svc = goal.New(h.store, h.runs, h.clones, &counterEnv{clock: h.clock}).WithTasks(h.tasks).WithScheduler(h.kicker).
		WithSettings(goal.Settings{PollEvery: 5 * time.Millisecond}).WithHoldClock(h.hold)
	h.seen = observe(t, h.rig, nil)
	t.Cleanup(h.svc.Drain)
	h.svc.StartHolds()
}

func (h *holdRig) approvedEarlier(t *testing.T) {
	t.Helper()
	view := h.proposedWith(t, validPlan())
	require.False(t, h.goalState(t, view.ID).Held(), "the first plan of a project always asks")
	_, err := h.svc.Approve(t.Context(), view.ID)
	require.NoError(t, err)
	h.svc.Wait()
}

func (h *holdRig) proposedWith(t *testing.T, plan domain.PlanInput) goal.GoalView {
	t.Helper()
	h.proposes(plan)
	view := h.submit(t)
	h.awaitGoal(t, view.ID, domain.GoalStateProposed)
	h.svc.Wait()
	return view
}

func (h *holdRig) held(t *testing.T) goal.GoalView {
	t.Helper()
	h.approvedEarlier(t)
	view := h.proposedWith(t, validPlan())
	g := h.goalState(t, view.ID)
	require.True(t, g.Held(), "a second small plan is held: %s", g.AutoApprovalCheck().Reason())
	require.Equal(t, at.Add(30*time.Second), g.HeldUntil())
	return view
}

func (h *holdRig) eventNames(t *testing.T, id string) []string {
	t.Helper()
	history, err := h.store.GoalHistory(t.Context(), domain.GoalID(id), 0, 100)
	require.NoError(t, err)
	var names []string
	for _, e := range history {
		names = append(names, e.Event.EventName())
	}
	return names
}

func (h *holdRig) approvalsOf(t *testing.T, id string) []domain.GoalApproved {
	t.Helper()
	history, err := h.store.GoalHistory(t.Context(), domain.GoalID(id), 0, 100)
	require.NoError(t, err)
	var out []domain.GoalApproved
	for _, e := range history {
		if approved, ok := e.Event.(domain.GoalApproved); ok {
			out = append(out, approved)
		}
	}
	return out
}

func (h *holdRig) rearmed(t *testing.T) {
	t.Helper()
	eventually.Until(t, func() bool { return h.hold.Calls() > h.calls }, 5*time.Second, time.Millisecond, "the hold timer waits on the clock again")
	h.calls = h.hold.Calls()
}

func (h *holdRig) stays(t *testing.T, id string, state domain.GoalState) {
	t.Helper()
	eventually.Never(t, func() bool { return h.goalState(t, id).State() != state }, 100*time.Millisecond, 5*time.Millisecond, "the goal stays %s", state)
}

func TestHold_TheFirstPlanOfAProjectAlwaysAsksAndSaysWhy(t *testing.T) {
	h := newHoldRig(t)
	h.svc.StartHolds()

	view := h.proposedWith(t, validPlan())

	g := h.goalState(t, view.ID)
	require.False(t, g.Held())
	require.True(t, g.AutoApprovalCheck().Checked())
	require.Equal(t, "This is the first plan for this project, and the first plan always waits for you", g.AutoApprovalCheck().Reason())
	fetched, err := h.svc.Get(t.Context(), view.ID)
	require.NoError(t, err)
	require.Equal(t, goal.AutoApprovalView{Checked: true, Reason: g.AutoApprovalCheck().Reason()}, fetched.Auto)
	eventually.Never(t, func() bool { return h.hold.Calls() > 0 }, 100*time.Millisecond, 5*time.Millisecond, "with nothing held the timer never waits on the clock")
}

func TestHold_AnApprovedGoalOfAnotherProjectDoesNotMakeThisProjectsFirstPlanQualify(t *testing.T) {
	h := newHoldRig(t)
	h.svc.StartHolds()
	h.approvedEarlier(t)
	name, _ := domain.ParseName("Other")
	repository, _ := domain.ParseRepository("/home/me/other")
	branch, _ := domain.ParseBranch("main")
	otherID, _ := domain.ParseProjectID("5b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a99")
	other, events := domain.AddProject(otherID, name, domain.NewRepositoryRoot(domain.RootIDOf(repository), repository, branch), at)
	require.NoError(t, h.store.SaveProject(t.Context(), other, events...))
	h.proposes(validPlan())

	view, err := h.svc.Submit(t.Context(), otherID.String(), "Add a /health endpoint")
	require.NoError(t, err)
	h.awaitGoal(t, view.ID, domain.GoalStateProposed)
	h.svc.Wait()

	g := h.goalState(t, view.ID)
	require.False(t, g.Held())
	require.Equal(t, "This is the first plan for this project, and the first plan always waits for you", g.AutoApprovalCheck().Reason())
}

func TestHold_ASecondSmallPlanIsHeldAndTheEngineApprovesItOnceWhenTheHoldEnds(t *testing.T) {
	h := newHoldRig(t)
	h.svc.StartHolds()
	view := h.held(t)
	kicks := h.kicker.count()
	h.rearmed(t)

	h.hold.Advance(30*time.Second - time.Second)
	h.stays(t, view.ID, domain.GoalStateProposed)
	h.hold.Advance(time.Second)
	h.awaitGoal(t, view.ID, domain.GoalStateRunning)

	g := h.goalState(t, view.ID)
	require.Equal(t, domain.ApprovedByEngine, g.ApprovedBy())
	require.Equal(t, autoNote, g.ApprovalNote())
	require.Len(t, g.Tasks(), 3)
	require.Equal(t, kicks+1, h.kicker.count())
	h.hold.Advance(10 * time.Minute)
	h.stays(t, view.ID, domain.GoalStateRunning)
	approvals := h.approvalsOf(t, view.ID)
	require.Len(t, approvals, 1, "it fires exactly once")
	require.Equal(t, domain.ApprovedByEngine, approvals[0].By)
	require.Equal(t, autoNote, approvals[0].Note)
	require.Equal(t, at.Add(30*time.Second), approvals[0].At, "it fires at the deadline, not later")
	eventually.Until(t, func() bool { return len(h.seen.calls()) == 2 }, 5*time.Second, 5*time.Millisecond, "the decision record hears of the earlier approval and this one")
	heard := h.seen.calls()[1]
	require.Equal(t, domain.ApprovedByEngine, heard.By)
	require.Equal(t, autoNote, heard.Note)
	require.Equal(t, domain.PersonaID("erlich"), heard.Host)
}

func TestHold_StopWinsAndThePlanWaitsForTheOwnerForGood(t *testing.T) {
	h := newHoldRig(t)
	h.svc.StartHolds()
	view := h.held(t)
	h.rearmed(t)
	h.hold.Advance(15 * time.Second)

	stopped, err := h.svc.StopHold(t.Context(), view.ID)
	require.NoError(t, err)
	again, err := h.svc.StopHold(t.Context(), view.ID)
	require.NoError(t, err, "a second window's stop changes nothing")

	require.Equal(t, stopped, again)
	require.True(t, stopped.Auto.HeldUntil.IsZero())
	h.hold.Advance(10 * time.Minute)
	h.stays(t, view.ID, domain.GoalStateProposed)
	require.Equal(t, []string{"goal.submitted", "goal.plan_proposed", "goal.auto_approval_held", "goal.auto_approval_stopped"}, h.eventNames(t, view.ID))
	approved, err := h.svc.Approve(t.Context(), view.ID)
	require.NoError(t, err)
	require.Equal(t, "owner", approved.Auto.ApprovedBy)
}

func TestHold_TheOwnersApprovalDuringTheHoldIsANormalApprovalAndTheTimerDoesNothingAfter(t *testing.T) {
	h := newHoldRig(t)
	h.svc.StartHolds()
	view := h.held(t)

	approved, err := h.svc.Approve(t.Context(), view.ID)
	require.NoError(t, err)
	h.hold.Advance(10 * time.Minute)
	h.stays(t, view.ID, domain.GoalStateRunning)

	require.Equal(t, "owner", approved.Auto.ApprovedBy)
	require.Empty(t, approved.Auto.Note)
	approvals := h.approvalsOf(t, view.ID)
	require.Len(t, approvals, 1)
	require.Equal(t, domain.ApprovedByOwner, approvals[0].By)
	require.Empty(t, approvals[0].Note)
}

func TestHold_SendingBackOrCancellingDuringTheHoldEndsItAndNothingIsApproved(t *testing.T) {
	for name, move := range map[string]func(*holdRig, context.Context, string) error{
		"cancel": func(h *holdRig, ctx context.Context, id string) error { _, err := h.svc.Cancel(ctx, id); return err },
		"send back": func(h *holdRig, ctx context.Context, id string) error {
			h.proposes()
			_, err := h.svc.SendBack(ctx, id, "smaller please")
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHoldRig(t)
			h.svc.StartHolds()
			view := h.held(t)

			require.NoError(t, move(h, t.Context(), view.ID))
			h.hold.Advance(10 * time.Minute)
			eventually.Never(t, func() bool { return len(h.approvalsOf(t, view.ID)) > 0 }, 100*time.Millisecond, 5*time.Millisecond, "nothing is approved")

			require.Empty(t, h.approvalsOf(t, view.ID))
			require.False(t, h.goalState(t, view.ID).Held())
		})
	}
}

func TestHold_ARestartInTheMiddleKeepsTheOriginalDeadline(t *testing.T) {
	h := newHoldRig(t)
	h.svc.StartHolds()
	view := h.held(t)
	h.rearmed(t)
	h.hold.Advance(15 * time.Second)

	h.restart(t)
	h.rearmed(t)

	require.Equal(t, at.Add(30*time.Second), h.goalState(t, view.ID).HeldUntil())
	h.hold.Advance(15*time.Second - time.Second)
	h.stays(t, view.ID, domain.GoalStateProposed)
	h.hold.Advance(time.Second)
	h.awaitGoal(t, view.ID, domain.GoalStateRunning)
	approvals := h.approvalsOf(t, view.ID)
	require.Len(t, approvals, 1)
	require.Equal(t, at.Add(30*time.Second), approvals[0].At, "the hold was not started again")
}

func TestHold_ADeadlineThatPassedWhileTheEngineWasOffApprovesAtStart(t *testing.T) {
	h := newHoldRig(t)
	h.svc.StartHolds()
	view := h.held(t)
	h.svc.Drain()
	h.hold.Advance(time.Hour)

	h.restart(t)

	h.awaitGoal(t, view.ID, domain.GoalStateRunning)
	approvals := h.approvalsOf(t, view.ID)
	require.Len(t, approvals, 1)
	require.Equal(t, domain.ApprovedByEngine, approvals[0].By)
	require.Equal(t, at.Add(time.Hour), approvals[0].At)
}

func TestHold_ClosingTheEngineDuringTheHoldApprovesNothingAndKeepsTheHold(t *testing.T) {
	h := newHoldRig(t)
	h.svc.StartHolds()
	view := h.held(t)

	h.svc.Drain()
	h.hold.Advance(time.Hour)

	h.stays(t, view.ID, domain.GoalStateProposed)
	require.True(t, h.goalState(t, view.ID).Held())
	require.Empty(t, h.approvalsOf(t, view.ID))
}

func TestHold_TheTimerRacingAStopHasOneOutcome(t *testing.T) {
	for i := range 8 {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			h := newHoldRig(t)
			view := h.held(t)
			h.hold.Advance(30 * time.Second)

			var wg sync.WaitGroup
			wg.Go(h.svc.StartHolds)
			wg.Go(func() { _, _ = h.svc.StopHold(context.Background(), view.ID) })
			wg.Wait()
			eventually.Until(t, func() bool {
				names := h.eventNames(t, view.ID)
				return slices.Contains(names, "goal.approved") || slices.Contains(names, "goal.auto_approval_stopped")
			}, 5*time.Second, 5*time.Millisecond, "one of them wins")
			h.svc.Drain()

			names := h.eventNames(t, view.ID)
			stopped, approved := slices.Contains(names, "goal.auto_approval_stopped"), slices.Contains(names, "goal.approved")
			require.True(t, stopped != approved, "exactly one outcome: %v", names)
			require.Equal(t, approved, h.goalState(t, view.ID).State() == domain.GoalStateRunning)
		})
	}
}

func TestHold_AStopThatLandsAfterTheTimerReadTheBoardLeavesNoTasksBehind(t *testing.T) {
	h := newHoldRig(t)
	view := h.held(t)
	h.hold.Advance(30 * time.Second)
	reading, resume := h.store.pauseNext("Board")
	h.svc.StartHolds()
	<-reading

	_, err := h.svc.StopHold(t.Context(), view.ID)
	require.NoError(t, err)
	close(resume)
	h.rearmed(t)

	board, err := h.store.Board(t.Context())
	require.NoError(t, err)
	for _, task := range board.Tasks {
		require.NotEqual(t, view.ID, task.GoalID().String(), "the timer created no task for the stopped plan")
	}
	g := h.goalState(t, view.ID)
	require.Equal(t, domain.GoalStateProposed, g.State())
	require.False(t, g.Held())
	require.Equal(t, []string{"goal.submitted", "goal.plan_proposed", "goal.auto_approval_held", "goal.auto_approval_stopped"}, h.eventNames(t, view.ID))
}

type steppingClock struct {
	*fakeclock.Clock
	mu    sync.Mutex
	steps []time.Time
}

func (c *steppingClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.steps) == 0 {
		return c.Clock.Now()
	}
	now := c.steps[0]
	c.steps = c.steps[1:]
	return now
}

func (c *steppingClock) stepTo(times ...time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.steps = times
}

func TestHold_ADueHoldSkippedBecauseTheClockSteppedBackStaysOnTheTimersSchedule(t *testing.T) {
	h := newHoldRig(t)
	clock := &steppingClock{Clock: h.hold}
	h.svc.WithHoldClock(clock)
	view := h.held(t)
	deadline := h.goalState(t, view.ID).HeldUntil()
	h.svc.StartHolds()
	eventually.Until(t, func() bool { return h.hold.Calls() == 2 }, 5*time.Second, time.Millisecond, "the timer waits after its first pass and after the proposal's nudge")
	h.calls = 2
	clock.stepTo(deadline, deadline.Add(-time.Second))

	h.hold.Advance(30 * time.Second)
	h.rearmed(t)
	h.stays(t, view.ID, domain.GoalStateProposed)
	h.hold.Advance(time.Second)

	h.awaitGoal(t, view.ID, domain.GoalStateRunning)
	require.Len(t, h.approvalsOf(t, view.ID), 1)
}

func TestHold_ASwitchFoundOffAtTheDeadlineReturnsThePlanToTheOwner(t *testing.T) {
	h := newHoldRig(t)
	h.svc.StartHolds()
	view := h.held(t)
	h.rearmed(t)
	off, err := domain.ParseAutoApprovalSettings(domain.AutoApprovalSettingsInput{On: false, MaxItems: 4, MaxSize: "M", Kinds: []string{"code"}})
	require.NoError(t, err)
	project, events := h.project.SetAutoApproval(off, at)
	require.NoError(t, h.store.SaveProject(t.Context(), project, events...))

	h.hold.Advance(5 * time.Minute)

	eventually.Until(t, func() bool { return !h.goalState(t, view.ID).Held() }, 5*time.Second, 5*time.Millisecond, "the hold is dropped")
	h.stays(t, view.ID, domain.GoalStateProposed)
	require.Empty(t, h.approvalsOf(t, view.ID))
}

func TestHold_PlansThatDoNotQualifyAskAsBeforeAndSayWhy(t *testing.T) {
	five := validPlan()
	for _, key := range []string{"d", "e"} {
		five.Items = append(five.Items, domain.PlanItemInput{Key: key, Role: "builder", Size: "S", Contract: domain.ContractInput{Title: "Task " + key, Objective: "do " + key, Criteria: []string{key + " works"}}, Review: domain.ReviewChoiceInput{Level: "full", Reason: "The test plan asks for the whole review."}})
	}
	research := validPlan()
	research.Items[0].Kind, research.Items[0].Role = "research", "researcher"
	large := validPlan()
	large.Items[1].Size = "L"
	for name, tt := range map[string]struct {
		plan   domain.PlanInput
		reason string
	}{
		"five items":      {five, "The plan has 5 items; this project allows up to 4"},
		"a research item": {research, `"Task a" is a research task; this project allows only code and document`},
		"a large item":    {large, `"Task b" is size L; this project allows up to M`},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHoldRig(t)
			limits, err := domain.ParseAutoApprovalSettings(domain.AutoApprovalSettingsInput{On: true, MaxItems: 4, MaxSize: "M", Kinds: []string{"code", "document"}, HoldSeconds: 30})
			require.NoError(t, err)
			project, events := h.project.SetAutoApproval(limits, at)
			require.NoError(t, h.store.SaveProject(t.Context(), project, events...))
			h.svc.StartHolds()
			h.approvedEarlier(t)

			view := h.proposedWith(t, tt.plan)

			g := h.goalState(t, view.ID)
			require.False(t, g.Held())
			require.Equal(t, tt.reason, g.AutoApprovalCheck().Reason())
			require.Equal(t, []string{"goal.submitted", "goal.plan_proposed"}, h.eventNames(t, view.ID))
		})
	}
}

func TestHold_APlanMadeAgainAfterASendBackAsks(t *testing.T) {
	h := newHoldRig(t)
	h.svc.StartHolds()
	h.approvedEarlier(t)
	h.proposes(validPlan())
	view := h.submit(t)
	h.awaitGoal(t, view.ID, domain.GoalStateProposed)
	h.svc.Wait()
	_, err := h.svc.StopHold(t.Context(), view.ID)
	require.NoError(t, err)

	_, err = h.svc.SendBack(t.Context(), view.ID, "smaller please")
	require.NoError(t, err)
	eventually.Until(t, func() bool {
		names := h.eventNames(t, view.ID)
		return len(names) > 0 && names[len(names)-1] == "goal.plan_proposed"
	}, 5*time.Second, 5*time.Millisecond, "the host plans again")
	h.svc.Wait()

	g := h.goalState(t, view.ID)
	require.False(t, g.Held())
	require.Equal(t, "This plan was made again after you sent one back, and a plan made again always waits for you", g.AutoApprovalCheck().Reason())
}

func TestHold_WithTheSwitchOffTheManualFlowWritesExactlyTheEventsItAlwaysWrote(t *testing.T) {
	h := newHoldRig(t)
	h.svc.StartHolds()
	off, err := domain.ParseAutoApprovalSettings(domain.AutoApprovalSettingsInput{On: false, MaxItems: 4, MaxSize: "M", Kinds: []string{"code", "document"}})
	require.NoError(t, err)
	project, events := h.project.SetAutoApproval(off, at)
	require.NoError(t, h.store.SaveProject(t.Context(), project, events...))
	h.approvedEarlier(t)
	view := h.proposedWith(t, validPlan())

	_, err = h.svc.Approve(t.Context(), view.ID)
	require.NoError(t, err)

	require.Equal(t, []string{"goal.submitted", "goal.plan_proposed", "goal.approved"}, h.eventNames(t, view.ID))
	approved := h.approvalsOf(t, view.ID)[0]
	require.Equal(t, domain.ApprovedByOwner, approved.By)
	require.Empty(t, approved.Note)
	require.Equal(t, "Auto-approval is off for this project", h.goalState(t, view.ID).AutoApprovalCheck().Reason())
}

func TestHold_AGoalThatWasNeverApprovedDoesNotMakeTheNextPlanTheSecond(t *testing.T) {
	h := newHoldRig(t)
	h.svc.StartHolds()
	earlier := h.proposedWith(t, validPlan())
	_, err := h.svc.Cancel(t.Context(), earlier.ID)
	require.NoError(t, err)

	view := h.proposedWith(t, validPlan())

	g := h.goalState(t, view.ID)
	require.False(t, g.Held())
	require.Equal(t, "This is the first plan for this project, and the first plan always waits for you", g.AutoApprovalCheck().Reason())
}

func TestStopHold_WaitsForTheEngineThatIsCreatingTheTasksAndIsThenToldThePlanWasDecided(t *testing.T) {
	h := newHoldRig(t)
	view := h.held(t)
	h.hold.Advance(30 * time.Second)
	release := make(chan struct{})
	h.store.mu.Lock()
	h.store.holdSave = release
	h.store.holding = make(chan struct{}, 1)
	holding := h.store.holding
	h.store.mu.Unlock()
	h.svc.StartHolds()
	<-holding
	stopping := make(chan error, 1)
	go func() {
		_, err := h.svc.StopHold(context.Background(), view.ID)
		stopping <- err
	}()

	select {
	case err := <-stopping:
		close(release)
		t.Fatalf("the stop did not wait for the approval in progress: %v", err)
	case <-time.After(150 * time.Millisecond):
	}
	h.store.mu.Lock()
	h.store.holdSave = nil
	h.store.mu.Unlock()
	close(release)

	require.ErrorIs(t, <-stopping, domain.ErrConflict)
	h.awaitGoal(t, view.ID, domain.GoalStateRunning)
	require.NotContains(t, h.eventNames(t, view.ID), "goal.auto_approval_stopped")
}

func TestStopHold_RefusesAGoalThatIsNoLongerProposedAndAnUnknownOne(t *testing.T) {
	h := newHoldRig(t)
	h.svc.StartHolds()
	view := h.held(t)
	_, err := h.svc.Approve(t.Context(), view.ID)
	require.NoError(t, err)

	_, err = h.svc.StopHold(t.Context(), view.ID)
	require.ErrorIs(t, err, domain.ErrConflict)
	require.Contains(t, err.Error(), "already decided")
	_, err = h.svc.StopHold(t.Context(), "9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a99")
	require.ErrorIs(t, err, domain.ErrNotFound)
	_, err = h.svc.StopHold(t.Context(), "nope")
	require.ErrorIs(t, err, domain.ErrInvalid)
}
