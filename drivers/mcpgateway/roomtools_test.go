package mcpgateway_test

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/mcpgateway"
	"github.com/bionis-labs/silly-cone-valley/usecases/room"
)

var _ room.Toolbox = (*mcpgateway.Toolbox)(nil)

type stubRoom struct {
	mu        sync.Mutex
	runs      []domain.RunID
	said      []room.SayInput
	moderated []room.ModerateInput
	failure   error
}

func (a *stubRoom) Say(_ context.Context, id domain.RunID, in room.SayInput) (room.Ack, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.runs = append(a.runs, id)
	if a.failure != nil {
		return room.Ack{}, a.failure
	}
	a.said = append(a.said, in)
	return room.Ack{Turn: 1, Note: "Recorded as turn 1."}, nil
}

func (a *stubRoom) Moderate(_ context.Context, id domain.RunID, in room.ModerateInput) (room.Ack, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.runs = append(a.runs, id)
	if a.failure != nil {
		return room.Ack{}, a.failure
	}
	a.moderated = append(a.moderated, in)
	return room.Ack{Turn: 3, Note: "Recorded as turn 3."}, nil
}

func TestRoomTools_APartyTurnGetsExactlyRoomSayAndAModeratorTurnExactlyRoomModerate(t *testing.T) {
	box, client, _ := toolboxRig(t)
	agent := &stubRoom{}

	party, err := box.OpenRoomTurn(t.Context(), "run-1", room.ToolSay, agent, true)
	require.NoError(t, err)
	host, err := box.OpenRoomTurn(t.Context(), "run-2", room.ToolModerate, agent, false)
	require.NoError(t, err)

	require.Equal(t, []string{"room_say"}, toolNames(t, client, tokenOf(t, party)))
	require.Equal(t, []string{"room_moderate"}, toolNames(t, client, tokenOf(t, host)))
}

func TestRoomTools_ATurnCannotCallTheOtherRoomToolOrAnyWorkReviewOrHostTool(t *testing.T) {
	box, client, _ := toolboxRig(t)
	agent := &stubRoom{}
	party, _ := box.OpenRoomTurn(t.Context(), "run-1", room.ToolSay, agent, true)
	host, _ := box.OpenRoomTurn(t.Context(), "run-2", room.ToolModerate, agent, false)

	for _, tool := range []string{"room_moderate", "work_submit", "work_block", "work_note", "review_verdict", "plan_propose", "web_fetch"} {
		_, body := call(client, tokenOf(t, party), tool, `{"action":"summary","text":"x","reason":"x","checklist":[]}`)
		require.Contains(t, body["error"].(map[string]any)["message"], "unknown tool", tool)
	}
	_, body := call(client, tokenOf(t, host), "room_say", `{"stance":"propose","text":"x"}`)
	require.Contains(t, body["error"].(map[string]any)["message"], "unknown tool")
	require.Empty(t, agent.runs)
}

func TestRoomTools_TheRunTokenIsTheIdentityAndTheArgumentsReachTheAgent(t *testing.T) {
	box, client, _ := toolboxRig(t)
	agent := &stubRoom{}
	party, _ := box.OpenRoomTurn(t.Context(), "run-7", room.ToolSay, agent, true)
	host, _ := box.OpenRoomTurn(t.Context(), "run-8", room.ToolModerate, agent, false)

	_, said := call(client, tokenOf(t, party), "room_say", `{"stance":"object","text":"No.","refs":["a.go:3"]}`)
	_, moderated := call(client, tokenOf(t, host), "room_moderate", `{"action":"propose","decision":"Use it.","rationale":"Turn 1."}`)

	text, isError := resultText(t, said)
	require.False(t, isError)
	require.Equal(t, "Recorded as turn 1.", text)
	_, isError = resultText(t, moderated)
	require.False(t, isError)
	require.Equal(t, []domain.RunID{"run-7", "run-8"}, agent.runs)
	require.Equal(t, []room.SayInput{{Stance: "object", Text: "No.", Refs: []string{"a.go:3"}}}, agent.said)
	require.Equal(t, []room.ModerateInput{{Action: "propose", Decision: "Use it.", Rationale: "Turn 1."}}, agent.moderated)
}

