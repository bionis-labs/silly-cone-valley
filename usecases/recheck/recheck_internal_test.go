package recheck

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

var retryAt = time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)

type fakeBoard struct {
	mu    sync.Mutex
	tasks []domain.Task
	err   error
}

func (b *fakeBoard) Board(context.Context) (task.Snapshot, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return task.Snapshot{Tasks: b.tasks}, b.err
}

func (b *fakeBoard) GetTask(_ context.Context, id domain.TaskID) (domain.Task, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, t := range b.tasks {
		if t.ID() == id {
			return t, nil
		}
	}
	return domain.Task{}, domain.ErrNotFound
}

func (b *fakeBoard) set(tasks ...domain.Task) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.tasks = tasks
}

type fakeQueue struct {
	mu  sync.Mutex
	ids []domain.TaskID
}

func (q *fakeQueue) Queue(id domain.TaskID) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.ids = append(q.ids, id)
}

func (q *fakeQueue) queued() []domain.TaskID {
	q.mu.Lock()
	defer q.mu.Unlock()
	return append([]domain.TaskID(nil), q.ids...)
}

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) After(time.Duration) <-chan time.Time { return nil }

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func retryTaskID(n int) domain.TaskID {
	id, err := domain.ParseTaskID(fmt.Sprintf("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a%02x", n))
	if err != nil {
		panic(err)
	}
	return id
}

func retryContract(t *testing.T) domain.Contract {
	t.Helper()
	contract, err := domain.ParseContract(domain.ContractInput{Title: "T", Objective: "o", Criteria: []string{"c"}})
	require.NoError(t, err)
	return contract
}

func retryProfile(t *testing.T) domain.GateProfile {
	t.Helper()
	repository, err := domain.ParseRepository("/home/me/repo")
	require.NoError(t, err)
	branch, err := domain.ParseBranch("main")
	require.NoError(t, err)
	return domain.ProfileFor(domain.KindCode, []domain.Root{domain.NewRepositoryRoot(domain.RootIDOf(repository), repository, branch)}, domain.ReviewChoice{})
}

func submittedTask(t *testing.T, n int, goal bool) domain.Task {
	t.Helper()
	projectID, err := domain.ParseProjectID("5b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	require.NoError(t, err)
	var created domain.Task
	if goal {
		goalID, err := domain.ParseGoalID("9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
		require.NoError(t, err)
		created, _, err = domain.CreateGoalTask(retryTaskID(n), projectID, goalID, nil, "", domain.KindCode, domain.SizeS, 0, retryContract(t), retryAt)
		require.NoError(t, err)
	} else {
		var ready domain.Task
		ready, _ = domain.CreateTask(retryTaskID(n), projectID, retryContract(t), retryAt)
		created, _, err = ready.MakeReady(retryAt)
		require.NoError(t, err)
	}
	base, err := domain.ParseGitHash("a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1")
	require.NoError(t, err)
	started, _, err := created.Start("erlich", "11111111-1111-4111-8111-111111111111", domain.NewPin([]domain.RootCommit{{Root: "repo", Commit: base}}), retryAt)
	require.NoError(t, err)
	subject, err := domain.ParseSubject("c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3", "d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4")
	require.NoError(t, err)
	submitted, _, err := started.Submit("11111111-1111-4111-8111-111111111111", subject, []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "x"}}, retryAt)
	require.NoError(t, err)
	return submitted
}

func stalledVerifying(t *testing.T, n int) domain.Task {
	t.Helper()
	gate, _ := domain.ParseGateID("review")
	stalled, _, err := submittedTask(t, n, true).CheckStalled(gate, "no reviewer is free", retryAt)
	require.NoError(t, err)
	return stalled
}

func stalledVerified(t *testing.T, n int) domain.Task {
	t.Helper()
	profile := retryProfile(t)
	submitted := submittedTask(t, n, true)
	var receipts []domain.Receipt
	for _, g := range profile.Gates() {
		receipt, err := domain.NewReceipt(submitted.ID(), g.ID(), submitted.Submitted(), domain.VerdictPass, nil, retryAt, retryAt.Add(time.Second))
		require.NoError(t, err)
		receipts = append(receipts, receipt)
	}
	verified, _, err := submitted.Settle(profile, receipts, retryAt)
	require.NoError(t, err)
	gate, _ := domain.ParseGateID("integrate")
	stalled, _, err := verified.CheckStalled(gate, "no jail", retryAt)
	require.NoError(t, err)
	return stalled
}

