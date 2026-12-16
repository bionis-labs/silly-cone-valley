package mcpgateway_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/mcpgateway"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/work"
)

var _ work.Toolbox = (*mcpgateway.Toolbox)(nil)

type stubAgent struct {
	inputStub
	mu        sync.Mutex
	submitted []submitCall
	blocked   []textCall
	named     []string
	blockNote string
	noted     []textCall
	failure   error
	commit    string
	roots     []domain.RootSubject
	consults  []domain.ConsultInput
}

type submitCall struct {
	run       domain.RunID
	checklist []domain.ChecklistEntry
}

type textCall struct {
	run  domain.RunID
	text string
}

func (a *stubAgent) Submit(_ context.Context, run domain.RunID, checklist []domain.ChecklistEntry, _ domain.ReviewChoiceInput, consult domain.ConsultInput) (work.Submission, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.submitted = append(a.submitted, submitCall{run, checklist})
	a.consults = append(a.consults, consult)
	if a.failure != nil {
		return work.Submission{}, a.failure
	}
	hash, _ := domain.ParseGitHash(a.commit)
	return work.Submission{Commit: hash, Roots: a.roots, Consult: domain.Role(consult.Role), Consulted: consult.Role != ""}, nil
}

func (a *stubAgent) Block(_ context.Context, run domain.RunID, reason, conflictsWith string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.blocked = append(a.blocked, textCall{run, reason})
	a.named = append(a.named, conflictsWith)
	return a.blockNote, a.failure
}

func (a *stubAgent) Note(_ context.Context, run domain.RunID, text string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.noted = append(a.noted, textCall{run, text})
	return a.failure
}

func toolboxRig(t *testing.T) (*mcpgateway.Toolbox, rpc, *stubAgent) {
	t.Helper()
	gateway := mcpgateway.New()
	client := newRPC(t, gateway)
	parsed, err := url.Parse(client.server.URL)
	require.NoError(t, err)
	port, err := strconv.Atoi(parsed.Port())
	require.NoError(t, err)
	return mcpgateway.NewToolbox(gateway, port), client, &stubAgent{commit: strings.Repeat("a1", 20)}
}

func tokenOf(t *testing.T, access run.GatewayAccess) string {
	t.Helper()
	require.Len(t, access.Env, 1)
	token, ok := strings.CutPrefix(access.Env[0], mcpgateway.TokenEnv+"=")
	require.True(t, ok)
	return token
}

func call(c rpc, token, tool, args string) (int, map[string]any) {
	c.t.Helper()
	return c.post(token, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"`+tool+`","arguments":`+args+`}}`)
}

func resultText(t *testing.T, body map[string]any) (string, bool) {
	t.Helper()
	result, ok := body["result"].(map[string]any)
	require.True(t, ok, "%v", body)
	content := result["content"].([]any)[0].(map[string]any)
	isError, _ := result["isError"].(bool)
	return content["text"].(string), isError
}

const checklistArgs = `{"checklist":[{"criterion":"a1","met":true,"evidence":"TestLimit"},{"criterion":"a2","met":false,"evidence":"not yet"}]}`

func TestToolbox_OpeningARunGivesItsTokenItsConfigAndExactlyThreeTools(t *testing.T) {
	box, client, agent := toolboxRig(t)

	access, err := box.Open(t.Context(), "run-1", agent)
	require.NoError(t, err)
	status, body := client.post(tokenOf(t, access), `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)

	require.Equal(t, 200, status)
	var names []string
	for _, tool := range body["result"].(map[string]any)["tools"].([]any) {
		names = append(names, tool.(map[string]any)["name"].(string))
	}
	require.Equal(t, []string{"work_block", "work_note", "work_submit"}, names)
	require.Equal(t, mcpgateway.Config(mustPort(t, client)), access.MCPConfig)
}

func mustPort(t *testing.T, c rpc) int {
	t.Helper()
	parsed, err := url.Parse(c.server.URL)
	require.NoError(t, err)
	port, err := strconv.Atoi(parsed.Port())
	require.NoError(t, err)
	return port
}

