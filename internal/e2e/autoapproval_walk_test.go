package e2e_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/bridges"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/internal/fakeclock"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
)

type holdWorld struct {
	*taskWorld
	clock *fakeclock.Clock
}

func newHoldWorld(t *testing.T) *holdWorld {
	t.Helper()
	clock := fakeclock.New(time.Now())
	w := newTaskWorldOpts(t, true, nil, []bridges.Option{bridges.WithHoldClock(clock)}, "SCV_FAKE_CLAUDE=autoapprove")
	return &holdWorld{taskWorld: w, clock: clock}
}

func (w *holdWorld) proposed(t *testing.T, brief string) goal.GoalView {
	t.Helper()
	view, err := w.b.Goal.Submit(t.Context(), w.project, brief)
	require.NoError(t, err)
	return w.awaitGoal(t, view.ID, "proposed")
}

func (w *holdWorld) asks(t *testing.T, view goal.GoalView, reason string) {
	t.Helper()
	require.True(t, view.Auto.Checked)
	require.True(t, view.Auto.HeldUntil.IsZero(), "the plan waits for the owner: %s", view.Auto.Reason)
	require.Equal(t, reason, view.Auto.Reason)
}

func (w *holdWorld) cancel(t *testing.T, id string) {
	t.Helper()
	_, err := w.b.Goal.Cancel(t.Context(), id)
	require.NoError(t, err)
}

func (w *holdWorld) eventNames(t *testing.T, id string) []string {
	t.Helper()
	history, err := w.store.GoalHistory(t.Context(), domain.GoalID(id), 0, 1000)
	require.NoError(t, err)
	var names []string
	for _, e := range history {
		names = append(names, e.Event.EventName())
	}
	return names
}

func (w *holdWorld) stays(t *testing.T, id, state string) {
	t.Helper()
	eventually.Never(t, func() bool { return w.goalView(t, id).State != state }, 400*time.Millisecond, 20*time.Millisecond, "the goal stays %s", state)
}

func (w *holdWorld) tasksStart(t *testing.T, view goal.GoalView) {
	t.Helper()
	eventually.Until(t, func() bool {
		return slices.ContainsFunc(w.goalView(t, view.ID).Tasks, func(p goal.TaskProgress) bool { return p.State != string(domain.TaskStateReady) })
	}, time.Minute, 50*time.Millisecond, "a task of the goal starts through the normal scheduler")
}

type recordDetail struct {
	Record struct {
		DecidedBy string `json:"decided_by"`
		Author    string `json:"author"`
	} `json:"record"`
	Body string `json:"body"`
}

func TestAutoApprovalWalk_TheFirstPlanAsksAndASecondSmallPlanStartsAfterAHoldThatSurvivesARestart(t *testing.T) {
	t.Parallel()
	w := newHoldWorld(t)
	board, err := w.b.Task.Board(t.Context())
	require.NoError(t, err)
	require.Equal(t, domain.DefaultAutoApproval().Input(), board.Projects[0].AutoApproval, "a new project has auto-approval on")

	first := w.proposed(t, "[small] First goal of the project")
	w.asks(t, first, "This is the first plan for this project, and the first plan always waits for you")
	_, err = w.b.Goal.Approve(t.Context(), first.ID)
	require.NoError(t, err)
	w.tasksStart(t, w.goalView(t, first.ID))
	w.cancel(t, first.ID)

	started := w.clock.Now()
	second := w.proposed(t, "[small] Second goal of the project")
	require.Equal(t, started.Add(30*time.Second).UTC(), second.Auto.HeldUntil.UTC(), "a second small plan is held for the project's 30 seconds")
	require.Contains(t, w.eventNames(t, second.ID), "goal.auto_approval_held")
	w.clock.Advance(15 * time.Second)
	w.stays(t, second.ID, "proposed")

	w.restart(t)
	require.Equal(t, started.Add(30*time.Second).UTC(), w.goalView(t, second.ID).Auto.HeldUntil.UTC(), "the restart keeps the original deadline")
	w.clock.Advance(15*time.Second - time.Second)
	w.stays(t, second.ID, "proposed")
	w.clock.Advance(time.Second)
	approved := w.awaitGoal(t, second.ID, "running")

	require.Equal(t, "engine", approved.Auto.ApprovedBy)
	require.Equal(t, "Approved automatically by Erlich: 3 items, sizes S M S, rule: project auto-approval", approved.Auto.Note)
	w.tasksStart(t, approved)
	a := serveAPI(t, w.taskWorld)
	listing := w.decisions(t, a, 2)
	i := slices.IndexFunc(listing.Records, func(r decisionEntry) bool { return r.Item == second.ID })
	require.GreaterOrEqual(t, i, 0)
	var record recordDetail
	a.get("/api/v1/snapshot/record/"+listing.Records[i].ID, &record)
	require.Equal(t, "engine", record.Record.DecidedBy)
	require.Equal(t, "erlich", record.Record.Author)
	require.True(t, strings.HasPrefix(record.Body, "Approved automatically by Erlich: 3 items, sizes S M S, rule: project auto-approval. The engine approved this plan on"), record.Body)
	w.cancel(t, second.ID)
}

