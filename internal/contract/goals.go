package contract

import (
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	goalOne = "9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a01"
	goalTwo = "9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a02"
)

func Goals(t *testing.T, newStore StoreFactory) {
	t.Helper()
	cases := map[string]func(*testing.T, StoreFactory){
		"a goal survives storage in every shape it can have":                             goalsRoundTrip,
		"saving a goal again keeps its place and shows its latest state":                 goalKeepsItsPlace,
		"a goal of an unknown project is not found and appends no events":                unknownProjectForGoal,
		"a task of an unknown goal is not found and appends no events":                   unknownGoalForTask,
		"updating a goal is one atomic step and a refusal changes nothing":               goalUpdateIsAtomic,
		"updates racing on one goal let exactly one win":                                 goalUpdatesDoNotRace,
		"the board lists the goals in the order they were saved, as of the last event":   boardHoldsGoals,
		"a task of a goal keeps its goal, dependencies, role, size, priority and report": goalTasksRoundTrip,
		"a standalone task keeps no goal fields":                                         standaloneTaskKeepsNoGoalFields,
		"a goal task keeps its kind and a code task keeps none":                          goalTaskKindsRoundTrip,
		"a goal whose plan names a kind and a role not yet proposable still loads":       goalWithUnproposablePlanLoads,
		"a published research task keeps its record and is saved with its event":         publishedTaskRoundTrip,
		"a published goal is shipped with no landing and keeps none":                     publishedGoalHasNoLanding,
		"a goal of a GitHub issue keeps the issue, and its event says it":                issueGoalRoundTrips,
		"goal history holds only that goal's events, after a cursor, up to a limit":      goalHistoryScopes,
		"a review receipt keeps its verdict, results, evidence and findings exactly":     reviewReceiptsRoundTrip,
		"a plain receipt keeps its stored form and id next to a review receipt":          plainReceiptsAreUntouched,
	}
	for name, run := range cases {
		t.Run(name, func(t *testing.T) { run(t, newStore) })
	}
}

func (w workFixture) plan(t *testing.T) domain.Plan {
	t.Helper()
	plan, err := domain.ParsePlan(domain.PlanInput{
		Rationale: "Endpoint first, then docs. Résumé: \"quoted\" <tag>",
		Items: []domain.PlanItemInput{
			{Key: "api", Kind: "code", Role: "builder", Size: "s", Contract: domain.ContractInput{Title: "Add /version", Objective: "Serve the version.", Criteria: []string{"GET /version returns 200."}, Scope: []string{"internal/api/**"}}, Review: domain.ReviewChoiceInput{Level: "full", Reason: "The test plan asks for the whole review."}},
			{Key: "docs", Role: "builder", Size: "M", DependsOn: []string{"api"}, Contract: domain.ContractInput{
				Title: "Document it", Objective: "One README line.\nSecond line.", Criteria: []string{"README mentions /version."}, Constraints: []string{"Keep it short."},
			}, Review: domain.ReviewChoiceInput{Level: "full", Reason: "The test plan asks for the whole review."}},
		},
	})
	require.NoError(t, err)
	return plan
}

func (w workFixture) goal(t *testing.T, id string) domain.Goal {
	t.Helper()
	goalID, err := domain.ParseGoalID(id)
	require.NoError(t, err)
	brief, err := domain.ParseBrief("Add a /version endpoint. Résumé: \"quoted\"\nWith a test.")
	require.NoError(t, err)
	root, err := domain.ParseGitHash(sampleCommit)
	require.NoError(t, err)
	goal, _ := domain.SubmitGoal(goalID, w.project.ID(), brief, []domain.RootCommit{{Root: w.project.Home().ID(), Commit: root}}, sampleAt)
	return goal
}

