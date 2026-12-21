package integrate_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/integrate"
)

func (r *rig) readyGoal(t *testing.T) domain.Goal {
	t.Helper()
	goal := r.runningGoal(t, goalUID, 1, 2)
	for n := 1; n <= 2; n++ {
		r.verifiedTask(t, goal, n)
		_, err := r.svc.Integrate(t.Context(), taskID(n))
		require.NoError(t, err)
		r.git.held[hash(100+n)] = true
	}
	require.Equal(t, domain.GoalStateReadyToShip, r.goal(t, goalUID).State())
	return goal
}

func TestShip_PushesTheGoalBranchFromTheOwnersRepositoryWithOneDraftPullRequestAndRecordsTheLanding(t *testing.T) {
	r := newRig(t)
	goal := r.readyGoal(t)

	got, err := r.svc.Ship(t.Context(), goal.ID(), domain.StageDraftPR)

	require.NoError(t, err)
	require.Equal(t, domain.GoalStateShipped, got.Goal.State())
	require.Equal(t, "https://github.com/o/r/pull/9", got.Goal.Landings()[0].Landing.PullRequest())
	require.Equal(t, goal.Branch(), got.Goal.Landings()[0].Landing.Branch())
	require.Equal(t, "gh said hi", got.Note)
	require.Equal(t, domain.GoalStateShipped, r.goal(t, goalUID).State())
	require.Len(t, r.lander.reqs, 1)
	req := r.lander.reqs[0]
	require.Equal(t, goal.Branch(), req.Branch)
	require.Equal(t, r.git.tip(goal.ID()).Commit(), req.Commit)
	require.Equal(t, "/home/me/repo", req.Repository.String())
	require.Equal(t, "main", req.Base.String())
	require.Equal(t, "Add a /version endpoint", req.Title)
	for _, want := range []string{"Add a /version endpoint", "Task 1 of 2: `Part 1`", "Task 2 of 2: `Part 2`", "Merged into " + goal.Branch().String()} {
		require.Contains(t, req.Body, want)
	}
}

func TestShip_AGoalOnAPullRequestPushesToThePullRequestBranchAndAsksForNoPullRequestOfItsOwn(t *testing.T) {
	r := newRig(t)
	target, err := domain.ParsePullTarget("https://github.com/o/r/pull/12", "feature/login", r.project.Home().ID())
	require.NoError(t, err)
	r.pull = target
	goal := r.readyGoal(t)

	got, err := r.svc.Ship(t.Context(), goal.ID(), domain.StageDraftPR)

	require.NoError(t, err)
	require.Equal(t, domain.GoalStateShipped, got.Goal.State())
	require.Equal(t, "feature/login", got.Goal.Landings()[0].Landing.Branch().String())
	req := r.lander.reqs[0]
	require.Equal(t, "feature/login", req.Branch.String())
	require.Equal(t, "https://github.com/o/r/pull/12", req.PullRequest)
	require.Equal(t, r.git.tip(goal.ID()).Commit(), req.Commit)
	require.NotEqual(t, goal.Branch(), req.Branch)
}

func TestShip_AGoalOfItsOwnAsksForANewPullRequest(t *testing.T) {
	r := newRig(t)
	goal := r.readyGoal(t)

	_, err := r.svc.Ship(t.Context(), goal.ID(), domain.StageDraftPR)

	require.NoError(t, err)
	require.Empty(t, r.lander.reqs[0].PullRequest)
}

func TestShip_TellsTheAfterShipHookWithTheShippedGoal(t *testing.T) {
	r := newRig(t)
	goal := r.readyGoal(t)
	var seen []domain.GoalState
	r.svc.AfterShip(func(_ context.Context, shipped domain.Goal) { seen = append(seen, shipped.State()) })

	_, err := r.svc.Ship(t.Context(), goal.ID(), domain.StageDraftPR)

	require.NoError(t, err)
	require.Equal(t, []domain.GoalState{domain.GoalStateShipped}, seen)
}

