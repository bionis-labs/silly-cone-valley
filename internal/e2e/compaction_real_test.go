package e2e_test

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/bridges"
	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
)

func randomWords(r *rand.Rand, count int) string {
	const letters = "abcdefghijklmnopqrstuvwxyz"
	var b strings.Builder
	for range count {
		for range 3 + r.IntN(6) {
			b.WriteByte(letters[r.IntN(len(letters))])
		}
		b.WriteByte(' ')
	}
	return b.String()
}

func TestRealClaude_AConversationThatGrowsPastItsWindowIsCompactedAndTheHostStillRemembersWhatItWasTold(t *testing.T) {
	t.Parallel()
	requireRealCLI(t, "to run against the real claude CLI and your login; it reads about a dozen large files, so it uses a real amount of your window")
	model := modelFromEnv(floorModelHostEnv, "haiku")
	realHome, err := os.UserHomeDir()
	require.NoError(t, err)
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	root := filepath.Join(base, "scv-e2e-real-compaction")
	t.Cleanup(func() { removeCliFolders(t, realHome, base) })
	env := []string{"HOME=" + realHome, "PATH=" + os.Getenv("PATH"), "USER=" + os.Getenv("USER"), "LOGNAME=" + os.Getenv("LOGNAME")}
	cfg := realConfig(root, realHome, env)
	cfg.Models = config.Models{Host: model, Builder: model, Reviewer: model}
	cfg.Windows.Host = config.MinWindow
	b, err := bridges.New(t.Context(), cfg, testLogger(), bridges.WithStore(memory.NewStore()))
	require.NoError(t, err)
	require.NoError(t, b.Recover(t.Context()))
	t.Cleanup(func() { require.NoError(t, b.Close()) })

	first, err := b.Thread.Send(t.Context(), "erlich", "Remember the code word plum for later. Reply with the single word noted.")
	require.NoError(t, err)
	turnsOf := func() int {
		detail, err := b.Run.Detail(t.Context(), first.RunID, 0, 1)
		require.NoError(t, err)
		return detail.Run.Turns
	}
	idle := func(turns int) bool {
		detail, err := b.Run.Detail(t.Context(), first.RunID, 0, 1)
		require.NoError(t, err)
		return detail.Run.Turns >= turns && !detail.Run.TurnRunning
	}
	eventually.Until(t, func() bool { return idle(1) }, 4*time.Minute, time.Second, "Erlich did not answer; is claude logged in?")
	detail, err := b.Run.Detail(t.Context(), first.RunID, 0, 1)
	require.NoError(t, err)
	folder := detail.Run.Workspace
	rng := rand.New(rand.NewPCG(7, 11))

	compacted := func() *domain.RunCompacted {
		page, err := b.Run.Detail(t.Context(), first.RunID, 0, 1000)
		require.NoError(t, err)
		for _, e := range page.Events {
			if c, ok := e.Event.(domain.RunCompacted); ok {
				return &c
			}
		}
		return nil
	}
	var seen *domain.RunCompacted
	for part := 1; part <= 24 && seen == nil; part++ {
		name := fmt.Sprintf("part-%02d.txt", part)
		require.NoError(t, os.WriteFile(filepath.Join(folder, name), []byte(randomWords(rng, 7000)+"endword"+fmt.Sprint(part)), 0o644))
		_, err := b.Thread.Send(t.Context(), "erlich", fmt.Sprintf("Read %s with the Read tool and reply with its last word only.", name))
		require.NoError(t, err)
		want := turnsOf() + 1
		eventually.Until(t, func() bool { return idle(want) }, 5*time.Minute, time.Second, "a turn never finished")
		seen = compacted()
		view, err := b.Thread.Thread(t.Context(), "erlich")
		require.NoError(t, err)
		t.Logf("after %s the conversation is %d tokens (window %d), compacted: %v", name, view.Context, view.Window, seen != nil)
	}
	require.NotNil(t, seen, "the conversation never compacted")
	t.Logf("compaction: %s, before it %d tokens, %s", seen.Result, seen.PreTokens, seen.Detail)
	require.Equal(t, domain.CompactionDone, seen.Result)

	_, err = b.Thread.Send(t.Context(), "erlich", "What was the code word I asked you to remember at the start? Answer with that word only.")
	require.NoError(t, err)
	eventually.Until(t, func() bool {
		return idle(turnsOf()) && strings.Contains(strings.ToLower(lastReplyOf(t, b, first.RunID)), "plum")
	}, 5*time.Minute, time.Second, "the host did not remember the code word after compacting")
}

func lastReplyOf(t *testing.T, b *bridges.Bridges, runID string) string {
	t.Helper()
	page, err := b.Run.Detail(t.Context(), runID, 0, 1000)
	require.NoError(t, err)
	var reply string
	for _, e := range page.Events {
		if m, ok := e.Event.(domain.RunMessage); ok && m.Role == domain.RoleAssistant {
			reply = m.Text
		}
	}
	return reply
}