func (w workFixture) goalIn(t *testing.T, id string, state domain.GoalState) domain.Goal {
	t.Helper()
	goal := w.goal(t, id)
	step := func(next domain.Goal, _ []domain.Event, err error) {
		t.Helper()
		require.NoError(t, err)
		goal = next
	}
	switch state {
	case domain.GoalStatePlanning:
		return goal
	case domain.GoalStateCancelled:
		step(goal.Cancel(sampleAt))
		return goal
	}
	step(goal.Propose(w.plan(t), sampleAt))
	if state == domain.GoalStateProposed {
		return goal
	}
	step(goal.Approve([]domain.TaskID{taskOne, taskTwo}, sampleAt))
	if state == domain.GoalStateRunning {
		return goal
	}
	step(goal.Finish([]domain.GoalTaskOutcome{{State: domain.TaskStateDone}, {State: domain.TaskStateDone}}, sampleAt))
	if state == domain.GoalStateReadyToShip {
		return goal
	}
	landing, err := domain.ParseLanding(goal.Branch(), true, "https://github.com/o/r/pull/2", "https://github.com/o/r/compare/y")
	require.NoError(t, err)
	step(goal.Ship([]domain.RootLanding{{Root: "repo", Landing: landing}}, sampleAt))
	return goal
}

func (w workFixture) pullGoal(t *testing.T) domain.Goal {
	t.Helper()
	target, err := domain.ParsePullTarget("https://github.com/o/r/pull/3", "feature/version", w.project.Home().ID())
	require.NoError(t, err)
	goalID, err := domain.ParseGoalID(goalOne)
	require.NoError(t, err)
	brief, err := domain.ParseBrief("Fix the failing check.")
	require.NoError(t, err)
	root, err := domain.ParseGitHash(sampleCommit)
	require.NoError(t, err)
	goal, _, err := domain.SubmitGoalOnPullRequest(goalID, w.project.ID(), brief, []domain.RootCommit{{Root: w.project.Home().ID(), Commit: root}}, target, sampleAt, nil)
	require.NoError(t, err)
	return goal.WithCheckLogs("\nLog of the failed check \"test\": résumé <tag>\n\tat line 3\n")
}

func issueGoalRoundTrips(t *testing.T, newStore StoreFactory) {
	store := newStore(t)
	w := newWork(t)
	seedProject(t, store, w)
	goalID, err := domain.ParseGoalID(goalOne)
	require.NoError(t, err)
	brief, err := domain.ParseBrief("Login breaks")
	require.NoError(t, err)
	root, err := domain.ParseGitHash(sampleCommit)
	require.NoError(t, err)
	issue := domain.IssueRef{Repo: "Acme/Web", Number: 7}
	goal, events := domain.SubmitGoalFromIssue(goalID, w.project.ID(), brief, []domain.RootCommit{{Root: w.project.Home().ID(), Commit: root}}, issue, sampleAt, nil)

	require.NoError(t, store.SaveGoal(t.Context(), goal, events...))

	kept, err := store.GetGoal(t.Context(), goalID)
	require.NoError(t, err)
	require.Equal(t, issue, kept.Issue())
	history, err := store.GoalHistory(t.Context(), goalID, 0, 10)
	require.NoError(t, err)
	require.Len(t, history, 1)
	require.Equal(t, issue, history[0].Event.(domain.GoalSubmitted).Issue)
}

func (w workFixture) leftoverGoals(t *testing.T) []domain.Goal {
	t.Helper()
	sentBack, _, err := w.goalIn(t, goalOne, domain.GoalStateProposed).SendBack("split the docs from the code", sampleAt)
	require.NoError(t, err)
	failed, _, err := sentBack.PlanFailed("the host did not answer", sampleAt)
	require.NoError(t, err)
	cancelled, _, err := w.goalIn(t, goalOne, domain.GoalStateRunning).Cancel(sampleAt)
	require.NoError(t, err)
	answered, _, err := w.goal(t, goalOne).Reply("It lives in `internal/limit`. Résumé: \"quoted\" <tag>\n\n- one", sampleAt)
	require.NoError(t, err)
	planAsked, _, err := answered.Replan(sampleAt)
	require.NoError(t, err)
	proposedAfter, _, err := planAsked.Propose(w.plan(t), sampleAt)
	require.NoError(t, err)
	closed, _, err := answered.Cancel(sampleAt)
	require.NoError(t, err)
	return []domain.Goal{sentBack, failed, cancelled, answered, planAsked, proposedAfter, closed}
}

