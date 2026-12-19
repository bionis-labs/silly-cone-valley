package integrate_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/integrate"
)

const (
	webRepository               = "/home/me/web"
	web           domain.RootID = "web"
)

func newRootsRig(t *testing.T) *rig {
	t.Helper()
	r := newRig(t)
	repository, err := domain.ParseRepository(webRepository)
	require.NoError(t, err)
	branch, err := domain.ParseBranch("main")
	require.NoError(t, err)
	r.project, err = r.store.UpdateProject(t.Context(), r.project.ID(), func(p domain.Project) (domain.Project, []domain.Event, error) {
		return p.AddRoot(domain.NewRepositoryRoot(web, repository, branch), at)
	})
	require.NoError(t, err)
	return r
}

func webDir(goal domain.Goal) string { return goalsDir + goal.ID().String() + webRepository }

func (r *rig) bothRootsTask(t *testing.T, goal domain.Goal, n int) domain.Task {
	t.Helper()
	contract, err := domain.ParseContract(domain.ContractInput{Title: fmt.Sprintf("Part %d", n), Objective: "do it", Criteria: []string{"it works"}})
	require.NoError(t, err)
	created, _, err := domain.CreateGoalTask(taskID(n), r.project.ID(), goal.ID(), nil, "", domain.KindCode, domain.SizeS, 0, contract, at)
	require.NoError(t, err)
	var bases []domain.RootCommit
	for i, root := range r.project.Roots() {
		bases = append(bases, domain.RootCommit{Root: root.ID(), Commit: hash(startTip + i)})
	}
	started, _, err := created.Start("erlich", runUID, domain.NewPin(bases), at)
	require.NoError(t, err)
	verified, receipts := r.deliver(t, started, subject(100+n, 600+n), subject(300+n, 800+n))
	require.NoError(t, r.store.SaveTask(t.Context(), verified))
	r.saveReceipts(t, receipts)
	return verified
}

func (r *rig) saveReceipts(t *testing.T, receipts []domain.Receipt) {
	t.Helper()
	for _, receipt := range receipts {
		require.NoError(t, r.store.SaveReceipt(t.Context(), receipt, receipt.Recorded()))
	}
}

func (r *rig) deliver(t *testing.T, started domain.Task, subjects ...domain.Subject) (domain.Task, []domain.Receipt) {
	t.Helper()
	var roots []domain.RootSubject
	for i, root := range r.project.Roots() {
		roots = append(roots, domain.RootSubject{Root: root.ID(), Subject: subjects[i]})
	}
	delivery, err := domain.NewDelivery(roots)
	require.NoError(t, err)
	submitted, _, err := started.SubmitDelivery(runUID, delivery, []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "x"}}, at)
	require.NoError(t, err)
	verified, receipts := r.settle(t, submitted)
	return verified, receipts
}

func (r *rig) resubmit(t *testing.T, n int, subjects ...domain.Subject) {
	t.Helper()
	var receipts []domain.Receipt
	_, err := r.store.UpdateTask(t.Context(), taskID(n), func(current domain.Task) (domain.Task, []domain.Event, error) {
		started, _, err := current.Start("erlich", runUID, current.Pin(), at)
		if err != nil {
			return current, nil, err
		}
		var verified domain.Task
		verified, receipts = r.deliver(t, started, subjects...)
		return verified, nil, nil
	})
	require.NoError(t, err)
	r.saveReceipts(t, receipts)
}

func TestIntegrate_AGoalBranchThatCannotMoveInOneRootLeavesEveryRootsGoalBranchWhereItWas(t *testing.T) {
	r := newRootsRig(t)
	goal := r.runningGoal(t, goalUID, 1)
	r.bothRootsTask(t, goal, 1)
	r.git.refuse[webDir(goal)] = fmt.Errorf("%w: %s is checked out in /home/me/elsewhere", integrate.ErrBranchCheckedOut, goal.Branch())
	home := r.git.tip(goal.ID())

	_, err := r.svc.Integrate(t.Context(), taskID(1))

	require.ErrorIs(t, err, integrate.ErrBranchCheckedOut)
	require.ErrorContains(t, err, "of the root web")
	require.Empty(t, r.git.named("advance "), "no root's goal branch moved")
	require.Equal(t, home, r.git.tip(goal.ID()))
	stored := r.task(t, 1)
	require.Equal(t, domain.TaskStateVerified, stored.State())
	require.Equal(t, "integrate", stored.Stalled())

	delete(r.git.refuse, webDir(goal))
	got, err := r.svc.Integrate(t.Context(), taskID(1))

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateDone, got.State())
	require.Len(t, r.git.named("advance "), 2)
}