func TestToolbox_SubmitOfSeveralRootsNamesACommitForARepositoryAndInPlaceForAFolder(t *testing.T) {
	box, client, agent := toolboxRig(t)
	subject, err := domain.ParseSubject(strings.Repeat("c3", 20), strings.Repeat("d4", 20))
	require.NoError(t, err)
	agent.roots = []domain.RootSubject{
		{Root: "source", Subject: subject},
		{Root: "notes", Subject: subject, Changes: domain.FolderChanges{Added: []string{"api.md"}}},
		{Root: "docs"},
	}
	access, _ := box.Open(t.Context(), "run-1", agent)

	_, body := call(client, tokenOf(t, access), "work_submit", checklistArgs)

	text, isError := resultText(t, body)
	require.False(t, isError)
	require.Contains(t, text, "Submitted source at commit c3c3c3c3c3c3, notes with its changes in place, docs unchanged.")
}

func TestToolbox_SubmitPassesTheChecklistAndTheRunToTheAgentAndTellsTheModelToStop(t *testing.T) {
	box, client, agent := toolboxRig(t)
	access, _ := box.Open(t.Context(), "run-1", agent)

	_, body := call(client, tokenOf(t, access), "work_submit", checklistArgs)

	text, isError := resultText(t, body)
	require.False(t, isError)
	require.Contains(t, text, "Submitted commit a1a1a1a1a1a1")
	require.Contains(t, text, "Stop working")
	require.Equal(t, []submitCall{{run: "run-1", checklist: []domain.ChecklistEntry{
		{Criterion: "a1", Met: true, Evidence: "TestLimit"}, {Criterion: "a2", Met: false, Evidence: "not yet"},
	}}}, agent.submitted)
}

func TestToolbox_SubmitPassesAConsultToTheAgentAndSaysWhoReadsItAfterTheReview(t *testing.T) {
	box, client, agent := toolboxRig(t)
	access, _ := box.Open(t.Context(), "run-1", agent)

	_, body := call(client, tokenOf(t, access), "work_submit", `{"checklist":[{"criterion":"a1","met":true,"evidence":"TestLimit"}],"consult":{"role":"ux","ask":"Does the empty state say what to do next?"}}`)

	text, isError := resultText(t, body)
	require.False(t, isError)
	require.Contains(t, text, "The ux consult reads it after the review.")
	require.Equal(t, []domain.ConsultInput{{Role: "ux", Ask: "Does the empty state say what to do next?"}}, agent.consults)
}

func TestToolbox_BlockAndNoteReachTheAgentWithTheRun(t *testing.T) {
	box, client, agent := toolboxRig(t)
	access, _ := box.Open(t.Context(), "run-1", agent)
	token := tokenOf(t, access)

	_, blocked := call(client, token, "work_block", `{"reason":"need the API key"}`)
	_, noted := call(client, token, "work_note", `{"text":"halfway"}`)

	blockedText, _ := resultText(t, blocked)
	notedText, _ := resultText(t, noted)
	require.Contains(t, blockedText, "Stop working")
	require.Equal(t, "Noted.", notedText)
	require.Equal(t, []textCall{{"run-1", "need the API key"}}, agent.blocked)
	require.Equal(t, []textCall{{"run-1", "halfway"}}, agent.noted)
}

func TestToolbox_ABlockThatNamesATaskPassesItsKeyAndAnswersWithWhatTheEngineSaid(t *testing.T) {
	box, client, agent := toolboxRig(t)
	access, _ := box.Open(t.Context(), "run-1", agent)
	token := tokenOf(t, access)
	agent.blockNote = "A war room opened between you and the persona who works on task \"beta\"."

	_, blocked := call(client, token, "work_block", `{"reason":"it contradicts beta","conflicts_with":"beta"}`)

	text, isError := resultText(t, blocked)
	require.False(t, isError)
	require.Equal(t, "Recorded. A war room opened between you and the persona who works on task \"beta\". Stop working.", text)
	require.Equal(t, []string{"beta"}, agent.named)
}

