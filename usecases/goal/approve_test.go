package goal_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
)

func (r *rig) goalTasks(t *testing.T, id string) []domain.Task {
	t.Helper()
	board, err := r.store.Board(t.Context())
	require.NoError(t, err)
	var out []domain.Task
	for _, tk := range board.Tasks {
		if tk.GoalID().String() == id {
			out = append(out, tk)
		}
	}
	return out
}

func TestApprove_CreatesOneTaskPerPlanItemWithResolvedDependenciesRoleSizeAndPriorityThenRunsTheGoalAndKicksTheSchedulerOnce(t *testing.T) {
	r := newRig(t)
	view := r.proposed(t)

	approved, err := r.svc.Approve(t.Context(), view.ID)

	require.NoError(t, err)
	require.Equal(t, "running", approved.State)
	require.Equal(t, 1, r.kicker.count())
	tasks := r.goalTasks(t, view.ID)
	require.Len(t, tasks, 3)
	byTitle := map[string]domain.Task{}
	for _, tk := range tasks {
		byTitle[tk.Contract().Title().String()] = tk
		require.Equal(t, domain.TaskStateReady, tk.State())
		require.Equal(t, domain.RoleBuilder, tk.Role())
		require.Equal(t, 3, tk.Priority())
		require.Equal(t, view.ID, tk.GoalID().String())
	}
	a, b, c := byTitle["Task a"], byTitle["Task b"], byTitle["Task c"]
	require.Equal(t, domain.SizeS, a.Size())
	require.Equal(t, domain.SizeM, b.Size())
	require.Empty(t, a.Deps())
	require.Empty(t, b.Deps())
	require.ElementsMatch(t, []domain.TaskID{a.ID(), b.ID()}, c.Deps())
	require.Equal(t, []domain.TaskID{a.ID(), b.ID(), c.ID()}, r.goalState(t, view.ID).Tasks(), "task ids follow the order of the plan items")
	require.Equal(t, []string{"a", "b", "c"}, keysOf(approved))
	require.Equal(t, "do a", a.Contract().Objective())
	require.Equal(t, []string{"Task a", "Task b", "Task c"}, titlesOf(approved))
}

func TestApprove_EveryTaskAndEveryPlanItemOfTheViewIsCodeAndTheTaskDetailsSaySo(t *testing.T) {
	r := newRig(t)
	view := r.proposed(t)

	approved, err := r.svc.Approve(t.Context(), view.ID)
	require.NoError(t, err)
	detail, err := r.svc.Detail(t.Context(), view.ID)
	require.NoError(t, err)

	for _, tk := range r.goalTasks(t, view.ID) {
		require.Equal(t, domain.KindCode, tk.Kind())
		require.Empty(t, tk.Snapshot().Kind)
	}
	require.Len(t, approved.Tasks, 3)
	for _, progress := range approved.Tasks {
		require.Equal(t, "code", progress.Kind)
	}
	require.Len(t, approved.Plan.Items, 3)
	for _, item := range approved.Plan.Items {
		require.Equal(t, "code", item.Kind)
	}
	require.Len(t, detail.Tasks, 3)
	for _, entry := range detail.Tasks {
		require.Equal(t, "code", entry.Kind)
	}
}

func TestApprove_AStoredPlanThatGivesAKindToTheWrongRoleMakesNoTaskAndIsRefused(t *testing.T) {
	for name, change := range map[string]func(*domain.PlanItemInput){
		"code for the researcher": func(i *domain.PlanItemInput) { i.Kind, i.Role = "", "researcher" },
		"research for a builder":  func(i *domain.PlanItemInput) { i.Kind, i.Role = "research", "builder" },
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			r.proposes(validPlan())
			view := r.submit(t)
			r.awaitGoal(t, view.ID, domain.GoalStateProposed)
			r.svc.Wait()
			stored, err := r.store.GetGoal(t.Context(), domain.GoalID(view.ID))
			require.NoError(t, err)
			snapshot := stored.Snapshot()
			change(&snapshot.Plan.Items[2])
			broken, err := domain.RestoreGoal(snapshot)
			require.NoError(t, err)
			_, err = r.store.UpdateGoal(t.Context(), stored.ID(), func(domain.Goal) (domain.Goal, []domain.Event, error) { return broken, nil, nil })
			require.NoError(t, err)

			_, err = r.svc.Approve(t.Context(), view.ID)

			require.ErrorIs(t, err, domain.ErrInvalid)
			require.ErrorContains(t, err, "no task was made")
			require.Empty(t, r.goalTasks(t, view.ID), "not even the items that were fine")
		})
	}
}

