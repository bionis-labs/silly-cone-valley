package schedule_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/schedule"
)

func loadOf(t *testing.T, loads []domain.RoleLoad, role domain.Role) domain.RoleLoad {
	t.Helper()
	for _, l := range loads {
		if l.Role == role {
			return l
		}
	}
	return domain.RoleLoad{Role: role}
}

func TestLoads_CountsPeopleBusyAndQueuedTasksPerRole(t *testing.T) {
	s := snapshot(
		[]schedule.Persona{busy(builders("dinesh")[0]), builders("carla")[0], {ID: "erlich", Role: domain.RoleHost}},
		worked("dinesh", in(domain.TaskStateActive, ready("running"))), ready("a"), ready("b"), in(domain.TaskStateChangesRequested, ready("c")),
	)

	loads := schedule.Loads(s, schedule.Reasons(s, limits()))

	require.Equal(t, []domain.RoleLoad{{Role: domain.RoleBuilder, People: 2, Busy: 1, Waiting: 2}}, loads, "carla takes the first of the three ready tasks and two queue; the host takes no tasks")
}

func TestLoads_TasksOfEveryGoalQueueTogetherAndOnlyLiveWaitingTasksCount(t *testing.T) {
	other := ready("other")
	other.Goal = "goal-b"
	frozen := in(domain.TaskStateFrozen, ready("frozen"))
	deferred := in(domain.TaskStateDeferred, ready("deferred"))
	cancelled := in(domain.TaskStateCancelled, ready("cancelled"))
	stuck := ready("stuck")
	stuck.Blocker = "the builder reported a block"
	s := snapshot(
		[]schedule.Persona{busy(builders("dinesh")[0])},
		ready("a"), ready("b", "a"), other, frozen, deferred, cancelled, stuck,
	)
	s.Goals = append(s.Goals, schedule.Goal{ID: "goal-b", State: domain.GoalStateRunning, Tasks: []domain.TaskID{"other"}})

	load := loadOf(t, schedule.Loads(s, schedule.Reasons(s, limits())), domain.RoleBuilder)

	require.Equal(t, 3, load.Waiting, "a, b (behind a) and the other goal's task; frozen, deferred, cancelled and a task that needs the owner are not counted")
}

func TestLoads_ARoleWithNobodyButWaitingTasksIsListedAndARoleWithNothingToSayIsNot(t *testing.T) {
	qa := ready("qa-task")
	qa.Role = domain.RoleQA
	s := snapshot(builders("dinesh"), qa)

	loads := schedule.Loads(s, schedule.Reasons(s, limits()))

	require.Equal(t, []domain.RoleLoad{{Role: domain.RoleBuilder, People: 1}, {Role: domain.RoleQA, Waiting: 1}}, loads)
}

func TestLoad_AgreesWithTheSchedulerOnWhoIsBusyAndWhatQueuesAcrossGoals(t *testing.T) {
	r := newRig(t)
	r.runs.set(func(f *fakeRuns) {
		f.live = run.LiveView{Count: 1, Personas: []domain.PersonaID{"bighead"}}
	})
	_, err := r.store.UpdatePersonas(t.Context(), []domain.PersonaID{"dinesh"}, func(rows []domain.Persona) ([]domain.Persona, []domain.Event, error) {
		waiting, events := rows[0].WaitToGoHome(r.clock.Now())
		return []domain.Persona{waiting}, events, nil
	})
	require.NoError(t, err)
	r.activate(r.standaloneTask("by hand"), "carla")
	for _, title := range []string{"a1", "a2", "a3", "a4", "a5", "a6"} {
		r.goalTask(title)
	}
	r.goal = r.runningGoal(uid(601))
	for _, title := range []string{"b1", "b2", "b3", "b4", "b5", "b6"} {
		r.goalTask(title)
	}
	dropped := r.goalTask("dropped")
	r.update(dropped, func(task domain.Task) (domain.Task, []domain.Event, error) {
		return task.Cancel(r.clock.Now())
	})

	before := loadOf(t, r.svc.Load(t.Context()), domain.RoleBuilder)
	r.svc.Start()
	r.awaitStarted(before.People - before.Busy)
	r.idle()

	require.Greater(t, before.Busy, 2, "bighead in a run, carla at work and dinesh going home")
	require.Len(t, r.started(), before.People-before.Busy, "the scheduler starts a task on exactly the people the load calls idle")
	require.Equal(t, 12-len(r.started()), loadOf(t, r.svc.Load(t.Context()), domain.RoleBuilder).Waiting, "what did not start queues, the cancelled task is not counted")
}
