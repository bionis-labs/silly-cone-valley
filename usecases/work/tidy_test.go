package work_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/work"
)

type tidier struct {
	mu       sync.Mutex
	dirs     []string
	branches []domain.Branch
	retired  []work.Retirement
	err      error
	onList   func()
	kept     []work.KeptRef
	dropped  []string
	aside    []time.Time
	lists    []domain.TaskID
	listed   []domain.TaskID
	answers  map[string]answer
	asked    []string
	tips     map[domain.Branch]domain.GitHash
	goals    []domain.Branch
}

type answer struct {
	pr  domain.PullRequest
	err error
}

func (f *tidier) PullRequest(_ context.Context, address string) (domain.PullRequest, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, address)
	return f.answers[address].pr, f.answers[address].err
}

func (f *tidier) RetireGoalBranch(_ context.Context, _ domain.Repository, branch domain.Branch, merged domain.GitHash) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	i := slices.Index(f.branches, branch)
	switch {
	case i < 0:
		return false, nil
	case f.tips[branch] != merged:
		return false, errors.New("the branch is not where its pull request was merged")
	}
	f.branches = slices.Delete(f.branches, i, i+1)
	f.goals = append(f.goals, branch)
	return true, nil
}

func (f *tidier) PruneLists(_ context.Context, keep func(domain.TaskID) bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.listed = f.listed[:0]
	for _, id := range f.lists {
		if keep(id) {
			f.listed = append(f.listed, id)
		}
	}
	return nil
}

func (f *tidier) KeptRefs(context.Context, domain.Repository) ([]work.KeptRef, error) {
	return f.kept, nil
}

func (f *tidier) DropKept(_ context.Context, _ domain.Repository, ref work.KeptRef) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.dropped = append(f.dropped, ref.Name)
	return nil
}

func (f *tidier) ClearAside(_ context.Context, _ domain.Repository, before time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.aside = append(f.aside, before)
	return nil
}

func (f *tidier) Worktrees(context.Context, domain.Repository) ([]string, error) {
	if f.onList != nil {
		f.onList()
	}
	return f.dirs, nil
}

func (f *tidier) Branches(context.Context, domain.Repository) ([]domain.Branch, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.branches), nil
}

func (f *tidier) Retire(_ context.Context, _ domain.Repository, r work.Retirement) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.retired = append(f.retired, r)
	return f.err
}

func (r *rig) tidying(t *testing.T) *tidier {
	t.Helper()
	fake := &tidier{}
	r.svc.WithTidier(fake)
	return fake
}

func (r *rig) finishedTask(t *testing.T, how string) domain.Task {
	t.Helper()
	started := r.started(t)
	var change func(domain.Task) (domain.Task, []domain.Event, error)
	switch how {
	case "cancelled":
		change = func(current domain.Task) (domain.Task, []domain.Event, error) {
			released, _, err := current.Release(current.Run(), domain.ReleaseRunStopped, at)
			if err != nil {
				return current, nil, err
			}
			return released.Cancel(at)
		}
	default:
		submitted, _, err := started.Submit(started.Run(), r.source.head, checklist(), at)
		require.NoError(t, err)
		receipts := r.passing(t, submitted)
		verified, _, err := submitted.Settle(r.profile, receipts, at)
		require.NoError(t, err)
		merged, _, err := verified.Land([]domain.RootLanding{{Root: verified.Pin().Bases()[0].Root, Landing: landing(t)}}, at)
		require.NoError(t, err)
		change = func(domain.Task) (domain.Task, []domain.Event, error) { return merged, nil, nil }
	}
	got, err := r.store.UpdateTask(t.Context(), started.ID(), change)
	require.NoError(t, err)
	return got
}

func (r *rig) passing(t *testing.T, submitted domain.Task) []domain.Receipt {
	t.Helper()
	var receipts []domain.Receipt
	for _, g := range r.profile.Gates() {
		receipt, err := domain.NewReceipt(submitted.ID(), g.ID(), submitted.Submitted(), domain.VerdictPass, nil, at, at)
		require.NoError(t, err)
		receipts = append(receipts, receipt)
	}
	return receipts
}

func landing(t *testing.T) domain.Landing {
	t.Helper()
	branch, err := domain.ParseBranch("scv/" + taskUID)
	require.NoError(t, err)
	got, err := domain.ParseLanding(branch, true, "https://github.com/o/r/pull/9", "https://github.com/o/r/compare/main...x")
	require.NoError(t, err)
	return got
}