func TestApprove_EachTaskTakesTheKindOfItsPlanItem(t *testing.T) {
	r := newRig(t)
	plan := validPlan()
	plan.Items[1].Kind = "document"
	plan.Items[1].Role = "architect"
	r.proposes(plan)
	view := r.submit(t)
	r.awaitGoal(t, view.ID, domain.GoalStateProposed)
	r.svc.Wait()

	approved, err := r.svc.Approve(t.Context(), view.ID)

	require.NoError(t, err)
	byTitle := map[string]domain.Task{}
	for _, tk := range r.goalTasks(t, view.ID) {
		byTitle[tk.Contract().Title().String()] = tk
	}
	require.Equal(t, []domain.TaskKind{domain.KindCode, domain.KindDocument, domain.KindCode}, []domain.TaskKind{byTitle["Task a"].Kind(), byTitle["Task b"].Kind(), byTitle["Task c"].Kind()})
	require.Equal(t, []domain.Role{domain.RoleBuilder, domain.RoleArchitect, domain.RoleBuilder}, []domain.Role{byTitle["Task a"].Role(), byTitle["Task b"].Role(), byTitle["Task c"].Role()})
	kinds := map[string]domain.TaskKind{}
	entries, err := r.store.After(t.Context(), 0, 1000)
	require.NoError(t, err)
	for _, e := range entries {
		if created, ok := e.Event.(domain.GoalTaskCreated); ok {
			kinds[created.TaskID.String()] = created.Kind
		}
	}
	require.Equal(t, map[string]domain.TaskKind{byTitle["Task a"].ID().String(): "", byTitle["Task b"].ID().String(): domain.KindDocument, byTitle["Task c"].ID().String(): ""}, kinds)
	require.Equal(t, []string{"code", "document", "code"}, []string{approved.Tasks[0].Kind, approved.Tasks[1].Kind, approved.Tasks[2].Kind})
}

func keysOf(view goal.GoalView) []string {
	var keys []string
	for _, p := range view.Tasks {
		keys = append(keys, p.Key)
	}
	return keys
}

func titlesOf(view goal.GoalView) []string {
	var titles []string
	for _, p := range view.Tasks {
		titles = append(titles, p.Title)
	}
	return titles
}

func TestApprove_TheViewShowsThePlanItemsWithDependencyTitlesAndTheirTaskIds(t *testing.T) {
	r := newRig(t)
	view := r.proposed(t)

	approved, err := r.svc.Approve(t.Context(), view.ID)

	require.NoError(t, err)
	require.Equal(t, "three parts", approved.Plan.Rationale)
	require.Len(t, approved.Plan.Items, 3)
	c := approved.Plan.Items[2]
	require.Equal(t, "c", c.Key)
	require.Equal(t, []string{"Task a", "Task b"}, c.DependsOn)
	require.Equal(t, []string{"a", "b"}, c.DependsOnKeys)
	require.Equal(t, []string{"c works"}, c.Criteria)
	require.Equal(t, "S", c.Size)
	require.Equal(t, "builder", c.Role)
	require.Equal(t, approved.Tasks[2].Task, c.Task)
	require.Equal(t, "ready", approved.Tasks[2].State)
}

func TestApprove_TwiceCreatesNoDuplicatesAndKicksOnlyTheFirstTime(t *testing.T) {
	r := newRig(t)
	view := r.proposed(t)
	first, err := r.svc.Approve(t.Context(), view.ID)
	require.NoError(t, err)

	second, err := r.svc.Approve(t.Context(), view.ID)

	require.NoError(t, err)
	require.Equal(t, first, second)
	require.Len(t, r.goalTasks(t, view.ID), 3)
	require.Equal(t, 1, r.kicker.count())
}

