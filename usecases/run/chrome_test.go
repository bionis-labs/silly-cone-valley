package run_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

func chromeSettings(everyone bool) run.Settings {
	return run.Settings{StartGap: time.Nanosecond, Live: func() domain.LiveSettings { return domain.LiveSettings{Chrome: everyone} }}
}

func (r *rig) setChrome(t *testing.T, id domain.PersonaID, choice domain.ChromeChoice) {
	t.Helper()
	_, err := r.store.UpdatePersona(t.Context(), id, func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		return p.SetChrome(choice, r.env.Now())
	})
	require.NoError(t, err)
}

func requireChrome(t *testing.T, spec run.SessionSpec, allowed bool) {
	t.Helper()
	require.Equal(t, allowed, spec.Chrome)
	if allowed {
		require.Contains(t, spec.Prompt, "\n\n"+domain.ChromeGuidance(nil))
		return
	}
	require.NotContains(t, spec.Prompt, domain.ChromeGuidance(nil))
}

func TestStartIn_ARegularSessionUsesChromeWhenThePersonasValueOrTheSettingForEveryoneSaysSo(t *testing.T) {
	for _, c := range []struct {
		name     string
		choice   domain.ChromeChoice
		everyone bool
		allowed  bool
	}{
		{"default with the setting off", domain.ChromeDefault, false, false},
		{"default with the setting on", domain.ChromeDefault, true, true},
		{"on over off", domain.ChromeOn, false, true},
		{"off over on", domain.ChromeOff, true, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newRigWith(t, chromeSettings(c.everyone))
			r.setChrome(t, "erlich", c.choice)

			_, err := r.svc.StartIn(t.Context(), regularTaskRequest())

			require.NoError(t, err)
			requireChrome(t, r.rt.last().spec, c.allowed)
		})
	}
}

func TestStart_AConfinedRunNeverUsesChrome(t *testing.T) {
	r := newRigWith(t, chromeSettings(true))
	r.setChrome(t, "erlich", domain.ChromeOn)

	_, session := r.confined(t, "erlich", "plan it")

	requireChrome(t, session.spec, false)
}

func TestStartIn_APersonaOnCodexNeverUsesChromeAndKeepsItsValue(t *testing.T) {
	r := newRigWith(t, chromeSettings(true))
	r.setChrome(t, "erlich", domain.ChromeOn)
	_, err := r.store.UpdatePersona(t.Context(), "erlich", func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		return p.SetRuntime(domain.RuntimeCodex, r.env.Now())
	})
	require.NoError(t, err)

	_, err = r.svc.StartIn(t.Context(), regularTaskRequest())

	require.NoError(t, err)
	require.Equal(t, domain.RuntimeCodex, r.rt.last().spec.Kind)
	requireChrome(t, r.rt.last().spec, false)
	kept, err := r.store.Get(t.Context(), "erlich")
	require.NoError(t, err)
	require.Equal(t, domain.ChromeOn, kept.Chrome())
}

func TestResume_ASessionPicksUpTheChromeValueSetSinceItStarted(t *testing.T) {
	for _, c := range []struct {
		name          string
		before, after domain.ChromeChoice
		allowed       bool
	}{
		{"off to on", domain.ChromeOff, domain.ChromeOn, true},
		{"on to off", domain.ChromeOn, domain.ChromeOff, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newRigWith(t, chromeSettings(false))
			r.setChrome(t, "erlich", c.before)
			view, err := r.svc.StartIn(t.Context(), regularTaskRequest())
			require.NoError(t, err)
			started := r.rt.last()
			requireChrome(t, started.spec, !c.allowed)
			started.emit(run.SessionStarted{SessionID: started.spec.ID, Tools: []string{}, PermissionMode: "default"}, run.Context{Tokens: 1000})
			r.waitFor(t, view.ID, func(v run.RunView) bool { return v.State == "live" })
			require.NoError(t, r.svc.Drain(t.Context()))
			r.setChrome(t, "erlich", c.after)

			next := run.New(r.store, r.rt, r.ws, r.env).WithSettings(chromeSettings(false)).WithTaskRuns(regularTasks(view.ID))
			_, err = next.Resume(t.Context(), view.ID)
			require.NoError(t, err)
			again := r.rt.last()
			t.Cleanup(func() { again.crash(0); next.Wait() })

			require.True(t, again.spec.Resume)
			requireChrome(t, again.spec, c.allowed)
		})
	}
}

func regularTasks(runID string) *fakeTaskRuns {
	return &fakeTaskRuns{known: map[domain.RunID]run.TaskRun{domain.RunID(runID): {Regular: true}}}
}

func (r *rig) resumeThatWaits(t *testing.T, meanwhile func()) error {
	t.Helper()
	r.env.freeze()
	view, err := r.svc.StartIn(t.Context(), regularTaskRequest())
	require.NoError(t, err)
	started := r.rt.last()
	started.emit(run.SessionStarted{SessionID: started.spec.ID, Tools: []string{}, PermissionMode: "default"}, run.Context{Tokens: 1000})
	r.waitFor(t, view.ID, func(v run.RunView) bool { return v.State == "live" })
	started.crash(1)
	r.waitFor(t, view.ID, func(v run.RunView) bool { return v.State == "interrupted" })
	r.svc.WithTaskRuns(regularTasks(view.ID))
	timers := r.env.timerCount()
	resumed := make(chan error, 1)
	go func() {
		_, err := r.svc.Resume(context.Background(), view.ID)
		resumed <- err
	}()
	eventually.Until(t, func() bool { return r.env.timerCount() > timers }, 5*time.Second, 5*time.Millisecond)
	meanwhile()
	r.env.fire(timers)
	select {
	case err := <-resumed:
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("the resume did not finish")
		return nil
	}
}

func staggered() run.Settings {
	settings := chromeSettings(false)
	settings.StartGap = time.Minute
	return settings
}

func TestResume_ChromeTurnedOffWhileTheStartWaitsItsTurnStaysOff(t *testing.T) {
	r := newRigWith(t, staggered())
	r.setChrome(t, "erlich", domain.ChromeOn)

	err := r.resumeThatWaits(t, func() { r.setChrome(t, "erlich", domain.ChromeOff) })

	require.NoError(t, err)
	require.True(t, r.rt.last().spec.Resume)
	requireChrome(t, r.rt.last().spec, false)
}

func TestResume_APersonaSentHomeWhileTheStartWaitsItsTurnIsNotResumed(t *testing.T) {
	r := newRigWith(t, staggered())

	err := r.resumeThatWaits(t, func() {
		_, err := r.store.UpdatePersona(t.Context(), "erlich", func(p domain.Persona) (domain.Persona, []domain.Event, error) {
			next, events := p.GoHome(r.env.Now())
			return next, events, nil
		})
		require.NoError(t, err)
	})

	require.Error(t, err)
	require.False(t, r.rt.last().spec.Resume, "no session was started again")
}

func TestStartIn_ChromeGuidanceFollowsTheRunsGateway(t *testing.T) {
	gateway := []string{domain.GatewayToolPrefix + "owner_share"}
	r := newRigWith(t, chromeSettings(true))
	req := regularTaskRequest()
	req.Task.Gateway = gateway

	_, err := r.svc.StartIn(t.Context(), req)

	require.NoError(t, err)
	require.Contains(t, r.rt.last().spec.Prompt, "\n\n"+domain.ChromeGuidance(gateway))
}
