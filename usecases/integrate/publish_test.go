package integrate_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
)

type fakePublisher struct {
	mu      sync.Mutex
	calls   []domain.TaskID
	written map[domain.TaskID]domain.RecordID
	err     error
	hold    chan struct{}
}

func newPublisher() *fakePublisher {
	return &fakePublisher{written: map[domain.TaskID]domain.RecordID{}}
}

func (p *fakePublisher) Publish(ctx context.Context, t domain.Task) (domain.RecordID, error) {
	p.mu.Lock()
	p.calls = append(p.calls, t.ID())
	err, hold := p.err, p.hold
	p.mu.Unlock()
	if hold != nil {
		select {
		case <-hold:
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	if err != nil {
		return "", err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if id, again := p.written[t.ID()]; again {
		return id, nil
	}
	id := domain.RecordID(fmt.Sprintf("research/2026-11-26-part-%d", len(p.written)+1))
	p.written[t.ID()] = id
	return id, nil
}

func (p *fakePublisher) callCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.calls)
}

func (p *fakePublisher) records() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.written)
}

func (r *rig) withPublisher() *fakePublisher {
	publisher := newPublisher()
	r.svc.WithPublisher(publisher)
	return publisher
}

func (r *rig) verifiedResearch(t *testing.T, goal domain.Goal, n int) domain.Task {
	t.Helper()
	contract, err := domain.ParseContract(domain.ContractInput{Title: fmt.Sprintf("Question %d", n), Objective: "find out", Criteria: []string{"it is answered"}})
	require.NoError(t, err)
	created, _, err := domain.CreateGoalTask(taskID(n), r.project.ID(), goal.ID(), nil, domain.RoleResearcher, domain.KindResearch, domain.SizeS, 0, contract, at)
	require.NoError(t, err)
	started, _, err := created.Start("laurie", runUID, domain.NewPin([]domain.RootCommit{{Root: r.project.Home().ID(), Commit: hash(startTip)}}), at)
	require.NoError(t, err)
	submitted, _, err := started.Submit(runUID, subject(100+n, 600+n), []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "c1"}}, at)
	require.NoError(t, err)
	verified, receipts := r.settle(t, submitted)
	require.NoError(t, r.store.SaveTask(t.Context(), verified))
	for _, receipt := range receipts {
		require.NoError(t, r.store.SaveReceipt(t.Context(), receipt, receipt.Recorded()))
	}
	return verified
}

func (r *rig) cancelled(t *testing.T, goal domain.Goal, n int) {
	t.Helper()
	contract, err := domain.ParseContract(domain.ContractInput{Title: "T", Objective: "o", Criteria: []string{"c"}})
	require.NoError(t, err)
	sibling, _, err := domain.CreateGoalTask(taskID(n), r.project.ID(), goal.ID(), nil, "", domain.KindCode, domain.SizeS, 0, contract, at)
	require.NoError(t, err)
	require.NoError(t, r.store.SaveTask(t.Context(), sibling))
	_, err = r.store.UpdateTask(t.Context(), taskID(n), func(current domain.Task) (domain.Task, []domain.Event, error) { return current.Cancel(at) })
	require.NoError(t, err)
}

func (r *rig) historyOf(t *testing.T, n int) []string {
	t.Helper()
	entries, err := r.store.TaskHistory(t.Context(), taskID(n), 0, 100)
	require.NoError(t, err)
	var names []string
	for _, e := range entries {
		names = append(names, e.Event.EventName())
	}
	return names
}

