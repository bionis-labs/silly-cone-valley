package thread_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/thread"
	"github.com/bionis-labs/silly-cone-valley/usecases/work"
)

const (
	turnHost = domain.PersonaID("erlich")
	turnRun  = domain.RunID("bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb")
)

type turnRig struct {
	*rig
	t *testing.T
}

func newTurnRig(t *testing.T) turnRig {
	r := turnRig{rig: newRig(t), t: t}
	r.chat(false)
	return r
}

func (r turnRig) chat(running bool) {
	r.runs.hold(turnHost, run.LiveRun{RunView: run.RunView{ID: turnRun.String(), State: "live", TurnRunning: running}, Chat: true, TakesMessages: true})
}

func (r turnRig) types(text string) {
	_, err := r.svc.Send(r.t.Context(), turnHost.String(), text)
	require.NoError(r.t, err)
}

func (r turnRig) scheduled() {
	_, delivered, err := r.svc.Offer(r.t.Context(), turnHost, "Scheduled: from a file")
	require.NoError(r.t, err)
	require.True(r.t, delivered)
}

func (r turnRig) answered(run domain.RunID, owners bool) {
	_, err := r.svc.Answer(r.t.Context(), turnHost, run, "Answer to question 1", owners)
	require.NoError(r.t, err)
}

func (r turnRig) ends() {
	r.chat(false)
	r.svc.TurnEnded(turnRun)
}

func (r turnRig) owner() bool { return r.svc.OwnerAsked(turnHost) }

func TestOwnerAsked_TheOwnersMessageCountsAndTheEnginesDoesNot(t *testing.T) {
	r := newTurnRig(t)
	require.False(t, r.owner(), "nothing is known before the owner writes")

	r.types("make it weekly")
	require.True(t, r.owner())
	r.ends()

	r.scheduled()
	require.False(t, r.owner())
	r.ends()
	require.False(t, r.owner())

	r.types(work.PromptMarker + " a brief the engine wrote")
	require.False(t, r.owner())
}

func TestOwnerAsked_AMessageTypedDuringTheEnginesTurnCountsOnceTheirOwnTurnStarts(t *testing.T) {
	for name, running := range map[string]bool{"the turn has started": true, "the turn has not started yet": false} {
		t.Run(name, func(t *testing.T) {
			r := newTurnRig(t)
			r.scheduled()
			r.chat(running)

			r.types("and remove the other one")
			require.False(t, r.owner(), "the engine's turn does not become the owner's")

			r.ends()
			require.True(t, r.owner())
		})
	}
}

func TestOwnerAsked_TheOwnersRunSendCountsAsTheOwner(t *testing.T) {
	r := newTurnRig(t)

	require.NoError(t, r.svc.SendToRun(t.Context(), turnRun.String(), "yes, do it"))
	require.True(t, r.owner())
	r.ends()

	r.scheduled()
	r.chat(true)
	require.NoError(t, r.svc.SendToRun(t.Context(), turnRun.String(), "and this"))
	require.False(t, r.owner())
	r.ends()
	require.True(t, r.owner())
}

func TestOwnerAsked_TheOwnersAnswerCountsAtOnceInTheRunOrTheConversation(t *testing.T) {
	for name, into := range map[string]domain.RunID{"into the run": turnRun, "into the conversation": ""} {
		t.Run(name, func(t *testing.T) {
			r := newTurnRig(t)
			r.scheduled()
			r.chat(into != "")

			r.answered(into, true)

			require.True(t, r.owner())
		})
	}
}

func TestOwnerAsked_AColleaguesAnswerEndsTheOwnersWordForTheRestOfTheTurn(t *testing.T) {
	for name, into := range map[string]domain.RunID{"into the run": turnRun, "into the conversation": ""} {
		t.Run(name, func(t *testing.T) {
			r := newTurnRig(t)
			r.types("ask the PM")
			r.ends()

			r.answered(into, false)

			require.False(t, r.owner())
		})
	}

	r := newTurnRig(t)
	r.types("ask the PM")
	r.chat(true)
	r.answered(turnRun, false)
	require.False(t, r.owner())
}

func TestOwnerAsked_AColleaguesAnswerWaitsForAConversationThatIsBusy(t *testing.T) {
	r := newTurnRig(t)
	r.chat(true)

	_, err := r.svc.Answer(t.Context(), turnHost, "", "Answer to question 1", false)

	require.ErrorIs(t, err, domain.ErrConflict)
	require.Empty(t, r.queued(t, turnHost.String()), "a queued answer would later pass for the owner's")
}

func TestOwnerAsked_AfterARestartNothingCountsUntilTheOwnerWritesOrAnswers(t *testing.T) {
	r := newTurnRig(t)
	r.types("make it weekly")
	restarted := turnRig{rig: &rig{svc: thread.New(r.runs, r.store, r.clock), runs: r.runs, store: r.store, clock: r.clock}, t: t}
	restarted.chat(true)
	require.False(t, restarted.owner())

	restarted.answered(turnRun, true)

	require.True(t, restarted.owner(), "the way out the refusal names")
}
