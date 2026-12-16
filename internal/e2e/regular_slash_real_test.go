package e2e_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/bridges"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
)

func TestRealClaude_AProjectCommandGoesThroughResumeIsRefusedAndClearStartsANewConversation(t *testing.T) {
	t.Parallel()
	requireRealCLI(t, "to run against the real claude CLI and your login")
	realHome, err := os.UserHomeDir()
	require.NoError(t, err)
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	root := filepath.Join(base, "scv-e2e-real-slash")
	cfg := realConfig(root, realHome, []string{"HOME=" + realHome, "PATH=" + os.Getenv("PATH"), "USER=" + os.Getenv("USER"), "LOGNAME=" + os.Getenv("LOGNAME")})
	cfg = cfg.WithLoginEnvironment(os.Environ())
	cfg.Claude.Binary, cfg.Claude.Explicit = limitedClaude(t, base), true
	cfg.Models.Host, cfg.Models.Builder, cfg.Models.Reviewer = "haiku", "haiku", "haiku"
	persona := filepath.Join(cfg.PersonaDir(), "celeste")
	t.Cleanup(func() { removeCliFolders(t, realHome, persona) })
	require.NoError(t, os.MkdirAll(filepath.Join(persona, ".claude", "commands"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(persona, ".claude", "commands", "fruit.md"), []byte("Reply with exactly the single word kiwi and nothing else.\n"), 0o600))
	b, err := bridges.New(t.Context(), cfg, testLogger(), bridges.WithStore(memory.NewStore()))
	require.NoError(t, err)
	require.NoError(t, b.Recover(t.Context()))
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	_, err = b.Roster.Add(t.Context(), roster.AddInput{ID: "celeste", Name: "Celeste", Role: "pm"})
	require.NoError(t, err)

	turn := func(runID string, n int) {
		eventually.Until(t, func() bool {
			detail, err := b.Run.Detail(t.Context(), runID, 0, 1)
			require.NoError(t, err)
			return detail.Run.Turns >= n && !detail.Run.TurnRunning
		}, 4*time.Minute, time.Second, "no answer; is claude logged in?")
	}
	conversation := func() string {
		view, err := b.Thread.Thread(t.Context(), "celeste")
		require.NoError(t, err)
		return view.Conversation
	}
	answers := func(runID string) []string {
		texts, _ := (&taskWorld{b: b}).runTexts(t, runID)
		return texts
	}

	first, err := b.Thread.Send(t.Context(), "celeste", "Remember the code word plum. Reply with the single word noted.")
	require.NoError(t, err)
	turn(first.RunID, 1)
	before := conversation()
	t.Logf("first run %s, conversation %s, answers %q", first.RunID, before, answers(first.RunID))

	_, err = b.Thread.Send(t.Context(), "celeste", "/fruit")
	require.NoError(t, err)
	turn(first.RunID, 2)
	t.Logf("answers after /fruit: %q", answers(first.RunID))
	require.True(t, hasText(answers(first.RunID), "kiwi"), "the project command did not reach the CLI as a command")

	_, err = b.Thread.Send(t.Context(), "celeste", "/resume")
	require.ErrorIs(t, err, domain.ErrInvalid)
	t.Logf("/resume: %v", err)

	cleared, err := b.Thread.Send(t.Context(), "celeste", "/clear")
	require.NoError(t, err)
	require.Empty(t, cleared.RunID)
	ended, err := b.Run.Detail(t.Context(), first.RunID, 0, 1)
	require.NoError(t, err)
	require.Equal(t, "ended", ended.Run.State, "the chat was stopped")
	t.Logf("after /clear: run %s, conversation %q (was %s)", ended.Run.State, conversation(), before)
	require.NotEqual(t, before, conversation())

	again, err := b.Thread.Send(t.Context(), "celeste", "What was the code word I asked you to remember earlier in this conversation? Answer with that word only, or the word none if you do not know.")
	require.NoError(t, err)
	require.NotEqual(t, first.RunID, again.RunID)
	turn(again.RunID, 1)
	fresh, err := b.Run.Detail(t.Context(), again.RunID, 0, 1)
	require.NoError(t, err)
	t.Logf("new run %s resumes %t, answers %q, conversation %s", again.RunID, fresh.Run.Resumes, answers(again.RunID), conversation())
	require.False(t, fresh.Run.Resumes, "the new run starts a new session")
	require.False(t, hasText(answers(again.RunID), "plum"), "the new conversation does not know the old one")
}
