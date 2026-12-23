package run_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

func (r *rig) moveTo(t *testing.T, persona domain.PersonaID, kind domain.RuntimeKind) {
	t.Helper()
	_, err := r.store.UpdatePersona(t.Context(), persona, func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		return p.SetRuntime(kind, r.env.Now())
	})
	require.NoError(t, err)
}

func TestWhileUnused_ARunHoldsTheCLIItStartedOnAlsoAfterItsPersonaMovedToAnother(t *testing.T) {
	r := newRig(t)
	r.moveTo(t, "erlich", domain.RuntimeCodex)
	view, _ := r.goLive(t, "erlich")
	r.moveTo(t, "erlich", domain.RuntimeClaude)

	require.Equal(t, []domain.PersonaID{"erlich"}, r.svc.LiveOn(domain.RuntimeCodex))
	require.Empty(t, r.svc.LiveOn(domain.RuntimeClaude))
	require.False(t, r.svc.WhileUnused(domain.RuntimeCodex, func() { t.Error("replaced Codex under a run") }))
	require.True(t, r.svc.WhileUnused(domain.RuntimeClaude, func() {}))

	require.NoError(t, r.svc.Stop(t.Context(), view.ID))
	require.Empty(t, r.svc.LiveOn(domain.RuntimeCodex))
	require.True(t, r.svc.WhileUnused(domain.RuntimeCodex, func() {}))
}

func TestWhileUnused_NobodyStartsOnTheHeldCLIAndTheOthersKeepEveryPlace(t *testing.T) {
	r := newRigWith(t, run.Settings{StartGap: time.Nanosecond, Live: func() domain.LiveSettings { return domain.LiveSettings{MaxLive: 1} }})
	r.moveTo(t, "gilfoyle", domain.RuntimeCodex)

	require.True(t, r.svc.WhileUnused(domain.RuntimeCodex, func() {
		require.Equal(t, []domain.RuntimeKind{domain.RuntimeCodex}, r.svc.Live().Updating)
		r.moveTo(t, "dinesh", domain.RuntimeCodex)
		for _, persona := range []string{"gilfoyle", "dinesh"} {
			_, err := r.startOwned(t.Context(), run.StartInput{PersonaID: persona, Prompt: "hello"})
			require.ErrorIs(t, err, run.ErrBeingUpdated)
			require.ErrorIs(t, err, run.ErrRunBusy, "every caller that waits for a place waits for this too")
			require.ErrorContains(t, err, "Codex is being updated")
			require.ErrorIs(t, r.svc.CanStart(domain.PersonaID(persona)), run.ErrBeingUpdated)
		}
		require.False(t, r.svc.WhileUnused(domain.RuntimeCodex, func() {}), "one update at a time")
		view, _ := r.goLive(t, "jared")
		require.NoError(t, r.svc.Stop(t.Context(), view.ID))
	}))

	require.Empty(t, r.svc.Live().Updating)
	r.goLive(t, "dinesh")
}

func TestWhileUnused_APersonaMovedToTheHeldCLIWhileItsStartWaitedDoesNotStart(t *testing.T) {
	r := newRigWith(t, run.Settings{StartGap: time.Hour})
	r.goLive(t, "jared")
	timers := r.env.timerCount()
	result := make(chan error, 1)
	go func() {
		_, err := r.startOwned(t.Context(), run.StartInput{PersonaID: "dinesh", Prompt: "hello"})
		result <- err
	}()
	eventually.Until(t, func() bool { return r.env.timerCount() > timers }, 5*time.Second, time.Millisecond)

	require.True(t, r.svc.WhileUnused(domain.RuntimeCodex, func() {
		r.moveTo(t, "dinesh", domain.RuntimeCodex)
		r.env.fire(timers)
		require.ErrorIs(t, <-result, run.ErrBeingUpdated)
	}))

	_, held, err := r.svc.LiveOf(t.Context(), "dinesh")
	require.NoError(t, err)
	require.False(t, held, "the refused start gave its place back")
}