func TestIntegrate_AVerifiedResearchTaskIsPublishedInsteadOfMergedAndIsDoneWithTheRecordOfThePublisher(t *testing.T) {
	r := newRig(t)
	publisher := r.withPublisher()
	goal := r.runningGoal(t, goalUID, 1, 2)
	verified := r.verifiedResearch(t, goal, 1)
	r.verifiedResearch(t, goal, 2)

	got, err := r.svc.Integrate(t.Context(), taskID(1))

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateDone, got.State())
	require.Equal(t, domain.RecordID("research/2026-11-26-part-1"), got.Record())
	require.Equal(t, got, r.task(t, 1))
	require.Equal(t, []domain.TaskID{taskID(1)}, publisher.calls)
	require.Empty(t, r.git.named(""), "no goal branch is opened and nothing is merged")
	require.Equal(t, hash(rootCommit), r.git.tip(goal.ID()).Commit())
	require.Contains(t, r.historyOf(t, 1), "task.published")
	require.NotContains(t, r.historyOf(t, 1), "task.merged")
	require.Equal(t, verified.Submitted().Commit(), got.Submitted().Commit())
	require.Equal(t, []string{taskID(1).String() + " done goal running"}, r.observer.seen())
}

func TestIntegrate_APublishThatFailsLeavesTheTaskVerifiedAndStalledAndTheRetryPublishesItExactlyOnce(t *testing.T) {
	r := newRig(t)
	publisher := r.withPublisher()
	goal := r.runningGoal(t, goalUID, 1)
	r.verifiedResearch(t, goal, 1)
	publisher.err = errors.New("the vault is read-only")

	_, err := r.svc.Integrate(t.Context(), taskID(1))

	require.ErrorContains(t, err, "the vault is read-only")
	stuck := r.task(t, 1)
	require.Equal(t, domain.TaskStateVerified, stuck.State(), "the verified report is never lost")
	require.Equal(t, "integrate", stuck.Stalled())
	require.Empty(t, stuck.Record())
	require.Equal(t, domain.GoalStateRunning, r.goal(t, goalUID).State())
	require.Empty(t, r.observer.seen())
	publisher.mu.Lock()
	publisher.err = nil
	publisher.mu.Unlock()

	got, err := r.svc.Integrate(t.Context(), taskID(1))

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateDone, got.State())
	require.Empty(t, got.Stalled())
	require.Equal(t, 1, publisher.records())
	require.Equal(t, 2, publisher.callCount())
}

func TestIntegrate_AVaultThatRefusesWithAConflictStillStallsTheTaskSoTheRetrierFindsIt(t *testing.T) {
	r := newRig(t)
	publisher := r.withPublisher()
	goal := r.runningGoal(t, goalUID, 1)
	r.verifiedResearch(t, goal, 1)
	publisher.err = &domain.ConflictError{Reason: "the folder research is a link or a file, so no record can be kept there. Replace it with a folder"}

	_, err := r.svc.Integrate(t.Context(), taskID(1))

	require.Error(t, err)
	require.NotErrorIs(t, err, domain.ErrConflict, "a refusal of the vault is not a state conflict of the task")
	require.Equal(t, domain.TaskStateVerified, r.task(t, 1).State())
	require.Equal(t, "integrate", r.task(t, 1).Stalled())
}

func TestIntegrate_ARecordWrittenBeforeACrashIsTheRecordTheTaskEndsWithAndNoSecondOneIsMade(t *testing.T) {
	r := newRig(t)
	publisher := r.withPublisher()
	goal := r.runningGoal(t, goalUID, 1)
	r.verifiedResearch(t, goal, 1)
	publisher.written[taskID(1)] = "research/2026-11-26-written-before-the-crash"
	publisher.err = errors.New("the engine stopped after the write")

	_, err := r.svc.Integrate(t.Context(), taskID(1))
	require.Error(t, err)
	require.Equal(t, domain.TaskStateVerified, r.task(t, 1).State())
	publisher.mu.Lock()
	publisher.err = nil
	publisher.mu.Unlock()
	got, err := r.svc.Integrate(t.Context(), taskID(1))

	require.NoError(t, err)
	require.Equal(t, domain.RecordID("research/2026-11-26-written-before-the-crash"), got.Record())
	require.Equal(t, got.Record(), r.task(t, 1).Record())
}

