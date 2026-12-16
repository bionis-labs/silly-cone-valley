package mcpgateway_test

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type readCall struct {
	run    domain.RunID
	id     string
	offset int
}

type inputStub struct {
	inputMu  sync.Mutex
	inputs   bool
	hasErr   error
	readText string
	readErr  error
	reads    []readCall
}

func (a *inputStub) HasInputs(context.Context, domain.RunID) (bool, error) {
	a.inputMu.Lock()
	defer a.inputMu.Unlock()
	return a.inputs, a.hasErr
}

func (a *inputStub) ReadRecord(_ context.Context, run domain.RunID, id string, offset int) (string, error) {
	a.inputMu.Lock()
	defer a.inputMu.Unlock()
	a.reads = append(a.reads, readCall{run, id, offset})
	return a.readText, a.readErr
}

func TestRecordsRead_ACodeRunWithInputsGetsTheToolBesideItsThreeAndARunWithoutInputsDoesNot(t *testing.T) {
	box, client, agent := toolboxRig(t)
	plain, err := box.Open(t.Context(), "run-1", agent)
	require.NoError(t, err)
	agent.inputs = true
	reading, err := box.Open(t.Context(), "run-2", agent)
	require.NoError(t, err)

	require.Equal(t, []string{"work_block", "work_note", "work_submit"}, toolNames(t, client, tokenOf(t, plain)))
	require.Equal(t, []string{"records_read", "work_block", "work_note", "work_submit"}, toolNames(t, client, tokenOf(t, reading)))
	require.Contains(t, toolNames(t, client, tokenOf(t, reading)), strings.TrimPrefix(domain.RecordsReadTool, domain.GatewayToolPrefix), "the name the run history is read by is the name the gateway serves")
}

func TestRecordsRead_AResearchRunWithInputsGetsTheToolAndNoOtherChange(t *testing.T) {
	box, client, agent := researchRig(t)
	plain, err := box.OpenResearch(t.Context(), "run-1", agent)
	require.NoError(t, err)
	agent.inputs = true
	reading, err := box.OpenResearch(t.Context(), "run-2", agent)
	require.NoError(t, err)

	require.Equal(t, []string{"research_submit", "web_fetch", "work_block", "work_note"}, toolNames(t, client, tokenOf(t, plain)))
	require.Equal(t, []string{"records_read", "research_submit", "web_fetch", "work_block", "work_note"}, toolNames(t, client, tokenOf(t, reading)))
}

func TestRecordsRead_ARunThatCannotBeAskedWhetherItHasInputsIsNotOpened(t *testing.T) {
	box, _, agent := toolboxRig(t)
	agent.hasErr = errors.New("the board is gone")

	_, err := box.Open(t.Context(), "run-1", agent)

	require.ErrorContains(t, err, "the board is gone")
	research, _, researcher := researchRig(t)
	researcher.hasErr = errors.New("the board is gone")
	_, err = research.OpenResearch(t.Context(), "run-1", researcher)
	require.ErrorContains(t, err, "the board is gone")
}

func TestRecordsRead_PassesTheRunTheIDAndTheOffsetAndReturnsTheTextAsItCame(t *testing.T) {
	box, client, agent := toolboxRig(t)
	agent.inputs = true
	agent.readText = "Research record x\n===== RECORD m BEGIN =====\ntext\n===== RECORD m END =====\nnext: none"
	access, err := box.Open(t.Context(), "run-1", agent)
	require.NoError(t, err)

	_, withOffset := call(client, tokenOf(t, access), "records_read", `{"id":"research/2026-11-28-a","offset":4000}`)
	_, withoutOffset := call(client, tokenOf(t, access), "records_read", `{"id":"research/2026-11-28-a"}`)

	text, isError := resultText(t, withOffset)
	require.False(t, isError)
	require.Equal(t, agent.readText, text)
	_, isError = resultText(t, withoutOffset)
	require.False(t, isError)
	require.Equal(t, []readCall{{"run-1", "research/2026-11-28-a", 4000}, {"run-1", "research/2026-11-28-a", 0}}, agent.reads)
}

func TestRecordsRead_ABadArgumentIsAToolErrorAndNeverReachesTheAgent(t *testing.T) {
	box, client, agent := toolboxRig(t)
	agent.inputs = true
	access, err := box.Open(t.Context(), "run-1", agent)
	require.NoError(t, err)

	for name, args := range map[string]string{
		"an unknown member":  `{"id":"research/2026-11-28-a","path":"/etc/passwd"}`,
		"an offset as text":  `{"id":"research/2026-11-28-a","offset":"0"}`,
		"a fractional":       `{"id":"research/2026-11-28-a","offset":1.5}`,
		"an id that is text": `{"id":7}`,
		"no object":          `"research/2026-11-28-a"`,
	} {
		_, body := call(client, tokenOf(t, access), "records_read", args)

		text, isError := resultText(t, body)
		require.True(t, isError, name+": "+text)
	}
	require.Empty(t, agent.reads)
}

