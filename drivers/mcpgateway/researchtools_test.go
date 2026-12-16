package mcpgateway_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/mcpgateway"
	"github.com/bionis-labs/silly-cone-valley/usecases/work"
)

var _ work.Toolbox = (*mcpgateway.Toolbox)(nil)

type researchStub struct {
	inputStub
	mu       sync.Mutex
	reports  []domain.ResearchInput
	blocked  []textCall
	noted    []textCall
	failure  error
	commit   string
	fetches  []fetchCall
	page     string
	fetchErr error
}

type fetchCall struct {
	run    domain.RunID
	url    string
	offset int
}

func (a *researchStub) FetchPage(_ context.Context, run domain.RunID, url string, offset int) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.fetches = append(a.fetches, fetchCall{run, url, offset})
	return a.page, a.fetchErr
}

func (a *researchStub) SubmitReport(_ context.Context, _ domain.RunID, report domain.ResearchInput, _ domain.ReviewChoiceInput) (work.Submission, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.reports = append(a.reports, report)
	if a.failure != nil {
		return work.Submission{}, a.failure
	}
	hash, _ := domain.ParseGitHash(a.commit)
	return work.Submission{Commit: hash}, nil
}

func (a *researchStub) Block(_ context.Context, run domain.RunID, reason, _ string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.blocked = append(a.blocked, textCall{run, reason})
	return "", nil
}

func (a *researchStub) Note(_ context.Context, run domain.RunID, text string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.noted = append(a.noted, textCall{run, text})
	return nil
}

const reportArgs = `{"summary":"Token bucket fits.","claims":[` +
	`{"id":"c1","label":"single-source","text":"A is a token bucket.","sources":["s1"]},` +
	`{"id":"c2","label":"inferred","text":"A is enough.","from":["c1"]}],` +
	`"sources":[{"id":"s1","url":"https://example.org/a","title":"A docs"}],` +
	`"checklist":[{"criterion":"a1","met":true,"evidence":"c1, c2"}]}`

func researchRig(t *testing.T) (*mcpgateway.Toolbox, rpc, *researchStub) {
	t.Helper()
	box, client, _ := toolboxRig(t)
	return box, client, &researchStub{commit: strings.Repeat("b2", 20)}
}

func TestResearchTools_AResearchRunGetsTheReportToolAndTheTwoWorkToolsAndNothingElse(t *testing.T) {
	box, client, agent := researchRig(t)

	access, err := box.OpenResearch(t.Context(), "run-1", agent)
	require.NoError(t, err)
	status, body := client.post(tokenOf(t, access), `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)

	require.Equal(t, 200, status)
	var names []string
	for _, tool := range body["result"].(map[string]any)["tools"].([]any) {
		names = append(names, tool.(map[string]any)["name"].(string))
	}
	require.Equal(t, []string{"research_submit", "web_fetch", "work_block", "work_note"}, names)
}

func TestResearchTools_TheBlockToolKeepsItsOldSchemaAndDescriptionAndNeverNamesATask(t *testing.T) {
	box, client, agent := researchRig(t)
	access, err := box.OpenResearch(t.Context(), "run-1", agent)
	require.NoError(t, err)

	_, body := client.post(tokenOf(t, access), `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	_, blocked := call(client, tokenOf(t, access), "work_block", `{"reason":"need a source","conflicts_with":"alpha"}`)

	for _, raw := range body["result"].(map[string]any)["tools"].([]any) {
		tool := raw.(map[string]any)
		if tool["name"] == "work_block" {
			require.NotContains(t, tool["description"], "conflicts_with")
			require.NotContains(t, tool["inputSchema"].(map[string]any)["properties"], "conflicts_with")
		}
	}
	text, isError := resultText(t, blocked)
	require.False(t, isError)
	require.Contains(t, text, "Stop working")
	require.Equal(t, []textCall{{"run-1", "need a source"}}, agent.blocked)
}

func TestResearchTools_TheCodeTokenCannotSubmitAReportAndTheResearchTokenCannotSubmitCode(t *testing.T) {
	box, client, agent := researchRig(t)
	code, err := box.Open(t.Context(), "run-1", &stubAgent{commit: strings.Repeat("a1", 20)})
	require.NoError(t, err)
	research, err := box.OpenResearch(t.Context(), "run-2", agent)
	require.NoError(t, err)

	_, byCode := call(client, tokenOf(t, code), "research_submit", reportArgs)
	_, fetchByCode := call(client, tokenOf(t, code), "web_fetch", `{"url":"https://example.org/a"}`)
	_, byResearch := call(client, tokenOf(t, research), "work_submit", checklistArgs)

	require.Contains(t, byCode["error"].(map[string]any)["message"], "research_submit")
	require.Contains(t, fetchByCode["error"].(map[string]any)["message"], "web_fetch", "a code run has no web tool")
	require.Contains(t, byResearch["error"].(map[string]any)["message"], "work_submit")
	require.Empty(t, agent.reports)
	require.Empty(t, agent.fetches)
}

func TestResearchTools_SubmitPassesTheWholeReportToTheAgentAndTellsTheModelToStop(t *testing.T) {
	box, client, agent := researchRig(t)
	access, _ := box.OpenResearch(t.Context(), "run-1", agent)

	_, body := call(client, tokenOf(t, access), "research_submit", reportArgs)

	text, isError := resultText(t, body)
	require.False(t, isError)
	require.Contains(t, text, "Submitted commit b2b2b2b2b2b2")
	require.Contains(t, text, "Stop working")
	require.Equal(t, []domain.ResearchInput{{
		Summary: "Token bucket fits.",
		Claims: []domain.ClaimInput{
			{ID: "c1", Label: "single-source", Text: "A is a token bucket.", Sources: []string{"s1"}},
			{ID: "c2", Label: "inferred", Text: "A is enough.", From: []string{"c1"}},
		},
		Sources:   []domain.SourceInput{{ID: "s1", URL: "https://example.org/a", Title: "A docs"}},
		Checklist: []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "c1, c2"}},
	}}, agent.reports)
}