func TestIntegrate_APublishThatIsCancelledReturnsTheCancellationAndDoesNotStallTheTask(t *testing.T) {
	r := newRig(t)
	publisher := r.withPublisher()
	publisher.hold = make(chan struct{})
	goal := r.runningGoal(t, goalUID, 1)
	r.verifiedResearch(t, goal, 1)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		_, err := r.svc.Integrate(ctx, taskID(1))
		done <- err
	}()
	eventually.Until(t, func() bool { return publisher.callCount() == 1 }, 5*time.Second, time.Millisecond)

	cancel()

	require.ErrorIs(t, <-done, context.Canceled)
	require.Equal(t, domain.TaskStateVerified, r.task(t, 1).State())
	require.Empty(t, r.task(t, 1).Stalled(), "a drain is not a failure of the vault")
}

func TestIntegrate_ATaskThatIsAlreadyPublishedIsANoOpAndTheVaultIsNotAskedAgain(t *testing.T) {
	r := newRig(t)
	publisher := r.withPublisher()
	goal := r.runningGoal(t, goalUID, 1, 2)
	r.verifiedResearch(t, goal, 1)
	r.verifiedResearch(t, goal, 2)
	_, err := r.svc.Integrate(t.Context(), taskID(1))
	require.NoError(t, err)

	again, err := r.svc.Integrate(t.Context(), taskID(1))

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateDone, again.State())
	require.Equal(t, 1, publisher.callCount())
	require.Equal(t, 1, r.countEvents(t, 1, "task.published"))
}

func (r *rig) countEvents(t *testing.T, n int, name string) int {
	t.Helper()
	count := 0
	for _, got := range r.historyOf(t, n) {
		if got == name {
			count++
		}
	}
	return count
}

func TestIntegrate_SixteenCallsForOneResearchTaskPublishItOnce(t *testing.T) {
	r := newRig(t)
	publisher := r.withPublisher()
	goal := r.runningGoal(t, goalUID, 1, 2)
	r.verifiedResearch(t, goal, 1)
	r.verifiedResearch(t, goal, 2)
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() { _, _ = r.svc.Integrate(t.Context(), taskID(1)) })
	}
	wg.Wait()

	require.Equal(t, 1, publisher.callCount(), "the goal lock serialises them and the first one finishes the task")
	require.Equal(t, 1, r.countEvents(t, 1, "task.published"))
}

func TestIntegrate_WithoutAPublisherAResearchTaskStaysVerifiedAndIsStalledSoTheOwnerSeesIt(t *testing.T) {
	r := newRig(t)
	goal := r.runningGoal(t, goalUID, 1)
	r.verifiedResearch(t, goal, 1)

	_, err := r.svc.Integrate(t.Context(), taskID(1))

	require.ErrorContains(t, err, "nothing to publish research with")
	require.NotErrorIs(t, err, domain.ErrConflict)
	require.Equal(t, domain.TaskStateVerified, r.task(t, 1).State())
	require.Equal(t, "integrate", r.task(t, 1).Stalled())
	require.Empty(t, r.git.named(""))
}

func TestIntegrate_AResearchTaskOfAGoalThatIsNotRunningIsNeverPublished(t *testing.T) {
	r := newRig(t)
	publisher := r.withPublisher()
	goal := r.runningGoal(t, goalUID, 1)
	r.verifiedResearch(t, goal, 1)
	_, err := r.store.UpdateGoal(t.Context(), goal.ID(), func(g domain.Goal) (domain.Goal, []domain.Event, error) { return g.Cancel(at) })
	require.NoError(t, err)

	_, err = r.svc.Integrate(t.Context(), taskID(1))

	require.ErrorIs(t, err, domain.ErrConflict)
	require.Zero(t, publisher.callCount())
	require.Equal(t, domain.TaskStateVerified, r.task(t, 1).State())
}

