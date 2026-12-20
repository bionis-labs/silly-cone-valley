package goal_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
)

type amendments struct {
	mu   sync.Mutex
	seen []goal.AmendmentOutcome
}

func (a *amendments) observe(_ context.Context, o goal.AmendmentOutcome) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.seen = append(a.seen, o)
}

func (a *amendments) calls() []goal.AmendmentOutcome {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]goal.AmendmentOutcome(nil), a.seen...)
}

type readied struct {
	mu  sync.Mutex
	ids []domain.GoalID
}

func (r *readied) check(_ context.Context, id domain.GoalID) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ids = append(r.ids, id)
}

func (r *readied) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.ids)
}

type amendRig struct {
	*holdRig
	told    *amendments
	ready   *readied
	goalID  string
	changes goal.GoalView
}

func newAmendRig(t *testing.T) *amendRig {
	t.Helper()
	h := newHoldRig(t)
	h.svc.StartHolds()
	view := h.proposedWith(t, validPlan())
	_, err := h.svc.Approve(t.Context(), view.ID)
	require.NoError(t, err)
	h.svc.Wait()
	r := &amendRig{holdRig: h, told: &amendments{}, ready: &readied{}, goalID: view.ID}
	h.svc.AfterAmendment(r.told.observe).AfterReadiness(r.ready.check)
	return r
}

func newItem(key string, deps ...string) domain.PlanItemInput {
	return domain.PlanItemInput{
		Key: key, Role: "builder", Size: "S", DependsOn: deps,
		Contract: domain.ContractInput{Title: "Task " + key, Objective: "do " + key, Criteria: []string{key + " works"}},
		Review:   domain.ReviewChoiceInput{Level: "light", Reason: "A small change."},
	}
}

func (r *amendRig) taskOf(t *testing.T, key string) domain.Task {
	t.Helper()
	id, found := r.goalState(t, r.goalID).TaskOf(domain.PlanKey(key))
	require.True(t, found, key)
	stored, err := r.store.GetTask(t.Context(), id)
	require.NoError(t, err)
	return stored
}

func TestAmend_TheOwnerAddsATaskThatWaitsForTheTasksItNames(t *testing.T) {
	r := newAmendRig(t)
	kicks := r.kicker.count()

	view, err := r.svc.Amend(t.Context(), r.goalID, domain.AmendmentInput{Reason: "A rollout step.", Add: []domain.PlanItemInput{newItem("d", "c")}})

	require.NoError(t, err)
	require.Equal(t, 4, view.Total)
	require.Len(t, view.Plan.Items, 4)
	g := r.goalState(t, r.goalID)
	require.Equal(t, domain.GoalStateRunning, g.State())
	added := r.taskOf(t, "d")
	require.Equal(t, g.ID(), added.GoalID())
	require.Equal(t, []domain.TaskID{r.taskOf(t, "c").ID()}, added.Deps())
	require.Equal(t, kicks+1, r.kicker.count())
	require.Equal(t, []string{"goal.submitted", "goal.plan_proposed", "goal.approved", "goal.amended"}, r.eventNames(t, r.goalID)[:4])
	eventually.Until(t, func() bool { return len(r.told.calls()) == 1 }, 5*time.Second, 5*time.Millisecond, "the host hears of the amendment")
	told := r.told.calls()[0]
	require.Equal(t, goal.AmendmentApplied, told.Decision)
	require.Equal(t, []string{"Task d"}, told.Added)
	require.Equal(t, domain.ApprovedByOwner, told.By)
}

