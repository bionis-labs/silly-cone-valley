package domain_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	goalUID  = "9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"
	taskUID2 = "8a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"
)

var allGoalStates = []domain.GoalState{
	domain.GoalStatePlanning, domain.GoalStateProposed, domain.GoalStateRunning,
	domain.GoalStateReadyToShip, domain.GoalStateShipped, domain.GoalStateCancelled,
}

func goalID(t *testing.T) domain.GoalID {
	t.Helper()
	id, err := domain.ParseGoalID(goalUID)
	require.NoError(t, err)
	return id
}

func goodPlan(t *testing.T) domain.Plan {
	t.Helper()
	plan, err := domain.ParsePlan(domain.PlanInput{Rationale: "api then docs", Items: []domain.PlanItemInput{planItem("api"), planItem("docs", "api")}})
	require.NoError(t, err)
	return plan
}

var allDone = []domain.GoalTaskOutcome{{State: domain.TaskStateDone}, {State: domain.TaskStateDone}}

func goalTaskIDs(t *testing.T) []domain.TaskID {
	t.Helper()
	second, err := domain.ParseTaskID(taskUID2)
	require.NoError(t, err)
	return []domain.TaskID{taskID(t), second}
}

func mustGoal(t *testing.T) domain.Goal {
	t.Helper()
	project, err := domain.ParseProjectID(projectUID)
	require.NoError(t, err)
	brief, err := domain.ParseBrief("Add a /version endpoint.")
	require.NoError(t, err)
	root, err := domain.ParseGitHash(commitA)
	require.NoError(t, err)
	goal, events := domain.SubmitGoal(goalID(t), project, brief, []domain.RootCommit{{Root: "repo", Commit: root}}, at)
	require.Len(t, events, 1)
	return goal
}

func goalLanding(t *testing.T, branch domain.Branch) []domain.RootLanding {
	t.Helper()
	landing, err := domain.ParseLanding(branch, true, "https://github.com/o/r/pull/2", "")
	require.NoError(t, err)
	return inRepo(landing)
}

func inRepo(l domain.Landing) []domain.RootLanding {
	return []domain.RootLanding{{Root: "repo", Landing: l}}
}

func goalIn(t *testing.T, state domain.GoalState) domain.Goal {
	t.Helper()
	goal := mustGoal(t)
	if state == domain.GoalStatePlanning {
		return goal
	}
	if state == domain.GoalStateCancelled {
		goal, ev, err := goal.Cancel(at)
		return advanceGoal(t, goal, ev, err)
	}
	goal, ev, err := goal.Propose(goodPlan(t), at)
	goal = advanceGoal(t, goal, ev, err)
	if state == domain.GoalStateProposed {
		return goal
	}
	goal, ev, err = goal.Approve(goalTaskIDs(t), at)
	goal = advanceGoal(t, goal, ev, err)
	if state == domain.GoalStateRunning {
		return goal
	}
	goal, ev, err = goal.Finish(allDone, at)
	goal = advanceGoal(t, goal, ev, err)
	if state == domain.GoalStateReadyToShip {
		return goal
	}
	goal, ev, err = goal.Ship(goalLanding(t, goal.Branch()), at)
	return advanceGoal(t, goal, ev, err)
}

func advanceGoal(t *testing.T, goal domain.Goal, events []domain.Event, err error) domain.Goal {
	t.Helper()
	require.NoError(t, err)
	require.NotEmpty(t, events)
	return goal
}

type goalTrigger struct {
	name  string
	apply func(*testing.T, domain.Goal) (domain.Goal, []domain.Event, error)
	moves map[domain.GoalState]domain.GoalState
}

