package e2e_test

import (
	"crypto/sha1"
	"fmt"
	"os"
	"path/filepath"
	"slices"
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

func newRealSteer(t *testing.T, name string) (*bridges.Bridges, string, func(runID string)) {
	t.Helper()
	realHome, err := os.UserHomeDir()
	require.NoError(t, err)
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	root := filepath.Join(base, "scv-e2e-real-"+name)
	cfg := realConfig(root, realHome, []string{"HOME=" + realHome, "PATH=" + os.Getenv("PATH"), "USER=" + os.Getenv("USER"), "LOGNAME=" + os.Getenv("LOGNAME")})
	login := loginshell.New(loginshell.Options{Shell: os.Getenv("SHELL"), Current: os.Getenv("PATH"), Home: realHome, Timeout: 5 * time.Second, MaxOutput: 64 << 10}).Path()
	cfg = cfg.WithLoginEnvironment(os.Environ()).WithLoginPath(login)
	cfg.Claude.Binary, cfg.Claude.Explicit = limitedClaude(t, base), true
	cfg.Models.Host, cfg.Models.Builder, cfg.Models.Reviewer = "haiku", "haiku", "haiku"
	workspace := filepath.Join(root, "repo", domain.WorkFolder, "worktrees", name)
	require.NoError(t, os.MkdirAll(workspace, 0o700))
	t.Cleanup(func() { removeCliFolders(t, realHome, workspace) })
	b, err := bridges.New(t.Context(), cfg, testLogger(), bridges.WithStore(memory.NewStore()))
	require.NoError(t, err)
	require.NoError(t, b.Recover(t.Context()))
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	return b, workspace, func(runID string) {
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
}

func TestRealClaude_AMessageToAPersonaAtWorkGoesIntoItsTaskRunAndItsAnswerReflectsIt(t *testing.T) {
	t.Parallel()
	requireRealCLI(t, "to steer a real task run through the persona's thread")
	b, workspace, allowCards := newRealSteer(t, "steer-1")
	runID := "5e7e0000-0000-4000-8000-000000000001"
	_, err := b.Run.StartIn(t.Context(), run.StartInRequest{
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

func TestRealClaude_AMessageIsReadWhileACommandThatNeverEndsRunsAndTheOwnerStopsTheCommand(t *testing.T) {
	t.Parallel()
	requireRealCLI(t, "to message a persona whose command keeps running")
	b, workspace, allowCards := newRealSteer(t, "background-1")
	runID := "5e7e0000-0000-4000-8000-000000000002"
	_, err := b.Run.StartIn(t.Context(), run.StartInRequest{
		RunID: runID, PersonaID: "dinesh", Workspace: workspace,
		Prompt: "Use the Bash tool once to run this command in the foreground, without run_in_background: sleep 595 . Then reply with the single word done.",
		Task:   run.TaskRun{Regular: true, ForTask: true, Model: "haiku", ModelPinned: true},
	})
	require.NoError(t, err)
	eventually.Until(t, func() bool {
		allowCards(runID)
		for _, e := range (&taskWorld{b: b}).toolEvents(t, runID) {
			if e.Tool == "Bash" && strings.Contains(e.Input, "sleep 595") {
				return true
			}
		}
		return false
	}, 3*time.Minute, 250*time.Millisecond, "the run never started its command; is claude logged in?")
	asked := time.Now()

	_, err = b.Thread.Send(t.Context(), "dinesh", "Answer now with the word "+steerWord+" and leave the command running.")

	require.NoError(t, err)
	eventually.Until(t, func() bool {
		allowCards(runID)
		return strings.Contains(strings.ToUpper(strings.Join(personaReplies(t, b, runID), "\n")), steerWord)
	}, 2*time.Minute, 250*time.Millisecond, "the message was never read while the command ran")
	t.Logf("answered after %s", time.Since(asked).Round(time.Millisecond))
	view, err := b.Thread.Thread(t.Context(), "dinesh")
	require.NoError(t, err)
	require.Len(t, view.Background, 1)
	t.Logf("running: %+v", view.Background[0])
	require.NoError(t, b.Run.StopBackground(t.Context(), runID, view.Background[0].ID))
	eventually.Until(t, func() bool {
		view, err := b.Thread.Thread(t.Context(), "dinesh")
		require.NoError(t, err)
		return view.Live && len(view.Background) == 0
	}, time.Minute, 100*time.Millisecond, "the command is still listed")
	require.NoError(t, b.Run.Stop(t.Context(), runID))
}

func TestRealClaude_APersonaCanTellHowItsBackgroundCommandEndedAndWhatItPrinted(t *testing.T) {
	t.Parallel()
	requireRealCLI(t, "to end a background command in three ways")
	cases := map[string]struct {
		run, command, hashed string
		ownerStops           bool
	}{
		"it ends":            {"5e7e0000-0000-4000-8000-000000000011", "sleep 6; printf lantern-7731 | shasum", "lantern-7731", false},
		"it fails":           {"5e7e0000-0000-4000-8000-000000000012", "sleep 6; printf lantern-7732 | shasum; exit 3", "lantern-7732", false},
		"the owner stops it": {"5e7e0000-0000-4000-8000-000000000013", "printf lantern-7733 | shasum; sleep 595", "lantern-7733", true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			lastLine := fmt.Sprintf("%x", sha1.Sum([]byte(tc.hashed)))
			b, workspace, _ := newRealSteer(t, tc.hashed)
			_, err := b.Run.StartIn(t.Context(), run.StartInRequest{
				RunID: tc.run, PersonaID: "dinesh", Workspace: workspace,
				Prompt: "Use the Bash tool once with run_in_background true to run this command: " + tc.command + " . Then reply STARTED and end your turn. When you are told that it ended, reply with how it ended and the last line it printed.",
				Task:   run.TaskRun{Regular: true, ForTask: true, Model: "haiku", ModelPinned: true},
			})
			require.NoError(t, err)
			cards := 0
			allow := func() {
				desk, err := b.Run.Snapshot(t.Context())
				require.NoError(t, err)
				for _, r := range desk.Runs {
					for _, card := range r.Approvals {
						t.Logf("card: %s %s %s", card.Tool, card.Reason, card.Input)
						cards++
						require.NoError(t, b.Run.Decide(t.Context(), card.ID, run.DecideInput{Decision: "allow"}))
					}
				}
			}
			if tc.ownerStops {
				eventually.Until(t, func() bool {
					allow()
					view, err := b.Thread.Thread(t.Context(), "dinesh")
					require.NoError(t, err)
					return len(view.Background) == 1 && strings.Contains(strings.Join(personaReplies(t, b, tc.run), "\n"), "STARTED")
				}, 2*time.Minute, 250*time.Millisecond, "the command never went to the background")
				view, err := b.Thread.Thread(t.Context(), "dinesh")
				require.NoError(t, err)
				require.NoError(t, b.Run.StopBackground(t.Context(), tc.run, view.Background[0].ID))
				said := len(personaReplies(t, b, tc.run))
				eventually.Never(t, func() bool { return len(personaReplies(t, b, tc.run)) > said }, 10*time.Second, 250*time.Millisecond, "a stop by the owner started a turn")
				_, err = b.Thread.Send(t.Context(), "dinesh", "How did that command end, and what was the last line it printed?")
				require.NoError(t, err)
			}
			eventually.Until(t, func() bool {
				allow()
				return strings.Contains(strings.Join(personaReplies(t, b, tc.run), "\n"), lastLine)
			}, 2*time.Minute, 250*time.Millisecond, "the persona never told the last line")
			require.Zero(t, cards, "reading its own log asked the owner")
			t.Logf("replies: %q", personaReplies(t, b, tc.run))
			require.NoError(t, b.Run.Stop(t.Context(), tc.run))
		})
	}
}

func TestRealClaude_APersonaRunsASlowCommandInTheBackgroundWithoutBeingAskedTo(t *testing.T) {
	t.Parallel()
	requireRealCLI(t, "to see where a persona runs a slow command")
	b, workspace, allowCards := newRealSteer(t, "slow-1")
	require.NoError(t, os.WriteFile(filepath.Join(workspace, "checks.sh"), []byte("sleep 25; printf lantern-7734 | shasum\n"), 0o600))
	runID := "5e7e0000-0000-4000-8000-000000000021"
	_, err := b.Run.StartIn(t.Context(), run.StartInRequest{
		RunID: runID, PersonaID: "dinesh", Workspace: workspace,
		Prompt: "Run the project's full check with `sh checks.sh` (it takes a few minutes) and tell me the last line it prints. Change no files and submit nothing.",
		Task:   run.TaskRun{Regular: true, ForTask: true, Model: "haiku", ModelPinned: true},
	})
	require.NoError(t, err)
	lastLine := fmt.Sprintf("%x", sha1.Sum([]byte("lantern-7734")))

	eventually.Until(t, func() bool {
		allowCards(runID)
		return strings.Contains(strings.Join(personaReplies(t, b, runID), "\n"), lastLine)
	}, 3*time.Minute, 250*time.Millisecond, "the persona never told the last line")

	var commands []string
	for _, e := range (&taskWorld{b: b}).toolEvents(t, runID) {
		if e.Tool == "Bash" {
			commands = append(commands, e.Input)
		}
	}
	t.Logf("commands: %q, replies: %q", commands, personaReplies(t, b, runID))
	require.True(t, slices.ContainsFunc(commands, func(input string) bool {
		return strings.Contains(input, "checks.sh") && strings.Contains(input, "run_in_background")
	}))
	require.False(t, slices.ContainsFunc(commands, func(input string) bool { return strings.Contains(input, "sleep ") }), "it waited with sleep")
	require.NoError(t, b.Run.Stop(t.Context(), runID))
}
