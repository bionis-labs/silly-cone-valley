package e2e_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

type floor struct {
	*taskWorld
	goal  domain.GoalID
	tasks map[string]domain.TaskID
}

type floorTask struct {
	key  string
	deps []string
}

func newFloor(t *testing.T, tasks []floorTask, env ...string) *floor {
	t.Helper()
	f := &floor{taskWorld: newTaskWorldOn(t, true, env...), tasks: map[string]domain.TaskID{}}
	projectID, err := domain.ParseProjectID(f.project)
	require.NoError(t, err)
	project, err := f.store.GetProject(t.Context(), projectID)
	require.NoError(t, err)
	branch, _ := domain.ParseBranch("main")
	rootBase, err := f.b.Git.BaseCommit(t.Context(), project.Home().Repository(), branch)
	require.NoError(t, err)
	f.goal = domain.GoalID(newUUID(t))
	brief, _ := domain.ParseBrief("Do the floor work")
	submitted, events := domain.SubmitGoal(f.goal, projectID, brief, []domain.RootCommit{{Root: project.Home().ID(), Commit: rootBase}}, time.Now())
	require.NoError(t, f.store.SaveGoal(t.Context(), submitted, events...))
	var items []domain.PlanItemInput
	var ids []domain.TaskID
	for _, spec := range tasks {
		items = append(items, domain.PlanItemInput{
			Key: spec.key, Role: "builder", Size: "S", DependsOn: spec.deps,
			Contract: domain.ContractInput{Title: "Task " + spec.key, Objective: "commit " + spec.key + ".txt", Criteria: []string{"the file exists"}},
			Review:   domain.ReviewChoiceInput{Level: "full", Reason: "The test plan asks for the whole review."},
		})
		id := domain.TaskID(newUUID(t))
		f.tasks[spec.key] = id
		ids = append(ids, id)
	}
	plan, err := domain.ParsePlan(domain.PlanInput{Rationale: "floor", Items: items})
	require.NoError(t, err)
	_, err = f.store.UpdateGoal(t.Context(), f.goal, func(g domain.Goal) (domain.Goal, []domain.Event, error) {
		proposed, e1, err := g.Propose(plan, time.Now())
		if err != nil {
			return g, nil, err
		}
		approved, e2, err := proposed.Approve(ids, time.Now())
		return approved, append(e1, e2...), err
	})
	require.NoError(t, err)
	for i, spec := range tasks {
		var deps []domain.TaskID
		for _, d := range spec.deps {
			deps = append(deps, f.tasks[d])
		}
		contract, err := domain.ParseContract(items[i].Contract)
		require.NoError(t, err)
		created, events, err := domain.CreateGoalTask(ids[i], projectID, f.goal, deps, "", domain.KindCode, domain.SizeS, 0, contract, time.Now())
		require.NoError(t, err)
		require.NoError(t, f.store.SaveTask(t.Context(), created, events...))
	}
	return f
}

func newUUID(t *testing.T) string {
	t.Helper()
	return uuid.New().String()
}

func (f *floor) get(t *testing.T, key string) task.TaskView {
	t.Helper()
	view, err := f.b.Task.Get(context.Background(), f.tasks[key].String())
	require.NoError(t, err)
	return view
}

func (f *floor) awaitState(t *testing.T, key, state string) task.TaskView {
	t.Helper()
	eventually.Until(t, func() bool { return f.get(t, key).State == state }, time.Minute, 50*time.Millisecond, "task %s should be %s, it is %s", key, state, f.get(t, key).State)
	return f.get(t, key)
}

func (f *floor) awaitLive(t *testing.T, key string) task.TaskView {
	t.Helper()
	view := f.awaitState(t, key, "active")
	eventually.Until(t, func() bool {
		detail, err := f.b.Run.Detail(t.Context(), view.Run, 0, 1)
		return err == nil && detail.Run.State == "live"
	}, time.Minute, 50*time.Millisecond, "the run of %s goes live", key)
	return view
}

func (f *floor) deliver(t *testing.T, key, file string) task.TaskView {
	t.Helper()
	view := f.awaitLive(t, key)
	root := worktreeOfTask(t, f.store, f.tasks[key])
	writeFile(t, root, file, "done\n")
	shell(t, root, "git", "add", "-A")
	shell(t, root, "git", "commit", "--quiet", "-m", "work "+key)
	require.NoError(t, f.b.Run.Send(t.Context(), view.Run, submitMet))
	return view
}