func TestApprove_ConcurrentApprovalsCreateTheTasksOnce(t *testing.T) {
	r := newRig(t)
	view := r.proposed(t)
	errs := make(chan error, 6)

	for range 6 {
		go func() {
			_, err := r.svc.Approve(context.Background(), view.ID)
			errs <- err
		}()
	}

	for range 6 {
		require.NoError(t, <-errs)
	}
	require.Len(t, r.goalTasks(t, view.ID), 3)
	require.Equal(t, 1, r.kicker.count())
}

func TestApprove_AfterACrashInTheMiddleARetryCreatesTheMissingTasksOnlyAndKeepsTheOnesThatExist(t *testing.T) {
	r := newRig(t)
	view := r.proposed(t)
	r.store.mu.Lock()
	r.store.failAfter = 1
	r.store.mu.Unlock()

	_, err := r.svc.Approve(t.Context(), view.ID)

	require.Error(t, err)
	require.Equal(t, domain.GoalStateProposed, r.goalState(t, view.ID).State(), "the goal is not running until every task exists")
	require.Equal(t, 0, r.kicker.count())
	survivors := r.goalTasks(t, view.ID)
	require.Len(t, survivors, 1)
	r.store.heal()

	approved, err := r.svc.Approve(t.Context(), view.ID)

	require.NoError(t, err)
	require.Equal(t, "running", approved.State)
	tasks := r.goalTasks(t, view.ID)
	require.Len(t, tasks, 3)
	require.Contains(t, mapSlice(tasks, func(tk domain.Task) domain.TaskID { return tk.ID() }), survivors[0].ID())
	require.Equal(t, 1, r.kicker.count())
	entries, err := r.store.After(t.Context(), 0, 1000)
	require.NoError(t, err)
	created := map[domain.TaskID]int{}
	for _, e := range entries {
		if ev, ok := e.Event.(domain.GoalTaskCreated); ok {
			created[ev.TaskID]++
		}
	}
	require.Len(t, created, 3)
	for id, n := range created {
		require.Equal(t, 1, n, "task %s was created once, the retry did not record it again", id)
	}
}

func mapSlice[T, U any](in []T, f func(T) U) []U {
	out := make([]U, 0, len(in))
	for _, v := range in {
		out = append(out, f(v))
	}
	return out
}

func TestApprove_TheTaskIdsAreTheSameForTheSameGoalAndKeyAndDifferentAcrossGoals(t *testing.T) {
	first := newRig(t)
	one := first.proposed(t)
	approvedOne, err := first.svc.Approve(t.Context(), one.ID)
	require.NoError(t, err)
	second := newRig(t)
	two := second.proposed(t)
	approvedTwo, err := second.svc.Approve(t.Context(), two.ID)
	require.NoError(t, err)

	require.Equal(t, one.ID, two.ID, "the fake environment hands out the same first goal id")
	require.Equal(t, approvedOne.Tasks, approvedTwo.Tasks)
	other, err := first.svc.Submit(t.Context(), projectUID, "another goal")
	require.NoError(t, err)
	require.NotEqual(t, one.ID, other.ID)
	first.awaitGoal(t, other.ID, domain.GoalStateProposed)
	approvedOther, err := first.svc.Approve(t.Context(), other.ID)
	require.NoError(t, err)
	for i := range approvedOther.Tasks {
		require.NotEqual(t, approvedOne.Tasks[i].Task, approvedOther.Tasks[i].Task)
	}
}

