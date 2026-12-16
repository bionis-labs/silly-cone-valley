package task_test

import (
	"context"
	"fmt"
	"math/rand/v2"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

func (r *rig) countComparisons() *atomic.Int32 {
	var calls atomic.Int32
	r.svc.SpyOnClaims(func(tasks []domain.Task, stop func() bool) domain.ClaimsReport {
		calls.Add(1)
		return domain.ClaimsUntil(tasks, stop)
	})
	return &calls
}

func (r *rig) scoped(t *testing.T, projectID string, scope ...string) task.TaskView {
	t.Helper()
	contract := goodContract()
	contract.Scope = scope
	view, err := r.svc.CreateTask(t.Context(), task.CreateTaskInput{ProjectID: projectID, Contract: contract})
	require.NoError(t, err)
	return view
}

func (r *rig) claims(t *testing.T) task.ClaimsView {
	t.Helper()
	_, claims, err := r.svc.BoardWithClaims(t.Context())
	require.NoError(t, err)
	return claims
}

func (r *rig) secondProject(t *testing.T) string {
	t.Helper()
	view, err := r.svc.AddProject(t.Context(), task.AddProjectInput{Name: "Second", Repository: "/home/me/second", BaseBranch: "main"})
	require.NoError(t, err)
	return view.ID
}

func TestBoardWithClaims_AnUnchangedBoardIsComparedOnceAndAnswersTheSameEveryTime(t *testing.T) {
	r := newRig(t)
	project := r.project(t).ID
	r.scoped(t, project, "internal/**")
	r.scoped(t, project, "internal/api/*.go")
	calls := r.countComparisons()

	first := r.claims(t)
	second := r.claims(t)
	third := r.claims(t)

	require.Equal(t, int32(1), calls.Load())
	require.Len(t, first.Overlaps, 1)
	require.Equal(t, first, second)
	require.Equal(t, first, third)
}

func TestBoardWithClaims_ACallerThatChangesItsAnswerDoesNotChangeTheNextOne(t *testing.T) {
	r := newRig(t)
	project := r.project(t).ID
	r.scoped(t, project, "internal/**")
	r.scoped(t, project, "internal/api/*.go")
	r.countComparisons()

	first := r.claims(t)
	first.Overlaps[0].First = "tampered"
	first.Overlaps = first.Overlaps[:0]

	require.Len(t, r.claims(t).Overlaps, 1)
	require.NotEqual(t, "tampered", r.claims(t).Overlaps[0].First)
}

func TestBoardWithClaims_EveryInputOfTheComparisonThatChangesIsComparedAgainAndAnswersTheNewBoard(t *testing.T) {
	r := newRig(t)
	project := r.project(t).ID
	other := r.secondProject(t)
	wide := r.scoped(t, project, "internal/**")
	narrow := r.scoped(t, project, "internal/api/*.go")
	calls := r.countComparisons()
	require.Len(t, r.claims(t).Overlaps, 1)
	require.Equal(t, int32(1), calls.Load())
	step := int32(1)
	changed := func(name string, wantOverlaps int) {
		t.Helper()
		got := r.claims(t)
		step++
		require.Equal(t, step, calls.Load(), "%s: compared again", name)
		require.Len(t, got.Overlaps, wantOverlaps, name)
		r.claims(t)
		require.Equal(t, step, calls.Load(), "%s: and then once", name)
	}

	third := r.scoped(t, project, "internal/api/handler.go")
	changed("a task opened in the same project", 3)

	r.scoped(t, other, "internal/**")
	changed("a task opened in another project", 3)

	_, err := r.svc.EditTask(t.Context(), task.EditTaskInput{TaskID: third.ID, Contract: func() task.ContractInput {
		c := goodContract()
		c.Scope = []string{"docs/**"}
		return c
	}()})
	require.NoError(t, err)
	changed("a scope edited", 1)

	_, err = r.svc.EditTask(t.Context(), task.EditTaskInput{TaskID: third.ID, Contract: func() task.ContractInput {
		c := goodContract()
		c.Scope = []string{"docs/**", "internal/api/handler.go"}
		return c
	}()})
	require.NoError(t, err)
	changed("a pattern added to a scope", 3)

	_, err = r.svc.Cancel(t.Context(), narrow.ID)
	require.NoError(t, err)
	changed("a task cancelled", 1)

	_, err = r.svc.Cancel(t.Context(), wide.ID)
	require.NoError(t, err)
	changed("the other task cancelled", 0)
}

func TestBoardWithClaims_ATaskThatClaimsNothingDoesNotMakeTheNextSnapshotCompareAgain(t *testing.T) {
	r := newRig(t)
	project := r.project(t).ID
	r.scoped(t, project, "internal/**")
	r.scoped(t, project, "internal/api/*.go")
	calls := r.countComparisons()
	r.claims(t)

	r.scoped(t, project)
	r.claims(t)

	require.Equal(t, int32(1), calls.Load())
}

func TestBoardWithClaims_AStoppedComparisonIsNotKeptAndTheNextSnapshotCompares(t *testing.T) {
	r := newRig(t)
	project := r.project(t).ID
	r.scoped(t, project, "internal/**")
	r.scoped(t, project, "internal/api/*.go")
	var calls atomic.Int32
	r.svc.SpyOnClaims(func(tasks []domain.Task, stop func() bool) domain.ClaimsReport {
		if calls.Add(1) == 1 {
			return domain.ClaimsReport{Stopped: stop()}
		}
		return domain.ClaimsUntil(tasks, stop)
	})
	gone, cancel := context.WithCancel(t.Context())
	cancel()

	_, _, err := r.svc.BoardWithClaims(gone)
	require.ErrorIs(t, err, context.Canceled)
	got := r.claims(t)

	require.Equal(t, int32(2), calls.Load())
	require.Len(t, got.Overlaps, 1)
	require.False(t, got.TooMany)
}

func TestBoardWithClaims_ATooManyAnswerIsKeptBecauseItIsTheAnswerForThatBoard(t *testing.T) {
	r := newRig(t)
	project := r.project(t).ID
	r.scoped(t, project, "internal/**")
	var calls atomic.Int32
	r.svc.SpyOnClaims(func([]domain.Task, func() bool) domain.ClaimsReport {
		calls.Add(1)
		return domain.ClaimsReport{TooMany: true}
	})

	first := r.claims(t)
	second := r.claims(t)

	require.True(t, first.TooMany)
	require.True(t, second.TooMany)
	require.Equal(t, int32(1), calls.Load())
}

func TestBoardWithClaims_KeepsOneAnswerSoGoingBackToAnEarlierBoardComparesAgain(t *testing.T) {
	r := newRig(t)
	project := r.project(t).ID
	r.scoped(t, project, "internal/**")
	edited := r.scoped(t, project, "internal/api/*.go")
	calls := r.countComparisons()
	scopeOf := func(pattern string) task.EditTaskInput {
		contract := goodContract()
		contract.Scope = []string{pattern}
		return task.EditTaskInput{TaskID: edited.ID, Contract: contract}
	}

	r.claims(t)
	_, err := r.svc.EditTask(t.Context(), scopeOf("docs/**"))
	require.NoError(t, err)
	r.claims(t)
	_, err = r.svc.EditTask(t.Context(), scopeOf("internal/api/*.go"))
	require.NoError(t, err)
	r.claims(t)

	require.Equal(t, int32(3), calls.Load())
}

func TestBoardWithClaims_ParallelSnapshotsOfOneBoardCompareOnceAndAgree(t *testing.T) {
	r := newRig(t)
	project := r.project(t).ID
	for i := range 6 {
		r.scoped(t, project, "internal/**", fmt.Sprintf("docs/n%d.md", i))
	}
	var calls atomic.Int32
	r.svc.SpyOnClaims(func(tasks []domain.Task, stop func() bool) domain.ClaimsReport {
		if calls.Add(1) == 1 {
			time.Sleep(20 * time.Millisecond)
		}
		return domain.ClaimsUntil(tasks, stop)
	})

	const callers = 32
	answers := make([]task.ClaimsView, callers)
	errs := make([]error, callers)
	var wg sync.WaitGroup
	for i := range callers {
		wg.Go(func() {
			_, answers[i], errs[i] = r.svc.BoardWithClaims(t.Context())
		})
	}
	wg.Wait()

	require.Equal(t, int32(1), calls.Load())
	require.Len(t, answers[0].Overlaps, 15)
	for i, got := range answers {
		require.NoError(t, errs[i])
		require.Equal(t, answers[0], got)
	}
}

func TestBoardWithClaims_ParallelSnapshotsWhileTheBoardChangesNeverShowAnotherBoardsAnswer(t *testing.T) {
	r := newRig(t)
	project := r.project(t).ID
	r.scoped(t, project, "lib/**")
	r.countComparisons()

	type seen struct {
		tasks    int
		overlaps int
		tooMany  bool
		err      error
	}
	const writers, rounds = 8, 6
	results := make([][]seen, writers)
	createErrs := make([][]error, writers)
	var wg sync.WaitGroup
	for i := range writers {
		wg.Go(func() {
			for k := range rounds {
				contract := goodContract()
				contract.Scope = []string{"lib/**", fmt.Sprintf("n/%d/%d.go", i, k)}
				_, createErr := r.svc.CreateTask(t.Context(), task.CreateTaskInput{ProjectID: project, Contract: contract})
				board, claims, err := r.svc.BoardWithClaims(t.Context())
				results[i] = append(results[i], seen{len(board.Tasks), len(claims.Overlaps), claims.TooMany, err})
				createErrs[i] = append(createErrs[i], createErr)
			}
		})
	}
	wg.Wait()

	for i := range writers {
		for k := range rounds {
			require.NoError(t, createErrs[i][k])
			got := results[i][k]
			require.NoError(t, got.err)
			require.False(t, got.tooMany)
			require.Equal(t, got.tasks*(got.tasks-1)/2, got.overlaps, "every pair of tasks shares lib/** and nothing else overlaps, so the answer must be the one of the board it was read with")
		}
	}
	want := task.ViewOfClaims(domain.Claims(r.openTasks(t)))
	require.Equal(t, want, r.claims(t))
}

type pausedFirstRead struct {
	task.Repository
	paused  atomic.Bool
	taken   chan struct{}
	release chan struct{}
}

func (p *pausedFirstRead) Board(ctx context.Context) (task.Snapshot, error) {
	snap, err := p.Repository.Board(ctx)
	if p.paused.CompareAndSwap(false, true) {
		close(p.taken)
		<-p.release
	}
	return snap, err
}

func TestBoardWithClaims_AnOlderReadThatFinishesAfterANewerOneDoesNotEvictIt(t *testing.T) {
	r := newRig(t)
	project := r.project(t).ID
	r.scoped(t, project, "lib/**")
	r.scoped(t, project, "lib/a.go")
	paused := &pausedFirstRead{Repository: r.store, taken: make(chan struct{}), release: make(chan struct{})}
	svc := task.New(paused, r.git, r.env)
	var calls atomic.Int32
	svc.SpyOnClaims(func(tasks []domain.Task, stop func() bool) domain.ClaimsReport {
		calls.Add(1)
		return domain.ClaimsUntil(tasks, stop)
	})
	type answer struct {
		board  task.BoardView
		claims task.ClaimsView
		err    error
	}
	older := make(chan answer, 1)
	go func() {
		board, claims, err := svc.BoardWithClaims(t.Context())
		older <- answer{board, claims, err}
	}()
	<-paused.taken
	r.scoped(t, project, "lib/b.go")

	newerBoard, newerClaims, err := svc.BoardWithClaims(t.Context())
	require.NoError(t, err)
	close(paused.release)
	late := <-older
	require.NoError(t, late.err)
	_, afterwards, err := svc.BoardWithClaims(t.Context())
	require.NoError(t, err)

	require.Less(t, late.board.AsOf, newerBoard.AsOf)
	require.Len(t, late.claims.Overlaps, 1, "the older read is answered for its own board")
	require.Len(t, newerClaims.Overlaps, 2)
	require.Equal(t, newerClaims, afterwards)
	require.Equal(t, int32(2), calls.Load(), "the snapshot after both is served from the newer entry")
}

func (r *rig) openTasks(t *testing.T) []domain.Task {
	t.Helper()
	snap, err := r.store.Board(t.Context())
	require.NoError(t, err)
	return snap.Tasks
}

func TestBoardWithClaims_GivesTheAnswerOfComparingEveryTimeOnTwoHundredRandomBoards(t *testing.T) {
	rng := rand.New(rand.NewPCG(11, 3))
	pool := []string{"src/a.go", "src/b.go", "docs/x.md", "src/**", "docs/*.md", "**/*.go", "src/c/*", "lib/**", "x/y/z", "[a-c]/*"}
	for round := range 200 {
		r := newRig(t)
		projects := []string{r.project(t).ID, r.secondProject(t)}
		r.countComparisons()
		var views []task.TaskView
		for range 2 + rng.IntN(7) {
			scope := make([]string, rng.IntN(5))
			for p := range scope {
				scope[p] = pool[rng.IntN(len(pool))]
			}
			views = append(views, r.scoped(t, projects[rng.IntN(len(projects))], scope...))
		}
		check := func(step string) {
			want := task.ViewOfClaims(domain.ClaimsUntil(r.openTasks(t), nil))
			require.Equal(t, want, r.claims(t), "round %d %s", round, step)
			require.Equal(t, want, r.claims(t), "round %d %s again", round, step)
		}
		check("opened")
		_, err := r.svc.Cancel(t.Context(), views[rng.IntN(len(views))].ID)
		require.NoError(t, err)
		check("one cancelled")
		contract := goodContract()
		contract.Scope = []string{pool[rng.IntN(len(pool))], pool[rng.IntN(len(pool))]}
		_, err = r.svc.EditTask(t.Context(), task.EditTaskInput{TaskID: views[0].ID, Contract: contract})
		if err == nil {
			check("one edited")
		}
	}
}
