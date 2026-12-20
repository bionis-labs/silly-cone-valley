package e2e_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/bridges"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

type keepWorld struct {
	b     *bridges.Bridges
	keeps map[string]string
	asked map[string]int
	runs  map[string][]domain.RunID
}

func (w *keepWorld) decideCards(t *testing.T, runID string) {
	t.Helper()
	desk, err := w.b.Run.Snapshot(t.Context())
	require.NoError(t, err)
	for _, r := range desk.Runs {
		if r.ID != runID {
			continue
		}
		for _, card := range r.Approvals {
			keep := ""
			for command, chosen := range w.keeps {
				if strings.Contains(card.Input, command) && slices.Contains(card.Keeps, chosen) {
					keep = chosen
				}
			}
			w.asked[card.Input]++
			t.Logf("card in run %s: %s %s rules %v keeps %v, answered with keep %q", runID, card.Reason, card.Input, card.Rules, card.Keeps, keep)
			require.NoError(t, w.b.Run.Decide(t.Context(), card.ID, run.DecideInput{Decision: "allow", Keep: keep}))
		}
	}
}

func (w *keepWorld) turn(t *testing.T, runID string, n int) {
	t.Helper()
	eventually.Until(t, func() bool {
		w.decideCards(t, runID)
		detail, err := w.b.Run.Detail(t.Context(), runID, 0, 1)
		require.NoError(t, err)
		return detail.Run.Turns >= n && !detail.Run.TurnRunning
	}, 4*time.Minute, time.Second, "no answer; is claude logged in?")
}

func (w *keepWorld) stop(t *testing.T, runID string) {
	t.Helper()
	require.NoError(t, w.b.Run.Stop(t.Context(), runID))
	eventually.Until(t, func() bool {
		detail, err := w.b.Run.Detail(t.Context(), runID, 0, 1)
		require.NoError(t, err)
		return detail.Run.State == "ended"
	}, time.Minute, 100*time.Millisecond, "the run ends")
}

func (w *keepWorld) start(t *testing.T, persona, workspace string, forTask bool, prompt string) string {
	t.Helper()
	view, err := w.b.Run.StartIn(t.Context(), run.StartInRequest{
		RunID: w.b.Environment.NewID(), PersonaID: persona, Workspace: workspace, Prompt: prompt,
		Task: run.TaskRun{Regular: true, ForTask: forTask, TaskRuns: slices.Clone(w.runs[workspace]), Model: "haiku", ModelPinned: true},
	})
	require.NoError(t, err)
	w.runs[workspace] = append(w.runs[workspace], domain.RunID(view.ID))
	return view.ID
}

func touch(file string) string {
	return "Use the Bash tool to run exactly this command and nothing else: touch " + file + " . Then reply with the single word done."
}

func compound(file string) string {
	return `Use the Bash tool once to run exactly this one command, unchanged and nothing else: touch "c (1) x.txt" && touch ` + file + ` . Then reply with the single word done.`
}