func TestTidy_ACancelledCodeTaskIsRetiredWithItsKeptRefAlwaysAndItsBranchDeleted(t *testing.T) {
	r := newRig(t)
	fake := r.tidying(t)
	cancelled := r.finishedTask(t, "cancelled")
	fake.dirs = []string{r.project.Home().Repository().TaskWorktree(cancelled.ID())}
	fake.branches = []domain.Branch{cancelled.Branch()}

	require.NoError(t, r.svc.Tidy(t.Context(), false))

	require.Equal(t, []work.Retirement{{Dir: fake.dirs[0], Keep: domain.KeptRef(cancelled.ID()), Always: true, Branch: cancelled.Branch()}}, fake.retired)
}

func TestTidy_ADoneTaskIsRetiredWithoutTheAlwaysKeepFlag(t *testing.T) {
	r := newRig(t)
	fake := r.tidying(t)
	done := r.finishedTask(t, "done")
	fake.dirs = []string{r.project.Home().Repository().TaskWorktree(done.ID())}
	fake.branches = []domain.Branch{done.Branch()}

	require.NoError(t, r.svc.Tidy(t.Context(), false))

	require.Equal(t, []work.Retirement{{Dir: fake.dirs[0], Keep: domain.KeptRef(done.ID()), Always: false, Branch: done.Branch()}}, fake.retired)
}

func TestTidy_AnActiveTaskAndATaskWithNothingLeftToRetireAreLeftAlone(t *testing.T) {
	r := newRig(t)
	fake := r.tidying(t)
	active := r.started(t)
	fake.dirs = []string{r.project.Home().Repository().TaskWorktree(active.ID())}
	fake.branches = []domain.Branch{active.Branch()}

	require.NoError(t, r.svc.Tidy(t.Context(), false))

	require.Empty(t, fake.retired)
}

func TestTidy_AWorktreeOfNoKnownTaskIsRetiredWithItsRefAndLookWorktreesOnlyAtStart(t *testing.T) {
	r := newRig(t)
	fake := r.tidying(t)
	repository := r.project.Home().Repository()
	orphan := domain.TaskID("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a99")
	look := repository.Look("review-" + taskUID + "-" + commitB)
	fake.dirs = []string{repository.TaskWorktree(orphan), look}

	require.NoError(t, r.svc.Tidy(t.Context(), false))
	require.Equal(t, []work.Retirement{{Dir: repository.TaskWorktree(orphan), Keep: domain.KeptRef(orphan), Always: true, Branch: orphan.Branch()}}, fake.retired)

	fake.retired = nil
	require.NoError(t, r.svc.Tidy(t.Context(), true))
	require.Contains(t, fake.retired, work.Retirement{Dir: look}, "a look worktree is only ever a leftover at start")
}

