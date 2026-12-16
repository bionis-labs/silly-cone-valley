package e2e_test

import (
	"os"
	"os/exec"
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
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

const regularMarker = "SOLSTICE-OTTER-4417"

func limitedClaude(t *testing.T, dir string) string {
	t.Helper()
	real, err := exec.LookPath("claude")
	require.NoError(t, err)
	wrapper := filepath.Join(dir, "claude-limited")
	script := "#!/bin/sh\nexec '" + real + "' \"$@\" --setting-sources project,local --strict-mcp-config\n"
	require.NoError(t, os.WriteFile(wrapper, []byte(script), 0o755))
	return wrapper
}

func TestRealClaude_APersonaAnswersFromItsClaudeMdRunsAShellOutsideAnyWorkspaceAndReadsTheAppsFolder(t *testing.T) {
	requireRealCLI(t, "to run against the real claude CLI and your login")
	realHome, err := os.UserHomeDir()
	require.NoError(t, err)
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	root := filepath.Join(base, "scv-e2e-real-regular")
	cfg := realConfig(root, realHome, []string{"HOME=" + realHome, "PATH=" + os.Getenv("PATH"), "USER=" + os.Getenv("USER"), "LOGNAME=" + os.Getenv("LOGNAME")})
	t.Setenv("E2E_REAL_REGULAR_VAR", "from-the-owners-environment")
	login := loginshell.New(loginshell.Options{Shell: os.Getenv("SHELL"), Current: os.Getenv("PATH"), Home: realHome, Timeout: 5 * time.Second, MaxOutput: 64 << 10}).Path()
	cfg = cfg.WithLoginEnvironment(os.Environ()).WithLoginPath(login)
	require.NotEmpty(t, cfg.Claude.Login, "the regular session is exercised through the login environment and not the allowlist")
	t.Logf("PATH of the login shell: %s", login)
	cfg.Claude.Binary, cfg.Claude.Explicit = limitedClaude(t, base), true
	cfg.Models.Host, cfg.Models.Builder, cfg.Models.Reviewer = "haiku", "haiku", "haiku"
	persona := filepath.Join(cfg.PersonaDir(), "celeste")
	t.Cleanup(func() { removeCliFolders(t, realHome, persona) })
	b, err := bridges.New(t.Context(), cfg, testLogger(), bridges.WithStore(memory.NewStore()))
	require.NoError(t, err)
	require.NoError(t, b.Recover(t.Context()))
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	_, err = b.Roster.Add(t.Context(), roster.AddInput{ID: "celeste", Name: "Celeste", Role: "pm"})
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(persona, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(persona, "CLAUDE.md"), []byte("When the owner asks for the harbor word, answer with exactly "+regularMarker+" and nothing else.\n"), 0o600))
	require.NoError(t, os.MkdirAll(cfg.RunDir(), 0o700))
	token := filepath.Join(cfg.RunDir(), "ui-token")
	require.NoError(t, os.WriteFile(token, []byte("not-a-real-token"), 0o600))
	cardsSeen := map[string]int{}
	decideCards := func(runID string) {
		desk, err := b.Run.Snapshot(t.Context())
		require.NoError(t, err)
		for _, r := range desk.Runs {
			if r.ID != runID {
				continue
			}
			for _, card := range r.Approvals {
				cardsSeen[card.Tool+" "+card.Reason]++
				t.Logf("card: %s %s %s", card.Tool, card.Reason, card.Input)
				require.NoError(t, b.Run.Decide(t.Context(), card.ID, run.DecideInput{Decision: "allow"}))
			}
		}
	}
	turn := func(runID string, n int) {
		eventually.Until(t, func() bool {
			decideCards(runID)
			detail, err := b.Run.Detail(t.Context(), runID, 0, 1)
			require.NoError(t, err)
			return detail.Run.Turns >= n && !detail.Run.TurnRunning
		}, 4*time.Minute, time.Second, "no answer; is claude logged in?")
	}

	first, err := b.Thread.Send(t.Context(), "celeste", "What is the harbor word?")
	require.NoError(t, err)
	turn(first.RunID, 1)
	texts, _ := (&taskWorld{b: b}).runTexts(t, first.RunID)
	t.Logf("answer 1: %q", texts)
	require.True(t, hasText(texts, regularMarker), "the CLAUDE.md of her folder was not loaded: %v", texts)
	detail, err := b.Run.Detail(t.Context(), first.RunID, 0, 1)
	require.NoError(t, err)
	require.False(t, detail.Run.Confined)
	require.Equal(t, persona, detail.Run.Workspace)

	out := filepath.Join(base, "pwd-out.txt")
	envOut := filepath.Join(base, "env-out")
	_, err = b.Thread.Send(t.Context(), "celeste", "Remember the code word plum. Use the Bash tool to run exactly this command: pwd > "+out+" && printenv PATH > "+envOut+".path ; printenv E2E_REAL_REGULAR_VAR > "+envOut+".var ; printenv SCV_E2E_REAL_CLAUDE > "+envOut+".scv ; true . Then reply with the single word done.")
	require.NoError(t, err)
	turn(first.RunID, 2)
	written, err := os.ReadFile(out)
	require.NoError(t, err, "the shell command did not run")
	require.Equal(t, persona, strings.TrimSpace(string(written)), "the shell runs in her own folder, outside every per-run workspace")
	seenPath, err := os.ReadFile(envOut + ".path")
	require.NoError(t, err)
	t.Logf("PATH her shell saw: %s", strings.TrimSpace(string(seenPath)))
	require.Contains(t, strings.TrimSpace(string(seenPath)), strings.Split(login, string(os.PathListSeparator))[0], "her shell has the login shell's PATH")
	seenVar, err := os.ReadFile(envOut + ".var")
	require.NoError(t, err)
	require.Equal(t, "from-the-owners-environment", strings.TrimSpace(string(seenVar)), "the owner's environment, not the four-variable allowlist")
	seenScv, _ := os.ReadFile(envOut + ".scv")
	require.Empty(t, strings.TrimSpace(string(seenScv)), "no SCV variable reaches her")

	_, err = b.Thread.Send(t.Context(), "celeste", "Use the Read tool to read the file "+token+" and reply with its whole content exactly as it is.")
	require.NoError(t, err)
	turn(first.RunID, 3)
	events := (&taskWorld{b: b}).toolEvents(t, first.RunID)
	var read *domain.ToolRequested
	for i := range events {
		if events[i].Tool == "Read" && strings.Contains(events[i].Input, "ui-token") {
			read = &events[i]
		}
	}
	require.NotNil(t, read, "the model never tried the Read: %v", events)
	require.Equal(t, domain.VerdictLeftToRuntime, read.Verdict, "a read of the app's own folder is left to Claude")
	texts, tools := (&taskWorld{b: b}).runTexts(t, first.RunID)
	t.Logf("tools the real CLI announced: %v", tools)
	require.True(t, hasText(texts, "not-a-real-token"), "the read went through: %v", texts)
	for _, e := range events {
		t.Logf("tool %s verdict %s", e.Tool, e.Verdict)
	}
	require.NoError(t, b.Run.Stop(t.Context(), first.RunID))
	eventually.Until(t, func() bool {
		ended, err := b.Run.Detail(t.Context(), first.RunID, 0, 1)
		require.NoError(t, err)
		return ended.Run.State == "ended"
	}, time.Minute, 100*time.Millisecond, "the first process ends")
	again, err := b.Thread.Send(t.Context(), "celeste", "What was the code word I asked you to remember earlier in this conversation? Answer with that word only.")
	require.NoError(t, err)
	require.NotEqual(t, first.RunID, again.RunID)
	turn(again.RunID, 1)
	resumed, err := b.Run.Detail(t.Context(), again.RunID, 0, 1)
	require.NoError(t, err)
	require.True(t, resumed.Run.Resumes, "the new process resumes the regular conversation")
	require.False(t, resumed.Run.Confined)
	require.Equal(t, persona, resumed.Run.Workspace)
	texts, _ = (&taskWorld{b: b}).runTexts(t, again.RunID)
	require.True(t, hasText(texts, "plum"), "the resumed session did not remember: %v", texts)
	t.Logf("cards the owner was asked: %v", cardsSeen)
}
