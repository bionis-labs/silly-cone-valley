package review_test

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/review"
)

type heldReviews struct {
	mu    sync.Mutex
	asked []domain.Ask
}

func (h *heldReviews) Holds(context.Context) (domain.AskHolds, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return domain.HoldsOf(h.asked), nil
}

func (h *heldReviews) WaitedIn(_ context.Context, run domain.RunID) (bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.ContainsFunc(h.asked, func(a domain.Ask) bool { return a.WaitedIn(run) }), nil
}

func (h *heldReviews) ask(t *testing.T, task domain.TaskID, persona domain.PersonaID, run domain.RunID, blocking bool) {
	t.Helper()
	in := domain.AskInput{Kind: domain.AskQuestion, Blocking: blocking, Body: domain.AskBody{Items: []domain.AskItem{{
		Header: "Scope", Question: "Is the second endpoint in scope?", Recommended: []string{"No"},
		Options: []domain.AskOption{{Label: "No", Description: "Only /version."}, {Label: "Yes", Description: "Both."}},
	}}}}
	a, _, err := domain.OpenAsk("a5c00000-0000-4000-8000-000000000001", domain.AskOrigin{Persona: persona, Run: run, In: domain.AskedInReview, Task: task}, in, time.Now())
	require.NoError(t, err)
	h.mu.Lock()
	defer h.mu.Unlock()
	h.asked = append(h.asked, a)
}

func (h *heldReviews) answer(t *testing.T) {
	t.Helper()
	h.mu.Lock()
	defer h.mu.Unlock()
	for i, a := range h.asked {
		if !a.Open() {
			continue
		}
		answered, _, err := a.Respond(domain.AskAnswer{Picks: []domain.AskPick{{Picked: []string{"No"}}}}, time.Now())
		require.NoError(t, err)
		h.asked[i] = answered
	}
}

func TestReview_AReviewerWaitingForTheOwnersAnswerIsNoFailedGateAndTheSameReviewerStartsAgainWhenTheAnswerComes(t *testing.T) {
	r := newRig(t, persona("dinesh", domain.RoleBuilder), persona("gilfoyle", domain.RoleReviewer), persona("jared", domain.RoleReviewer))
	holds := &heldReviews{}
	r.svc.WithAsks(holds)
	tk := r.standalone(t, 1, "dinesh")
	var mu sync.Mutex
	runs := 0
	r.runs.script = func(req review.StartRun) {
		mu.Lock()
		runs++
		first := runs == 1
		mu.Unlock()
		if first {
			holds.ask(t, tk.ID(), req.Persona, req.RunID, true)
			r.svc.TurnCompleted(req.RunID)
			return
		}
		if _, err := req.Agent.Verdict(context.Background(), req.RunID, approval()); err != nil {
			panic(err)
		}
	}

	done := r.reviewAsync(t.Context(), r.request(t, tk, domain.Goal{}))
	eventually.Until(t, func() bool {
		_, stopped, _ := r.runs.snapshot()
		return len(stopped) == 1
	}, 5*time.Second, time.Millisecond)
	select {
	case got := <-done.out:
		t.Fatalf("the review ended while its question was open: %v", got.err)
	case <-time.After(50 * time.Millisecond):
	}

	holds.answer(t)
	r.svc.AsksChanged()
	got := <-done.out

	require.NoError(t, got.err)
	require.Equal(t, domain.ReviewApproved, got.review.Verdict())
	started, _, _ := r.runs.snapshot()
	require.Len(t, started, 2)
	require.Equal(t, started[0].Persona, started[1].Persona, "the reviewer who asked reviews again")
	require.NotEqual(t, started[0].RunID, started[1].RunID, "on a fresh run")
}

func TestReview_AQuestionThatDoesNotBlockLeavesARunWithoutAVerdictAFailure(t *testing.T) {
	r := newRig(t)
	holds := &heldReviews{}
	r.svc.WithAsks(holds)
	tk := r.standalone(t, 1, "dinesh")
	r.runs.script = func(req review.StartRun) {
		holds.ask(t, tk.ID(), req.Persona, req.RunID, false)
		r.svc.TurnCompleted(req.RunID)
	}

	_, err := r.svc.Review(t.Context(), r.request(t, tk, domain.Goal{}))

	require.ErrorIs(t, err, review.ErrNoVerdict)
}

func TestReview_AReviewerWhoWaitedAndWasAnsweredBeforeItsTurnEndedReviewsAgainInsteadOfFailing(t *testing.T) {
	r := newRig(t, persona("dinesh", domain.RoleBuilder), persona("gilfoyle", domain.RoleReviewer))
	holds := &heldReviews{}
	r.svc.WithAsks(holds)
	tk := r.standalone(t, 1, "dinesh")
	var mu sync.Mutex
	runs := 0
	r.runs.script = func(req review.StartRun) {
		mu.Lock()
		runs++
		first := runs == 1
		mu.Unlock()
		if first {
			holds.ask(t, tk.ID(), req.Persona, req.RunID, true)
			holds.answer(t)
			r.svc.TurnCompleted(req.RunID)
			return
		}
		if _, err := req.Agent.Verdict(context.Background(), req.RunID, approval()); err != nil {
			panic(err)
		}
	}

	got, err := r.svc.Review(t.Context(), r.request(t, tk, domain.Goal{}))

	require.NoError(t, err)
	require.Equal(t, domain.ReviewApproved, got.Verdict())
	started, _, _ := r.runs.snapshot()
	require.Len(t, started, 2, "the answer goes to the review run after the one that asked")
}

func TestReview_AReviewWhoseReviewerStillWaitsForAnAnswerStartsOnlyOnceItIsAnswered(t *testing.T) {
	r := newRig(t, persona("dinesh", domain.RoleBuilder), persona("gilfoyle", domain.RoleReviewer), persona("jared", domain.RoleReviewer))
	holds := &heldReviews{}
	r.svc.WithAsks(holds)
	tk := r.standalone(t, 1, "dinesh")
	holds.ask(t, tk.ID(), "gilfoyle", "run-before-the-restart", true)
	r.runs.script = func(req review.StartRun) {
		if _, err := req.Agent.Verdict(context.Background(), req.RunID, approval()); err != nil {
			panic(err)
		}
	}

	done := r.reviewAsync(t.Context(), r.request(t, tk, domain.Goal{}))
	eventually.Never(t, func() bool {
		started, _, _ := r.runs.snapshot()
		return len(started) > 0
	}, 50*time.Millisecond, 5*time.Millisecond, "no review run starts while the reviewer's question is open")

	holds.answer(t)
	r.svc.AsksChanged()
	got := <-done.out

	require.NoError(t, got.err)
	require.Equal(t, domain.ReviewApproved, got.review.Verdict())
	started, _, _ := r.runs.snapshot()
	require.Len(t, started, 1)
}