func TestResearchTools_AReportTheEngineRefusesComesBackAsAToolErrorListingEveryProblem(t *testing.T) {
	box, client, agent := researchRig(t)
	agent.failure = domain.ResearchProblems{`claim "c1" sources: nothing opened`, `source "s2": not cited`}
	access, _ := box.OpenResearch(t.Context(), "run-1", agent)

	_, body := call(client, tokenOf(t, access), "research_submit", reportArgs)

	text, isError := resultText(t, body)
	require.True(t, isError)
	require.Contains(t, text, "the report has 2 problems")
	require.Contains(t, text, `- claim "c1" sources: nothing opened`)
	require.Contains(t, text, `- source "s2": not cited`)
}

func TestResearchTools_AnUnknownMemberOrAWrongTypeIsAToolErrorAndNothingReachesTheAgent(t *testing.T) {
	box, client, agent := researchRig(t)
	access, _ := box.OpenResearch(t.Context(), "run-1", agent)
	token := tokenOf(t, access)

	for name, args := range map[string]string{
		"an extra member":       `{"summary":"s","claims":[],"sources":[],"checklist":[],"web":true}`,
		"an extra claim member": `{"summary":"s","claims":[{"id":"c1","label":"inferred","text":"t","extra":1}],"sources":[],"checklist":[]}`,
		"a wrong type":          `{"summary":1,"claims":[],"sources":[],"checklist":[]}`,
	} {
		_, body := call(client, token, "research_submit", args)

		text, isError := resultText(t, body)
		require.True(t, isError, name)
		require.Contains(t, text, "not valid", name)
	}
	require.Empty(t, agent.reports)
}

func TestResearchTools_BlockAndNoteReachTheAgentWithTheRun(t *testing.T) {
	box, client, agent := researchRig(t)
	access, _ := box.OpenResearch(t.Context(), "run-1", agent)
	token := tokenOf(t, access)

	call(client, token, "work_block", `{"reason":"the question is unclear"}`)
	call(client, token, "work_note", `{"text":"halfway"}`)

	require.Equal(t, []textCall{{"run-1", "the question is unclear"}}, agent.blocked)
	require.Equal(t, []textCall{{"run-1", "halfway"}}, agent.noted)
}

