package mcpgateway_test

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/room"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

type stubKeeper struct {
	mu    sync.Mutex
	runs  []domain.RunID
	lists [][]domain.ProgressItem
}

func (k *stubKeeper) Set(_ context.Context, run domain.RunID, items []domain.ProgressItem) (string, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	parsed, err := domain.ParseProgressItems(items)
	if err != nil {
		return "", err
	}
	k.runs = append(k.runs, run)
	k.lists = append(k.lists, parsed)
	return domain.Progress{Items: parsed}.KeptText(), nil
}

func TestProgressTools_OnlyATaskResearchOrConversationRunKeepsAChecklist(t *testing.T) {
	box, client, builder := toolboxRig(t)
	box.WithProgress(&stubKeeper{})
	_, _, researcher := researchRig(t)
	names := func(access run.GatewayAccess, err error) []string {
		require.NoError(t, err)
		return toolNames(t, client, tokenOf(t, access))
	}

	require.Contains(t, names(box.Open(t.Context(), "run-build", builder)), "task_progress")
	require.Contains(t, names(box.OpenResearch(t.Context(), "run-research", researcher)), "task_progress")
	require.Contains(t, names(box.OpenPersona(t.Context(), "run-chat", &stubPersona{})), "task_progress")
	for kind, got := range map[string][]string{
		"review":          names(box.OpenReview(t.Context(), "run-review", &stubReviewer{})),
		"research review": names(box.OpenResearchReview(t.Context(), "run-research-review", &stubResearchReviewer{})),
		"planning":        names(box.OpenHost(t.Context(), "run-host", &stubHost{})),
		"room turn":       names(box.OpenRoomTurn(t.Context(), "run-say", room.ToolSay, &stubRoom{}, true)),
		"confined turn":   names(box.OpenRoomTurn(t.Context(), "run-confined", room.ToolSay, &stubRoom{}, false)),
	} {
		require.NotContains(t, got, "task_progress", kind)
	}
}

func TestProgressTools_AListReachesTheEngineAsTheRunOfTheTokenAndTheToolAnswersWithTheCount(t *testing.T) {
	box, client, builder := toolboxRig(t)
	keeper := &stubKeeper{}
	box.WithProgress(keeper)
	access, err := box.Open(t.Context(), "run-7", builder)
	require.NoError(t, err)

	_, body := call(client, tokenOf(t, access), "task_progress", `{"items":[{"text":"Read the store","state":"done"},{"text":"Write the cache tests","state":"doing"},{"text":"Wire it","state":"pending"}]}`)
	text, isError := resultText(t, body)
	require.False(t, isError, text)
	require.Equal(t, "Kept 3 items: 1 done, 1 doing, 1 pending.", text)
	require.Equal(t, []domain.RunID{"run-7"}, keeper.runs)
	require.Equal(t, []domain.ProgressItem{{Text: "Read the store", State: domain.ProgressDone}, {Text: "Write the cache tests", State: domain.ProgressDoing}, {Text: "Wire it", State: domain.ProgressPending}}, keeper.lists[0])
}

func TestProgressTools_ABadListIsAToolErrorThatNamesTheProblemAndAnUnknownFieldNeverReachesTheEngine(t *testing.T) {
	box, client, builder := toolboxRig(t)
	keeper := &stubKeeper{}
	box.WithProgress(keeper)
	access, err := box.Open(t.Context(), "run-7", builder)
	require.NoError(t, err)

	_, body := call(client, tokenOf(t, access), "task_progress", `{"items":[{"text":"First","state":"started"}]}`)
	text, isError := resultText(t, body)
	require.True(t, isError)
	require.Contains(t, text, "must be pending, doing, done or blocked")

	_, body = call(client, tokenOf(t, access), "task_progress", fmt.Sprintf(`{"items":[{"text":"First","state":"doing"}],"task_id":%q}`, "other"))
	text, isError = resultText(t, body)
	require.True(t, isError)
	require.Contains(t, text, "task_id")
	require.Empty(t, keeper.runs)
}
