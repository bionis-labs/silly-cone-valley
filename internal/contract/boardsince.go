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