func TestShip_OnlyAReadyGoalIsShippedAndNothingIsPushedOtherwise(t *testing.T) {
	r := newRig(t)
	running := r.runningGoal(t, goalUID, 1)
	r.verifiedTask(t, running, 1)

	_, err := r.svc.Ship(t.Context(), running.ID(), domain.StageDraftPR)

	require.ErrorIs(t, err, domain.ErrConflict)
	_, err = r.svc.Ship(t.Context(), goalID("00000000-0000-4000-8000-0000000000ff"), domain.StageDraftPR)
	require.ErrorIs(t, err, domain.ErrNotFound)
	require.Empty(t, r.lander.reqs)
}

func TestShip_AFailedPushLeavesTheGoalReadyToShipSoTheOwnerCanTryAgain(t *testing.T) {
	r := newRig(t)
	goal := r.readyGoal(t)
	r.lander.err = errors.New("push rejected")

	_, err := r.svc.Ship(t.Context(), goal.ID(), domain.StageDraftPR)

	require.ErrorContains(t, err, "push rejected")
	require.Equal(t, domain.GoalStateReadyToShip, r.goal(t, goalUID).State())
	r.lander.err = nil
	_, err = r.svc.Ship(t.Context(), goal.ID(), domain.StageDraftPR)
	require.NoError(t, err)
	require.Equal(t, domain.GoalStateShipped, r.goal(t, goalUID).State())
}

func TestShip_ABranchThatLostTheWorkOfAMergedTaskIsNeverPushed(t *testing.T) {
	r := newRig(t)
	goal := r.readyGoal(t)
	delete(r.git.held, hash(102))

	_, err := r.svc.Ship(t.Context(), goal.ID(), domain.StageDraftPR)

	require.ErrorIs(t, err, domain.ErrConflict)
	require.ErrorContains(t, err, taskID(2).String())
	require.Empty(t, r.lander.reqs)
	require.Equal(t, domain.GoalStateReadyToShip, r.goal(t, goalUID).State())
}

func TestShip_ReadsEveryCommitOfTheGoalBranchAndPushesWhenEachIsAMergeTheAppMade(t *testing.T) {
	r := newRig(t)
	goal := r.readyGoal(t)

	_, err := r.svc.Ship(t.Context(), goal.ID(), domain.StageDraftPR)

	require.NoError(t, err)
	chain, err := r.git.FirstParents(t.Context(), goalsDir+goal.ID().String(), goal.RootBase(), r.git.tip(goal.ID()).Commit())
	require.NoError(t, err)
	require.Len(t, chain, 2, "both task merges were on the branch and were checked")
}

func TestShip_ACommitOnTheGoalBranchTheAppDidNotMakeIsNeverPushedAndTheRefusalNamesIt(t *testing.T) {
	for name, planted := range map[string]integrate.ChainCommit{
		"a plain commit":                     {Commit: hash(999), Parents: []domain.GitHash{hash(2002)}, Subject: "wip: a quick fix"},
		"a merge of something else":          {Commit: hash(999), Parents: []domain.GitHash{hash(2002), hash(777)}, Subject: "Merge branch 'experiment'"},
		"a merge that only borrows the name": {Commit: hash(999), Parents: []domain.GitHash{hash(2002), hash(777)}, Subject: "Merge task " + taskID(1).String() + ": Part 1"},
		"a merge of a task's work by hand":   {Commit: hash(999), Parents: []domain.GitHash{hash(2002), hash(101)}, Subject: "Merge branch 'scv/" + taskID(1).String() + "'"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			goal := r.readyGoal(t)
			r.git.plant(goal.ID(), planted)

			_, err := r.svc.Ship(t.Context(), goal.ID(), domain.StageDraftPR)

			require.ErrorIs(t, err, domain.ErrConflict)
			require.ErrorContains(t, err, hash(999).String())
			require.ErrorContains(t, err, planted.Subject)
			require.Empty(t, r.lander.reqs, "nothing was pushed")
			require.Equal(t, domain.GoalStateReadyToShip, r.goal(t, goalUID).State())
		})
	}
}