func TestIntegrate_AMoveThatFailsAfterAnotherRootMovedIsFinishedByTheRetryWithoutMergingThatRootAgain(t *testing.T) {
	r := newRootsRig(t)
	goal := r.runningGoal(t, goalUID, 1)
	first := r.bothRootsTask(t, goal, 1)
	r.git.failMove[webDir(goal)] = errors.New("cannot lock ref")
	webBase := subject(rootCommit+1, rootCommit+1)

	_, err := r.svc.Integrate(t.Context(), taskID(1))

	require.ErrorContains(t, err, "cannot lock ref")
	require.Equal(t, domain.TaskStateVerified, r.task(t, 1).State())
	moved := r.git.tip(goal.ID())
	require.True(t, r.git.held[first.Delivery().Of(r.project.Home().ID()).Commit()], "the home root moved before the failure")
	require.Equal(t, webBase, r.git.tipAt(webDir(goal)))

	delete(r.git.failMove, webDir(goal))
	got, err := r.svc.Integrate(t.Context(), taskID(1))

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateDone, got.State())
	require.Equal(t, moved, r.git.tip(goal.ID()), "the root that already holds the task is not merged again")
	require.NotEqual(t, webBase, r.git.tipAt(webDir(goal)))
	require.Len(t, r.git.named("advance "), 3, "home once, web failed once and then moved")
	require.Equal(t, domain.GoalStateReadyToShip, r.goal(t, goalUID).State())
}

func TestIntegrate_ATaskHalfMergedWhoseOtherRootNowConflictsIsSentBackForThatRootAndItsGoalShipsOnceItIsMerged(t *testing.T) {
	r := newRootsRig(t)
	goal := r.runningGoal(t, goalUID, 1)
	first := r.bothRootsTask(t, goal, 1)
	home := r.project.Home().ID()
	r.git.failMove[webDir(goal)] = errors.New("cannot lock ref")
	_, err := r.svc.Integrate(t.Context(), taskID(1))
	require.ErrorContains(t, err, "cannot lock ref")
	delete(r.git.failMove, webDir(goal))
	r.git.conflictAt[webDir(goal)] = []string{"shared.txt"}

	back, err := r.svc.Integrate(t.Context(), taskID(1))

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateChangesRequested, back.State())
	require.Equal(t, hash(startTip), back.Pin().Base(home), "the root already merged keeps its base")
	require.Equal(t, r.git.tipAt(webDir(goal)).Commit(), back.Pin().Base(web))

	delete(r.git.conflictAt, webDir(goal))
	moreHome := subject(201, 701)
	r.git.ancestors[moreHome.Commit()] = []domain.GitHash{first.Delivery().Of(home).Commit()}
	r.resubmit(t, 1, moreHome, subject(401, 901))
	got, err := r.svc.Integrate(t.Context(), taskID(1))
	require.NoError(t, err)
	require.Equal(t, domain.TaskStateDone, got.State())
	require.Equal(t, domain.GoalStateReadyToShip, r.goal(t, goalUID).State())

	shipped, err := r.svc.Ship(t.Context(), goal.ID(), domain.StageDraftPR)

	require.NoError(t, err, "the first merge of the home root holds work the final delivery builds on")
	require.Equal(t, domain.GoalStateShipped, shipped.Goal.State())
	require.Len(t, r.lander.reqs, 2)
}

func TestShip_APushThatFailsInOneRootLeavesTheGoalReadyAndTheNextShipPushesEveryRoot(t *testing.T) {
	r := newRootsRig(t)
	goal := r.runningGoal(t, goalUID, 1)
	r.bothRootsTask(t, goal, 1)
	_, err := r.svc.Integrate(t.Context(), taskID(1))
	require.NoError(t, err)
	r.lander.failIn = map[string]error{webRepository: errors.New("push rejected")}

	_, err = r.svc.Ship(t.Context(), goal.ID(), domain.StageDraftPR)

	require.ErrorContains(t, err, "push rejected")
	require.ErrorContains(t, err, "of the root web")
	require.Equal(t, domain.GoalStateReadyToShip, r.goal(t, goalUID).State())
	require.Len(t, r.lander.reqs, 2, "the home root was pushed before the web root failed")

	delete(r.lander.failIn, webRepository)
	got, err := r.svc.Ship(t.Context(), goal.ID(), domain.StageDraftPR)

	require.NoError(t, err)
	require.Equal(t, domain.GoalStateShipped, got.Goal.State())
	landings := got.Goal.Landings()
	require.Len(t, landings, 2)
	require.Equal(t, []domain.RootID{r.project.Home().ID(), web}, []domain.RootID{landings[0].Root, landings[1].Root})
	require.Equal(t, homeRepository, r.lander.reqs[2].Repository.String(), "the retry pushes the home root again, a no-op on the remote")
	require.Equal(t, webRepository, r.lander.reqs[3].Repository.String())
}
