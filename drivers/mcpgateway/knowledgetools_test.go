package mcpgateway_test

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/mcpgateway"
	"github.com/bionis-labs/silly-cone-valley/usecases/room"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

type stubKnowledge struct {
	mu      sync.Mutex
	runs    []domain.RunID
	saves   []mcpgateway.KnowledgeSave
	retired []string
}

func (k *stubKnowledge) Save(_ context.Context, run domain.RunID, in mcpgateway.KnowledgeSave) (string, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if _, err := domain.ParseKnowledgeText(in.Title, in.When, in.Text); err != nil {
		return "", err
	}
	k.runs, k.saves = append(k.runs, run), append(k.saves, in)
	return "Kept for the root api of Storefront: " + in.Title + " (knowledge/p/api/x).", nil
}

func (k *stubKnowledge) Retire(_ context.Context, run domain.RunID, id, reason string) (string, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if _, err := domain.ParseKnowledgeReason(reason, true); err != nil {
		return "", err
	}
	k.runs, k.retired = append(k.runs, run), append(k.retired, id+": "+reason)
	return "Retired.", nil
}

func TestKnowledgeTools_EveryRunWithFilesKeepsAndRetiresEntriesAndATurnWithoutFilesHasNeither(t *testing.T) {
	box, client, builder := toolboxRig(t)
	box.WithKnowledge(&stubKnowledge{})
	_, _, researcher := researchRig(t)
	names := func(access run.GatewayAccess, err error) []string {
		require.NoError(t, err)
		return toolNames(t, client, tokenOf(t, access))
	}
	for kind, got := range map[string][]string{
		"task":            names(box.Open(t.Context(), "run-build", builder)),
		"research":        names(box.OpenResearch(t.Context(), "run-research", researcher)),
		"conversation":    names(box.OpenPersona(t.Context(), "run-chat", &stubPersona{})),
		"review":          names(box.OpenReview(t.Context(), "run-review", &stubReviewer{})),
		"research review": names(box.OpenResearchReview(t.Context(), "run-research-review", &stubResearchReviewer{})),
		"planning":        names(box.OpenHost(t.Context(), "run-host", &stubHost{})),
		"room turn":       names(box.OpenRoomTurn(t.Context(), "run-say", room.ToolSay, &stubRoom{}, true)),
	} {
		require.Contains(t, got, "knowledge_save", kind)
		require.Contains(t, got, "knowledge_retire", kind)
	}
	for kind, got := range map[string][]string{
		"confined turn": names(box.OpenRoomTurn(t.Context(), "run-confined", room.ToolSay, &stubRoom{}, false)),
		"moderator":     names(box.OpenRoomTurn(t.Context(), "run-moderate", room.ToolModerate, &stubRoom{}, false)),
	} {
		require.NotContains(t, got, "knowledge_save", kind)
		require.NotContains(t, got, "knowledge_retire", kind)
	}
}

func TestKnowledgeTools_ASaveReachesTheEngineAsTheRunOfTheTokenAndARefusalIsAToolError(t *testing.T) {
	box, client, builder := toolboxRig(t)
	keeper := &stubKnowledge{}
	box.WithKnowledge(keeper)
	access, err := box.Open(t.Context(), "run-7", builder)
	require.NoError(t, err)
	token := tokenOf(t, access)

	_, body := call(client, token, "knowledge_save", `{"level":"root","root":"api","title":"API tests need Postgres on port 5433","when":"Running the API tests","text":"Use the pg-test container."}`)
	text, isError := resultText(t, body)
	require.False(t, isError, text)
	require.Equal(t, "Kept for the root api of Storefront: API tests need Postgres on port 5433 (knowledge/p/api/x).", text)
	require.Equal(t, []mcpgateway.KnowledgeSave{{Level: "root", Root: "api", Title: "API tests need Postgres on port 5433", When: "Running the API tests", Text: "Use the pg-test container."}}, keeper.saves)

	_, body = call(client, token, "knowledge_save", `{"level":"global","title":"Long","text":"`+strings.Repeat("a", 1501)+`"}`)
	text, isError = resultText(t, body)
	require.True(t, isError)
	require.Contains(t, text, "The text is 1,501 characters; it may have at most 1,500.")

	_, body = call(client, token, "knowledge_save", `{"level":"global","title":"Kind","text":"x","kind":"tip"}`)
	_, isError = resultText(t, body)
	require.True(t, isError, "an entry has no kind field")

	_, body = call(client, token, "knowledge_retire", `{"id":"knowledge/global/old","reason":""}`)
	text, isError = resultText(t, body)
	require.True(t, isError)
	require.Contains(t, text, "Say in one line why the entry is retired.")
	_, body = call(client, token, "knowledge_retire", `{"id":"knowledge/global/old","reason":"Wrong since the move to SQLite"}`)
	text, isError = resultText(t, body)
	require.False(t, isError, text)
	require.Equal(t, []string{"knowledge/global/old: Wrong since the move to SQLite"}, keeper.retired)
	require.Equal(t, []domain.RunID{"run-7", "run-7"}, keeper.runs)
}
