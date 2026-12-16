package e2e_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/bridges"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/loginshell"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

const steerWord = "LANTERN-7731"

func TestRealClaude_AMessageToAPersonaAtWorkGoesIntoItsTaskRunAndItsAnswerReflectsIt(t *testing.T) {
	t.Parallel()
	requireRealCLI(t, "to steer a real task run through the persona's thread")
	realHome, err := os.UserHomeDir()
	require.NoError(t, err)
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	root := filepath.Join(base, "scv-e2e-real-steer")
	cfg := realConfig(root, realHome, []string{"HOME=" + realHome, "PATH=" + os.Getenv("PATH"), "USER=" + os.Getenv("USER"), "LOGNAME=" + os.Getenv("LOGNAME")})
	login := loginshell.New(loginshell.Options{Shell: os.Getenv("SHELL"), Current: os.Getenv("PATH"), Home: realHome, Timeout: 5 * time.Second, MaxOutput: 64 << 10}).Path()
	cfg = cfg.WithLoginEnvironment(os.Environ()).WithLoginPath(login)
	cfg.Claude.Binary, cfg.Claude.Explicit = limitedClaude(t, base), true
	cfg.Models.Host, cfg.Models.Builder, cfg.Models.Reviewer = "haiku", "haiku", "haiku"
	workspace := filepath.Join(root, "repo", domain.WorkFolder, "worktrees", "steer-1")
	require.NoError(t, os.MkdirAll(workspace, 0o700))
	t.Cleanup(func() { removeCliFolders(t, realHome, workspace) })
	b, err := bridges.New(t.Context(), cfg, testLogger(), bridges.WithStore(memory.NewStore()))
	require.NoError(t, err)
	require.NoError(t, b.Recover(t.Context()))
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	allowCards := func(runID string) {
		desk, err := b.Run.Snapshot(t.Context())
		require.NoError(t, err)
		for _, r := range desk.Runs {
			if r.ID != runID {
				continue
			}
			for _, card := range r.Approvals {
				t.Logf("card: %s %s %s", card.Tool, card.Reason, card.Input)
				require.NoError(t, b.Run.Decide(t.Context(), card.ID, run.DecideInput{Decision: "allow"}))
			}
		}
	}
	runID := "5e7e0000-0000-4000-8000-000000000001"
	_, err = b.Run.StartIn(t.Context(), run.StartInRequest{
		RunID: runID, PersonaID: "dinesh", Workspace: workspace,
		Prompt: "Use the Bash tool to run this command: sleep 25 . Then reply with the single word done.",
		Task:   run.TaskRun{Regular: true, ForTask: true, Model: "haiku", ModelPinned: true},
	})
	require.NoError(t, err)
	eventually.Until(t, func() bool {
		allowCards(runID)
		for _, e := range (&taskWorld{b: b}).toolEvents(t, runID) {
			if e.Tool == "Bash" && strings.Contains(e.Input, "sleep") {
				return true
			}
		}
		return false
	}, 3*time.Minute, 250*time.Millisecond, "the task run never started its sleep; is claude logged in?")

	sent, err := b.Thread.Send(t.Context(), "dinesh", "Also end your final reply with the word "+steerWord+".")

	require.NoError(t, err)
	require.False(t, sent.Queued, "a message to a persona at work goes into its run, not onto the queue")
	require.True(t, sent.DuringTurn)
	require.Equal(t, runID, sent.RunID)
	var replies []string
	eventually.Until(t, func() bool {
		allowCards(runID)
		replies = personaReplies(t, b, runID)
		return len(replies) > 0 && strings.Contains(strings.ToUpper(strings.Join(replies, "\n")), steerWord)
	}, 4*time.Minute, time.Second, "the task run never answered with the word the owner sent it mid-turn")
	detail, err := b.Run.Detail(t.Context(), runID, 0, 1)
	require.NoError(t, err)
	t.Logf("turns: %d, replies: %q", detail.Run.Turns, replies)
	require.NoError(t, b.Run.Stop(t.Context(), runID))
}

func personaReplies(t *testing.T, b *bridges.Bridges, runID string) []string {
	t.Helper()
	detail, err := b.Run.Detail(t.Context(), runID, 0, 1000)
	require.NoError(t, err)
	var out []string
	for _, e := range detail.Events {
		if said, ok := e.Event.(domain.RunMessage); ok && said.Role == domain.RoleAssistant {
			out = append(out, said.Text)
		}
	}
	return out
}