func TestToolbox_ABlockThatNamesNobodyKeepsTheOldAnswer(t *testing.T) {
	box, client, agent := toolboxRig(t)
	access, _ := box.Open(t.Context(), "run-1", agent)

	_, blocked := call(client, tokenOf(t, access), "work_block", `{"reason":"need the API key"}`)

	text, _ := resultText(t, blocked)
	require.Equal(t, "Recorded. The owner has been told. Stop working.", text)
	require.Equal(t, []string{""}, agent.named)
}

func TestToolbox_ARefusedKeyComesBackAsAToolErrorThatListsTheKeys(t *testing.T) {
	box, client, agent := toolboxRig(t)
	access, _ := box.Open(t.Context(), "run-1", agent)
	agent.failure = fmt.Errorf("%w: conflicts_with %q is not another task of this goal; the keys are: alpha, beta", domain.ErrInvalid, "nope")

	_, blocked := call(client, tokenOf(t, access), "work_block", `{"reason":"x","conflicts_with":"nope"}`)

	text, isError := resultText(t, blocked)
	require.True(t, isError)
	require.Contains(t, text, "the keys are: alpha, beta")
}

func TestToolbox_TheBlockToolDescribesWhenToNameATaskAndLeavesTheKeyOptional(t *testing.T) {
	box, client, agent := toolboxRig(t)
	access, _ := box.Open(t.Context(), "run-1", agent)

	_, body := client.post(tokenOf(t, access), `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)

	for _, raw := range body["result"].(map[string]any)["tools"].([]any) {
		tool := raw.(map[string]any)
		if tool["name"] != "work_block" {
			continue
		}
		require.Contains(t, tool["description"], "conflicts_with")
		schema := tool["inputSchema"].(map[string]any)
		require.Contains(t, schema["properties"], "conflicts_with")
		require.Equal(t, []any{"reason"}, schema["required"])
		return
	}
	require.Fail(t, "work_block is not listed")
}

func TestToolbox_EachRunsToolsActForThatRunOnly(t *testing.T) {
	box, client, agent := toolboxRig(t)
	one, _ := box.Open(t.Context(), "run-1", agent)
	two, _ := box.Open(t.Context(), "run-2", agent)

	call(client, tokenOf(t, one), "work_note", `{"text":"from one"}`)
	call(client, tokenOf(t, two), "work_note", `{"text":"from two"}`)

	require.Equal(t, []textCall{{"run-1", "from one"}, {"run-2", "from two"}}, agent.noted)
	require.NotEqual(t, tokenOf(t, one), tokenOf(t, two))
}

func TestToolbox_BadArgumentsComeBackAsAToolErrorTheModelCanReadAndNothingReachesTheAgent(t *testing.T) {
	box, client, agent := toolboxRig(t)
	access, _ := box.Open(t.Context(), "run-1", agent)
	token := tokenOf(t, access)
	for name, args := range map[string]struct{ tool, args string }{
		"unknown member": {"work_note", `{"text":"x","extra":1}`},
		"wrong type":     {"work_submit", `{"checklist":"all done"}`},
		"bad entry":      {"work_submit", `{"checklist":[{"criterion":1,"met":true,"evidence":"x"}]}`},
	} {
		_, body := call(client, token, args.tool, args.args)

		text, isError := resultText(t, body)
		require.True(t, isError, "%s: %s", name, text)
		require.Contains(t, text, "not valid", name)
	}
	require.Empty(t, agent.noted)
	require.Empty(t, agent.submitted)
}

func TestToolbox_ARefusalFromTheTaskIsAToolErrorWithItsReason(t *testing.T) {
	box, client, agent := toolboxRig(t)
	access, _ := box.Open(t.Context(), "run-1", agent)
	agent.failure = &domain.ValidationError{Field: "checklist", Reason: "has no entry for a2"}

	_, body := call(client, tokenOf(t, access), "work_submit", `{"checklist":[]}`)

	text, isError := resultText(t, body)
	require.True(t, isError)
	require.Contains(t, text, "has no entry for a2")
}

func TestToolbox_AConflictIsAlsoAToolError(t *testing.T) {
	box, client, agent := toolboxRig(t)
	access, _ := box.Open(t.Context(), "run-1", agent)
	agent.failure = errors.Join(domain.ErrConflict, errors.New("a verifying task cannot submit"))

	_, body := call(client, tokenOf(t, access), "work_note", `{"text":"x"}`)

	_, isError := resultText(t, body)
	require.True(t, isError)
}

func TestToolbox_AnUnexpectedFailureIsAProtocolErrorWithoutItsDetail(t *testing.T) {
	box, client, agent := toolboxRig(t)
	access, _ := box.Open(t.Context(), "run-1", agent)
	agent.failure = errors.New("database is locked: /secret/path")

	status, body := call(client, tokenOf(t, access), "work_note", `{"text":"x"}`)

	require.Equal(t, 200, status)
	require.NotNil(t, body["error"], "%v", body)
	require.NotContains(t, body["error"].(map[string]any)["message"], "/secret/path")
}

func TestToolbox_ClosingARunRevokesItsToken(t *testing.T) {
	box, client, agent := toolboxRig(t)
	access, _ := box.Open(t.Context(), "run-1", agent)
	other, _ := box.Open(t.Context(), "run-2", agent)

	box.Close("run-1")
	box.Close("run-1")

	status, _ := call(client, tokenOf(t, access), "work_note", `{"text":"late"}`)
	require.Equal(t, 401, status)
	status, _ = call(client, tokenOf(t, other), "work_note", `{"text":"still here"}`)
	require.Equal(t, 200, status)
	require.Equal(t, []textCall{{"run-2", "still here"}}, agent.noted)
}

func TestToolbox_OpeningARunAgainKeepsTheTokenTheRunningProcessAlreadyHolds(t *testing.T) {
	box, client, agent := toolboxRig(t)
	first, _ := box.Open(t.Context(), "run-1", agent)
	second, _ := box.Open(t.Context(), "run-1", agent)

	require.Equal(t, tokenOf(t, first), tokenOf(t, second))
	status, _ := call(client, tokenOf(t, first), "work_note", `{"text":"still the same process"}`)
	require.Equal(t, 200, status)
	require.Equal(t, []textCall{{"run-1", "still the same process"}}, agent.noted)
}

func TestToolbox_ARunClosedAfterBeingOpenedTwiceStopsAnsweringAndANewOpenGetsANewToken(t *testing.T) {
	box, client, agent := toolboxRig(t)
	first, _ := box.Open(t.Context(), "run-1", agent)
	_, _ = box.Open(t.Context(), "run-1", agent)

	box.Close("run-1")
	status, _ := call(client, tokenOf(t, first), "work_note", `{"text":"late"}`)
	require.Equal(t, 401, status)

	again, _ := box.Open(t.Context(), "run-1", agent)
	require.NotEqual(t, tokenOf(t, first), tokenOf(t, again))
}

func TestLaunch_ServesOnLoopbackAndStopsWhenAsked(t *testing.T) {
	box, stop, err := mcpgateway.Launch(slog.New(slog.DiscardHandler))
	require.NoError(t, err)
	agent := &stubAgent{commit: strings.Repeat("a1", 20)}
	access, err := box.Open(t.Context(), "run-1", agent)
	require.NoError(t, err)

	require.Contains(t, access.MCPConfig, "http://127.0.0.1:")
	require.NoError(t, stop())
}

func TestToolbox_OpeningWithoutAnAgentIsRefused(t *testing.T) {
	toolbox := mcpgateway.NewToolbox(mcpgateway.New(), 1)

	_, err := toolbox.Open(t.Context(), "run-1", nil)

	require.ErrorContains(t, err, "needs an agent")
}