func (w workFixture) autoApprovalGoals(t *testing.T) []domain.Goal {
	t.Helper()
	proposed := w.goalIn(t, goalOne, domain.GoalStateProposed)
	qualifies := domain.AutoApproval(domain.AutoApprovalCase{Floor: domain.Cast(), Plan: proposed.Plan().Input(), Settings: domain.DefaultAutoApproval()})
	held, _, err := proposed.CheckAutoApproval(qualifies, sampleAt)
	require.NoError(t, err)
	refused, _, err := proposed.CheckAutoApproval(domain.AutoApproval(domain.AutoApprovalCase{Floor: domain.Cast(), Plan: proposed.Plan().Input(), Settings: domain.DefaultAutoApproval(), Replan: true}), sampleAt)
	require.NoError(t, err)
	stopped, _, err := held.StopHold(sampleAt)
	require.NoError(t, err)
	host, err := domain.ParseName("Erlich \"the host\"")
	require.NoError(t, err)
	approved, _, err := held.ApproveHeld([]domain.TaskID{taskOne, taskTwo}, host, sampleAt.Add(domain.DefaultAutoApproval().Hold()))
	require.NoError(t, err)
	return []domain.Goal{held, refused, stopped, approved}
}

func sampleAmendmentInput() domain.AmendmentInput {
	return domain.AmendmentInput{
		Reason: "The cache needs a warm-up. Résumé: \"quoted\" <tag>", Brief: "Add a /version endpoint and warm the cache.\nWith a test.",
		Add: []domain.PlanItemInput{{
			Key: "warm", Kind: "code", Role: "builder", Size: "S", DependsOn: []string{"api"},
			Contract: domain.ContractInput{Title: "Warm the cache", Objective: "Warm it at start.", Criteria: []string{"The first call is fast."}, Scope: []string{"internal/cache/**"}},
			Review:   domain.ReviewChoiceInput{Level: "light", Reason: "A small change."},
		}},
		Drop: []string{"docs"},
	}
}

func (w workFixture) amendmentGoals(t *testing.T) []domain.Goal {
	t.Helper()
	running := w.goalIn(t, goalOne, domain.GoalStateRunning)
	amendment, err := domain.ParseAmendment(running.Plan(), map[domain.PlanKey]domain.TaskState{"api": domain.TaskStateActive, "docs": domain.TaskStateReady}, sampleAmendmentInput())
	require.NoError(t, err)
	qualifies := domain.AmendmentApproval(amendment.Added(), domain.DefaultAutoApproval(), domain.Cast())
	held, _, err := running.ProposeAmendment(amendment, qualifies, sampleAt)
	require.NoError(t, err)
	waiting, _, err := running.ProposeAmendment(amendment, domain.AmendmentApproval(amendment.Added(), domain.AutoApprovalSettings{}, domain.Cast()), sampleAt)
	require.NoError(t, err)
	amended, _, err := waiting.ApproveAmendment([]domain.TaskID{taskThree}, sampleAt)
	require.NoError(t, err)
	return []domain.Goal{held, waiting, amended}
}

func (w workFixture) goalTask(t *testing.T, id, goal string, deps ...domain.TaskID) domain.Task {
	t.Helper()
	taskID, err := domain.ParseTaskID(id)
	require.NoError(t, err)
	goalID, err := domain.ParseGoalID(goal)
	require.NoError(t, err)
	contract, err := domain.ParseContract(domain.ContractInput{
		Title: "Add /version", Objective: "Serve the version. <tag>\nsecond line", Criteria: []string{"one", "two"}, Constraints: []string{"keep it small"}, Scope: []string{"internal/api/**"},
	})
	require.NoError(t, err)
	task, _, err := domain.CreateGoalTask(taskID, w.project.ID(), goalID, deps, domain.RoleBuilder, domain.KindCode, domain.SizeL, 2, contract, sampleAt)
	require.NoError(t, err)
	return task
}

func (w workFixture) verifiedGoalTask(t *testing.T, id, goal string, deps ...domain.TaskID) domain.Task {
	t.Helper()
	base, err := domain.ParseGitHash(sampleCommit)
	require.NoError(t, err)
	task, _, err := w.goalTask(t, id, goal, deps...).Start("erlich", sampleRunID, domain.NewPin([]domain.RootCommit{{Root: w.project.Home().ID(), Commit: base}}), sampleAt)
	require.NoError(t, err)
	task, _, err = task.Submit(sampleRunID, w.subject, []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "TestOne"}, {Criterion: "a2", Met: true, Evidence: "TestTwo"}}, sampleAt)
	require.NoError(t, err)
	task, _, err = task.Settle(w.profile, w.passingReceipts(t, task), sampleAt)
	require.NoError(t, err)
	require.Equal(t, domain.TaskStateVerified, task.State())
	return task
}

