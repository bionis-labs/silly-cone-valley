package goal_test

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
)

func (h *holdRig) projectEvents(t *testing.T) []string {
	t.Helper()
	entries, err := h.store.After(t.Context(), 0, 1000)
	require.NoError(t, err)
	var names []string
	for _, e := range entries {
		if name := e.Event.EventName(); strings.HasPrefix(name, "project.") {
			names = append(names, name)
		}
	}
	return names
}

func (h *holdRig) switchTo(t *testing.T, on bool, kinds ...string) goal.ProjectSettings {
	t.Helper()
	set, err := h.svc.SetAutoApproval(t.Context(), goal.SetAutoApprovalInput{
		ProjectID: projectUID, Settings: domain.AutoApprovalSettingsInput{On: on, MaxItems: 4, MaxSize: "M", Kinds: kinds},
	})
	require.NoError(t, err)
	return set
}

func switchOff(h *holdRig) error {
	_, err := h.svc.SetAutoApproval(context.Background(), goal.SetAutoApprovalInput{
		ProjectID: projectUID, Settings: domain.AutoApprovalSettingsInput{On: false, MaxItems: 4, MaxSize: "M", Kinds: []string{"code"}},
	})
	return err
}

func TestSetAutoApproval_SavesTheSwitchAndTheLimitsWithOneEventAndTheSameAgainChangesNothing(t *testing.T) {
	h := newHoldRig(t)
	off := domain.AutoApprovalSettingsInput{On: false, MaxItems: 2, MaxSize: "s", Kinds: []string{"document", "code"}}

	set, err := h.svc.SetAutoApproval(t.Context(), goal.SetAutoApprovalInput{ProjectID: projectUID, Settings: off})
	require.NoError(t, err)
	again, err := h.svc.SetAutoApproval(t.Context(), goal.SetAutoApprovalInput{ProjectID: projectUID, Settings: off})
	require.NoError(t, err)

	want := domain.AutoApprovalSettingsInput{On: false, MaxItems: 2, MaxSize: "S", Kinds: []string{"code", "document"}}
	require.Equal(t, want, set.Project.AutoApproval)
	require.Equal(t, set, again)
	require.Zero(t, set.EndedHolds, "nothing was held")
	require.Equal(t, []string{"project.added", "project.auto_approval_set"}, h.projectEvents(t))
	project, err := h.store.GetProject(t.Context(), h.project.ID())
	require.NoError(t, err)
	require.Equal(t, want, project.AutoApproval().Input())
}

func TestSetAutoApproval_RefusesBadLimitsAndAnUnknownProjectAndWritesNothing(t *testing.T) {
	h := newHoldRig(t)
	for name, tt := range map[string]struct {
		in   goal.SetAutoApprovalInput
		want error
	}{
		"thirty-one items": {goal.SetAutoApprovalInput{ProjectID: projectUID, Settings: domain.AutoApprovalSettingsInput{On: true, MaxItems: 31, MaxSize: "M", Kinds: []string{"code"}}}, domain.ErrInvalid},
		"no kinds":         {goal.SetAutoApprovalInput{ProjectID: projectUID, Settings: domain.AutoApprovalSettingsInput{On: true, MaxItems: 4, MaxSize: "M"}}, domain.ErrInvalid},
		"a bad id":         {goal.SetAutoApprovalInput{ProjectID: "nope", Settings: domain.DefaultAutoApproval().Input()}, domain.ErrInvalid},
		"no project":       {goal.SetAutoApprovalInput{ProjectID: "5b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a99", Settings: domain.DefaultAutoApproval().Input()}, domain.ErrNotFound},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := h.svc.SetAutoApproval(t.Context(), tt.in)
			require.ErrorIs(t, err, tt.want)
		})
	}
	require.Equal(t, []string{"project.added"}, h.projectEvents(t))
}

func TestSetAutoApproval_TurningTheSwitchOffEndsTheHoldAtOnceAndThePlanWaitsForTheOwner(t *testing.T) {
	h := newHoldRig(t)
	h.svc.StartHolds()
	view := h.held(t)
	h.rearmed(t)

	set := h.switchTo(t, false, "code", "document")

	require.Equal(t, 1, set.EndedHolds, "the answer says how many holds it ended")
	g := h.goalState(t, view.ID)
	require.False(t, g.Held(), "the hold ended before the deadline")
	require.Equal(t, domain.GoalStateProposed, g.State())
	require.True(t, g.AutoApprovalCheck().Qualifies(), "the verdict of the proposal is kept")
	require.Equal(t, []string{"goal.submitted", "goal.plan_proposed", "goal.auto_approval_held", "goal.auto_approval_stopped"}, h.eventNames(t, view.ID))
	fetched, err := h.svc.Get(t.Context(), view.ID)
	require.NoError(t, err)
	require.True(t, fetched.Auto.HeldUntil.IsZero())
	h.hold.Advance(10 * time.Minute)
	h.stays(t, view.ID, domain.GoalStateProposed)
	require.Empty(t, h.approvalsOf(t, view.ID))
}

