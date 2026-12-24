package thread_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/work"
)

func TestOwnerAsked_TrueOnlyWhileTheTurnStartedWithTheOwnersOwnMessage(t *testing.T) {
	r := newRig(t)
	const host = domain.PersonaID("erlich")
	chat := func(running bool) {
		r.runs.hold(host, run.LiveRun{RunView: run.RunView{ID: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", State: "live", TurnRunning: running}, Chat: true, TakesMessages: true})
	}
	send := func(text string) {
		_, err := r.svc.Send(t.Context(), host.String(), text)
		require.NoError(t, err)
	}
	offer := func() {
		_, delivered, err := r.svc.Offer(t.Context(), host, "Scheduled: from a file")
		require.NoError(t, err)
		require.True(t, delivered)
	}

	require.False(t, r.svc.OwnerAsked(host), "nothing is known before the owner writes")

	chat(false)
	send("make it weekly")
	require.True(t, r.svc.OwnerAsked(host))

	offer()
	require.False(t, r.svc.OwnerAsked(host), "a message the engine handed over is not the owner's")

	chat(true)
	send("and remove the other one")
	require.False(t, r.svc.OwnerAsked(host), "a message into the engine's turn does not make it the owner's")

	chat(false)
	send("yes, do it")
	require.True(t, r.svc.OwnerAsked(host))

	send(work.PromptMarker + " a brief the engine wrote")
	require.False(t, r.svc.OwnerAsked(host))
}