func seedGoal(t *testing.T, s Store, w workFixture, id string) domain.Goal {
	t.Helper()
	seedProject(t, s, w)
	goal := w.goal(t, id)
	require.NoError(t, s.SaveGoal(t.Context(), goal))
	return goal
}

func goalsRoundTrip(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	w := newWork(t)
	seedProject(t, s, w)
	shapes := append(w.leftoverGoals(t), w.autoApprovalGoals(t)...)
	shapes = append(shapes, w.pullGoal(t))
	shapes = append(shapes, w.amendmentGoals(t)...)
	for _, state := range []domain.GoalState{domain.GoalStatePlanning, domain.GoalStateProposed, domain.GoalStateRunning, domain.GoalStateReadyToShip, domain.GoalStateShipped, domain.GoalStateCancelled} {
		shapes = append(shapes, w.goalIn(t, goalOne, state))
	}
	for _, goal := range shapes {
		require.NoError(t, s.SaveGoal(t.Context(), goal))

		got, err := s.GetGoal(t.Context(), goal.ID())

		require.NoError(t, err, goal.State())
		require.Equal(t, goal, got, goal.State())
		require.Equal(t, goal.Plan().Items(), got.Plan().Items())
	}
	_, err := s.GetGoal(t.Context(), goalTwo)
	require.ErrorIs(t, err, domain.ErrNotFound)
}

func goalKeepsItsPlace(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	w := newWork(t)
	first := seedGoal(t, s, w, goalOne)
	second := w.goal(t, goalTwo)
	require.NoError(t, s.SaveGoal(t.Context(), second))
	proposed, _, err := first.Propose(w.plan(t), sampleAt)
	require.NoError(t, err)
	require.NoError(t, s.SaveGoal(t.Context(), proposed))

	board, err := s.Board(t.Context())

	require.NoError(t, err)
	require.Equal(t, []domain.Goal{proposed, second}, board.Goals)
}

func unknownProjectForGoal(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	w := newWork(t)
	goal, events := domain.SubmitGoal(w.goal(t, goalOne).ID(), w.project.ID(), w.goal(t, goalOne).Brief(), w.goal(t, goalOne).RootBases(), sampleAt)

	require.ErrorIs(t, s.SaveGoal(t.Context(), goal, events...), domain.ErrNotFound)

	_, err := s.GetGoal(t.Context(), goal.ID())
	require.ErrorIs(t, err, domain.ErrNotFound)
	logged, err := s.After(t.Context(), 0, 10)
	require.NoError(t, err)
	require.Empty(t, logged)
}

func unknownGoalForTask(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	w := newWork(t)
	seedProject(t, s, w)
	task, _, err := domain.CreateGoalTask(w.task(t, taskOne).ID(), w.project.ID(), w.goal(t, goalOne).ID(), nil, domain.RoleBuilder, domain.KindCode, domain.SizeS, 0, w.task(t, taskOne).Contract(), sampleAt)
	require.NoError(t, err)
	_, events, err := domain.CreateGoalTask(task.ID(), w.project.ID(), w.goal(t, goalOne).ID(), nil, domain.RoleBuilder, domain.KindCode, domain.SizeS, 0, task.Contract(), sampleAt)
	require.NoError(t, err)

	require.ErrorIs(t, s.SaveTask(t.Context(), task, events...), domain.ErrNotFound)

	_, err = s.GetTask(t.Context(), task.ID())
	require.ErrorIs(t, err, domain.ErrNotFound)
	logged, err := s.After(t.Context(), 0, 10)
	require.NoError(t, err)
	require.Empty(t, logged)
}