func TestAutoApprovalWalk_StopKeepsThePlanAndThePlansOutsideTheRuleAsk(t *testing.T) {
	t.Parallel()
	w := newHoldWorld(t)
	first := w.proposed(t, "[small] First goal of the project")
	_, err := w.b.Goal.Approve(t.Context(), first.ID)
	require.NoError(t, err)
	w.cancel(t, first.ID)
	a := serveAPI(t, w.taskWorld)
	a.ok("project.set_auto_approval", `{"project_id":"`+w.project+`","on":true,"max_items":4,"max_size":"M","kinds":["code","document"]}`)

	stopped := w.proposed(t, "[small] A plan the owner stops")
	require.False(t, stopped.Auto.HeldUntil.IsZero())
	a.ok("goal.stop_auto_approval", `{"goal_id":"`+stopped.ID+`"}`)
	w.clock.Advance(10 * time.Minute)
	w.stays(t, stopped.ID, "proposed")
	require.True(t, w.goalView(t, stopped.ID).Auto.HeldUntil.IsZero())
	require.NotContains(t, w.eventNames(t, stopped.ID), "goal.approved")

	five := w.proposed(t, "[five] Five tasks")
	w.asks(t, five, "The plan has 5 items; this project allows up to 4")
	research := w.proposed(t, "[research] With a research task")
	w.asks(t, research, `"Survey rate-limiting algorithms" is a research task; this project allows only code and document`)

	_, err = w.b.Goal.SendBack(t.Context(), stopped.ID, "Make it smaller.")
	require.NoError(t, err)
	eventually.Until(t, func() bool {
		names := w.eventNames(t, stopped.ID)
		return names[len(names)-1] == "goal.plan_proposed"
	}, time.Minute, 50*time.Millisecond, "the host plans again")
	w.asks(t, w.goalView(t, stopped.ID), "This plan was made again after you sent one back, and a plan made again always waits for you")

	pending := w.proposed(t, "[small] Held when the switch goes off")
	require.False(t, pending.Auto.HeldUntil.IsZero())
	a.ok("project.set_auto_approval", `{"project_id":"`+w.project+`","on":false,"max_items":4,"max_size":"M","kinds":["code","document"]}`)
	require.True(t, w.goalView(t, pending.ID).Auto.HeldUntil.IsZero(), "turning the switch off ends the hold at once")
	require.Equal(t, "goal.auto_approval_stopped", w.eventNames(t, pending.ID)[3])
	off := w.proposed(t, "[small] With the switch off")
	w.asks(t, off, "Auto-approval is off for this project")
	require.Equal(t, []string{"goal.submitted", "goal.plan_proposed"}, w.eventNames(t, off.ID), "the manual flow writes what it always wrote")
	w.clock.Advance(10 * time.Minute)
	w.stays(t, off.ID, "proposed")
	w.stays(t, pending.ID, "proposed")
}