func TestRecordsRead_ARefusalOfTheAgentIsAToolErrorTheModelCanReadAndAnythingElseIsAnError(t *testing.T) {
	box, client, agent := toolboxRig(t)
	agent.inputs = true
	access, err := box.Open(t.Context(), "run-1", agent)
	require.NoError(t, err)
	agent.readErr = domain.NotFound("record", domain.RecordID("research/x"))

	_, notFound := call(client, tokenOf(t, access), "records_read", `{"id":"research/x"}`)
	agent.readErr = errors.New("the vault is on fire")
	_, broken := call(client, tokenOf(t, access), "records_read", `{"id":"research/x"}`)

	text, isError := resultText(t, notFound)
	require.True(t, isError)
	require.Contains(t, text, "research/x")
	require.NotNil(t, broken["error"], "an infrastructure failure is a protocol error")
}

func TestRecordsRead_TheTokenOfARunWithoutInputsCannotCallTheTool(t *testing.T) {
	box, client, agent := toolboxRig(t)
	access, err := box.Open(t.Context(), "run-1", agent)
	require.NoError(t, err)

	_, body := call(client, tokenOf(t, access), "records_read", `{"id":"research/x"}`)

	require.Contains(t, body["error"].(map[string]any)["message"], "records_read")
	require.Empty(t, agent.reads)
}

func TestRecordsRead_TheGatewayAndTheReadsOfTheHistoryTakeEveryInputTheSameWay(t *testing.T) {
	const id = `"research/2026-11-28-first"`
	inputs := []string{
		`{"id":` + id + `}`, `{"id":` + id + `,"offset":0}`, `{"id":` + id + `,"offset":4000}`, `{"offset":8000,"id":` + id + `}`,
		`{"id":` + id + `,"offset":null}`, `{"id":` + id + `,"Offset":4000}`, `{"ID":` + id + `}`, `{"id":` + id + `,"offset":4e3}`, `{"id":` + id + `,"offset":4000.0}`,
		`{"id":` + id + `,"offset":1.5}`, `{"id":` + id + `,"offset":-1}`, `{"id":` + id + `,"offset":-0}`, `{"id":` + id + `,"offset":01}`, `{"id":` + id + `,"offset":+1}`,
		`{"id":` + id + `,"offset":"0"}`, `{"id":` + id + `,"offset":true}`, `{"id":` + id + `,"offset":99999999999999999999}`, `{"id":` + id + `,"offset":2147483648}`, `{"id":` + id + `,"path":"/etc/passwd"}`,
		`{"id":` + id + `,"id":"research/2026-11-28-other"}`, `{"offset":0}`, `{"id":null}`, `{"id":7}`, `{}`, `null`, `[` + id + `]`, id,
	}
	box, client, agent := toolboxRig(t)
	agent.inputs = true
	access, err := box.Open(t.Context(), "run-1", agent)
	require.NoError(t, err)
	for _, raw := range inputs {
		before := len(agent.reads)

		call(client, tokenOf(t, access), "records_read", raw)

		served := len(agent.reads) > before
		counted := len(domain.RecordReads([]domain.Event{
			domain.ToolRequested{ToolUseID: "u", Tool: domain.RecordsReadTool, Input: raw, Verdict: domain.VerdictAllow},
			domain.ToolCompleted{ToolUseID: "u"},
		})) == 1
		require.Equal(t, served, counted, raw)
	}
	require.Len(t, agent.reads, 4, "only the four well formed inputs were served")
}

func TestRecordsRead_TheDescriptionNamesThePageSizeTheEngineCutsAt(t *testing.T) {
	box, client, agent := toolboxRig(t)
	agent.inputs = true
	access, err := box.Open(t.Context(), "run-1", agent)
	require.NoError(t, err)

	_, body := client.post(tokenOf(t, access), `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)

	var description string
	for _, tool := range body["result"].(map[string]any)["tools"].([]any) {
		if tool.(map[string]any)["name"] == "records_read" {
			description = tool.(map[string]any)["description"].(string)
		}
	}
	require.Contains(t, description, strconv.Itoa(domain.RecordPageRunes)+" characters at a time")
}
