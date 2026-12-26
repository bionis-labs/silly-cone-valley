package mcpgateway_test

import (
	"context"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/room"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

type stubSharer struct {
	mu    sync.Mutex
	runs  []domain.RunID
	calls []domain.ShareRequest
}

func (s *stubSharer) Share(_ context.Context, run domain.RunID, in domain.ShareRequest) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.runs, s.calls = append(s.runs, run), append(s.calls, in)
	return "Shared 2 files with the owner.", nil
}

func TestShareTools_OnlyAConversationTaskResearchOrPlanningRunSharesFiles(t *testing.T) {
	box, client, builder := toolboxRig(t)
	box.WithShares(&stubSharer{})
	_, _, researcher := researchRig(t)
	names := func(access run.GatewayAccess, err error) []string {
		require.NoError(t, err)
		return toolNames(t, client, tokenOf(t, access))
	}

	require.Contains(t, names(box.Open(t.Context(), "run-build", builder)), "owner_share")
	require.Contains(t, names(box.OpenResearch(t.Context(), "run-research", researcher)), "owner_share")
	require.Contains(t, names(box.OpenPersona(t.Context(), "run-chat", &stubPersona{})), "owner_share")
	require.Contains(t, names(box.OpenHost(t.Context(), "run-host", &stubHost{})), "owner_share")
	for kind, got := range map[string][]string{
		"review":          names(box.OpenReview(t.Context(), "run-review", &stubReviewer{})),
		"research review": names(box.OpenResearchReview(t.Context(), "run-research-review", &stubResearchReviewer{})),
		"room turn":       names(box.OpenRoomTurn(t.Context(), "run-say", room.ToolSay, &stubRoom{}, true)),
		"confined turn":   names(box.OpenRoomTurn(t.Context(), "run-confined", room.ToolSay, &stubRoom{}, false)),
	} {
		require.NotContains(t, got, "owner_share", kind)
	}
}

func TestShareTools_APlainBoxWithoutTheServiceOffersNoTool(t *testing.T) {
	box, client, builder := toolboxRig(t)
	access, err := box.Open(t.Context(), "run-build", builder)
	require.NoError(t, err)

	require.NotContains(t, toolNames(t, client, tokenOf(t, access)), "owner_share")
}

func TestShareTools_ACallReachesTheEngineAsTheRunOfTheTokenAndAnswersAtOnce(t *testing.T) {
	box, client, builder := toolboxRig(t)
	sharer := &stubSharer{}
	box.WithShares(sharer)
	access, err := box.Open(t.Context(), "run-7", builder)
	require.NoError(t, err)

	_, body := call(client, tokenOf(t, access), "owner_share", `{"title":"Result","note":"Two things","files":["out/a.png","/work/b.md"]}`)

	text, isError := resultText(t, body)
	require.False(t, isError, text)
	require.Equal(t, "Shared 2 files with the owner.", text)
	require.Equal(t, []domain.RunID{"run-7"}, sharer.runs)
	require.Equal(t, []domain.ShareRequest{{Title: "Result", Note: "Two things", Files: []string{"out/a.png", "/work/b.md"}}}, sharer.calls)
}

func TestShareTools_ACallWithOnlyPairsReachesTheEngineEvenWhenASideIsMissing(t *testing.T) {
	box, client, builder := toolboxRig(t)
	sharer := &stubSharer{}
	box.WithShares(sharer)
	access, err := box.Open(t.Context(), "run-7", builder)
	require.NoError(t, err)

	_, body := call(client, tokenOf(t, access), "owner_share", `{"title":"t","pairs":[{"label":"Settings","before":"a.png","after":"b.png"},{"label":"Home","before":"c.png"}]}`)

	text, isError := resultText(t, body)
	require.False(t, isError, text)
	require.Equal(t, []domain.ShareRequest{{Title: "t", Pairs: []domain.SharePairPaths{{Label: "Settings", Before: "a.png", After: "b.png"}, {Label: "Home", Before: "c.png"}}}}, sharer.calls)
}

func TestShareTools_AnUnknownFieldNeverReachesTheEngine(t *testing.T) {
	box, client, builder := toolboxRig(t)
	sharer := &stubSharer{}
	box.WithShares(sharer)
	access, err := box.Open(t.Context(), "run-7", builder)
	require.NoError(t, err)

	_, body := call(client, tokenOf(t, access), "owner_share", `{"title":"t","files":["a"],"persona_id":"erlich"}`)

	text, isError := resultText(t, body)
	require.True(t, isError)
	require.Contains(t, text, "persona_id")
	require.Empty(t, sharer.runs)
}

func TestShareTools_TheSchemaAsksForATitleAndTakesPairsThatNeedOnlyALabel(t *testing.T) {
	box, client, builder := toolboxRig(t)
	box.WithShares(&stubSharer{})
	access, err := box.Open(t.Context(), "run-7", builder)
	require.NoError(t, err)

	_, body := client.post(tokenOf(t, access), `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)

	schema := listedTool(t, body, "owner_share")["inputSchema"].(map[string]any)
	require.Equal(t, []any{"title"}, schema["required"])
	pairs := schema["properties"].(map[string]any)["pairs"].(map[string]any)
	require.Equal(t, float64(domain.MaxShareFiles/2), pairs["maxItems"])
	require.Equal(t, []any{"label"}, pairs["items"].(map[string]any)["required"])
}