func TestSetAutoApproval_TurningTheSwitchOffLeavesTheHoldsOfOtherProjects(t *testing.T) {
	h := newHoldRig(t)
	h.svc.StartHolds()
	name, _ := domain.ParseName("Other")
	repository, _ := domain.ParseRepository("/home/me/other")
	branch, _ := domain.ParseBranch("main")
	otherID, _ := domain.ParseProjectID("5b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a99")
	other, events := domain.AddProject(otherID, name, domain.NewRepositoryRoot(domain.RootIDOf(repository), repository, branch), at)
	require.NoError(t, h.store.SaveProject(t.Context(), other, events...))
	proposedIn := func() string {
		h.proposes(validPlan())
		view, err := h.svc.Submit(t.Context(), otherID.String(), "Add a /health endpoint")
		require.NoError(t, err)
		h.awaitGoal(t, view.ID, domain.GoalStateProposed)
		h.svc.Wait()
		return view.ID
	}
	_, err := h.svc.Approve(t.Context(), proposedIn())
	require.NoError(t, err)
	h.svc.Wait()
	elsewhere := proposedIn()
	require.True(t, h.goalState(t, elsewhere).Held())
	here := h.held(t)

	h.switchTo(t, false, "code")

	require.False(t, h.goalState(t, here.ID).Held())
	require.True(t, h.goalState(t, elsewhere).Held(), "another project's hold goes on")
}

func TestSetAutoApproval_ThePlanWhoseHoldTheSwitchEndedIsNotHeldAgainWhenTheSwitchComesBackOn(t *testing.T) {
	h := newHoldRig(t)
	h.svc.StartHolds()
	view := h.held(t)
	h.switchTo(t, false, "code", "document")

	h.switchTo(t, true, "code", "document")
	h.hold.Advance(10 * time.Minute)

	h.stays(t, view.ID, domain.GoalStateProposed)
	require.False(t, h.goalState(t, view.ID).Held())
	require.Empty(t, h.approvalsOf(t, view.ID))
	approved, err := h.svc.Approve(t.Context(), view.ID)
	require.NoError(t, err)
	require.Equal(t, "owner", approved.Auto.ApprovedBy)
}

func TestSetAutoApproval_ChangingOnlyTheLimitsKeepsTheHold(t *testing.T) {
	h := newHoldRig(t)
	h.svc.StartHolds()
	view := h.held(t)

	h.switchTo(t, true, "research")

	require.True(t, h.goalState(t, view.ID).Held(), "the limits are read only when a plan is proposed")
	require.NotContains(t, h.eventNames(t, view.ID), "goal.auto_approval_stopped")
}

func TestSetAutoApproval_WaitsForTheEngineThatIsCreatingTheTasksAndThePlanItApprovedStaysApproved(t *testing.T) {
	h := newHoldRig(t)
	view := h.held(t)
	h.hold.Advance(2 * time.Minute)
	release := make(chan struct{})
	h.store.mu.Lock()
	h.store.holdSave = release
	h.store.holding = make(chan struct{}, 1)
	holding := h.store.holding
	h.store.mu.Unlock()
	h.svc.StartHolds()
	<-holding
	switching := make(chan error, 1)
	go func() { switching <- switchOff(h) }()

	select {
	case err := <-switching:
		close(release)
		t.Fatalf("the switch did not wait for the approval in progress: %v", err)
	case <-time.After(150 * time.Millisecond):
	}
	h.store.mu.Lock()
	h.store.holdSave = nil
	h.store.mu.Unlock()
	close(release)

	require.NoError(t, <-switching)
	h.awaitGoal(t, view.ID, domain.GoalStateRunning)
	require.NotContains(t, h.eventNames(t, view.ID), "goal.auto_approval_stopped")
	project, err := h.store.GetProject(t.Context(), h.project.ID())
	require.NoError(t, err)
	require.False(t, project.AutoApproval().On())
}

func TestSetAutoApproval_TheSwitchTurnedOffRacingTheTimerHasOneOutcome(t *testing.T) {
	for i := range 8 {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			h := newHoldRig(t)
			view := h.held(t)
			h.hold.Advance(2 * time.Minute)

			switched := make(chan error, 1)
			var wg sync.WaitGroup
			wg.Go(h.svc.StartHolds)
			wg.Go(func() { switched <- switchOff(h) })
			wg.Wait()
			require.NoError(t, <-switched)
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

func TestPropose_ASwitchTurnedOffWhileTheRuleIsReadLeavesNoPlanHeld(t *testing.T) {
	h := newHoldRig(t)
	h.approvedEarlier(t)
	submitted := make(chan struct{})
	type paused struct {
		reached <-chan struct{}
		resume  chan<- struct{}
	}
	reading := make(chan paused, 1)
	h.runs.script = func(req goal.StartRun) {
		<-submitted
		reached, resume := h.store.pauseNext("Board")
		reading <- paused{reached: reached, resume: resume}
		_, _ = req.Agent.Propose(context.Background(), req.RunID, validPlan())
	}
	view := h.submit(t)
	close(submitted)
	board := <-reading
	<-board.reached
	switched := make(chan error, 1)
	go func() { switched <- switchOff(h) }()

	select {
	case err := <-switched:
		close(board.resume)
		t.Fatalf("the switch did not wait for the proposal in progress: %v", err)
	case <-time.After(150 * time.Millisecond):
	}
	close(board.resume)

	require.NoError(t, <-switched)
	h.awaitGoal(t, view.ID, domain.GoalStateProposed)
	h.svc.Wait()
	g := h.goalState(t, view.ID)
	require.False(t, g.Held(), "no plan stays held on a project whose switch is off")
	require.Equal(t, []string{"goal.submitted", "goal.plan_proposed", "goal.auto_approval_held", "goal.auto_approval_stopped"}, h.eventNames(t, view.ID))
}