type moment struct {
	seq   uint64
	name  string
	key   string
	extra string
}

func (f *floor) history(t *testing.T) []moment {
	t.Helper()
	keys := map[domain.TaskID]string{}
	for key, id := range f.tasks {
		keys[id] = key
	}
	entries, err := f.store.After(context.Background(), 0, 100000)
	require.NoError(t, err)
	var out []moment
	for _, e := range entries {
		id, ok := domain.TaskOf(e.Event)
		if !ok || keys[id] == "" {
			continue
		}
		m := moment{seq: e.Seq, name: e.Event.EventName(), key: keys[id]}
		if started, ok := e.Event.(domain.TaskStarted); ok {
			m.extra = started.PersonaID.String()
		}
		out = append(out, m)
	}
	return out
}

func first(moments []moment, name, key string) (moment, bool) {
	i := slices.IndexFunc(moments, func(m moment) bool { return m.name == name && m.key == key })
	if i < 0 {
		return moment{}, false
	}
	return moments[i], true
}

func count(moments []moment, name, key string) int {
	n := 0
	for _, m := range moments {
		if m.name == name && m.key == key {
			n++
		}
	}
	return n
}

func TestFloorWalk_ThreeIndependentTasksStartTogetherOnThreeBuildersAndTheFourthStartsOnlyOnceBothItsDependenciesAreMerged(t *testing.T) {
	t.Parallel()
	f := newFloor(t, []floorTask{{key: "a"}, {key: "b"}, {key: "c"}, {key: "d", deps: []string{"a", "b"}}})
	f.b.Schedule.Kick()

	a, b, c := f.awaitLive(t, "a"), f.awaitLive(t, "b"), f.awaitLive(t, "c")

	require.Len(t, map[string]bool{a.Persona: true, b.Persona: true, c.Persona: true}, 3, "three different builder personas")
	for _, persona := range []string{a.Persona, b.Persona, c.Persona} {
		require.Contains(t, []string{"dinesh", "bighead", "carla", "gabe", "gwart"}, persona)
	}
	require.Equal(t, "ready", f.get(t, "d").State)
	require.Equal(t, "waiting for Task a and 1 more", f.b.Schedule.Waiting(t.Context())[f.tasks["d"]])
	require.Equal(t, "ready", f.taskWorld.state(t).State, "the standalone task stays manual")

	f.deliver(t, "a", "a.txt")
	f.awaitState(t, "a", "done")
	eventually.Never(t, func() bool { return f.get(t, "d").State != "ready" }, 2*time.Second, 100*time.Millisecond, "one dependency merged is not enough")
	f.deliver(t, "b", "b.txt")
	f.awaitState(t, "b", "done")

	d := f.awaitLive(t, "d")
	require.Equal(t, b.Persona, d.Persona, "the persona of the last dependency, which is idle again")
	require.NotEqual(t, c.Persona, d.Persona)
	moments := f.history(t)
	started, _ := first(moments, "task.started", "d")
	for _, key := range []string{"a", "b"} {
		merged, ok := first(moments, "task.merged", key)
		require.True(t, ok)
		require.Less(t, merged.seq, started.seq, "%s was merged before d started", key)
	}
	root := worktreeOfTask(t, f.store, f.tasks["d"])
	require.Equal(t, "a.txt\nb.txt", strings.Join(strings.Fields(shell(t, root, "git", "ls-files", "*.txt")), "\n"), "d starts from a goal tip that holds the work of a and b")
	for _, key := range []string{"a", "b"} {
		merged := f.get(t, key)
		shell(t, root, "git", "merge-base", "--is-ancestor", merged.Commit, f.get(t, "d").Bases[0].Commit)
	}
	require.Equal(t, "ready", f.taskWorld.state(t).State)

	f.deliver(t, "c", "c.txt")
	f.deliver(t, "d", "d.txt")
	f.awaitState(t, "c", "done")
	f.awaitState(t, "d", "done")
	eventually.Until(t, func() bool {
		goal, err := f.store.GetGoal(t.Context(), f.goal)
		return err == nil && goal.State() == domain.GoalStateReadyToShip
	}, time.Minute, 50*time.Millisecond)
	final := f.history(t)
	for _, key := range []string{"a", "b", "c", "d"} {
		require.Equal(t, 1, count(final, "task.started", key), "%s started exactly once", key)
	}
}