func newTestRetrier(board *fakeBoard) (*Service, *fakeQueue, *fakeQueue, *clock) {
	verify, integrate, c := &fakeQueue{}, &fakeQueue{}, &clock{now: retryAt}
	return New(board, verify, integrate, c), verify, integrate, c
}

func TestRecheck_AStalledReviewIsQueuedAgainAfterFiveThenTenThenTwentyMinutesAndThenLeftToTheOwner(t *testing.T) {
	board := &fakeBoard{}
	board.set(stalledVerifying(t, 1))
	r, verify, integrate, clk := newTestRetrier(board)

	r.tick(t.Context())
	require.Empty(t, verify.queued(), "first seen: the wait starts now")
	clk.advance(4*time.Minute + 59*time.Second)
	r.tick(t.Context())
	require.Empty(t, verify.queued(), "not yet five minutes")
	clk.advance(time.Second)
	r.tick(t.Context())
	require.Len(t, verify.queued(), 1)
	clk.advance(9*time.Minute + 59*time.Second)
	r.tick(t.Context())
	require.Len(t, verify.queued(), 1, "the second wait is ten minutes")
	clk.advance(time.Second)
	r.tick(t.Context())
	require.Len(t, verify.queued(), 2)
	clk.advance(19*time.Minute + 59*time.Second)
	r.tick(t.Context())
	require.Len(t, verify.queued(), 2, "the third wait is twenty minutes")
	clk.advance(time.Second)
	r.tick(t.Context())
	require.Len(t, verify.queued(), 3)

	clk.advance(24 * time.Hour)
	r.tick(t.Context())
	r.tick(t.Context())

	require.Len(t, verify.queued(), 3, "no automatic try after the third")
	require.Empty(t, integrate.queued())
}

func TestRecheck_AVerifiedGoalTaskWhoseMergeStalledGoesToTheIntegratorWithTheSameBackoff(t *testing.T) {
	board := &fakeBoard{}
	board.set(stalledVerified(t, 2))
	r, verify, integrate, clk := newTestRetrier(board)

	r.tick(t.Context())
	clk.advance(5 * time.Minute)
	r.tick(t.Context())

	require.Equal(t, []domain.TaskID{retryTaskID(2)}, integrate.queued())
	require.Empty(t, verify.queued())
}

func TestRecheck_ATaskThatIsNotStalledIsNeverQueuedAndAHealedOneForgetsItsBackoff(t *testing.T) {
	board := &fakeBoard{}
	plain := submittedTask(t, 3, true)
	board.set(plain, stalledVerifying(t, 1))
	r, verify, _, clk := newTestRetrier(board)
	r.tick(t.Context())
	clk.advance(5 * time.Minute)
	r.tick(t.Context())
	require.Equal(t, []domain.TaskID{retryTaskID(1)}, verify.queued())

	board.set(plain)
	clk.advance(time.Minute)
	r.tick(t.Context())
	board.set(plain, stalledVerifying(t, 1))
	r.tick(t.Context())
	clk.advance(4 * time.Minute)
	r.tick(t.Context())

	require.Len(t, verify.queued(), 1, "a task that healed and stalled again starts at five minutes, not at the ten it would have been")
	clk.advance(time.Minute)
	r.tick(t.Context())
	require.Len(t, verify.queued(), 2)
}

func TestRecheck_AStandaloneVerifiedTaskAndAFailingBoardAreLeftAlone(t *testing.T) {
	board := &fakeBoard{err: fmt.Errorf("database is locked")}
	r, verify, integrate, clk := newTestRetrier(board)

	r.tick(t.Context())
	clk.advance(time.Hour)
	r.tick(t.Context())

	require.Empty(t, verify.queued())
	require.Empty(t, integrate.queued())
}

func TestRecheck_StartAndCloseRunAndStopTheTickerWithoutLeavingAGoroutineAndCloseIsRepeatable(t *testing.T) {
	r, _, _, _ := newTestRetrier(&fakeBoard{})

	r.Start()
	r.Start()
	r.Close()
	r.Close()

	idle, _, _, _ := newTestRetrier(&fakeBoard{})
	idle.Close()
}