func TestResearchTools_ClosingTheRunRevokesItsToken(t *testing.T) {
	box, client, agent := researchRig(t)
	access, _ := box.OpenResearch(t.Context(), "run-1", agent)
	token := tokenOf(t, access)

	box.Close("run-1")
	status, _ := call(client, token, "research_submit", reportArgs)

	require.Equal(t, 401, status)
	require.Empty(t, agent.reports)
}

func TestWebFetch_PassesTheRunTheAddressAndTheOffsetAndReturnsThePageAsItCame(t *testing.T) {
	box, client, agent := researchRig(t)
	agent.page = "Web page https://example.org/a\n===== PAGE m BEGIN =====\ntext\n===== PAGE m END =====\nnext: none"
	access, err := box.OpenResearch(t.Context(), "run-1", agent)
	require.NoError(t, err)

	_, withOffset := call(client, tokenOf(t, access), "web_fetch", `{"url":"https://example.org/a","offset":10000}`)
	_, withoutOffset := call(client, tokenOf(t, access), "web_fetch", `{"url":"https://example.org/a"}`)

	text, isError := resultText(t, withOffset)
	require.False(t, isError)
	require.Equal(t, agent.page, text)
	_, isError = resultText(t, withoutOffset)
	require.False(t, isError)
	require.Equal(t, []fetchCall{{"run-1", "https://example.org/a", 10000}, {"run-1", "https://example.org/a", 0}}, agent.fetches)
}

func TestWebFetch_ABadArgumentIsAToolErrorAndNeverReachesTheAgent(t *testing.T) {
	box, client, agent := researchRig(t)
	access, err := box.OpenResearch(t.Context(), "run-1", agent)
	require.NoError(t, err)

	for name, args := range map[string]string{
		"the CLI's prompt member": `{"url":"https://example.org/a","prompt":"summarise"}`,
		"an offset as text":       `{"url":"https://example.org/a","offset":"0"}`,
		"a negative offset":       `{"url":"https://example.org/a","offset":-1}`,
		"a url that is no text":   `{"url":7}`,
		"no url":                  `{"offset":0}`,
	} {
		_, body := call(client, tokenOf(t, access), "web_fetch", args)

		text, isError := resultText(t, body)
		require.True(t, isError, name+": "+text)
	}
	require.Empty(t, agent.fetches)
}

func TestWebFetch_ARefusalIsAToolErrorTheModelCanReadAndAnythingElseIsAnError(t *testing.T) {
	box, client, agent := researchRig(t)
	access, err := box.OpenResearch(t.Context(), "run-1", agent)
	require.NoError(t, err)
	agent.fetchErr = fmt.Errorf("%w: https://example.org/a was not opened: it resolves to 127.0.0.1", domain.ErrConflict)

	_, refused := call(client, tokenOf(t, access), "web_fetch", `{"url":"https://example.org/a"}`)
	agent.fetchErr = errors.New("the database is gone")
	_, broken := call(client, tokenOf(t, access), "web_fetch", `{"url":"https://example.org/a"}`)

	text, isError := resultText(t, refused)
	require.True(t, isError)
	require.Contains(t, text, "resolves to 127.0.0.1")
	require.NotNil(t, broken["error"])
}

func TestWebFetch_TheGatewayFetchesExactlyTheInputsTheOneParserAccepts(t *testing.T) {
	inputs := []string{
		`{"url":"https://example.org/a"}`, `{"url":"https://example.org/a","offset":0}`, `{"offset":10000,"url":"https://example.org/a"}`,
		`{"url":"https://example.org/a","offset":1.5}`, `{"url":"https://example.org/a","offset":-1}`, `{"url":"https://example.org/a","prompt":"x"}`,
		`{"URL":"https://example.org/a"}`, `{"url":null}`, `{}`, `null`, `"https://example.org/a"`,
	}
	box, client, agent := researchRig(t)
	access, err := box.OpenResearch(t.Context(), "run-1", agent)
	require.NoError(t, err)

	for _, input := range inputs {
		before := len(agent.fetches)
		call(client, tokenOf(t, access), "web_fetch", input)
		_, parseErr := domain.ParseWebFetchInput([]byte(input))
		require.Equal(t, parseErr == nil, len(agent.fetches) > before, input)
	}
}