func TestRealClaude_AnAllowKeptForTheTaskIsNotAskedAgainInTheTasksRunsAndAnAlwaysIsWrittenToTheRepositorysLocalSettings(t *testing.T) {
	t.Parallel()
	requireRealCLI(t, "to run against the real claude CLI and your login")
	realHome, err := os.UserHomeDir()
	require.NoError(t, err)
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	repo := filepath.Join(base, "scv-e2e-real-keeps-repo")
	require.NoError(t, os.MkdirAll(repo, 0o755))
	git := func(dir string, args ...string) {
		out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
		require.NoError(t, err, string(out))
	}
	git(repo, "init", "--quiet", "--initial-branch=main")
	require.NoError(t, os.WriteFile(filepath.Join(repo, "README.md"), []byte("keeps\n"), 0o644))
	git(repo, "add", "README.md")
	git(repo, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "--quiet", "-m", "init")
	task := filepath.Join(repo, ".scv", "worktrees", "t1")
	other := filepath.Join(repo, ".scv", "worktrees", "t2")
	git(repo, "worktree", "add", "--quiet", "--detach", task)
	git(repo, "worktree", "add", "--quiet", "--detach", other)
	t.Cleanup(func() {
		removeCliFolders(t, realHome, task)
		removeCliFolders(t, realHome, other)
	})

	cfg := realConfig(filepath.Join(base, "scv-e2e-real-keeps"), realHome, []string{"HOME=" + realHome, "PATH=" + os.Getenv("PATH"), "USER=" + os.Getenv("USER"), "LOGNAME=" + os.Getenv("LOGNAME")})
	cfg = cfg.WithLoginEnvironment(os.Environ())
	cfg.Claude.Binary, cfg.Claude.Explicit = limitedClaude(t, base), true
	cfg.Models.Host, cfg.Models.Builder, cfg.Models.Reviewer = "haiku", "haiku", "haiku"
	b, err := bridges.New(t.Context(), cfg, testLogger(), bridges.WithStore(memory.NewStore()))
	require.NoError(t, err)
	require.NoError(t, b.Recover(t.Context()))
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	for _, id := range []string{"dinesh", "gilfoyle", "richard"} {
		_, err := b.Roster.SetOwnSetup(t.Context(), id, true)
		require.NoError(t, err)
	}
	w := &keepWorld{b: b, keeps: map[string]string{"touch a.txt": "task", "touch b.txt": "always", "touch c.txt": "task"}, asked: map[string]int{}, runs: map[string][]domain.RunID{}}

	first := w.start(t, "dinesh", task, true, touch("a.txt"))
	w.turn(t, first, 1)
	require.FileExists(t, filepath.Join(task, "a.txt"))
	require.NoError(t, os.Remove(filepath.Join(task, "a.txt")))
	require.NoError(t, b.Run.Send(t.Context(), first, touch("a.txt")))
	w.turn(t, first, 2)
	require.FileExists(t, filepath.Join(task, "a.txt"), "the second touch ran")
	require.Equal(t, 1, w.countOf("touch a.txt"), "the same run asks once")
	require.NoError(t, b.Run.Send(t.Context(), first, compound("c.txt")))
	w.turn(t, first, 3)
	require.FileExists(t, filepath.Join(task, "c.txt"))
	require.Equal(t, 1, w.countOf("touch c.txt"))
	w.stop(t, first)

	second := w.start(t, "gilfoyle", task, true, touch("a.txt"))
	w.turn(t, second, 1)
	require.Equal(t, 1, w.countOf("touch a.txt"), "the task's next run is not asked again")
	require.NoError(t, os.Remove(filepath.Join(task, "c.txt")))
	require.NoError(t, b.Run.Send(t.Context(), second, compound("c.txt")))
	w.turn(t, second, 2)
	require.FileExists(t, filepath.Join(task, "c.txt"), "the compound command ran again")
	require.Equal(t, 1, w.countOf("touch c.txt"), "a kept rule with parentheses and && inside reaches the task's next run whole")
	require.NoError(t, b.Run.Send(t.Context(), second, touch("b.txt")))
	w.turn(t, second, 3)
	require.FileExists(t, filepath.Join(task, "b.txt"))
	require.Equal(t, 1, w.countOf("touch b.txt"))
	w.stop(t, second)

	settings, err := os.ReadFile(filepath.Join(repo, ".claude", "settings.local.json"))
	require.NoError(t, err, "Always allow writes the repository's local settings")
	t.Logf("%s/.claude/settings.local.json: %s", repo, settings)
	require.Contains(t, string(settings), "Bash(touch b.txt)")
	require.NotContains(t, string(settings), "Bash(touch a.txt)", "a rule kept for the task stays out of the file")
	require.NotContains(t, string(settings), "touch c.txt", "a rule kept for the task stays out of the file")
	require.NoFileExists(t, filepath.Join(task, ".claude", "settings.local.json"))

	third := w.start(t, "richard", other, false, touch("b.txt")+" Then also run exactly: touch a.txt")
	w.turn(t, third, 1)
	require.FileExists(t, filepath.Join(other, "b.txt"))
	require.Equal(t, 1, w.countOf("touch b.txt"), "another worktree of the repository is not asked again for the always rule")
	require.Equal(t, 2, w.countOf("touch a.txt"), "but the rule kept for the task does not reach another worktree")
	t.Logf("cards the owner was asked: %v", w.asked)
}

func (w *keepWorld) countOf(command string) int {
	n := 0
	for input, count := range w.asked {
		if strings.Contains(input, command) {
			n += count
		}
	}
	return n
}