func TestIntegrate_AGoalOfOneResearchTaskAndOneCancelledTaskIsShippedWithNoLandingAndNoPush(t *testing.T) {
	r := newRig(t)
	r.withPublisher()
	goal := r.runningGoal(t, goalUID, 1, 2)
	r.cancelled(t, goal, 2)
	r.verifiedResearch(t, goal, 1)

	_, err := r.svc.Integrate(t.Context(), taskID(1))

	require.NoError(t, err)
	finished := r.goal(t, goalUID)
	require.Equal(t, domain.GoalStateShipped, finished.State())
	require.True(t, finished.Published())
	require.Empty(t, finished.Landings())
	require.Empty(t, r.lander.reqs)
	require.Empty(t, r.git.named("advance"))
	require.Equal(t, []string{taskID(1).String() + " done goal shipped"}, r.observer.seen())
	_, err = r.svc.Ship(t.Context(), goal.ID(), domain.StageDraftPR)
	require.ErrorIs(t, err, domain.ErrConflict)
	require.Empty(t, r.lander.reqs, "a published goal has nothing to push")
}

func TestIntegrate_AGoalOfTwoResearchTasksIsPublishedWhenTheSecondIsAndNotBefore(t *testing.T) {
	r := newRig(t)
	r.withPublisher()
	goal := r.runningGoal(t, goalUID, 1, 2)
	r.verifiedResearch(t, goal, 1)
	r.verifiedResearch(t, goal, 2)

	_, err := r.svc.Integrate(t.Context(), taskID(1))
	require.NoError(t, err)
	require.Equal(t, domain.GoalStateRunning, r.goal(t, goalUID).State())
	_, err = r.svc.Integrate(t.Context(), taskID(2))

	require.NoError(t, err)
	require.True(t, r.goal(t, goalUID).Published())
	require.Equal(t, 1, r.countGoalEvents(t, "goal.published"))
	require.Equal(t, 0, r.countGoalEvents(t, "goal.ready"))
}

func (r *rig) countGoalEvents(t *testing.T, name string) int {
	t.Helper()
	entries, err := r.store.GoalHistory(t.Context(), goalID(goalUID), 0, 100)
	require.NoError(t, err)
	count := 0
	for _, e := range entries {
		if e.Event.EventName() == name {
			count++
		}
	}
	return count
}

func TestIntegrate_AMixedGoalBecomesReadyToShipWhenItsCodeIsMergedAndItsBodyListsTheResearchAsNotOnTheBranch(t *testing.T) {
	r := newRig(t)
	r.withPublisher()
	goal := r.runningGoal(t, goalUID, 1, 2)
	r.verifiedResearch(t, goal, 1)
	r.verifiedTask(t, goal, 2)

	_, err := r.svc.Integrate(t.Context(), taskID(1))
	require.NoError(t, err)
	require.Equal(t, domain.GoalStateRunning, r.goal(t, goalUID).State(), "the code is still to merge")
	_, err = r.svc.Integrate(t.Context(), taskID(2))
	require.NoError(t, err)
	r.git.held[hash(102)] = true
	require.Equal(t, domain.GoalStateReadyToShip, r.goal(t, goalUID).State())
	require.False(t, r.goal(t, goalUID).Published())

	got, err := r.svc.Ship(t.Context(), goal.ID(), domain.StageDraftPR)

	require.NoError(t, err)
	require.Equal(t, domain.GoalStateShipped, got.Goal.State())
	require.False(t, got.Goal.Published())
	require.Len(t, r.lander.reqs, 1)
	body := r.lander.reqs[0].Body
	require.Contains(t, body, "Task 1 of 2: `Question 1` (research)")
	require.Contains(t, body, "Published to Records as `research/2026-11-26-part-1`. It is not part of this branch.")
	require.Contains(t, body, "Task 2 of 2: `Part 2`")
	require.Contains(t, body, "Merged into "+goal.Branch().String())
	require.Equal(t, 1, strings.Count(body, "Merged into"), "only the code task is merged")
}

