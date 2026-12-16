package e2e_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/bridges"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/thread"
)

func TestRealAntigravity_AnAntigravityPersonaOnTheOwnersOwnSetupAnswersATurn(t *testing.T) {
	t.Parallel()
	requireRealCLI(t, "to run an Antigravity persona on your own Antigravity setup (~/.gemini/antigravity-cli); it makes one short conversation turn")
	realHome, err := os.UserHomeDir()
	require.NoError(t, err)
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	env := []string{"HOME=" + realHome, "PATH=" + os.Getenv("PATH"), "USER=" + os.Getenv("USER"), "LOGNAME=" + os.Getenv("LOGNAME")}
	cfg := realConfig(filepath.Join(base, "scv-e2e-real-antigravity-ownsetup"), realHome, env)
	cfg.Claude.Login = env
	b, err := bridges.New(t.Context(), cfg, testLogger(), bridges.WithStore(memory.NewStore()))
	require.NoError(t, err)
	require.NoError(t, b.Recover(t.Context()))
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	_, err = b.Roster.SetRuntime(t.Context(), "dinesh", "antigravity")
	require.NoError(t, err)
	_, err = b.Roster.SetOwnSetup(t.Context(), "dinesh", true)
	require.NoError(t, err)

	sent, err := b.Thread.Send(t.Context(), "dinesh", "Reply with exactly the word: ready")
	require.NoError(t, err)

	var answer string
	eventually.Until(t, func() bool {
		view, err := b.Thread.Thread(t.Context(), "dinesh")
		require.NoError(t, err)
		for _, item := range view.Items {
			if item.Kind == thread.ItemPersona && item.Run == sent.RunID && strings.TrimSpace(item.Text) != "" {
				answer = item.Text
			}
		}
		detail, err := b.Run.Detail(t.Context(), sent.RunID, 0, 1)
		require.NoError(t, err)
		return answer != "" && !detail.Run.TurnRunning
	}, 5*time.Minute, time.Second, "the Antigravity persona did not answer; is agy signed in?")
	require.NoError(t, b.Run.Stop(t.Context(), sent.RunID))
	t.Logf("answer: %q", answer)

	require.Contains(t, strings.ToLower(answer), "ready")
}