func goalTriggers() []goalTrigger {
	from := func(to domain.GoalState, states ...domain.GoalState) map[domain.GoalState]domain.GoalState {
		m := map[domain.GoalState]domain.GoalState{}
		for _, s := range states {
			m[s] = to
		}
		return m
	}
	return []goalTrigger{
		{"propose", func(t *testing.T, g domain.Goal) (domain.Goal, []domain.Event, error) {
			return g.Propose(goodPlan(t), at)
		},
			from(domain.GoalStateProposed, domain.GoalStatePlanning)},
		{"plan failed", func(_ *testing.T, g domain.Goal) (domain.Goal, []domain.Event, error) {
			return g.PlanFailed("the host did not answer", at)
		},
			from(domain.GoalStatePlanning, domain.GoalStatePlanning)},
		{"replan", func(_ *testing.T, g domain.Goal) (domain.Goal, []domain.Event, error) { return g.Replan(at) },
			from(domain.GoalStatePlanning, domain.GoalStatePlanning)},
		{"reply", func(_ *testing.T, g domain.Goal) (domain.Goal, []domain.Event, error) {
			return g.Reply("It is in usecases/goal.", at)
		},
			from(domain.GoalStatePlanning, domain.GoalStatePlanning)},
		{"send back", func(_ *testing.T, g domain.Goal) (domain.Goal, []domain.Event, error) {
			return g.SendBack("split it up", at)
		},
			from(domain.GoalStatePlanning, domain.GoalStateProposed)},
		{"approve", func(t *testing.T, g domain.Goal) (domain.Goal, []domain.Event, error) {
			return g.Approve(goalTaskIDs(t), at)
		},
			from(domain.GoalStateRunning, domain.GoalStateProposed)},
		{"mark ready", func(_ *testing.T, g domain.Goal) (domain.Goal, []domain.Event, error) {
			return g.Finish(allDone, at)
		},
			from(domain.GoalStateReadyToShip, domain.GoalStateRunning)},
		{"ship", func(t *testing.T, g domain.Goal) (domain.Goal, []domain.Event, error) {
			return g.Ship(goalLanding(t, g.Branch()), at)
		},
			from(domain.GoalStateShipped, domain.GoalStateReadyToShip)},
		{"cancel", func(_ *testing.T, g domain.Goal) (domain.Goal, []domain.Event, error) { return g.Cancel(at) },
			from(domain.GoalStateCancelled, domain.GoalStatePlanning, domain.GoalStateProposed, domain.GoalStateRunning, domain.GoalStateReadyToShip)},
	}
}

func TestGoal_TransitionTable(t *testing.T) {
	for _, tr := range goalTriggers() {
		for _, from := range allGoalStates {
			t.Run(tr.name+" from "+string(from), func(t *testing.T) {
				goal, events, err := tr.apply(t, goalIn(t, from))

				want, allowed := tr.moves[from]
				if !allowed {
					require.ErrorIs(t, err, domain.ErrConflict)
					require.Empty(t, events)
					require.Equal(t, from, goal.State())
					return
				}
				require.NoError(t, err)
				require.Len(t, events, 1)
				require.Equal(t, want, goal.State())
			})
		}
	}
}

func TestGoal_TheTableCoversEveryStateOnce(t *testing.T) {
	for _, state := range allGoalStates {
		require.Equal(t, state, goalIn(t, state).State())
	}
}

func TestGoal_OnlyShippedAndCancelledAreTerminal(t *testing.T) {
	for _, state := range allGoalStates {
		require.Equal(t, state == domain.GoalStateShipped || state == domain.GoalStateCancelled, state.Terminal(), state)
	}
}

func TestGoal_SubmittingStartsPlanningAndRemembersTheRootBase(t *testing.T) {
	goal := mustGoal(t)

	require.Equal(t, domain.GoalStatePlanning, goal.State())
	require.Equal(t, commitA, goal.RootBase().String())
	require.Equal(t, "Add a /version endpoint.", goal.Brief().String())
	require.Equal(t, projectUID, goal.ProjectID().String())
	require.Empty(t, goal.Problem())
	require.Empty(t, goal.Tasks())
}

func TestGoal_TheBranchNamesTheBrief(t *testing.T) {
	require.Equal(t, "scv/add-a-version-endpoint", mustGoal(t).Branch().String())
	_, err := domain.ParseBranch(mustGoal(t).Branch().String())
	require.NoError(t, err)
}