func TestApprove_OnlyAProposedGoalCanBeApproved(t *testing.T) {
	r := newRig(t)
	started := make(chan struct{})
	r.runs.script = func(goal.StartRun) { close(started) }
	view := r.submit(t)
	<-started

	_, err := r.svc.Approve(t.Context(), view.ID)

	require.ErrorIs(t, err, domain.ErrConflict)
	require.Empty(t, r.goalTasks(t, view.ID))
	require.Equal(t, 0, r.kicker.count())
	_, err = r.svc.Approve(t.Context(), "11111111-1111-4111-8111-111111111111")
	require.ErrorIs(t, err, domain.ErrNotFound)
	_, err = r.svc.Approve(t.Context(), "nope")
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestApprove_ACancelledGoalCannotBeApprovedAndCreatesNoTask(t *testing.T) {
	r := newRig(t)
	view := r.proposed(t)
	_, err := r.svc.Cancel(t.Context(), view.ID)
	require.NoError(t, err)

	_, err = r.svc.Approve(t.Context(), view.ID)

	require.ErrorIs(t, err, domain.ErrConflict)
	require.Empty(t, r.goalTasks(t, view.ID))
}

func TestSendBack_PlansAgainInANewRunThatCarriesThePreviousPlanAndTheNote(t *testing.T) {
	r := newRig(t)
	view := r.proposed(t)

	sent, err := r.svc.SendBack(t.Context(), view.ID, "split task c in two and drop b")

	require.NoError(t, err)
	require.Equal(t, "planning", sent.State)
	require.Equal(t, "split task c in two and drop b", sent.Note)
	eventually.Until(t, func() bool { started, _, _ := r.runs.snapshot(); return len(started) == 2 }, 5*time.Second, 5*time.Millisecond)
	started, _, _ := r.runs.snapshot()
	require.NotEqual(t, started[0].RunID, started[1].RunID)
	require.Contains(t, started[1].Prompt, "split task c in two and drop b")
	require.Contains(t, started[1].Prompt, "Task a")
	require.Contains(t, started[1].Prompt, "c (S) Task c [after a, b]")
	require.NotContains(t, started[0].Prompt, "split task c")
	r.awaitGoal(t, view.ID, domain.GoalStateProposed)
}

func TestSendBack_OnlyAProposedGoalCanBeSentBackAndTheNoteIsNeeded(t *testing.T) {
	r := newRig(t)
	view := r.proposed(t)

	_, err := r.svc.SendBack(t.Context(), view.ID, "  ")
	require.ErrorIs(t, err, domain.ErrInvalid)
	_, err = r.svc.Approve(t.Context(), view.ID)
	require.NoError(t, err)
	_, err = r.svc.SendBack(t.Context(), view.ID, "too late")

	require.ErrorIs(t, err, domain.ErrConflict)
	started, _, _ := r.runs.snapshot()
	require.Len(t, started, 1)
}

func TestSendBack_RightAfterAcceptanceWaitsForTheFinishingRunBeforeThePlanStartsAgain(t *testing.T) {
	r := newRig(t)
	r.proposes(validPlan())
	view := r.submit(t)
	r.awaitGoal(t, view.ID, domain.GoalStateProposed)

	_, err := r.svc.SendBack(t.Context(), view.ID, "again please")

	require.NoError(t, err)
	r.svc.Wait()
	started, stopped, _ := r.runs.snapshot()
	require.Len(t, started, 2)
	require.Len(t, stopped, 2, "both runs were stopped")
}

func TestReplan_RunsTheHostAgainForAGoalWhoseLastAttemptFailedAndRefusesOtherStates(t *testing.T) {
	r := newRig(t)
	r.runs.script = func(req goal.StartRun) { r.svc.TurnCompleted(req.RunID) }
	view := r.submit(t)
	r.awaitProblem(t, view.ID)
	r.svc.Wait()
	r.proposes(validPlan())

	replanned, err := r.svc.Replan(t.Context(), view.ID)

	require.NoError(t, err)
	require.Equal(t, "planning", replanned.State)
	g := r.awaitGoal(t, view.ID, domain.GoalStateProposed)
	require.Empty(t, g.Problem(), "a plan clears the problem")
	r.svc.Wait()
	started, _, _ := r.runs.snapshot()
	require.Len(t, started, 2)
	_, err = r.svc.Replan(t.Context(), view.ID)
	require.ErrorIs(t, err, domain.ErrConflict)
}

func TestReplan_ClearsTheOldProblemAsTheNewHostRunStartsSoThePageNeedsNoGuess(t *testing.T) {
	r := newRig(t)
	r.runs.script = func(req goal.StartRun) { r.svc.TurnCompleted(req.RunID) }
	view := r.submit(t)
	r.awaitProblem(t, view.ID)
	r.svc.Wait()
	gate := make(chan struct{})
	r.runs.script = func(goal.StartRun) { <-gate }
	defer close(gate)

	replanned, err := r.svc.Replan(t.Context(), view.ID)

	require.NoError(t, err)
	require.Empty(t, replanned.Problem, "the answer already says the old failure is gone")
	require.Empty(t, r.goalState(t, view.ID).Problem(), "and so does the stored goal")
	eventually.Until(t, func() bool { started, _, _ := r.runs.snapshot(); return len(started) == 2 }, 5*time.Second, 5*time.Millisecond)
	require.Empty(t, r.goalState(t, view.ID).Problem(), "while the host plans there is no problem on the goal")
	entries, err := r.store.After(t.Context(), 0, 1000)
	require.NoError(t, err)
	var names []string
	for _, e := range entries {
		if _, ok := domain.GoalOf(e.Event); ok {
			names = append(names, e.Event.EventName())
		}
	}
	require.Equal(t, []string{"goal.submitted", "goal.plan_failed", "goal.replanning"}, names)
}

func TestReplan_RefusesAGoalWhoseHostIsStillPlanning(t *testing.T) {
	r := newRig(t)
	started := make(chan struct{})
	r.runs.script = func(goal.StartRun) { close(started) }
	view := r.submit(t)
	<-started

	_, err := r.svc.Replan(t.Context(), view.ID)

	require.ErrorIs(t, err, domain.ErrConflict)
}

func TestGet_ShowsTheGoalAndMissingOnesAreNotFound(t *testing.T) {
	r := newRig(t)
	view := r.proposed(t)

	got, err := r.svc.Get(t.Context(), view.ID)

	require.NoError(t, err)
	require.Equal(t, "proposed", got.State)
	require.Equal(t, "Add a /version endpoint with a test", got.Brief)
	require.Equal(t, "scv/add-a-version-endpoint-with-a-test-"+view.ID[:8], got.Branch)
	require.Len(t, got.Plan.Items, 3)
	require.Empty(t, got.Tasks)
	_, err = r.svc.Get(t.Context(), "11111111-1111-4111-8111-111111111111")
	require.ErrorIs(t, err, domain.ErrNotFound)
}

func TestApprove_TasksOfDifferentGoalsStayApartInTheView(t *testing.T) {
	r := newRig(t)
	view := r.proposed(t)
	approved, err := r.svc.Approve(t.Context(), view.ID)
	require.NoError(t, err)

	ids := mapSlice(approved.Tasks, func(p goal.TaskProgress) string { return p.Task })

	require.Len(t, slices.Compact(slices.Sorted(slices.Values(ids))), 3)
}

func TestApprove_CreatesTheTasksInTheOrderOfTheirDependenciesWhateverOrderThePlanListsThem(t *testing.T) {
	r := newRig(t)
	plan := validPlan()
	plan.Items = []domain.PlanItemInput{plan.Items[2], plan.Items[1], plan.Items[0]}
	r.proposes(plan)
	view := r.submit(t)
	r.awaitGoal(t, view.ID, domain.GoalStateProposed)
	r.svc.Wait()

	approved, err := r.svc.Approve(t.Context(), view.ID)

	require.NoError(t, err)
	require.Equal(t, []string{"c", "b", "a"}, keysOf(approved), "the goal keeps the order of the plan")
	entries, err := r.store.After(t.Context(), 0, 1000)
	require.NoError(t, err)
	var created []string
	for _, e := range entries {
		if ev, ok := e.Event.(domain.GoalTaskCreated); ok {
			created = append(created, ev.Contract.Title)
		}
	}
	require.Equal(t, []string{"Task b", "Task a", "Task c"}, created, "dependencies exist before the task that waits for them")
}
