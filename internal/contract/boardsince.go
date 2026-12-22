package contract

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type taskStep func(domain.Task, time.Time) (domain.Task, []domain.Event, error)

func edited(contract domain.Contract) taskStep {
	return func(t domain.Task, at time.Time) (domain.Task, []domain.Event, error) {
		return t.Edit(contract, "", at)
	}
}

var (
	madeReady  taskStep = func(t domain.Task, at time.Time) (domain.Task, []domain.Event, error) { return t.MakeReady(at) }
	deferred   taskStep = func(t domain.Task, at time.Time) (domain.Task, []domain.Event, error) { return t.Defer(at) }
	undeferred taskStep = func(t domain.Task, at time.Time) (domain.Task, []domain.Event, error) { return t.Undefer(at) }
	cancelled  taskStep = func(t domain.Task, at time.Time) (domain.Task, []domain.Event, error) { return t.Cancel(at) }
)

func stepsOfTask(n int, contract domain.Contract) []taskStep {
	switch n % 6 {
	case 0:
		return nil
	case 1:
		return []taskStep{madeReady}
	case 2:
		return []taskStep{madeReady, edited(contract)}
	case 3:
		return []taskStep{madeReady, deferred, undeferred}
	case 4:
		return []taskStep{madeReady, deferred, cancelled}
	default:
		return []taskStep{edited(contract), madeReady, edited(contract), edited(contract)}
	}
}

func boardStateTimes(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	w := newWork(t)
	seedProject(t, s, w)
	contract := w.task(t, taskOne).Contract()
	type fixtureTask struct {
		task  domain.Task
		steps []taskStep
	}
	var tasks []*fixtureTask
	for n := range 200 {
		id, err := domain.ParseTaskID(fmt.Sprintf("7a1c2b3a-1d4e-4f50-8a9b-%012x", 0x500+n))
		require.NoError(t, err)
		created, events := domain.CreateTask(id, w.project.ID(), contract, sampleAt.Add(time.Duration(n)*time.Minute+time.Duration(n)))
		require.NoError(t, s.SaveTask(t.Context(), created, events...))
		tasks = append(tasks, &fixtureTask{task: created, steps: stepsOfTask(n, contract)})
	}
	for round := 0; ; round++ {
		moved := false
		for n, f := range tasks {
			if round >= len(f.steps) {
				continue
			}
			moved = true
			at := sampleAt.Add(time.Duration(round+1)*time.Hour + time.Duration(n)*time.Second + time.Duration(round*n))
			next, events, err := f.steps[round](f.task, at)
			require.NoError(t, err)
			require.NoError(t, s.SaveTask(t.Context(), next, events...))
			f.task = next
		}
		if !moved {
			break
		}
	}

	board, err := s.Board(t.Context())
	require.NoError(t, err)
	require.Len(t, board.Tasks, 200)
	known := 0
	for _, task := range board.Tasks {
		history, err := s.TaskHistory(t.Context(), task.ID(), 0, 1000)
		require.NoError(t, err)
		events := make([]domain.Event, len(history))
		for i, entry := range history {
			events[i] = entry.Event
		}
		want, found := domain.StateSince(events)
		got, listed := board.StateSince[task.ID()]
		require.Equal(t, found, listed, "task %s", task.ID())
		if found {
			known++
			require.True(t, want.Equal(got), "task %s: the board says %s, its history says %s", task.ID(), got, want)
		}
	}
	require.Equal(t, 200, known)
}

type goalStep func(domain.Goal, time.Time) (domain.Goal, []domain.Event, error)