func TestParseGoalID_NeedsAUUID(t *testing.T) {
	_, err := domain.ParseGoalID("goal-1")
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestParseBrief_IsTrimmedAndBoundedAndHasNoNUL(t *testing.T) {
	brief, err := domain.ParseBrief("  build it\n")
	require.NoError(t, err)
	require.Equal(t, "build it", brief.String())
	_, err = domain.ParseBrief(strings.Repeat("é", 50000))
	require.NoError(t, err)

	for name, bad := range map[string]string{"empty": " \n", "long": strings.Repeat("é", 50001), "nul": "a\x00b"} {
		_, err := domain.ParseBrief(bad)
		require.ErrorIs(t, err, domain.ErrInvalid, name)
	}
}

func TestGoal_ProposingKeepsThePlanAndClearsTheProblemAndTheNote(t *testing.T) {
	goal, _, err := mustGoal(t).PlanFailed("no answer", at)
	require.NoError(t, err)
	require.Equal(t, "no answer", goal.Problem())

	goal, events, err := goal.Propose(goodPlan(t), at)

	require.NoError(t, err)
	require.Empty(t, goal.Problem())
	require.Equal(t, goodPlan(t).Input(), goal.Plan().Input())
	require.Equal(t, goodPlan(t).Input(), events[0].(domain.GoalPlanProposed).Plan)
}

func TestGoal_ProposingNeedsAPlanWithItems(t *testing.T) {
	_, _, err := mustGoal(t).Propose(domain.Plan{}, at)

	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestGoal_APlanFailureStaysInPlanningAndCanRepeat(t *testing.T) {
	goal, _, err := mustGoal(t).PlanFailed("first", at)
	require.NoError(t, err)

	goal, events, err := goal.PlanFailed("  second  ", at)

	require.NoError(t, err)
	require.Equal(t, domain.GoalStatePlanning, goal.State())
	require.Equal(t, "second", goal.Problem())
	require.Equal(t, "second", events[0].(domain.GoalPlanFailed).Problem)
}

func TestGoal_AProblemIsOneToAThousandRunes(t *testing.T) {
	_, _, err := mustGoal(t).PlanFailed(strings.Repeat("é", 1000), at)
	require.NoError(t, err)

	for name, bad := range map[string]string{"empty": "  ", "long": strings.Repeat("é", 1001), "nul": "a\x00"} {
		_, _, err := mustGoal(t).PlanFailed(bad, at)
		require.ErrorIs(t, err, domain.ErrInvalid, name)
	}
}

func TestGoal_SendingBackStoresTheNoteAndKeepsThePreviousPlan(t *testing.T) {
	goal, events, err := goalIn(t, domain.GoalStateProposed).SendBack("  split the docs  ", at)

	require.NoError(t, err)
	require.Equal(t, domain.GoalStatePlanning, goal.State())
	require.Equal(t, "split the docs", goal.SendBackNote())
	require.Equal(t, "split the docs", events[0].(domain.GoalPlanSentBack).Note)
	require.Len(t, goal.Plan().Items(), 2)
}

func TestGoal_ANoteIsOneToTenThousandRunes(t *testing.T) {
	_, _, err := goalIn(t, domain.GoalStateProposed).SendBack(strings.Repeat("é", 10000), at)
	require.NoError(t, err)

	for name, bad := range map[string]string{"empty": "  ", "long": strings.Repeat("é", 10001)} {
		_, _, err := goalIn(t, domain.GoalStateProposed).SendBack(bad, at)
		require.ErrorIs(t, err, domain.ErrInvalid, name)
	}
}

func TestGoal_AProposalAfterASendBackClearsTheNote(t *testing.T) {
	goal, _, err := goalIn(t, domain.GoalStateProposed).SendBack("split", at)
	require.NoError(t, err)

	goal, _, err = goal.Propose(goodPlan(t), at)

	require.NoError(t, err)
	require.Empty(t, goal.SendBackNote())
}

func TestGoal_ApprovingNeedsOneDistinctTaskIdPerPlanItem(t *testing.T) {
	ids := goalTaskIDs(t)
	for name, bad := range map[string][]domain.TaskID{
		"none": nil, "too few": ids[:1], "too many": append(append([]domain.TaskID{}, ids...), "3a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"),
		"duplicate": {ids[0], ids[0]}, "empty id": {ids[0], ""},
	} {
		goal, events, err := goalIn(t, domain.GoalStateProposed).Approve(bad, at)

		require.ErrorIs(t, err, domain.ErrInvalid, name)
		require.Empty(t, events, name)
		require.Equal(t, domain.GoalStateProposed, goal.State(), name)
	}
}

func TestGoal_ApprovingRemembersTheTaskIdsInPlanOrder(t *testing.T) {
	goal, events, err := goalIn(t, domain.GoalStateProposed).Approve(goalTaskIDs(t), at)

	require.NoError(t, err)
	require.Equal(t, goalTaskIDs(t), goal.Tasks())
	require.Equal(t, goalTaskIDs(t), events[0].(domain.GoalApproved).TaskIDs)
}

func TestGoal_TheTaskIdsAreCopiedNotShared(t *testing.T) {
	ids := goalTaskIDs(t)
	goal, _, err := goalIn(t, domain.GoalStateProposed).Approve(ids, at)
	require.NoError(t, err)

	ids[0] = "x"
	goal.Tasks()[1] = "y"

	require.Equal(t, goalTaskIDs(t), goal.Tasks())
}

func TestGoal_ShippingNeedsTheGoalsOwnBranchAndKeepsTheLanding(t *testing.T) {
	ready := goalIn(t, domain.GoalStateReadyToShip)

	_, _, err := ready.Ship(goalLanding(t, taskID(t).Branch()), at)
	require.ErrorIs(t, err, domain.ErrInvalid)
	_, _, err = ready.Ship(nil, at)
	require.ErrorIs(t, err, domain.ErrInvalid)

	shipped, events, err := ready.Ship(goalLanding(t, ready.Branch()), at)
	require.NoError(t, err)
	require.Equal(t, "https://github.com/o/r/pull/2", shipped.Landings()[0].Landing.PullRequest())
	require.Equal(t, goalLanding(t, ready.Branch()), events[0].(domain.GoalShipped).Landings)
}

func TestGoal_MethodsNeverMutateTheReceiver(t *testing.T) {
	goal := goalIn(t, domain.GoalStatePlanning)

	_, _, err := goal.Propose(goodPlan(t), at)

	require.NoError(t, err)
	require.Equal(t, domain.GoalStatePlanning, goal.State())
	require.Empty(t, goal.Plan().Items())
}

func TestGoal_EveryEventNamesItsGoal(t *testing.T) {
	_, events := domain.SubmitGoal(goalID(t), "p", domain.Brief{}, []domain.RootCommit{{Root: "repo", Commit: domain.GitHash{}}}, at)
	_, more, err := goalIn(t, domain.GoalStateProposed).Approve(goalTaskIDs(t), at)
	require.NoError(t, err)

	for _, e := range append(events, more...) {
		id, ok := domain.GoalOf(e)
		require.True(t, ok)
		require.Equal(t, goalID(t), id)
	}
	_, ok := domain.GoalOf(domain.ProjectAdded{})
	require.False(t, ok)
}

func TestGoalEventNamesAreStable(t *testing.T) {
	want := map[string]domain.Event{
		"goal.submitted": domain.GoalSubmitted{}, "goal.plan_proposed": domain.GoalPlanProposed{}, "goal.plan_failed": domain.GoalPlanFailed{},
		"goal.plan_sent_back": domain.GoalPlanSentBack{}, "goal.approved": domain.GoalApproved{}, "goal.ready": domain.GoalReady{},
		"goal.shipped": domain.GoalShipped{}, "goal.delivered": domain.GoalDelivered{}, "goal.cancelled": domain.GoalCancelled{}, "goal.replanning": domain.GoalReplanning{}, "goal.replied": domain.GoalReplied{}, "goal.root_added": domain.GoalRootAdded{}, "task.goal_created": domain.GoalTaskCreated{},
		"task.merged": domain.TaskMerged{}, "task.merge_failed": domain.TaskMergeFailed{},
	}
	for name, event := range want {
		require.Equal(t, name, event.EventName())
	}
}

func TestGoal_ReplanClearsTheProblemOfTheLastFailureAndOnlyThat(t *testing.T) {
	failed, _, err := mustGoal(t).PlanFailed("the host did not answer", at)
	require.NoError(t, err)
	require.Equal(t, "the host did not answer", failed.Problem())

	again, events, err := failed.Replan(at)

	require.NoError(t, err)
	require.Empty(t, again.Problem(), "a new host run starts with no old failure on the goal")
	require.Equal(t, domain.GoalStatePlanning, again.State())
	require.Equal(t, domain.GoalReplanning{GoalID: goalID(t), At: at}, events[0])
	_, err = domain.RestoreGoal(again.Snapshot())
	require.NoError(t, err)
}

func codeStatuses(states ...domain.TaskState) []domain.GoalTaskOutcome {
	out := make([]domain.GoalTaskOutcome, len(states))
	for i, state := range states {
		out[i] = domain.GoalTaskOutcome{State: state}
	}
	return out
}

func TestGoal_FinishNeedsTheStateOfEveryTaskAndNoneStillOpenAndOneDone(t *testing.T) {
	cases := map[string]struct {
		states []domain.GoalTaskOutcome
		want   error
	}{
		"an unfinished task":        {codeStatuses(domain.TaskStateDone, domain.TaskStateActive), domain.ErrConflict},
		"every task cancelled":      {codeStatuses(domain.TaskStateCancelled, domain.TaskStateCancelled), domain.ErrConflict},
		"a state missing":           {codeStatuses(domain.TaskStateDone), domain.ErrInvalid},
		"one more state than tasks": {codeStatuses(domain.TaskStateDone, domain.TaskStateDone, domain.TaskStateDone), domain.ErrInvalid},
		"done and cancelled":        {codeStatuses(domain.TaskStateDone, domain.TaskStateCancelled), nil},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			running := goalIn(t, domain.GoalStateRunning)

			got, events, err := running.Finish(c.states, at)

			if c.want != nil {
				require.ErrorIs(t, err, c.want)
				require.Equal(t, running, got)
				return
			}
			require.NoError(t, err)
			require.Equal(t, domain.GoalStateReadyToShip, got.State())
			require.Len(t, events, 1)
		})
	}
}