func TestShip_AGoalCannotBeShippedTwiceAtOnce(t *testing.T) {
	r := newRig(t)
	goal := r.readyGoal(t)
	r.lander.hold, r.lander.in = make(chan struct{}), make(chan struct{}, 2)
	var wg sync.WaitGroup
	wg.Go(func() { _, _ = r.svc.Ship(t.Context(), goal.ID(), domain.StageDraftPR) })
	<-r.lander.in

	refused := make(chan error, 1)
	go func() {
		_, err := r.svc.Ship(t.Context(), goal.ID(), domain.StageDraftPR)
		refused <- err
	}()
	select {
	case err := <-refused:
		require.ErrorIs(t, err, domain.ErrConflict)
	case <-time.After(5 * time.Second):
		close(r.lander.hold)
		t.Fatal("the second ship was not refused while the first one was pushing")
	}
	close(r.lander.hold)
	wg.Wait()
	require.Len(t, r.lander.reqs, 1)
}

func TestShip_WithoutALanderNothingIsPushed(t *testing.T) {
	r := newRig(t)
	goal := r.readyGoal(t)
	bare := integrate.New(r.store, r.git, env{})

	_, err := bare.Ship(t.Context(), goal.ID(), domain.StageDraftPR)

	require.ErrorIs(t, err, domain.ErrConflict)
	require.Equal(t, domain.GoalStateReadyToShip, r.goal(t, goalUID).State())
}

func TestShip_NeverPushesBeforeTheOwnerAsksEvenWhenTheGoalBecomesReady(t *testing.T) {
	r := newRig(t)

	r.readyGoal(t)

	require.Empty(t, r.lander.reqs)
}

func TestGoalChanges_ReadsTheFilesChangedBetweenTheRootBaseAndTheGoalTipFromTheOwnersRepositoryOnly(t *testing.T) {
	r := newRig(t)
	goal := r.readyGoal(t)
	r.git.changed = []domain.FileChange{{Path: "a.txt", Kind: domain.ChangeAdded, LinesAdded: 3}}

	files, err := r.svc.GoalChanges(t.Context(), goal)

	require.NoError(t, err)
	require.Equal(t, r.git.changed, files)
	calls := r.git.named("changes ")
	require.Equal(t, []string{"changes " + goalsDir + goalUID + " " + goal.RootBase().String() + " " + r.git.tip(goal.ID()).Commit().String()}, calls)
	r.git.changesErr = errors.New("git gave up")
	_, err = r.svc.GoalChanges(t.Context(), goal)
	require.ErrorContains(t, err, "git gave up")
}

func TestHoldShip_AShipThatIsPushingRefusesTheHoldAndAHeldGoalRefusesTheShipUntilItIsReleased(t *testing.T) {
	r := newRig(t)
	goal := r.readyGoal(t)
	r.lander.hold, r.lander.in = make(chan struct{}), make(chan struct{}, 2)
	var wg sync.WaitGroup
	wg.Go(func() { _, _ = r.svc.Ship(t.Context(), goal.ID(), domain.StageDraftPR) })
	<-r.lander.in

	_, held := r.svc.HoldShip(goal.ID())

	require.False(t, held, "a cancel cannot start while the push is running")
	close(r.lander.hold)
	wg.Wait()
}

func TestHoldShip_AHeldGoalCannotBeShippedAndIsShippableAgainAfterTheRelease(t *testing.T) {
	r := newRig(t)
	goal := r.readyGoal(t)

	release, held := r.svc.HoldShip(goal.ID())
	require.True(t, held)
	_, err := r.svc.Ship(t.Context(), goal.ID(), domain.StageDraftPR)
	require.ErrorIs(t, err, domain.ErrConflict)
	require.Empty(t, r.lander.reqs, "nothing was pushed while the goal was held")
	release()

	_, err = r.svc.Ship(t.Context(), goal.ID(), domain.StageDraftPR)
	require.NoError(t, err)
}