func TestShip_TheGoalBranchNeedNotHoldTheCommitOfAResearchTaskButMustStillHoldEveryMergedOne(t *testing.T) {
	r := newRig(t)
	r.withPublisher()
	goal := r.runningGoal(t, goalUID, 1, 2)
	r.verifiedResearch(t, goal, 1)
	r.verifiedTask(t, goal, 2)
	for n := 1; n <= 2; n++ {
		_, err := r.svc.Integrate(t.Context(), taskID(n))
		require.NoError(t, err)
	}
	require.Equal(t, domain.GoalStateReadyToShip, r.goal(t, goalUID).State())
	require.False(t, r.git.held[hash(101)], "the research commit was never merged")

	_, err := r.svc.Ship(t.Context(), goal.ID(), domain.StageDraftPR)

	require.NoError(t, err)
}

func TestShip_AMixedGoalWhoseBranchLostTheWorkOfAMergedCodeTaskIsStillNeverPushed(t *testing.T) {
	r := newRig(t)
	r.withPublisher()
	goal := r.runningGoal(t, goalUID, 1, 2)
	r.verifiedResearch(t, goal, 1)
	r.verifiedTask(t, goal, 2)
	for n := 1; n <= 2; n++ {
		_, err := r.svc.Integrate(t.Context(), taskID(n))
		require.NoError(t, err)
	}
	delete(r.git.held, hash(102))

	_, err := r.svc.Ship(t.Context(), goal.ID(), domain.StageDraftPR)

	require.ErrorIs(t, err, domain.ErrConflict)
	require.Empty(t, r.lander.reqs)
}

func TestRecover_QueuesAVerifiedResearchTaskAndFinishesAGoalWhoseLastTaskWasPublishedBeforeACrash(t *testing.T) {
	r := newRig(t)
	publisher := r.withPublisher()
	goal := r.runningGoal(t, goalUID, 1, 2)
	r.verifiedResearch(t, goal, 1)
	r.verifiedResearch(t, goal, 2)
	_, err := r.svc.Integrate(t.Context(), taskID(1))
	require.NoError(t, err)
	_, err = r.store.UpdateTask(t.Context(), taskID(2), func(current domain.Task) (domain.Task, []domain.Event, error) {
		return current.Publish("research/2026-11-26-part-2", at)
	})
	require.NoError(t, err)
	require.Equal(t, domain.GoalStateRunning, r.goal(t, goalUID).State(), "a crash between the last Task.Publish and the goal update")
	other := r.runningGoal(t, otherGoal, 3)
	r.verifiedResearch(t, other, 3)

	require.NoError(t, r.svc.Recover(t.Context()))
	r.svc.Wait()

	require.True(t, r.goal(t, goalUID).Published())
	require.Equal(t, domain.TaskStateDone, r.task(t, 3).State())
	require.True(t, r.goal(t, otherGoal).Published())
	require.Equal(t, 2, publisher.records())
}

func TestSettled_QueuesAVerifiedResearchTaskOfAGoalSoItIsPublishedInTheBackground(t *testing.T) {
	r := newRig(t)
	r.withPublisher()
	goal := r.runningGoal(t, goalUID, 1, 2)
	verified := r.verifiedResearch(t, goal, 1)

	r.svc.Settled(t.Context(), verified)
	r.svc.Wait()

	require.Equal(t, domain.TaskStateDone, r.task(t, 1).State())
	require.Equal(t, domain.RecordID("research/2026-11-26-part-1"), r.task(t, 1).Record())
}

func TestIntegrate_ARetryIsAskedForTheTaskItselfSoTheStalledResearchTaskIsRetriedByTheSameQueueAsCode(t *testing.T) {
	r := newRig(t)
	publisher := r.withPublisher()
	goal := r.runningGoal(t, goalUID, 1)
	verified := r.verifiedResearch(t, goal, 1)
	publisher.err = errors.New("the vault is busy")
	r.svc.Settled(t.Context(), verified)
	r.svc.Wait()
	require.Equal(t, "integrate", r.task(t, 1).Stalled())
	publisher.mu.Lock()
	publisher.err = nil
	publisher.mu.Unlock()

	r.svc.Queue(taskID(1))
	r.svc.Wait()

	require.Equal(t, domain.TaskStateDone, r.task(t, 1).State())
}