func goalJourneys(t *testing.T, w workFixture) [][]goalStep {
	t.Helper()
	addition, err := domain.ParseAmendment(w.plan(t), map[domain.PlanKey]domain.TaskState{"api": domain.TaskStateDone, "docs": domain.TaskStateDone}, domain.AmendmentInput{Reason: "One more.", Add: []domain.PlanItemInput{{
		Key: "more", Role: "builder", Size: "S", Contract: domain.ContractInput{Title: "More", Objective: "More of it.", Criteria: []string{"It is there."}},
		Review: domain.ReviewChoiceInput{Level: "full", Reason: "The whole review."},
	}}})
	require.NoError(t, err)
	moreTask, err := domain.ParseTaskID("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4aff")
	require.NoError(t, err)

	propose := goalStep(func(g domain.Goal, at time.Time) (domain.Goal, []domain.Event, error) {
		return g.Propose(w.plan(t), at)
	})
	approve := goalStep(func(g domain.Goal, at time.Time) (domain.Goal, []domain.Event, error) {
		return g.Approve([]domain.TaskID{taskOne, taskTwo}, at)
	})
	amend := goalStep(func(g domain.Goal, at time.Time) (domain.Goal, []domain.Event, error) {
		return g.Amend(addition, []domain.TaskID{moreTask}, at)
	})
	finish := goalStep(func(g domain.Goal, at time.Time) (domain.Goal, []domain.Event, error) {
		return g.Finish([]domain.GoalTaskOutcome{{State: domain.TaskStateDone}, {State: domain.TaskStateDone}}, at)
	})
	fail := goalStep(func(g domain.Goal, at time.Time) (domain.Goal, []domain.Event, error) {
		return g.PlanFailed("the host did not answer", at)
	})
	replan := goalStep(func(g domain.Goal, at time.Time) (domain.Goal, []domain.Event, error) { return g.Replan(at) })
	sendBack := goalStep(func(g domain.Goal, at time.Time) (domain.Goal, []domain.Event, error) {
		return g.SendBack("split it", at)
	})
	cancel := goalStep(func(g domain.Goal, at time.Time) (domain.Goal, []domain.Event, error) { return g.Cancel(at) })

	return [][]goalStep{
		{},
		{fail, replan},
		{propose},
		{propose, sendBack, fail},
		{propose, approve},
		{propose, approve, amend},
		{propose, approve, finish},
		{propose, approve, finish, amend},
		{cancel},
	}
}

func boardGoalStateTimes(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	w := newWork(t)
	seedProject(t, s, w)
	journeys := goalJourneys(t, w)
	for n, journey := range journeys {
		id := fmt.Sprintf("9c1c2b3a-1d4e-4f50-8a9b-%012x", 0x700+n)
		submitted := sampleAt.Add(time.Duration(n) * time.Minute)
		base := w.goal(t, id)
		goal, events := domain.SubmitGoal(base.ID(), w.project.ID(), base.Brief(), base.RootBases(), submitted)
		require.NoError(t, s.SaveGoal(t.Context(), goal, events...))
		for i, step := range journey {
			_, err := s.UpdateGoal(t.Context(), goal.ID(), func(current domain.Goal) (domain.Goal, []domain.Event, error) {
				return step(current, submitted.Add(time.Duration(i+1)*time.Hour+time.Duration(n)))
			})
			require.NoError(t, err, "journey %d step %d", n, i)
		}
	}

	board, err := s.Board(t.Context())
	require.NoError(t, err)
	require.Len(t, board.Goals, len(journeys))
	for _, goal := range board.Goals {
		history, err := s.GoalHistory(t.Context(), goal.ID(), 0, 100)
		require.NoError(t, err)
		var state domain.GoalState
		var want time.Time
		for _, entry := range history {
			if after, ok := domain.GoalStateAfter(entry.Event); ok && after != state {
				state, want = after, entry.Event.OccurredAt()
			}
		}
		require.Equal(t, goal.State(), state, "goal %s: its history ends in another state", goal.ID())
		got, listed := board.GoalSince[goal.ID()]
		require.True(t, listed, "goal %s", goal.ID())
		require.True(t, want.Equal(got), "goal %s: the board says %s, its history says %s", goal.ID(), got, want)
	}

	first := board.Goals[0].ID()
	delete(board.GoalSince, first)
	again, err := s.Board(t.Context())
	require.NoError(t, err)
	require.Contains(t, again.GoalSince, first, "the board is a copy")
}