func goalUpdateIsAtomic(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	w := newWork(t)
	goal := seedGoal(t, s, w, goalOne)

	proposed, err := s.UpdateGoal(t.Context(), goal.ID(), func(current domain.Goal) (domain.Goal, []domain.Event, error) {
		return current.Propose(w.plan(t), sampleAt)
	})
	require.NoError(t, err)
	require.Equal(t, domain.GoalStateProposed, proposed.State())
	stored, err := s.GetGoal(t.Context(), goal.ID())
	require.NoError(t, err)
	require.Equal(t, proposed, stored)
	logged, err := s.After(t.Context(), 0, 10)
	require.NoError(t, err)
	require.Len(t, logged, 1)

	refused, err := s.UpdateGoal(t.Context(), goal.ID(), func(current domain.Goal) (domain.Goal, []domain.Event, error) {
		return current.Propose(w.plan(t), sampleAt)
	})
	require.ErrorIs(t, err, domain.ErrConflict)
	require.Equal(t, proposed, refused)
	stored, err = s.GetGoal(t.Context(), goal.ID())
	require.NoError(t, err)
	require.Equal(t, proposed, stored)
	logged, err = s.After(t.Context(), 0, 10)
	require.NoError(t, err)
	require.Len(t, logged, 1, "a refused update appends nothing")

	_, err = s.UpdateGoal(t.Context(), goalTwo, func(current domain.Goal) (domain.Goal, []domain.Event, error) {
		t.Fatal("the change must not run for an unknown goal")
		return current, nil, nil
	})
	require.ErrorIs(t, err, domain.ErrNotFound)
}

func goalUpdatesDoNotRace(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	w := newWork(t)
	goal := seedGoal(t, s, w, goalOne)
	const writers = 20
	var wg sync.WaitGroup
	results := make(chan error, writers)
	for range writers {
		wg.Go(func() {
			_, err := s.UpdateGoal(t.Context(), goal.ID(), func(current domain.Goal) (domain.Goal, []domain.Event, error) {
				time.Sleep(time.Millisecond)
				return current.Propose(w.plan(t), sampleAt)
			})
			results <- err
		})
	}
	wg.Wait()
	close(results)
	won, refused := 0, 0
	for err := range results {
		if err == nil {
			won++
		} else {
			require.ErrorIs(t, err, domain.ErrConflict)
			refused++
		}
	}

	require.Equal(t, 1, won)
	require.Equal(t, writers-1, refused)
	logged, err := s.After(t.Context(), 0, writers+5)
	require.NoError(t, err)
	require.Len(t, logged, 1)
}

func boardHoldsGoals(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	w := newWork(t)
	_, added := domain.AddProject(w.project.ID(), w.project.Name(), w.project.Home(), sampleAt)
	require.NoError(t, s.SaveProject(t.Context(), w.project, added...))
	first, firstEvents := domain.SubmitGoal(w.goal(t, goalOne).ID(), w.project.ID(), w.goal(t, goalOne).Brief(), w.goal(t, goalOne).RootBases(), sampleAt)
	second, secondEvents := domain.SubmitGoal(w.goal(t, goalTwo).ID(), w.project.ID(), w.goal(t, goalTwo).Brief(), w.goal(t, goalTwo).RootBases(), sampleAt)
	require.NoError(t, s.SaveGoal(t.Context(), first, firstEvents...))
	require.NoError(t, s.SaveGoal(t.Context(), second, secondEvents...))
	task := w.goalTask(t, taskOne, goalOne)
	require.NoError(t, s.SaveTask(t.Context(), task))

	board, err := s.Board(t.Context())

	require.NoError(t, err)
	require.Equal(t, []domain.Goal{first, second}, board.Goals)
	require.Equal(t, []domain.Task{task}, board.Tasks)
	require.EqualValues(t, 3, board.AsOf)
}

func goalTasksRoundTrip(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	w := newWork(t)
	seedGoal(t, s, w, goalOne)
	failedMerge, _, err := w.verifiedGoalTask(t, taskThree, goalOne).MergeFailed("conflict in <internal/api/server.go>\nsecond line", mustHash(t, sampleTree), sampleAt)
	require.NoError(t, err)
	merged, _, err := w.verifiedGoalTask(t, "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a04", goalOne, taskOne, taskTwo).Merged(sampleAt)
	require.NoError(t, err)
	integrateGate, err := domain.ParseGateID("integrate")
	require.NoError(t, err)
	stalled, _, err := w.verifiedGoalTask(t, "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a06", goalOne, taskOne, taskTwo).CheckStalled(integrateGate, "no jail on this machine", sampleAt)
	require.NoError(t, err)
	for _, task := range []domain.Task{
		w.goalTask(t, taskOne, goalOne),
		w.goalTask(t, taskTwo, goalOne, taskOne),
		w.verifiedGoalTask(t, "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a05", goalOne, taskOne, taskTwo),
		failedMerge,
		merged,
		stalled,
	} {
		require.NoError(t, s.SaveTask(t.Context(), task))

		got, err := s.GetTask(t.Context(), task.ID())

		require.NoError(t, err, task.State())
		require.Equal(t, task, got, task.State())
		require.Equal(t, goalOne, got.GoalID().String())
		require.Equal(t, task.Deps(), got.Deps())
		require.Equal(t, domain.SizeL, got.Size())
		require.Equal(t, 2, got.Priority())
		require.Equal(t, task.MergeReport(), got.MergeReport())
		require.Equal(t, task.Stalled(), got.Stalled())
	}
	require.Equal(t, "integrate", mustGetTask(t, s, "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a06").Stalled())
	got, err := s.GetTask(t.Context(), taskThree)
	require.NoError(t, err)
	require.Equal(t, "conflict in <internal/api/server.go>\nsecond line", got.MergeReport())
	require.Equal(t, sampleTree, got.Snapshot().Pin.Base("").String())
	require.Equal(t, []domain.TaskID{taskOne, taskTwo}, mustGetTask(t, s, "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a04").Deps())
}