func TestAmend_TheOwnerDropsATaskThatHasNotStartedAndItIsCancelled(t *testing.T) {
	r := newAmendRig(t)
	dropped := r.taskOf(t, "c")

	view, err := r.svc.Amend(t.Context(), r.goalID, domain.AmendmentInput{Reason: "Not needed.", Drop: []string{"c"}})

	require.NoError(t, err)
	require.Equal(t, 1, view.Cancelled)
	require.Equal(t, domain.TaskStateCancelled, r.taskOf(t, "c").State())
	_, cancelled := r.tasks.calls()
	require.Equal(t, []string{dropped.ID().String()}, cancelled)
	require.Len(t, r.goalState(t, r.goalID).Tasks(), 3, "the plan keeps the dropped item so every task keeps its place")
	eventually.Until(t, func() bool { return r.ready.count() == 1 }, 5*time.Second, 5*time.Millisecond, "the goal is asked whether it is finished now")
}

func TestAmend_ATaskThatOthersWaitForCannotBeDroppedAlone(t *testing.T) {
	r := newAmendRig(t)

	_, err := r.svc.Amend(t.Context(), r.goalID, domain.AmendmentInput{Reason: "Skip a.", Drop: []string{"a"}})

	require.ErrorIs(t, err, domain.ErrInvalid)
	require.ErrorContains(t, err, `waits for "a"`)
	_, cancelled := r.tasks.calls()
	require.Empty(t, cancelled)
	require.Len(t, r.goalState(t, r.goalID).Tasks(), 3)
}

func TestAmend_ARefusedDropCreatesNoTask(t *testing.T) {
	r := newAmendRig(t)

	_, err := r.svc.Amend(t.Context(), r.goalID, domain.AmendmentInput{Reason: "Both.", Add: []domain.PlanItemInput{newItem("d")}, Drop: []string{"ghost"}})

	require.ErrorIs(t, err, domain.ErrInvalid)
	board, err := r.store.Board(t.Context())
	require.NoError(t, err)
	require.Len(t, board.Tasks, 3)
}

func TestAmend_ABriefReplacesTheBriefOfTheGoal(t *testing.T) {
	r := newAmendRig(t)

	view, err := r.svc.Amend(t.Context(), r.goalID, domain.AmendmentInput{Reason: "Wider.", Brief: "Add /version and /health."})

	require.NoError(t, err)
	require.Equal(t, "Add /version and /health.", view.Brief)
	require.Equal(t, "Add /version and /health.", r.goalState(t, r.goalID).Brief().String())
}