func TestShip_ACancelledGoalIsNotShipped(t *testing.T) {
	r := newRig(t)
	goal := r.readyGoal(t)
	_, err := r.store.UpdateGoal(t.Context(), goal.ID(), func(g domain.Goal) (domain.Goal, []domain.Event, error) { return g.Cancel(time.Now()) })
	require.NoError(t, err)

	_, err = r.svc.Ship(t.Context(), goal.ID(), domain.StageDraftPR)

	require.ErrorIs(t, err, domain.ErrConflict)
	require.Empty(t, r.lander.reqs)
}

func TestShip_ALongBriefMakesAPullRequestTitleCutAtAWordWithAnEllipsisNeverInTheMiddleOfOne(t *testing.T) {
	r := newRig(t)
	r.brief = "Add a Whisper(name string) string function to demo.go that returns lowercase hello plus the name, with a test in demo_test.go"
	goal := r.readyGoal(t)

	_, err := r.svc.Ship(t.Context(), goal.ID(), domain.StageDraftPR)

	require.NoError(t, err)
	title := r.lander.reqs[0].Title
	require.Equal(t, "Add a Whisper(name string) string function to demo.go that returns…", title)
	require.LessOrEqual(t, len([]rune(title)), 72)
}

type fakePolicy struct{ on bool }

func (p fakePolicy) ShipPullRequestWork(context.Context) bool { return p.on }

func (p fakePolicy) DeliveryTarget(context.Context) domain.DeliveryStage { return domain.StageDraftPR }

func (r *rig) onPullRequest(t *testing.T) {
	t.Helper()
	target, err := domain.ParsePullTarget("https://github.com/o/r/pull/12", "feature/login", r.project.Home().ID())
	require.NoError(t, err)
	r.pull = target
}

func (r *rig) readyGoalHoldingItsWork(t *testing.T) domain.Goal {
	t.Helper()
	goal := r.runningGoal(t, goalUID, 1, 2)
	for n := 1; n <= 2; n++ {
		r.verifiedTask(t, goal, n)
		r.git.held[hash(100+n)] = true
		_, err := r.svc.Integrate(t.Context(), taskID(n))
		require.NoError(t, err)
	}
	return goal
}

func TestReady_AGoalOnAPullRequestIsPushedByTheEngineWhenThePolicyAllowsIt(t *testing.T) {
	r := newRig(t)
	r.svc.WithPushPolicy(fakePolicy{on: true})
	r.onPullRequest(t)

	r.readyGoalHoldingItsWork(t)
	r.svc.Wait()

	got := r.goal(t, goalUID)
	require.Equal(t, domain.GoalStateShipped, got.State())
	require.Equal(t, "https://github.com/o/r/pull/12", r.lander.reqs[0].PullRequest)
	require.Empty(t, r.svc.ShipFailure(got.ID()))
}

func TestReady_AGoalOnAPullRequestWaitsForTheOwnersClickWhenThePolicyDoesNotAllowIt(t *testing.T) {
	r := newRig(t)
	r.svc.WithPushPolicy(fakePolicy{on: false})
	r.onPullRequest(t)

	r.readyGoalHoldingItsWork(t)
	r.svc.Wait()

	require.Equal(t, domain.GoalStateReadyToShip, r.goal(t, goalUID).State())
	require.Empty(t, r.lander.reqs)
}

func TestReady_AGoalOfItsOwnIsNeverPushedByTheEngine(t *testing.T) {
	r := newRig(t)
	r.svc.WithPushPolicy(fakePolicy{on: true})

	r.readyGoalHoldingItsWork(t)
	r.svc.Wait()

	require.Equal(t, domain.GoalStateReadyToShip, r.goal(t, goalUID).State())
	require.Empty(t, r.lander.reqs)
}