func TestRecheck_QueuesAStalledReviewAndAStalledMergeAtOnceAndStartsTheirBackoffOver(t *testing.T) {
	board := &fakeBoard{}
	board.set(stalledVerifying(t, 1), stalledVerified(t, 2))
	r, verify, integrate, clk := newTestRetrier(board)
	r.tick(t.Context())
	clk.advance(5 * time.Minute)
	r.tick(t.Context())
	require.Len(t, verify.queued(), 1, "the automatic try used the first wait")
	clk.advance(10 * time.Minute)

	view, err := r.Recheck(t.Context(), retryTaskID(1).String())
	require.NoError(t, err)
	_, err = r.Recheck(t.Context(), retryTaskID(2).String())
	require.NoError(t, err)

	require.Equal(t, retryTaskID(1).String(), view.ID)
	require.Len(t, verify.queued(), 2, "queued now, without waiting for the ticker")
	require.Equal(t, []domain.TaskID{retryTaskID(2), retryTaskID(2)}, integrate.queued())
	r.tick(t.Context())
	clk.advance(4*time.Minute + 59*time.Second)
	r.tick(t.Context())
	require.Len(t, verify.queued(), 2, "the backoff starts over at five minutes, not at the next step of the old one")
	clk.advance(time.Second)
	r.tick(t.Context())
	require.Len(t, verify.queued(), 3)
}

func TestRecheck_ATaskWithNothingStalledAnUnknownTaskAndABadIdAreRefused(t *testing.T) {
	board := &fakeBoard{}
	board.set(submittedTask(t, 3, true), submittedTask(t, 4, false))
	r, verify, integrate, _ := newTestRetrier(board)

	_, notStalled := r.Recheck(t.Context(), retryTaskID(3).String())
	_, standalone := r.Recheck(t.Context(), retryTaskID(4).String())
	_, unknown := r.Recheck(t.Context(), retryTaskID(9).String())
	_, badID := r.Recheck(t.Context(), "nope")

	require.ErrorIs(t, notStalled, domain.ErrConflict)
	require.ErrorIs(t, standalone, domain.ErrConflict)
	require.ErrorIs(t, unknown, domain.ErrNotFound)
	require.ErrorIs(t, badID, domain.ErrInvalid)
	require.Empty(t, verify.queued())
	require.Empty(t, integrate.queued())
}

func TestRecheck_AnOpenedLaneQueuesEveryStalledCheckAtOnceAndGivesBackTheTriesTheyHadUsed(t *testing.T) {
	board := &fakeBoard{}
	board.set(stalledVerifying(t, 1), stalledVerified(t, 2))
	r, verify, integrate, clk := newTestRetrier(board)
	r.tick(t.Context())
	for range 3 {
		clk.advance(21 * time.Minute)
		r.tick(t.Context())
	}
	require.Len(t, verify.queued(), 3)
	clk.advance(24 * time.Hour)
	r.tick(t.Context())
	require.Len(t, verify.queued(), 3, "the three tries are used")

	r.requeueStalled(t.Context())

	require.Len(t, verify.queued(), 4)
	require.Len(t, integrate.queued(), 4)
	clk.advance(4*time.Minute + 59*time.Second)
	r.tick(t.Context())
	require.Len(t, verify.queued(), 4, "the wait starts over at five minutes")
	clk.advance(time.Second)
	r.tick(t.Context())
	require.Len(t, verify.queued(), 5, "and the tries are available again")
}

func TestRecheck_AnOpenedLaneBeforeStartOrAfterCloseQueuesNothing(t *testing.T) {
	board := &fakeBoard{}
	board.set(stalledVerifying(t, 1))
	r, verify, _, _ := newTestRetrier(board)

	r.LaneOpened()
	r.Start()
	r.Close()
	r.LaneOpened()
	r.Close()

	require.Empty(t, verify.queued())
}

func TestRecheck_AnOpenedLaneQueuesThroughTheRunningRetrier(t *testing.T) {
	board := &fakeBoard{}
	board.set(stalledVerifying(t, 1))
	r, verify, _, _ := newTestRetrier(board)
	r.Start()
	t.Cleanup(r.Close)

	r.LaneOpened()

	eventually.Until(t, func() bool { return len(verify.queued()) == 1 }, 5*time.Second, 5*time.Millisecond)
}