func (f *floor) awaitSecondRun(t *testing.T, key, firstRun string) task.TaskView {
	t.Helper()
	eventually.Until(t, func() bool {
		view := f.get(t, key)
		return view.State == "active" && view.Run != "" && view.Run != firstRun
	}, time.Minute, 50*time.Millisecond, "task %s goes back to work in a new run on its own", key)
	return f.get(t, key)
}

func TestFloorWalk_ATaskSentBackByTheReviewerRestartsByItselfOnItsAuthor(t *testing.T) {
	t.Parallel()
	f := newFloor(t, []floorTask{{key: "x"}}, "SCV_FAKE_CLAUDE=reviewbug")
	f.b.Schedule.Kick()
	author := f.deliver(t, "x", "result.txt")

	again := f.awaitSecondRun(t, "x", author.Run)

	require.Equal(t, author.Persona, again.Persona)
	require.Equal(t, 2, again.Attempts)
	receipts, err := f.b.Task.Receipts(t.Context(), f.tasks["x"].String())
	require.NoError(t, err)
	require.True(t, slices.ContainsFunc(receipts, func(r task.ReceiptView) bool { return r.Gate == "review" && r.Verdict == "fail" }))
}

func TestFloorWalk_APausedLaneStartsNothingUntilItOpens(t *testing.T) {
	t.Parallel()
	f := newFloor(t, []floorTask{{key: "x"}, {key: "y"}})
	f.b.Run.HoldLane()

	f.b.Schedule.Kick()

	eventually.Never(t, func() bool { return f.get(t, "x").State != "ready" || f.get(t, "y").State != "ready" }, 2*time.Second, 100*time.Millisecond)
	waiting := f.b.Schedule.Waiting(t.Context())
	require.Equal(t, "the usage lane is paused", waiting[f.tasks["x"]])
	require.Equal(t, "the usage lane is paused", waiting[f.tasks["y"]])

	require.NoError(t, f.b.Run.ResumeLane(t.Context()))

	f.awaitLive(t, "x")
	f.awaitLive(t, "y")
	require.Empty(t, f.b.Schedule.Waiting(t.Context()))
}

func TestFloorWalk_ARestartedEngineStartsTheGoalTasksThatWereWaiting(t *testing.T) {
	t.Parallel()
	f := newFloor(t, []floorTask{{key: "x"}, {key: "y", deps: []string{"x"}}})
	require.Equal(t, "ready", f.get(t, "x").State)

	f.restart(t)

	f.awaitLive(t, "x")
	require.Equal(t, "ready", f.get(t, "y").State)
}

func TestFloorWalk_ATaskTheOwnerDefersAndThenTakesBackStartsWhenItIsReadyAgainWithoutAnyOtherEvent(t *testing.T) {
	t.Parallel()
	f := newFloor(t, []floorTask{{key: "x"}, {key: "y"}})
	_, err := f.b.Task.Defer(t.Context(), f.tasks["x"].String())
	require.NoError(t, err)

	f.awaitLive(t, "y")
	require.Equal(t, "deferred", f.get(t, "x").State)
	_, err = f.b.Task.Undefer(t.Context(), f.tasks["x"].String())
	require.NoError(t, err)

	f.awaitLive(t, "x")
}

func TestFloorWalk_ARunThatEndsWithoutHandingInPutsTheTaskBackAndTheSchedulerStartsItAgainOnceThePersonaIsFree(t *testing.T) {
	t.Parallel()
	f := newFloor(t, []floorTask{{key: "x"}})
	f.b.Schedule.Kick()
	first := f.awaitLive(t, "x")

	require.NoError(t, f.b.Run.Stop(t.Context(), first.Run))

	again := f.awaitSecondRun(t, "x", first.Run)
	require.Equal(t, 2, again.Attempts)
	require.Equal(t, 2, count(f.history(t), "task.started", "x"), "started once more, by one starter only")
}
