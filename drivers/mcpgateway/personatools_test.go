package mcpgateway_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/mcpgateway"
	"github.com/bionis-labs/silly-cone-valley/usecases/thread"
)

type stubPersona struct {
	recalls  [][2]string
	commits  [][2]string
	briefs   []string
	projects []string
	saves    [][2]string
	failure  error
}

func (p *stubPersona) Recall(_ context.Context, subject, query string) (string, error) {
	p.recalls = append(p.recalls, [2]string{subject, query})
	return "Memory of dinesh (builder).", p.failure
}

func (p *stubPersona) Remember(_ context.Context, title, text string) (string, error) {
	p.saves = append(p.saves, [2]string{title, text})
	return "Saved the note " + title, p.failure
}

func (p *stubPersona) Commit(_ context.Context, commit, path string) (string, error) {
	p.commits = append(p.commits, [2]string{commit, path})
	return "commit " + commit, p.failure
}

func (p *stubPersona) SuggestGoal(_ context.Context, brief, project string) (string, error) {
	p.briefs = append(p.briefs, brief)
	p.projects = append(p.projects, project)
	return "Suggested: " + brief, p.failure
}

var _ thread.Toolbox = (*mcpgateway.Toolbox)(nil)

func TestPersonaTools_ARunGetsMemoryRecallAndMemorySaveAndNothingElse(t *testing.T) {
	box, client, _ := toolboxRig(t)
	persona := &stubPersona{}

	access, err := box.OpenPersona(t.Context(), "run-1", persona)

	require.NoError(t, err)
	require.Equal(t, []string{"commit_read", "goal_suggest", "memory_recall", "memory_save"}, toolNames(t, client, tokenOf(t, access)))
}

func TestPersonaTools_TheAccessNamesEveryIssuedToolAsTheCLISeesItSoARunCanTrustExactlyThose(t *testing.T) {
	box, _, _ := toolboxRig(t)

	access, err := box.OpenPersona(t.Context(), "run-1", &stubPersona{})

	require.NoError(t, err)
	require.ElementsMatch(t, []string{"mcp__scv__commit_read", "mcp__scv__goal_suggest", "mcp__scv__memory_recall", "mcp__scv__memory_save"}, access.Tools)
}

func TestPersonaTools_TheCallsReachTheAgentAndItsRefusalsComeBackAsMessagesTheModelCanReadAndUnknownMembersAreRejected(t *testing.T) {
	box, client, _ := toolboxRig(t)
	persona := &stubPersona{}
	access, err := box.OpenPersona(t.Context(), "run-1", persona)
	require.NoError(t, err)
	token := tokenOf(t, access)

	_, body := call(client, token, "memory_recall", `{"persona":"dinesh","query":"circle"}`)
	text, isError := resultText(t, body)
	require.False(t, isError, text)
	require.Contains(t, text, "Memory of dinesh")
	_, body = call(client, token, "memory_save", `{"title":"Habits","text":"Small tasks."}`)
	text, isError = resultText(t, body)
	require.False(t, isError, text)
	require.Contains(t, text, "Saved the note Habits")
	require.Equal(t, [][2]string{{"dinesh", "circle"}}, persona.recalls)
	require.Equal(t, [][2]string{{"Habits", "Small tasks."}}, persona.saves)

	_, body = call(client, token, "commit_read", `{"commit":"abc1234","path":"a.go"}`)
	text, isError = resultText(t, body)
	require.False(t, isError, text)
	require.Contains(t, text, "commit abc1234")
	require.Equal(t, [][2]string{{"abc1234", "a.go"}}, persona.commits)

	_, body = call(client, token, "goal_suggest", `{"brief":"Add a logo"}`)
	text, isError = resultText(t, body)
	require.False(t, isError, text)
	require.Equal(t, []string{"Add a logo"}, persona.briefs)
	require.Equal(t, []string{""}, persona.projects, "no project named leaves the choice to the owner")

	_, body = call(client, token, "goal_suggest", `{"brief":"Move the kit","project":"_ops"}`)
	text, isError = resultText(t, body)
	require.False(t, isError, text)
	require.Equal(t, []string{"", "_ops"}, persona.projects)

	persona.failure = domain.NotFound("memory of", domain.PersonaID("erlich"))
	_, body = call(client, token, "memory_recall", `{"persona":"erlich"}`)
	text, isError = resultText(t, body)
	require.True(t, isError)
	require.Contains(t, text, "not found")
	_, body = call(client, token, "memory_save", `{"title":"x","text":"y","mood":"happy"}`)
	_, isError = resultText(t, body)
	require.True(t, isError)
}