func goalWithUnproposablePlanLoads(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	w := newWork(t)
	seedProject(t, s, w)
	snapshot := w.goalIn(t, goalOne, domain.GoalStateProposed).Snapshot()
	snapshot.Plan.Items[0].Kind, snapshot.Plan.Items[0].Role = "document", "architect"
	snapshot.Plan.Items[1].Kind, snapshot.Plan.Items[1].Role = "research", "researcher"
	goal, err := domain.RestoreGoal(snapshot)
	require.NoError(t, err)
	require.NoError(t, s.SaveGoal(t.Context(), goal))

	got, err := s.GetGoal(t.Context(), goal.ID())
	require.NoError(t, err)
	board, err := s.Board(t.Context())
	require.NoError(t, err)

	require.Equal(t, goal, got)
	require.Equal(t, []domain.Goal{goal}, board.Goals)
	require.Equal(t, []domain.TaskKind{domain.KindDocument, domain.KindResearch}, []domain.TaskKind{got.Plan().Items()[0].Kind(), got.Plan().Items()[1].Kind()})
}

func goalTaskKindsRoundTrip(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	w := newWork(t)
	seedGoal(t, s, w, goalOne)
	code := w.goalTask(t, taskOne, goalOne)
	document, documentEvents, err := domain.CreateGoalTask(mustTaskID(t, taskTwo), w.project.ID(), mustGoalID(t, goalOne), nil, domain.RoleArchitect, domain.KindDocument, domain.SizeS, 0, code.Contract(), sampleAt)
	require.NoError(t, err)
	research, researchEvents, err := domain.CreateGoalTask(mustTaskID(t, taskThree), w.project.ID(), mustGoalID(t, goalOne), nil, domain.RoleResearcher, domain.KindResearch, domain.SizeM, 0, code.Contract(), sampleAt)
	require.NoError(t, err)
	require.NoError(t, s.SaveTask(t.Context(), code))
	require.NoError(t, s.SaveTask(t.Context(), document, documentEvents...))
	require.NoError(t, s.SaveTask(t.Context(), research, researchEvents...))

	for _, c := range []struct {
		task domain.Task
		want domain.TaskKind
	}{{code, domain.KindCode}, {document, domain.KindDocument}, {research, domain.KindResearch}} {
		got := mustGetTask(t, s, c.task.ID().String())

		require.Equal(t, c.task, got, c.want)
		require.Equal(t, c.want, got.Kind())
		require.Equal(t, c.task.Snapshot(), got.Snapshot())
	}
	require.Empty(t, mustGetTask(t, s, taskOne).Snapshot().Kind)
	board, err := s.Board(t.Context())
	require.NoError(t, err)
	kinds := map[domain.TaskID]domain.TaskKind{}
	for _, task := range board.Tasks {
		kinds[task.ID()] = task.Kind()
	}
	require.Equal(t, map[domain.TaskID]domain.TaskKind{taskOne: domain.KindCode, taskTwo: domain.KindDocument, taskThree: domain.KindResearch}, kinds)
}

func mustTaskID(t *testing.T, s string) domain.TaskID {
	t.Helper()
	id, err := domain.ParseTaskID(s)
	require.NoError(t, err)
	return id
}

func mustGoalID(t *testing.T, s string) domain.GoalID {
	t.Helper()
	id, err := domain.ParseGoalID(s)
	require.NoError(t, err)
	return id
}

