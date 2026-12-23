package bridges

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
)

func TestUpdatable_OnlyAReleasedEngineUpdatesAndNeverACLITheOwnerPinned(t *testing.T) {
	entries := []runtimeEntry{{kind: domain.RuntimeClaude}, {kind: domain.RuntimeCodex}, {kind: domain.RuntimeAntigravity}}
	kindsOf := func(version string, set map[string]bool) map[domain.RuntimeKind]bool {
		kinds := map[domain.RuntimeKind]bool{}
		for _, cli := range updatable(version, set, entries) {
			kinds[cli.Kind] = cli.SafeWhileRunning
		}
		return kinds
	}

	require.Empty(t, kindsOf("dev", nil))
	require.Equal(t, map[domain.RuntimeKind]bool{domain.RuntimeClaude: true, domain.RuntimeCodex: false, domain.RuntimeAntigravity: false}, kindsOf("0.1.41", nil))
	require.Equal(t, map[domain.RuntimeKind]bool{domain.RuntimeAntigravity: false}, kindsOf("0.1.41", map[string]bool{"SCV_CLAUDE_BIN": true, "SCV_CODEX_BIN": true}))
	require.Empty(t, kindsOf("0.1.41", map[string]bool{"SCV_CLAUDE_BIN": true, "SCV_CODEX_BIN": true, "SCV_ANTIGRAVITY_BIN": true}))
}

func awaitIdle(t *testing.T, b *Bridges, runID string) {
	t.Helper()
	eventually.Until(t, func() bool {
		detail, err := b.Run.Detail(t.Context(), runID, 0, 1)
		require.NoError(t, err)
		return detail.Run.Turns >= 1 && !detail.Run.TurnRunning
	}, 20*time.Second, 20*time.Millisecond, "the reply is finished")
}

func TestQuietRuntimes_ClosesAnIdleChatAndAMessageSentMeanwhileIsAnsweredAfterwards(t *testing.T) {
	store := memory.NewStore()
	b := envRecordingBridgesOn(t, store)
	b.Thread.Start()
	t.Cleanup(b.Thread.Close)
	first, err := b.Thread.Send(t.Context(), "dinesh", "hello")
	require.NoError(t, err)
	awaitIdle(t, b, first.RunID)

	var state string
	var queued bool
	held, err := quietRuntimes{runs: b.Run, freed: b.Thread.LaneOpened}.WhileQuiet(t.Context(), domain.RuntimeClaude, func() {
		detail, err := b.Run.Detail(t.Context(), first.RunID, 0, 1)
		require.NoError(t, err)
		state = detail.Run.State
		sent, err := b.Thread.Send(t.Context(), "dinesh", "are you there?")
		require.NoError(t, err)
		queued = sent.Queued
	})

	require.NoError(t, err)
	require.True(t, held)
	require.Equal(t, "ended", state, "the idle chat was closed before the update")
	require.True(t, queued, "nobody starts on the CLI while it is replaced")
	eventually.Until(t, func() bool {
		live, on, err := b.Run.LiveOf(t.Context(), "dinesh")
		require.NoError(t, err)
		return on && live.ID != first.RunID
	}, 20*time.Second, 20*time.Millisecond, "the message starts a run by itself")
}

func TestQuietRuntimes_AreNotQuietWhileSomeoneOnThatCLIWorksAndOtherCLIsDoNotCount(t *testing.T) {
	store := memory.NewStore()
	b := envRecordingBridgesOn(t, store)
	idle, err := b.Thread.Send(t.Context(), "jared", "hello")
	require.NoError(t, err)
	awaitIdle(t, b, idle.RunID)
	busy, err := b.Thread.Send(t.Context(), "dinesh", "fake:interrupt")
	require.NoError(t, err)
	eventually.Until(t, func() bool {
		live, on, err := b.Run.LiveOf(t.Context(), "dinesh")
		require.NoError(t, err)
		return on && live.TurnRunning
	}, 20*time.Second, 20*time.Millisecond, "the reply is under way")
	freed := 0
	quiet := quietRuntimes{runs: b.Run, freed: func() { freed++ }}

	held, err := quiet.WhileQuiet(t.Context(), domain.RuntimeClaude, func() { t.Error("ran while Dinesh was working") })
	require.NoError(t, err)
	require.False(t, held)
	require.Zero(t, freed)
	detail, err := b.Run.Detail(t.Context(), idle.RunID, 0, 1)
	require.NoError(t, err)
	require.Equal(t, "live", detail.Run.State, "a refused update closes no chat")

	ran := false
	held, err = quiet.WhileQuiet(t.Context(), domain.RuntimeCodex, func() { ran = true })
	require.NoError(t, err)
	require.True(t, held && ran, "nobody uses Codex")
	require.Equal(t, 1, freed)
	require.NoError(t, b.Run.Stop(t.Context(), busy.RunID))
	require.NoError(t, b.Run.Stop(t.Context(), idle.RunID))
}

func TestQuietRuntimes_AnEngineThatEndsDuringAnUpdateWakesNobody(t *testing.T) {
	b := envRecordingBridgesOn(t, memory.NewStore())
	ctx, cancel := context.WithCancel(t.Context())

	held, err := quietRuntimes{runs: b.Run, freed: func() { t.Error("woke the queue while the update was unfinished") }}.WhileQuiet(ctx, domain.RuntimeCodex, cancel)

	require.NoError(t, err)
	require.True(t, held)
}
