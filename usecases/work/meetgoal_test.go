package work_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/integrate"
)

type fakeGoals struct {
	met   integrate.Meeting
	asked int
	err   error
}

func (f *fakeGoals) Meet(_ context.Context, t domain.Task, delivered []domain.RootSubject) (integrate.Meeting, error) {
	f.asked++
	if f.err != nil {
		return integrate.Meeting{}, f.err
	}
	met := f.met
	if met.Delivered == nil {
		met.Delivered = delivered
	}
	if met.Pin.IsZero() {
		met.Pin = t.Pin()
	}
	return met, nil
}

var done = []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "x"}}

func TestSubmit_WorkThatConflictsWithTheGoalIsRefusedInTheRunAndCostsNothing(t *testing.T) {
	w := newThreeTasks(t)
	goals := &fakeGoals{met: integrate.Meeting{Report: "Conflicting files:\n- a.go"}}
	w.svc.WithGoals(goals)
	alpha := w.start(t, alphaUID, "dinesh")

	_, err := w.svc.Submit(t.Context(), alpha.Run(), done, domain.ReviewChoiceInput{}, domain.ConsultInput{})

	require.ErrorIs(t, err, domain.ErrConflict)
	require.ErrorContains(t, err, "- a.go")
	require.Equal(t, alpha, w.stored(t, alphaUID), "the run goes on with the task as it was")

	newest := alpha.Pin().WithBase("", hash(t, commitB))
	goals.met = integrate.Meeting{Pin: newest}
	_, err = w.svc.Submit(t.Context(), alpha.Run(), done, domain.ReviewChoiceInput{}, domain.ConsultInput{})
	w.svc.Wait()

	require.NoError(t, err)
	handedIn := w.stored(t, alphaUID)
	require.Equal(t, domain.TaskStateVerifying, handedIn.State())
	require.Equal(t, 1, handedIn.Attempts())
	require.Equal(t, newest, handedIn.Pin())
}

func TestSubmit_WorkTheGoalAlreadyHoldsIsNothingToHandIn(t *testing.T) {
	w := newThreeTasks(t)
	alpha := w.start(t, alphaUID, "dinesh")
	w.svc.WithGoals(&fakeGoals{met: integrate.Meeting{Delivered: []domain.RootSubject{{Root: w.project.Home().ID()}}}})

	_, err := w.svc.Submit(t.Context(), alpha.Run(), done, domain.ReviewChoiceInput{}, domain.ConsultInput{})

	require.ErrorIs(t, err, domain.ErrInvalid)
	require.ErrorContains(t, err, "the goal already holds every commit of your branch")
}

func TestSubmit_AFaultOfGitWhileTryingTheMergeDoesNotKeepTheWorkFromBeingHandedIn(t *testing.T) {
	w := newThreeTasks(t)
	w.svc.WithGoals(&fakeGoals{err: errors.New("git: index.lock exists")})
	alpha := w.start(t, alphaUID, "dinesh")

	_, err := w.svc.Submit(t.Context(), alpha.Run(), done, domain.ReviewChoiceInput{}, domain.ConsultInput{})
	w.svc.Wait()

	require.NoError(t, err)
	handedIn := w.stored(t, alphaUID)
	require.Equal(t, domain.TaskStateVerifying, handedIn.State())
	require.Equal(t, alpha.Pin(), handedIn.Pin())
}

func TestSubmit_ABranchTheGoalRefusesIsRefusedInTheRun(t *testing.T) {
	w := newThreeTasks(t)
	w.svc.WithGoals(&fakeGoals{err: fmt.Errorf("%w: the branch moved", domain.ErrConflict)})
	alpha := w.start(t, alphaUID, "dinesh")

	_, err := w.svc.Submit(t.Context(), alpha.Run(), done, domain.ReviewChoiceInput{}, domain.ConsultInput{})

	require.ErrorIs(t, err, domain.ErrConflict)
	require.Equal(t, alpha, w.stored(t, alphaUID))
}

func TestStart_ARestartIsToldToBringInTheNewestGoalFirst(t *testing.T) {
	w := newThreeTasks(t)
	alpha := w.start(t, alphaUID, "dinesh")
	require.NotContains(t, w.runs.started[0].Prompt, "newest state")
	released, _, err := alpha.Release(alpha.Run(), domain.ReleaseRunStopped, at)
	require.NoError(t, err)
	require.NoError(t, w.store.SaveTask(t.Context(), released))
	other := "d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4"
	w.source.pin = alpha.Pin().WithBase("", hash(t, other))
	w.source.missing = w.source.pin.Bases()

	again := w.start(t, alphaUID, "dinesh")

	require.Equal(t, hash(t, other), again.Pin().Base(""))
	require.Contains(t, w.runs.started[1].Prompt, "git merge "+other)
}