func mustHash(t *testing.T, s string) domain.GitHash {
	t.Helper()
	h, err := domain.ParseGitHash(s)
	require.NoError(t, err)
	return h
}

func mustGetTask(t *testing.T, s Store, id string) domain.Task {
	t.Helper()
	taskID, err := domain.ParseTaskID(id)
	require.NoError(t, err)
	task, err := s.GetTask(t.Context(), taskID)
	require.NoError(t, err)
	return task
}

func standaloneTaskKeepsNoGoalFields(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	w := newWork(t)
	seedProject(t, s, w)
	task := w.verifying(t, taskOne)
	require.NoError(t, s.SaveTask(t.Context(), task))

	got := mustGetTask(t, s, taskOne)

	require.Equal(t, task.Snapshot(), got.Snapshot())
	require.False(t, got.InGoal())
	require.Empty(t, got.Deps())
	require.Empty(t, got.Size())
	require.Zero(t, got.Snapshot().Priority)
	require.Empty(t, got.MergeReport())
	board, err := s.Board(t.Context())
	require.NoError(t, err)
	require.Empty(t, board.Goals)
}

func goalHistoryScopes(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	w := newWork(t)
	seedProject(t, s, w)
	one, created := domain.SubmitGoal(w.goal(t, goalOne).ID(), w.project.ID(), w.goal(t, goalOne).Brief(), w.goal(t, goalOne).RootBases(), sampleAt)
	two, createdTwo := domain.SubmitGoal(w.goal(t, goalTwo).ID(), w.project.ID(), w.goal(t, goalTwo).Brief(), w.goal(t, goalTwo).RootBases(), sampleAt)
	require.NoError(t, s.SaveGoal(t.Context(), one, created...))
	require.NoError(t, s.SaveGoal(t.Context(), two, createdTwo...))
	proposed, err := s.UpdateGoal(t.Context(), one.ID(), func(current domain.Goal) (domain.Goal, []domain.Event, error) {
		return current.Propose(w.plan(t), sampleAt)
	})
	require.NoError(t, err)
	require.Equal(t, domain.GoalStateProposed, proposed.State())

	all, err := s.GoalHistory(t.Context(), one.ID(), 0, 10)
	require.NoError(t, err)
	require.Len(t, all, 2)
	require.EqualValues(t, 1, all[0].Seq)
	require.EqualValues(t, 3, all[1].Seq)
	require.Equal(t, created[0], all[0].Event)
	require.Equal(t, "goal.plan_proposed", all[1].Event.EventName())
	later, err := s.GoalHistory(t.Context(), one.ID(), 1, 10)
	require.NoError(t, err)
	require.Len(t, later, 1)
	limited, err := s.GoalHistory(t.Context(), one.ID(), 0, 1)
	require.NoError(t, err)
	require.Len(t, limited, 1)
	none, err := s.GoalHistory(t.Context(), one.ID(), 0, 0)
	require.NoError(t, err)
	require.Empty(t, none)
	other, err := s.GoalHistory(t.Context(), two.ID(), 0, 10)
	require.NoError(t, err)
	require.Len(t, other, 1)
}

func reviewReceiptsOf(t *testing.T, w workFixture, task domain.Task) []domain.Receipt {
	t.Helper()
	categories := []string{"correctness", "tests", "scope", "conflicts"}
	var passing []domain.CategoryInput
	for _, name := range categories {
		passing = append(passing, domain.CategoryInput{Category: name, Result: "pass", Evidence: []domain.CitationInput{
			{Path: "internal/api/server.go", Line: 12, Quote: "return \"<v1>\"\n"}, {Path: "README.md", Line: 3, Quote: "Résumé"},
		}})
	}
	approved, err := domain.ParseVerdict(domain.VerdictInput{
		Verdict: "approved", Categories: passing,
		Findings: []domain.FindingInput{{Severity: "minor", Category: "scope", Path: "a.go", Line: 2, Text: "Nit.", Fix: ""}, {Severity: "minor", Category: "scope", Text: "no place"}},
	}, categories)
	require.NoError(t, err)
	changes, err := domain.ParseVerdict(domain.VerdictInput{
		Verdict:    "changes_requested",
		Categories: []domain.CategoryInput{{Category: "tests", Result: "fail", Evidence: []domain.CitationInput{{Path: "api_test.go", Line: 5, Quote: "no case for 0"}}}},
		Findings: []domain.FindingInput{
			{Severity: "blocker", Category: "correctness", Path: "internal/api/server.go", Line: 12, Text: "Off by one. \"quoted\"\nSecond line.", Fix: "Use <=."},
			{Severity: "minor", Category: "tests", Path: "api_test.go", Line: 5, Text: "Add the zero case."},
			{Severity: "major", Category: "scope", Text: "dropped, no path"},
		},
	}, categories)
	require.NoError(t, err)
	require.Equal(t, 1, changes.Dropped())
	gate := mustGateID(t, "review")
	var out []domain.Receipt
	for i, review := range []domain.Review{approved, changes.By("gilfoyle")} {
		receipt, err := domain.NewReviewReceipt(task.ID(), gate, w.subject, review, sampleAt, sampleAt.Add(time.Duration(i+1)*time.Second))
		require.NoError(t, err)
		out = append(out, receipt)
	}
	return out
}

