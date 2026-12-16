package run_test

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

func sendHome(t *testing.T, r *rig, id domain.PersonaID) {
	t.Helper()
	_, err := r.store.UpdatePersona(t.Context(), id, func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		gone, events := p.GoHome(time.Now())
		return gone, events, nil
	})
	require.NoError(t, err)
}

func requireNotOnTheFloor(t *testing.T, err error, name string) {
	t.Helper()
	require.ErrorIs(t, err, run.ErrPersonaChanged)
	require.ErrorIs(t, err, domain.ErrConflict)
	refused, ok := errors.AsType[*roster.RefusedError](err)
	require.True(t, ok, "the owner is told in a sentence")
	require.Equal(t, name+" is not on the floor. Hire them back first.", refused.Reason)
}

func TestResume_ARunOfAPersonaWhoWasSentHomeIsRefusedWithAPlainSentenceAndStaysInterrupted(t *testing.T) {
	r := newRig(t)
	interrupted := seededRun(t, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", "dinesh", goLiveMove, func(d domain.Run) (domain.Run, []domain.Event, error) {
		return d.Interrupted(domain.InterruptEngineRestart, time.Now())
	})
	require.NoError(t, r.store.SaveRun(t.Context(), interrupted))
	sendHome(t, r, "dinesh")

	_, err := r.svc.Resume(t.Context(), interrupted.ID().String())

	requireNotOnTheFloor(t, err, "Dinesh")
	stored, err := r.store.GetRun(t.Context(), interrupted.ID())
	require.NoError(t, err)
	require.Equal(t, domain.RunStateInterrupted, stored.State(), "nothing was saved as resuming")
}

func TestResume_APersonaHiredBackResumesTheRunTheyLeft(t *testing.T) {
	r := newRig(t)
	interrupted := seededRun(t, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", "dinesh", goLiveMove, func(d domain.Run) (domain.Run, []domain.Event, error) {
		return d.Interrupted(domain.InterruptEngineRestart, time.Now())
	})
	require.NoError(t, r.store.SaveRun(t.Context(), interrupted))
	sendHome(t, r, "dinesh")
	_, err := r.store.UpdatePersona(t.Context(), "dinesh", func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		back, events := p.Rehire(time.Now())
		return back, events, nil
	})
	require.NoError(t, err)

	view, err := r.svc.Resume(t.Context(), interrupted.ID().String())

	require.NoError(t, err)
	require.Equal(t, "resuming", view.State)
}

func TestStart_ARunForAPersonaWhoWasSentHomeNamesThemAndIsRefused(t *testing.T) {
	r := newRig(t)
	sendHome(t, r, "dinesh")

	_, err := r.startOwned(t.Context(), run.StartInput{PersonaID: "dinesh", Prompt: "hello"})

	requireNotOnTheFloor(t, err, "Dinesh")
}