func TestRoomTools_AnErrorOfTheRoomIsAToolResultTheModelCanActOn(t *testing.T) {
	for name, failure := range map[string]error{
		"invalid":  fmt.Errorf("%w: text has 151 words and the limit is 150", domain.ErrInvalid),
		"conflict": fmt.Errorf("%w: your turn already has its statement", domain.ErrConflict),
		"missing":  fmt.Errorf("%w: run run-1 is not taking a turn", domain.ErrNotFound),
	} {
		t.Run(name, func(t *testing.T) {
			box, client, _ := toolboxRig(t)
			agent := &stubRoom{failure: failure}
			access, _ := box.OpenRoomTurn(t.Context(), "run-1", room.ToolSay, agent, true)

			status, body := call(client, tokenOf(t, access), "room_say", `{"stance":"propose","text":"x"}`)

			require.Equal(t, 200, status)
			text, isError := resultText(t, body)
			require.True(t, isError)
			require.Contains(t, text, failure.Error())
		})
	}
}

func TestRoomTools_AnUnexpectedFailureIsNotShownToTheModel(t *testing.T) {
	box, client, _ := toolboxRig(t)
	agent := &stubRoom{failure: fmt.Errorf("disk is on fire")}
	access, _ := box.OpenRoomTurn(t.Context(), "run-1", room.ToolSay, agent, true)

	_, body := call(client, tokenOf(t, access), "room_say", `{"stance":"propose","text":"x"}`)

	require.NotContains(t, fmt.Sprint(body), "disk is on fire")
	require.Contains(t, body["error"].(map[string]any)["message"], "the tool failed")
}

func TestRoomTools_TheSchemasAreClosedAndAnUnknownMemberIsRefusedBeforeTheAgentSeesIt(t *testing.T) {
	box, client, _ := toolboxRig(t)
	agent := &stubRoom{}
	party, _ := box.OpenRoomTurn(t.Context(), "run-1", room.ToolSay, agent, true)
	host, _ := box.OpenRoomTurn(t.Context(), "run-2", room.ToolModerate, agent, false)

	for _, access := range []string{tokenOf(t, party), tokenOf(t, host)} {
		_, body := client.post(access, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
		tool := body["result"].(map[string]any)["tools"].([]any)[0].(map[string]any)
		schema := tool["inputSchema"].(map[string]any)
		require.Equal(t, false, schema["additionalProperties"], tool["name"])
	}
	_, body := call(client, tokenOf(t, party), "room_say", `{"stance":"propose","text":"x","speaker":"gilfoyle"}`)
	_, isError := resultText(t, body)
	require.True(t, isError)
	require.Empty(t, agent.runs)
	_, body = call(client, tokenOf(t, host), "room_moderate", `{"action":"summary","text":"x","persona":"erlich"}`)
	_, isError = resultText(t, body)
	require.True(t, isError)
	require.Empty(t, agent.runs)
}

func TestRoomTools_ARevokedTokenCallsNothingAndAnUnknownToolIsRefused(t *testing.T) {
	box, client, _ := toolboxRig(t)
	agent := &stubRoom{}
	access, _ := box.OpenRoomTurn(t.Context(), "run-1", room.ToolSay, agent, true)
	token := tokenOf(t, access)
	box.Close("run-1")

	status, _ := call(client, token, "room_say", `{"stance":"propose","text":"x"}`)

	require.Equal(t, 401, status)
	_, err := box.OpenRoomTurn(t.Context(), "run-2", "room_wander", agent, false)
	require.Error(t, err)
	_, err = box.OpenRoomTurn(t.Context(), "run-3", room.ToolSay, nil, true)
	require.Error(t, err)
}