func TestAmend_AGoalThatIsNotRunningCannotBeAmended(t *testing.T) {
	r := newAmendRig(t)
	other := r.proposedWith(t, validPlan())

	_, err := r.svc.Amend(t.Context(), other.ID, domain.AmendmentInput{Reason: "Early.", Brief: "Different."})

	require.ErrorIs(t, err, domain.ErrConflict)
	_, err = r.svc.Amend(t.Context(), "not-an-id", domain.AmendmentInput{Reason: "Bad.", Brief: "Different."})
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestProposeAmendment_ASmallOneIsHeldAndTheEngineAppliesItOnceTheHoldEnds(t *testing.T) {
	r := newAmendRig(t)

	view, err := r.svc.ProposeAmendment(t.Context(), r.goalID, domain.AmendmentInput{Reason: "A rollout step.", Add: []domain.PlanItemInput{newItem("d", "c")}})

	require.NoError(t, err)
	require.NotNil(t, view.Amendment)
	require.Equal(t, "A rollout step.", view.Amendment.Reason)
	require.Equal(t, "d", view.Amendment.Added[0].Key)
	require.Equal(t, at.Add(30*time.Second), view.Auto.HeldUntil)
	require.Len(t, r.goalState(t, r.goalID).Tasks(), 3)
	r.rearmed(t)
	r.hold.Advance(29 * time.Second)
	eventually.Never(t, func() bool { return len(r.goalState(t, r.goalID).Tasks()) != 3 }, 100*time.Millisecond, 5*time.Millisecond, "nothing changes before the hold ends")

	r.hold.Advance(time.Second)

	eventually.Until(t, func() bool { return len(r.goalState(t, r.goalID).Tasks()) == 4 }, 5*time.Second, 5*time.Millisecond, "the amendment is applied")
	g := r.goalState(t, r.goalID)
	require.Equal(t, domain.ApprovedByOwner, g.ApprovedBy(), "the plan keeps its own approver")
	_, waiting := g.Amendment()
	require.False(t, waiting)
	eventually.Until(t, func() bool { return len(r.told.calls()) == 1 }, 5*time.Second, 5*time.Millisecond, "the host hears of it")
	require.Equal(t, domain.ApprovedByEngine, r.told.calls()[0].By)
	names := r.eventNames(t, r.goalID)
	require.Equal(t, []string{"goal.amendment_proposed", "goal.auto_approval_held", "goal.amended"}, names[len(names)-3:])
}

func TestProposeAmendment_TheOwnerStopsTheHoldAndItWaitsForTheirDecision(t *testing.T) {
	r := newAmendRig(t)
	_, err := r.svc.ProposeAmendment(t.Context(), r.goalID, domain.AmendmentInput{Reason: "A rollout step.", Add: []domain.PlanItemInput{newItem("d", "c")}})
	require.NoError(t, err)
	r.rearmed(t)

	stopped, err := r.svc.StopHold(t.Context(), r.goalID)

	require.NoError(t, err)
	require.NotNil(t, stopped.Amendment)
	require.True(t, stopped.Auto.HeldUntil.IsZero())
	r.hold.Advance(10 * time.Minute)
	eventually.Never(t, func() bool { return len(r.goalState(t, r.goalID).Tasks()) != 3 }, 100*time.Millisecond, 5*time.Millisecond, "it never applies by itself")

	approved, err := r.svc.ApproveAmendment(t.Context(), r.goalID)

	require.NoError(t, err)
	require.Nil(t, approved.Amendment)
	require.Equal(t, 4, approved.Total)
	eventually.Until(t, func() bool { return len(r.told.calls()) == 1 }, 5*time.Second, 5*time.Millisecond, "the host hears of it")
	require.Equal(t, domain.ApprovedByOwner, r.told.calls()[0].By)
}

func TestProposeAmendment_OneThatBreaksTheRulesWaitsForTheOwnerAndSaysWhy(t *testing.T) {
	r := newAmendRig(t)
	big := newItem("d", "c")
	big.Size = "XL"
	big.Size = "L"
	settings, err := domain.ParseAutoApprovalSettings(domain.AutoApprovalSettingsInput{On: true, MaxItems: 12, MaxSize: "M", Kinds: []string{"code", "document", "research"}})
	require.NoError(t, err)
	_, err = r.svc.SetAutoApproval(t.Context(), goal.SetAutoApprovalInput{ProjectID: projectUID, Settings: settings.Input()})
	require.NoError(t, err)

	view, err := r.svc.ProposeAmendment(t.Context(), r.goalID, domain.AmendmentInput{Reason: "A big step.", Add: []domain.PlanItemInput{big}})

	require.NoError(t, err)
	require.NotNil(t, view.Amendment)
	require.True(t, view.Auto.Checked)
	require.Equal(t, `"Task d" is size L; this project allows up to M`, view.Auto.Reason)
	require.True(t, view.Auto.HeldUntil.IsZero())
	r.hold.Advance(time.Hour)
	eventually.Never(t, func() bool { return len(r.goalState(t, r.goalID).Tasks()) != 3 }, 100*time.Millisecond, 5*time.Millisecond, "it waits for the owner")
}

func TestProposeAmendment_ARefusedAmendmentIsRejectedByTheOwnerAndTheGoalIsCheckedAgain(t *testing.T) {
	r := newAmendRig(t)
	_, err := r.svc.ProposeAmendment(t.Context(), r.goalID, domain.AmendmentInput{Reason: "A rollout step.", Add: []domain.PlanItemInput{newItem("d", "c")}})
	require.NoError(t, err)

	rejected, err := r.svc.RejectAmendment(t.Context(), r.goalID, "Not now.")

	require.NoError(t, err)
	require.Nil(t, rejected.Amendment)
	require.True(t, rejected.Auto.HeldUntil.IsZero())
	require.Len(t, r.goalState(t, r.goalID).Tasks(), 3)
	eventually.Until(t, func() bool { return len(r.told.calls()) == 1 && r.ready.count() == 1 }, 5*time.Second, 5*time.Millisecond, "the host hears of it and the goal is checked")
	require.Equal(t, goal.AmendmentRejected, r.told.calls()[0].Decision)
	require.Equal(t, "Not now.", r.told.calls()[0].Note)
	r.hold.Advance(time.Hour)
	eventually.Never(t, func() bool { return len(r.goalState(t, r.goalID).Tasks()) != 3 }, 100*time.Millisecond, 5*time.Millisecond, "a rejected amendment never applies")
	_, err = r.svc.RejectAmendment(t.Context(), r.goalID, "")
	require.ErrorIs(t, err, domain.ErrConflict)
	_, err = r.svc.ApproveAmendment(t.Context(), r.goalID)
	require.ErrorIs(t, err, domain.ErrConflict)
}

func TestProposeAmendment_OneAmendmentWaitsAtATime(t *testing.T) {
	r := newAmendRig(t)
	in := domain.AmendmentInput{Reason: "A rollout step.", Add: []domain.PlanItemInput{newItem("d", "c")}}
	_, err := r.svc.ProposeAmendment(t.Context(), r.goalID, in)
	require.NoError(t, err)

	_, err = r.svc.ProposeAmendment(t.Context(), r.goalID, domain.AmendmentInput{Reason: "Another.", Add: []domain.PlanItemInput{newItem("e")}})
	require.ErrorIs(t, err, domain.ErrConflict)

	_, err = r.svc.Amend(t.Context(), r.goalID, domain.AmendmentInput{Reason: "Mine.", Add: []domain.PlanItemInput{newItem("e")}})
	require.ErrorIs(t, err, domain.ErrConflict)
}

func TestProposeAmendment_TurningAutoApprovalOffDuringTheHoldLeavesItToTheOwner(t *testing.T) {
	r := newAmendRig(t)
	_, err := r.svc.ProposeAmendment(t.Context(), r.goalID, domain.AmendmentInput{Reason: "A rollout step.", Add: []domain.PlanItemInput{newItem("d", "c")}})
	require.NoError(t, err)

	settings, err := domain.ParseAutoApprovalSettings(domain.AutoApprovalSettingsInput{MaxItems: 12, MaxSize: "L", Kinds: []string{"code"}})
	require.NoError(t, err)
	changed, err := r.svc.SetAutoApproval(t.Context(), goal.SetAutoApprovalInput{ProjectID: projectUID, Settings: settings.Input()})

	require.NoError(t, err)
	require.Equal(t, 1, changed.EndedHolds)
	view, err := r.svc.Get(t.Context(), r.goalID)
	require.NoError(t, err)
	require.NotNil(t, view.Amendment)
	require.True(t, view.Auto.HeldUntil.IsZero())
}

func TestRecover_CancelsTheTasksAnAmendmentDroppedThatWereNotCancelledBeforeTheEngineStopped(t *testing.T) {
	r := newAmendRig(t)
	dropped := r.taskOf(t, "c").ID().String()
	r.tasks.failOn[dropped] = context.DeadlineExceeded

	_, err := r.svc.Amend(t.Context(), r.goalID, domain.AmendmentInput{Reason: "Not needed.", Drop: []string{"c"}})

	require.ErrorContains(t, err, "the amendment was recorded")
	require.Equal(t, domain.TaskStateReady, r.taskOf(t, "c").State())
	delete(r.tasks.failOn, dropped)

	require.NoError(t, r.svc.Recover(t.Context()))

	require.Equal(t, domain.TaskStateCancelled, r.taskOf(t, "c").State())
}
