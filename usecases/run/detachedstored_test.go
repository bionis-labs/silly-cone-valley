package run_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

func TestDetached_TheStartedEventAndTheStoredRunSayTheRunIsDetachedAndAPlainRunIsNot(t *testing.T) {
	r := newRig(t)
	plain, _ := r.start(t, "dinesh", "hello")

	started, err := r.svc.StartIn(t.Context(), run.StartInRequest{RunID: r.env.NewID(), PersonaID: "laurie", Workspace: "/data/ws/research-1", Prompt: "question", Detached: true, Task: run.TaskRun{Tools: []string{}}})
	require.NoError(t, err)

	detachedEvents := eventsOf[domain.RunStarted](r.history(t, started.ID))
	plainEvents := eventsOf[domain.RunStarted](r.history(t, plain.ID))
	require.Len(t, detachedEvents, 1)
	require.True(t, detachedEvents[0].Detached)
	require.False(t, plainEvents[0].Detached)
	stored, err := r.store.GetRun(t.Context(), domain.RunID(started.ID))
	require.NoError(t, err)
	require.True(t, stored.Detached())
	require.True(t, r.view(t, started.ID).Detached)
	require.False(t, r.view(t, plain.ID).Detached)
}

func TestDetached_ARunInterruptedByARestartResumesInTheSessionItOpenedAndNeverBecomesThePersonasConversation(t *testing.T) {
	r := newRig(t)
	chat, _ := r.finishFirstTurn(t, "laurie")
	held := r.conversationOf(t, "laurie")
	require.NoError(t, r.svc.Stop(t.Context(), chat.ID))
	started, err := r.svc.StartIn(t.Context(), run.StartInRequest{RunID: r.env.NewID(), PersonaID: "laurie", Workspace: "/data/ws/research-1", Prompt: "question", Detached: true, Task: run.TaskRun{Tools: []string{}}})
	require.NoError(t, err)
	opened := r.rt.last()
	opened.emit(run.SessionStarted{SessionID: opened.spec.ID, Tools: []string{}, PermissionMode: "default"}, run.Context{Tokens: 1000})
	r.waitFor(t, started.ID, func(v run.RunView) bool { return v.State == "live" })
	require.NoError(t, r.svc.Drain(t.Context()))

	next := run.New(r.store, r.rt, r.ws, r.env).WithSettings(run.Settings{StartGap: time.Nanosecond})
	resumed, err := next.Resume(t.Context(), started.ID)

	require.NoError(t, err)
	require.Equal(t, "resuming", resumed.State)
	again := r.rt.last()
	require.True(t, again.spec.Resume, "it resumes the session the run opened")
	require.Equal(t, opened.spec.Session, again.spec.Session)
	require.NotEqual(t, held.String(), again.spec.Session)
	again.emit(run.SessionStarted{SessionID: again.spec.ID, Tools: []string{}, PermissionMode: "default"}, run.Context{Tokens: 1000}, run.TurnCompleted{TerminalReason: "completed"})
	eventually.Until(t, func() bool {
		desk, err := next.Snapshot(t.Context())
		require.NoError(t, err)
		for _, v := range desk.Runs {
			if v.ID == started.ID && v.State == "live" && !v.TurnRunning {
				return true
			}
		}
		return false
	}, 5*time.Second, 5*time.Millisecond)
	require.Equal(t, held, r.conversationOf(t, "laurie"), "a resumed detached run is still no one's conversation")
	t.Cleanup(func() { again.crash(0); next.Wait() })
}
