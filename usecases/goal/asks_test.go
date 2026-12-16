package goal_test

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
)

type heldPlanning struct {
	mu    sync.Mutex
	asked []domain.Ask
}

func (h *heldPlanning) Holds(context.Context) (domain.AskHolds, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return domain.HoldsOf(h.asked), nil
}

func (h *heldPlanning) WaitedIn(_ context.Context, run domain.RunID) (bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.ContainsFunc(h.asked, func(a domain.Ask) bool { return a.WaitedIn(run) }), nil
}

func (h *heldPlanning) ask(t *testing.T, req goal.StartRun, id string, blocking bool) {
	t.Helper()
	goalID, err := domain.ParseGoalID(id)
	require.NoError(t, err)
	in := domain.AskInput{Kind: domain.AskQuestion, Blocking: blocking, Body: domain.AskBody{Items: []domain.AskItem{{
		Header: "Scope", Question: "Does the goal include the admin page?", Recommended: []string{"No"},
		Options: []domain.AskOption{{Label: "No", Description: "Only the endpoint."}, {Label: "Yes", Description: "The page too."}},
	}}}}
	a, _, err := domain.OpenAsk("a5c00000-0000-4000-8000-000000000003", domain.AskOrigin{Persona: req.Persona, Run: req.RunID, In: domain.AskedInPlanning, Goal: goalID}, in, time.Now())
	require.NoError(t, err)
	h.mu.Lock()
	defer h.mu.Unlock()
	h.asked = append(h.asked, a)
}

func (h *heldPlanning) answer(t *testing.T) {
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

func TestHost_AHostWhoWaitedAndWasAnsweredBeforeItsTurnEndedPlansAgainInsteadOfFailing(t *testing.T) {
	r := newRig(t)
	holds := &heldPlanning{}
	r.svc.WithAsks(holds)
	var mu sync.Mutex
	var goalID string
	runs := 0
	r.runs.script = func(req goal.StartRun) {
		mu.Lock()
		runs++
		first, id := runs == 1, goalID
		mu.Unlock()
		if first {
			holds.ask(t, req, id, true)
			holds.answer(t)
			r.svc.TurnCompleted(req.RunID)
			return
		}
		if _, err := req.Agent.Propose(context.Background(), req.RunID, validPlan()); err != nil {
			panic(err)
		}
	}
	mu.Lock()
	view := r.submitHeld(t, &goalID)
	mu.Unlock()

	r.awaitGoal(t, view, domain.GoalStateProposed)
	started, _, _ := r.runs.snapshot()
	require.Len(t, started, 2, "the answer goes to the planning run after the one that asked")
	require.Empty(t, r.goalState(t, view).Problem())
}

func TestHost_AHostWaitingForTheOwnersAnswerIsNoFailedPlanAndPlansAgainWhenTheAnswerComes(t *testing.T) {
	r := newRig(t)
	holds := &heldPlanning{}
	r.svc.WithAsks(holds)
	var mu sync.Mutex
	var goalID string
	runs := 0
	r.runs.script = func(req goal.StartRun) {
		mu.Lock()
		runs++
		first, id := runs == 1, goalID
		mu.Unlock()
		if first {
			holds.ask(t, req, id, true)
			r.svc.TurnCompleted(req.RunID)
			return
		}
		if _, err := req.Agent.Propose(context.Background(), req.RunID, validPlan()); err != nil {
			panic(err)
		}
	}
	mu.Lock()
	view := r.submitHeld(t, &goalID)
	mu.Unlock()

	eventually.Until(t, func() bool { return r.view(t, view).PlanWait == goal.PlanWaitAnswer }, 5*time.Second, time.Millisecond, "the goal says it waits for the owner's answer")
	require.Empty(t, r.goalState(t, view).Problem())
	require.Equal(t, domain.GoalStatePlanning, r.goalState(t, view).State())

	holds.answer(t)
	r.svc.AsksChanged()

	r.awaitGoal(t, view, domain.GoalStateProposed)
	started, _, _ := r.runs.snapshot()
	require.Len(t, started, 2)
	require.Empty(t, r.view(t, view).PlanWait)
}

func TestHost_AQuestionThatDoesNotBlockLeavesAHostWithoutAPlanAFailedPlan(t *testing.T) {
	r := newRig(t)
	holds := &heldPlanning{}
	r.svc.WithAsks(holds)
	var mu sync.Mutex
	var goalID string
	r.runs.script = func(req goal.StartRun) {
		mu.Lock()
		id := goalID
		mu.Unlock()
		holds.ask(t, req, id, false)
		r.svc.TurnCompleted(req.RunID)
	}
	mu.Lock()
	view := r.submitHeld(t, &goalID)
	mu.Unlock()

	g := r.awaitProblem(t, view)
	require.Equal(t, "the host ended its turn without proposing a plan", g.Problem())
}

func (r *rig) submitHeld(t *testing.T, into *string) string {
	t.Helper()
	view := r.submit(t)
	*into = view.ID
	return view.ID
}

func (r *rig) view(t *testing.T, id string) goal.GoalView {
	t.Helper()
	view, err := r.svc.Get(t.Context(), id)
	require.NoError(t, err)
	return view
}