func TestGoal_AdmitsATaskOnlyWhileRunningAndOnlyOfItsPlan(t *testing.T) {
	running := goalIn(t, domain.GoalStateRunning)
	member := goalTaskIDs(t)[0]
	orphan, err := domain.ParseTaskID("6a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	require.NoError(t, err)

	require.NoError(t, running.Admits(member))

	err = running.Admits(orphan)
	require.ErrorIs(t, err, domain.ErrConflict)
	require.ErrorContains(t, err, "not part of the plan")

	for _, state := range allGoalStates {
		if state == domain.GoalStateRunning {
			continue
		}
		err := goalIn(t, state).Admits(member)
		require.ErrorIs(t, err, domain.ErrConflict, string(state))
		require.ErrorContains(t, err, "the goal is not running", string(state))
	}
}

func TestGoal_PlannedTasksPairEachKeyWithItsTaskInPlanOrder(t *testing.T) {
	goal := goalIn(t, domain.GoalStateRunning)

	planned := goal.PlannedTasks()

	require.Len(t, planned, 2)
	require.Equal(t, domain.PlanKey("api"), planned[0].Key)
	require.Equal(t, goalTaskIDs(t)[0], planned[0].ID)
	require.Equal(t, "Task api", planned[0].Title)
	require.Equal(t, domain.PlanKey("docs"), planned[1].Key)
	require.Equal(t, goalTaskIDs(t)[1], planned[1].ID)
}

func TestGoal_AGoalThatWasNotApprovedHasNoPlannedTasks(t *testing.T) {
	require.Empty(t, goalIn(t, domain.GoalStateProposed).PlannedTasks())
	require.Empty(t, goalIn(t, domain.GoalStatePlanning).PlannedTasks())
}