func reviewReceiptsRoundTrip(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	w := newWork(t)
	seedGoal(t, s, w, goalOne)
	task := w.verifiedGoalTask(t, taskOne, goalOne)
	require.NoError(t, s.SaveTask(t.Context(), task))
	receipts := reviewReceiptsOf(t, w, task)
	for _, r := range receipts {
		require.NoError(t, s.SaveReceipt(t.Context(), r, r.Recorded()))
		require.NoError(t, s.SaveReceipt(t.Context(), r, r.Recorded()))
	}

	got, err := s.Receipts(t.Context(), task.ID())

	require.NoError(t, err)
	require.Equal(t, receipts, got)
	for i, r := range receipts {
		require.Equal(t, r.ID(), got[i].ID())
		require.Equal(t, r.Review().Summary(), got[i].Review().Summary())
		require.Equal(t, r.Review().Findings(), got[i].Review().Findings())
		require.Equal(t, r.Review().Results(), got[i].Review().Results())
		require.Equal(t, r.Review().Dropped(), got[i].Review().Dropped())
		require.Equal(t, r.Review().Reviewer(), got[i].Review().Reviewer())
		require.Equal(t, r.Verdict(), got[i].Verdict())
	}
	require.Equal(t, 1, got[1].Review().Dropped())
	logged, err := s.After(t.Context(), 0, 10)
	require.NoError(t, err)
	require.Len(t, logged, 2)
}

func plainReceiptsAreUntouched(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	w := newWork(t)
	seedGoal(t, s, w, goalOne)
	task := w.verifiedGoalTask(t, taskOne, goalOne)
	require.NoError(t, s.SaveTask(t.Context(), task))
	plain, err := domain.NewReceipt(task.ID(), mustGateID(t, "guard"), w.subject, domain.VerdictPass, []domain.Evidence{{Kind: domain.EvidenceChecklist, Ref: "blob-1", Summary: "212 passed"}}, sampleAt, sampleAt.Add(time.Second))
	require.NoError(t, err)
	reviews := reviewReceiptsOf(t, w, task)
	for _, r := range []domain.Receipt{plain, reviews[0], reviews[1]} {
		require.NoError(t, s.SaveReceipt(t.Context(), r))
	}

	got, err := s.Receipts(t.Context(), task.ID())

	require.NoError(t, err)
	require.Equal(t, []domain.Receipt{plain, reviews[0], reviews[1]}, got)
	require.Equal(t, plain.ID(), got[0].ID())
	require.Equal(t, domain.Review{}, got[0].Review())
	require.Equal(t, plain.Evidence(), got[0].Evidence())
}

func SampleGoal(t *testing.T) domain.Goal {
	t.Helper()
	return newWork(t).goalIn(t, goalOne, domain.GoalStateRunning)
}

type GoalWorkSet struct {
	Project domain.Project
	Goal    domain.Goal
	Task    domain.Task
	Receipt domain.Receipt
}

func SampleGoalWorkSet(t *testing.T) GoalWorkSet {
	t.Helper()
	w := newWork(t)
	task, _, err := w.verifiedGoalTask(t, taskOne, goalOne, taskTwo).MergeFailed("conflict in <internal/api/server.go>", mustHash(t, sampleTree), sampleAt)
	require.NoError(t, err)
	return GoalWorkSet{Project: w.project, Goal: w.goalIn(t, goalOne, domain.GoalStateRunning), Task: task, Receipt: reviewReceiptsOf(t, w, task)[1]}
}