func TestReady_APushThatFailsLeavesTheGoalReadyWithTheErrorAndTheOwnersClickStillWorks(t *testing.T) {
	r := newRig(t)
	r.svc.WithPushPolicy(fakePolicy{on: true})
	r.onPullRequest(t)
	r.lander.err = errors.New("the branch moved on")

	goal := r.readyGoalHoldingItsWork(t)
	r.svc.Wait()

	require.Equal(t, domain.GoalStateReadyToShip, r.goal(t, goalUID).State())
	require.Contains(t, r.svc.ShipFailure(goal.ID()), "the branch moved on")

	r.lander.mu.Lock()
	r.lander.err = nil
	r.lander.mu.Unlock()
	_, err := r.svc.Ship(t.Context(), goal.ID(), domain.StageDraftPR)
	require.NoError(t, err)
	require.Empty(t, r.svc.ShipFailure(goal.ID()))
}

func TestReady_TellsTheAfterShipFailureHookWithTheGoalWhenTheEnginePushFails(t *testing.T) {
	r := newRig(t)
	r.svc.WithPushPolicy(fakePolicy{on: true})
	r.onPullRequest(t)
	r.lander.err = errors.New("the branch moved on")
	var mu sync.Mutex
	var seen []domain.GoalID
	r.svc.AfterShipFailure(func(_ context.Context, g domain.Goal) {
		mu.Lock()
		defer mu.Unlock()
		seen = append(seen, g.ID())
	})

	goal := r.readyGoalHoldingItsWork(t)
	r.svc.Wait()

	mu.Lock()
	defer mu.Unlock()
	require.Equal(t, []domain.GoalID{goal.ID()}, seen)
}

func TestShip_AFailedPushTheOwnerStartedDoesNotTellTheAfterShipFailureHook(t *testing.T) {
	r := newRig(t)
	goal := r.readyGoal(t)
	r.lander.err = errors.New("the branch moved on")
	called := false
	r.svc.AfterShipFailure(func(context.Context, domain.Goal) { called = true })

	_, err := r.svc.Ship(t.Context(), goal.ID(), domain.StageDraftPR)

	require.Error(t, err)
	require.False(t, called)
}

func TestReady_AnEnginePushRefusedBecauseTheOwnerHoldsTheShipDoesNotTellTheAfterShipFailureHook(t *testing.T) {
	r := newRig(t)
	r.svc.WithPushPolicy(fakePolicy{on: true})
	r.onPullRequest(t)
	called := make(chan domain.GoalID, 1)
	r.svc.AfterShipFailure(func(_ context.Context, g domain.Goal) { called <- g.ID() })
	release, held := r.svc.HoldShip(goalID(goalUID))
	require.True(t, held)
	defer release()

	r.readyGoalHoldingItsWork(t)
	r.svc.Wait()

	require.Contains(t, r.svc.ShipFailure(goalID(goalUID)), "already being shipped")
	require.Empty(t, called)
}

type cancellingPolicy struct {
	r *rig
	t *testing.T
}

func (p cancellingPolicy) ShipPullRequestWork(ctx context.Context) bool {
	_, err := p.r.store.UpdateGoal(ctx, goalID(goalUID), func(g domain.Goal) (domain.Goal, []domain.Event, error) {
		return g.Cancel(time.Now())
	})
	require.NoError(p.t, err)
	return true
}

func (p cancellingPolicy) DeliveryTarget(context.Context) domain.DeliveryStage {
	return domain.StageDraftPR
}

func TestReady_AnEnginePushOfAGoalTheOwnerJustCancelledDoesNotTellTheAfterShipFailureHook(t *testing.T) {
	r := newRig(t)
	r.svc.WithPushPolicy(cancellingPolicy{r: r, t: t})
	r.onPullRequest(t)
	called := make(chan domain.GoalID, 1)
	r.svc.AfterShipFailure(func(_ context.Context, g domain.Goal) { called <- g.ID() })

	r.readyGoalHoldingItsWork(t)
	r.svc.Wait()

	require.Equal(t, domain.GoalStateCancelled, r.goal(t, goalUID).State())
	require.Contains(t, r.svc.ShipFailure(goalID(goalUID)), "nothing to ship")
	require.Empty(t, called)
}