func TestTidy_AGoalWorktreeIsRetiredOnlyWhenTheGoalIsShippedOrCancelledOrGone(t *testing.T) {
	r := newRig(t)
	fake := r.tidying(t)
	repository := r.project.Home().Repository()
	goalID, _ := domain.ParseGoalID("9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	brief, _ := domain.ParseBrief("Add a thing")
	root, _ := domain.ParseGitHash(commitB)
	goal, events := domain.SubmitGoal(goalID, r.project.ID(), brief, []domain.RootCommit{{Root: r.project.Home().ID(), Commit: root}}, at)
	r.saveRunningGoal(t, goal, events)
	fake.dirs = []string{repository.GoalWorktree(goalID)}

	require.NoError(t, r.svc.Tidy(t.Context(), true))
	require.Empty(t, fake.retired, "a running goal keeps its worktree, even at start")

	_, err := r.store.UpdateGoal(t.Context(), goalID, func(g domain.Goal) (domain.Goal, []domain.Event, error) { return g.Cancel(at) })
	require.NoError(t, err)
	require.NoError(t, r.svc.Tidy(t.Context(), false))
	require.Equal(t, []work.Retirement{{Dir: repository.GoalWorktree(goalID)}}, fake.retired)
}

func TestTidy_ARetirementThatFailsIsReturnedAndTheRestStillRun(t *testing.T) {
	r := newRig(t)
	fake := r.tidying(t)
	repository := r.project.Home().Repository()
	first := domain.TaskID("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a98")
	second := domain.TaskID("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a99")
	fake.dirs = []string{repository.TaskWorktree(first), repository.TaskWorktree(second)}
	fake.err = errors.New("the worktree is busy")

	err := r.svc.Tidy(t.Context(), false)

	require.ErrorContains(t, err, "the worktree is busy")
	require.Len(t, fake.retired, 2)
}

func TestTidy_WithNoTidierItDoesNothing(t *testing.T) {
	r := newRig(t)

	require.NoError(t, r.svc.Tidy(t.Context(), true))
}

func TestTidy_AFinishedResearchTaskKeepsItsReportBranchAtItsReportRef(t *testing.T) {
	r := newRig(t)
	fake := r.tidying(t)
	research := r.activeResearchTask(t)
	cancelled, err := r.store.UpdateTask(t.Context(), research.ID(), func(current domain.Task) (domain.Task, []domain.Event, error) {
		released, _, err := current.Release(current.Run(), domain.ReleaseRunStopped, at)
		if err != nil {
			return current, nil, err
		}
		return released.Cancel(at)
	})
	require.NoError(t, err)
	fake.dirs = []string{r.project.Home().Repository().TaskWorktree(cancelled.ID())}
	fake.branches = []domain.Branch{cancelled.Branch()}

	require.NoError(t, r.svc.Tidy(t.Context(), false))

	require.Equal(t, []work.Retirement{{Dir: fake.dirs[0], Keep: domain.KeptRef(cancelled.ID()), Branch: cancelled.Branch(), Report: domain.ReportRef(cancelled.ID())}}, fake.retired)
}

func TestTidy_ATidyOfASecondProjectOnTheSameRepositoryLeavesTheFirstProjectsLiveTaskAlone(t *testing.T) {
	r := newRig(t)
	fake := r.tidying(t)
	active := r.started(t)
	name, _ := domain.ParseName("Same repository, other branch")
	branch, _ := domain.ParseBranch("develop")
	otherID, _ := domain.ParseProjectID("6b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	other, _ := domain.AddProject(otherID, name, domain.NewRepositoryRoot(domain.RootIDOf(r.project.Home().Repository()), r.project.Home().Repository(), branch), at)
	require.NoError(t, r.store.SaveProject(t.Context(), other))
	fake.dirs = []string{r.project.Home().Repository().TaskWorktree(active.ID())}
	fake.branches = []domain.Branch{active.Branch()}

	require.NoError(t, r.svc.Tidy(t.Context(), false))

	require.Empty(t, fake.retired, "the live task's worktree and branch must be left alone")
}

func TestTidy_ATaskStartedWhileTheWorktreesAreListedIsKnownAndItsWorktreeLeftAlone(t *testing.T) {
	r := newRig(t)
	fake := r.tidying(t)
	fake.onList = func() {
		fake.onList = nil
		started := r.started(t)
		fake.dirs = []string{r.project.Home().Repository().TaskWorktree(started.ID())}
		fake.branches = []domain.Branch{started.Branch()}
	}

	require.NoError(t, r.svc.Tidy(t.Context(), false))

	require.NotEmpty(t, fake.dirs)
	require.Empty(t, fake.retired, "a worktree opened after the board was read but before the listing belongs to a task the store already has")
}

func TestTidy_NeverPrunesTheKeptRefsOfATaskStillOnTheBoardOrOfOneTheBoardDoesNotKnow(t *testing.T) {
	r := newRig(t)
	fake := r.tidying(t)
	live := r.started(t)
	old, fresh := at.Add(-domain.KeptFor-time.Hour), at.Add(-domain.KeptFor+time.Hour)
	orphan := domain.KeptRef(domain.TaskID("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a99"))
	fake.kept = []work.KeptRef{
		{Name: domain.KeptRef(live.ID()), Committed: old},
		{Name: domain.KeptRef(live.ID()) + "-2", Committed: old},
		{Name: orphan, Committed: old},
		{Name: orphan + "-2", Committed: fresh},
		{Name: domain.KeptRefPrefix + "not-a-task", Committed: old},
	}

	require.NoError(t, r.svc.Tidy(t.Context(), false))

	require.Empty(t, fake.dropped, "the live task keeps its refs however old their commits are, and work of a task this engine does not know is never dropped")
	require.Equal(t, []time.Time{at.Add(-domain.KeptFor)}, fake.aside, "folders moved aside are cleared by the same cutoff")
}

func TestTidy_PrunesAKeptRefOfATaskThatFinishedOverThirtyDaysAgoOnceItsCommitIsAsOld(t *testing.T) {
	r := newRig(t)
	fake := r.tidying(t)
	started := r.started(t)
	long := at.Add(-domain.KeptFor - time.Hour)
	_, err := r.store.UpdateTask(t.Context(), started.ID(), func(current domain.Task) (domain.Task, []domain.Event, error) {
		released, _, err := current.Release(current.Run(), domain.ReleaseRunStopped, long)
		if err != nil {
			return current, nil, err
		}
		return released.Cancel(long)
	})
	require.NoError(t, err)
	fake.kept = []work.KeptRef{
		{Name: domain.KeptRef(started.ID()), Committed: long},
		{Name: domain.KeptRef(started.ID()) + "-2", Committed: at.Add(-time.Hour)},
	}

	require.NoError(t, r.svc.Tidy(t.Context(), false))

	require.Equal(t, []string{domain.KeptRef(started.ID())}, fake.dropped, "a ref kept within the last thirty days stays, whenever the task finished")
}

func TestTidy_AFinishedTasksKeptRefIsAgedFromWhenTheTaskFinishedNotFromItsCommit(t *testing.T) {
	r := newRig(t)
	fake := r.tidying(t)
	done := r.finishedTask(t, "done")
	fake.kept = []work.KeptRef{{Name: domain.KeptRef(done.ID()), Committed: at.Add(-3 * domain.KeptFor)}}

	require.NoError(t, r.svc.Tidy(t.Context(), false))
	r.svc.TidyProject(t.Context(), r.project.ID())

	require.Empty(t, fake.dropped, "the task finished just now, so its work is kept for thirty days from now")
	require.Len(t, fake.aside, 2, "the start tidy and the tidy after a merge both prune, in the one place")
}

func TestSettled_ATaskFinishedAtItsChecksDropsItsFolderListsThenNotAtTheNextStart(t *testing.T) {
	r := newRig(t)
	fake := r.tidying(t)
	done := r.finishedTask(t, "done")
	open := r.readyTaskAgain(t)
	fake.lists = []domain.TaskID{done.ID(), open.ID()}

	r.svc.Settled(t.Context(), done)

	require.Equal(t, []domain.TaskID{open.ID()}, fake.listed)
}

func TestTidyRemovedRoot_RetiresTheWorktreesAndBranchesTheRootHeldForTheProjectsFinishedAndUnstartedTasks(t *testing.T) {
	r := newRig(t)
	fake := r.tidying(t)
	ready := r.readyTask(t)
	removedRepository, err := domain.ParseRepository("/home/me/web")
	require.NoError(t, err)
	removed := domain.NewRepositoryRoot("web", removedRepository, ready.Branch())
	fake.dirs = []string{removedRepository.TaskWorktree(ready.ID())}
	fake.branches = []domain.Branch{ready.Branch()}

	require.NoError(t, r.svc.Tidy(t.Context(), false))
	require.Empty(t, fake.retired, "a task that has not started keeps its folders while its root is in the project")

	r.svc.TidyRemovedRoot(t.Context(), r.project.ID(), removed)

	require.Equal(t, []work.Retirement{{Dir: removedRepository.TaskWorktree(ready.ID()), Branch: ready.Branch()}}, fake.retired, "a folder a start left in a root that is gone is cleared, as a new start clears it")
	require.Len(t, fake.aside, 2, "the kept work of the removed root is pruned by the same thirty-day rule")
}

func TestTidy_ARemovedRootKeepsTheWorktreeOfATaskAtWorkInItAndLosesItOnceTheTaskIsFinished(t *testing.T) {
	r := newRig(t)
	started := r.startedOnTwoRoots(t)
	fake := r.tidying(t)
	_, err := r.store.UpdateProject(t.Context(), r.project.ID(), func(p domain.Project) (domain.Project, []domain.Event, error) {
		return p.RemoveRoot("web", at)
	})
	require.NoError(t, err)
	web, err := domain.ParseRepository("/home/me/web")
	require.NoError(t, err)
	fake.dirs = []string{web.TaskWorktree(started.ID())}
	fake.branches = []domain.Branch{started.Branch()}

	require.NoError(t, r.svc.Tidy(t.Context(), false))
	require.Empty(t, fake.retired)

	_, err = r.store.UpdateTask(t.Context(), started.ID(), func(current domain.Task) (domain.Task, []domain.Event, error) {
		released, _, err := current.Release(current.Run(), domain.ReleaseRunStopped, at)
		if err != nil {
			return current, nil, err
		}
		return released.Cancel(at)
	})
	require.NoError(t, err)
	require.NoError(t, r.svc.Tidy(t.Context(), false))
	require.True(t, slices.ContainsFunc(fake.retired, func(r work.Retirement) bool { return r.Dir == web.TaskWorktree(started.ID()) }), "the worktree in the removed root goes once the task is finished")
}
