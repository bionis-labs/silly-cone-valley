package e2e_test

import (
	"encoding/json/v2"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"
)

type sentMessage struct {
	Result struct {
		RunID  string `json:"run_id"`
		Queued bool   `json:"queued"`
	} `json:"result"`
}

func (e *engine) message(persona, text string) sentMessage {
	e.t.Helper()
	payload, err := json.Marshal(map[string]string{"persona_id": persona, "text": text})
	require.NoError(e.t, err)
	var out sentMessage
	require.NoError(e.t, json.Unmarshal(e.ok("thread.send", string(payload)), &out))
	return out
}

func (e *engine) startRun(persona, prompt string) string {
	e.t.Helper()
	sent := e.message(persona, prompt)
	require.NotEmpty(e.t, sent.Result.RunID, "the message started the conversation of %s", persona)
	return sent.Result.RunID
}

func (e *engine) queuedFor(persona string) {
	e.t.Helper()
	sent := e.message(persona, "hello")
	require.True(e.t, sent.Result.Queued, "no run could start, so the message waits")
	require.Empty(e.t, sent.Result.RunID)
}

func (e *engine) say(id, text string) {
	e.t.Helper()
	payload, err := json.Marshal(map[string]string{"run_id": id, "text": text})
	require.NoError(e.t, err)
	e.ok("run.send", string(payload))
}

const askToRemove = `fake:regular ask Bash {"command":"rm -rf ../build"}`

func (e *engine) openCard(id string) approval {
	e.t.Helper()
	var card approval
	e.await("an approval card opens", func() bool {
		r := e.runOf(id)
		if len(r.Approvals) != 1 {
			return false
		}
		card = r.Approvals[0]
		return true
	})
	return card
}

func (e *engine) decide(card approval, decision string) {
	e.t.Helper()
	e.ok("approval.decide", `{"approval_id":"`+card.ID+`","decision":"`+decision+`","note":"from the walk"}`)
}

func (e *engine) turnsReach(id string, n int) {
	e.t.Helper()
	e.await("the run finishes another turn", func() bool { return e.turns(id) >= n })
}

func TestWalk_ASessionFromTheFirstMessageThroughAnApprovalAnInterruptAndTwoRestarts(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("builds and runs the engine")
	}
	root, home := newRoot(t)
	e := startEngine(t, root, home)

	id := e.startRun("erlich", "hello")
	e.await("the run goes live", func() bool { return e.runOf(id).State == "live" })
	e.turnsReach(id, 1)

	e.say(id, askToRemove)
	card := e.openCard(id)
	require.Equal(t, "Bash", card.Tool)
	require.Contains(t, card.Input, "rm -rf ../build")
	require.NotEmpty(t, card.Hash)
	require.True(t, e.runOf(id).Waiting)
	e.decide(card, "allow")
	e.turnsReach(id, 2)

	e.say(id, askToRemove)
	e.decide(e.openCard(id), "deny")
	e.turnsReach(id, 3)
	require.Contains(t, e.eventTypes(id), "approval.decided ")

	e.say(id, "fake:interrupt go")
	e.await("the turn is past the fake CLI's early window", func() bool { return slices.Contains(e.replies(id), "past the init window, waiting for an interrupt") })
	require.JSONEq(t, `{"accepted":true,"result":{"cancelled":true,"escalated":false}}`, string(e.ok("run.interrupt", `{"run_id":"`+id+`"}`)))
	e.await("the interrupted turn ends", func() bool { return e.turns(id) >= 4 })
	require.Equal(t, "live", e.runOf(id).State)

	e.say(id, askToRemove)
	e.openCard(id)
	require.NoError(t, e.terminate())

	e = startEngine(t, root, home)
	require.Equal(t, "hibernated", e.runOf(id).State)
	require.Empty(t, e.runOf(id).Approvals)
	require.Contains(t, e.eventTypes(id), "approval.expired drained")
	before := e.turns(id)
	e.ok("run.resume", `{"run_id":"`+id+`"}`)
	e.await("the resumed run goes live", func() bool { return e.runOf(id).State == "live" })
	e.turnsReach(id, before+1)

	e.say(id, askToRemove)
	e.openCard(id)
	e.crash()

	e = startEngine(t, root, home)
	require.Equal(t, "interrupted", e.runOf(id).State)
	require.Empty(t, e.runOf(id).Approvals)
	types := e.eventTypes(id)
	require.Contains(t, types, "run.interrupted engine_restart")
	require.Contains(t, types, "approval.expired engine_restart")
	before = e.turns(id)
	e.ok("run.resume", `{"run_id":"`+id+`"}`)
	e.await("the run goes live again", func() bool { return e.runOf(id).State == "live" })
	e.turnsReach(id, before+1)

	e.ok("run.stop", `{"run_id":"`+id+`"}`)
	require.Equal(t, "ended", e.runOf(id).State)
	require.NoError(t, e.terminate())
}

func TestWalk_RefusalsOnTheBuiltEngineCarryTheirCodes(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("builds and runs the engine")
	}
	root, home := newRoot(t)
	e := startEngine(t, root, home)
	id := e.startRun("erlich", "hello")

	status, body := e.command("run.resume", `{"run_id":"`+id+`"}`)

	require.Equal(t, 409, status)
	require.Contains(t, string(body), `"code":"run_busy"`)
	require.NoError(t, e.terminate())
}
