package e2e_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/bridges"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

const (
	realKindsNoProgress = 10 * time.Minute
	realKindsDeadline   = 30 * time.Minute
)

func shellQuoted(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func recordingClaudeWrapper(t *testing.T, dir, claude string) (script, argsDir string) {
	t.Helper()
	argsDir = filepath.Join(dir, "cli-args")
	require.NoError(t, os.MkdirAll(argsDir, 0o755))
	script = filepath.Join(dir, "claude-recorder")
	writeFile(t, dir, "claude-recorder", fmt.Sprintf("#!/bin/sh\nf=$(mktemp %s) || exit 1\nprintf '%%s\\000' \"$@\" > \"$f\"\nexec %s \"$@\"\n", shellQuoted(filepath.Join(argsDir, "arg.XXXXXX")), shellQuoted(claude)))
	require.NoError(t, os.Chmod(script, 0o755))
	return script, argsDir
}

func recordedNulInvocations(t *testing.T, dir string) [][]string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "arg.*"))
	require.NoError(t, err)
	var all [][]string
	for _, file := range files {
		raw, err := os.ReadFile(file)
		require.NoError(t, err)
		all = append(all, strings.Split(strings.TrimSuffix(string(raw), "\x00"), "\x00"))
	}
	return all
}

func TestRealClaude_TheKindsDemoGoalIsPlannedResearchedWrittenAndBuiltOnTheRealCLIWithItsProvenanceIntact(t *testing.T) {
	requireRealCLI(t, "to run the kinds demo goal (about ten runs and 15 to 30 minutes, run with -timeout 45m) against the real claude CLI and your login")
	if deadline, ok := t.Deadline(); ok && time.Until(deadline) < realKindsDeadline+10*time.Minute {
		t.Fatalf("the test deadline leaves %s and the run needs up to %s: pass -timeout 45m, because the CLI runs in its own process group and a timeout panic would leave it running", time.Until(deadline).Round(time.Second), realKindsDeadline+10*time.Minute)
	}
	claude, err := exec.LookPath("claude")
	require.NoError(t, err)
	realHome, err := os.UserHomeDir()
	require.NoError(t, err)
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	ghDir := filepath.Join(base, "bin")
	writeFile(t, ghDir, "gh", recordingGH)
	require.NoError(t, os.Chmod(filepath.Join(ghDir, "gh"), 0o755))
	t.Setenv("PATH", ghDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	source, origin := filepath.Join(base, "source"), filepath.Join(base, "origin.git")
	require.NoError(t, os.MkdirAll(source, 0o755))
	shell(t, base, "git", "init", "--quiet", "--bare", origin)
	shell(t, source, "git", "init", "--quiet", "--initial-branch=main")
	shell(t, source, "git", "config", "user.name", "Owner")
	shell(t, source, "git", "config", "user.email", "owner@example.com")
	shell(t, source, "git", "remote", "add", "origin", "https://github.com/acme/demo.git")
	shell(t, source, "git", "config", "url."+origin+".pushInsteadOf", "https://github.com/acme/demo.git")
	writeFile(t, source, "go.mod", realGoalModule)
	writeFile(t, source, "tiny.go", realGoalSource)
	writeFile(t, source, "tiny_test.go", realGoalTest)
	writeFile(t, source, "README.md", realGoalReadme)
	shell(t, source, "git", "add", ".")
	shell(t, source, "git", "commit", "--quiet", "-m", "base")

	root := filepath.Join(base, "scv-e2e-real-kinds")
	t.Cleanup(func() { removeCliFolders(t, realHome, base) })
	recorder, argsDir := recordingClaudeWrapper(t, base, claude)
	env := []string{"HOME=" + realHome, "PATH=" + os.Getenv("PATH"), "USER=" + os.Getenv("USER"), "LOGNAME=" + os.Getenv("LOGNAME")}
	cfg := realConfig(root, realHome, env)
	cfg.Claude.Binary = recorder
	store := memory.NewStore()
	b, err := bridges.New(t.Context(), cfg, testLogger(), bridges.WithStore(store))
	require.NoError(t, err)
	require.NoError(t, b.Recover(t.Context()))
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	t.Cleanup(func() { logRunsOfTheGoal(t, b) })
	project, err := b.Task.AddProject(t.Context(), task.AddProjectInput{Name: "Tiny", Repository: source, BaseBranch: "main"})
	require.NoError(t, err)

	started := time.Now()
	submitted, err := b.Goal.Submit(t.Context(), project.ID, kindsBrief)
	require.NoError(t, err)
	var view goal.GoalView
	eventually.Until(t, func() bool {
		view, err = b.Goal.Get(t.Context(), submitted.ID)
		return err == nil && (view.State == "proposed" || view.Problem != "")
	}, 7*time.Minute, time.Second, "the host never answered; is claude logged in?")
	require.Equal(t, "proposed", view.State, "the host did not produce a plan: %s", view.Problem)
	t.Logf("the host planned in %s: %d tasks", time.Since(started).Round(time.Second), len(view.Plan.Items))
	var planned []string
	keyOf, waits := map[string]string{}, map[string][]string{}
	for _, item := range view.Plan.Items {
		t.Logf("plan item %s [%s, %s by %s] %s, after %v", item.Key, item.Size, item.Kind, item.Role, item.Title, item.DependsOnKeys)
		planned = append(planned, item.Kind)
		keyOf[item.Kind], waits[item.Key] = item.Key, item.DependsOnKeys
	}
	require.ElementsMatch(t, []string{"research", "document", "code"}, planned, "the host planned one task of each kind")
	require.Contains(t, waits[keyOf["document"]], keyOf["research"], "the document waits for the research")
	require.Contains(t, waits[keyOf["code"]], keyOf["document"], "the code waits for the document")

	approved, err := b.Goal.Approve(t.Context(), submitted.ID)
	require.NoError(t, err)
	require.Equal(t, "running", approved.State)
	approvedAt := time.Now()

	var last string
	lastChange := time.Now()
	eventually.Until(t, func() bool {
		view, err = b.Goal.Get(t.Context(), submitted.ID)
		require.NoError(t, err)
		var states []string
		for _, p := range view.Tasks {
			tv, getErr := b.Task.Get(t.Context(), p.Task)
			require.NoError(t, getErr)
			states = append(states, fmt.Sprintf("%s=%s(a%d)", p.Key, tv.State, tv.Attempts))
			require.Empty(t, tv.Blocker, "task %s reported a block: %s", p.Key, tv.Blocker)
			require.Empty(t, tv.Stalled, "a check of task %s stalled: %s", p.Key, tv.Stalled)
			require.NotEqual(t, "frozen", tv.State, "task %s froze", p.Key)
			require.LessOrEqual(t, tv.Attempts, 3, "task %s used more than its attempts", p.Key)
		}
		if now := strings.Join(states, " "); now != last {
			last, lastChange = now, time.Now()
			t.Logf("%s after approval: %s", time.Since(approvedAt).Round(time.Second), now)
		}
		require.Less(t, time.Since(lastChange), realKindsNoProgress, "no task changed state for %s: %s", realKindsNoProgress, last)
		return view.State == "ready_to_ship"
	}, realKindsDeadline, 2*time.Second, "the goal did not reach ready_to_ship; the logged states show where it stopped")
	t.Logf("ready to ship %s after approval, %s after the goal was typed", time.Since(approvedAt).Round(time.Second), time.Since(started).Round(time.Second))

	_, err = b.Integrate.Ship(t.Context(), domain.GoalID(submitted.ID), domain.StageDraftPR)
	require.NoError(t, err)
	body, err := os.ReadFile(filepath.Join(ghDir, "pr-body.md"))
	require.NoError(t, err, "the pull request body was handed to gh")
	branch := submitted.Branch
	files := strings.Split(shell(t, origin, "git", "ls-tree", "-r", "--name-only", "refs/heads/"+branch), "\n")
	t.Logf("the pushed branch holds %v", files)
	t.Logf("the pull request body:\n%s", body)

	kindsProof{
		b: b, store: store, goalID: submitted.ID, invocations: recordedNulInvocations(t, argsDir),
		prBody: string(body), branchFiles: files,
	}.check(t)
	require.Equal(t, []string{branch}, strings.Fields(shell(t, source, "git", "for-each-ref", "--format=%(refname:lstrip=2)", "refs/heads/scv/")), "only the goal branch stays in the owner's repository, it is the pull request")
}

func TestRecordingClaudeWrapper_RecordsEveryArgumentOfEachProcessAndRunsTheProgramEvenWhenItsPathsHoldQuotesAndDollars(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "it's $HOME `id` here")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	script, argsDir := recordingClaudeWrapper(t, dir, "/bin/echo")

	out, err := exec.Command(script, "--tools", "", "a b\nc").Output()
	require.NoError(t, err)
	_, err = exec.Command(script, "--resume", "s1").Output()
	require.NoError(t, err)

	require.Equal(t, "--tools  a b\nc\n", string(out))
	require.ElementsMatch(t, [][]string{{"--tools", "", "a b\nc"}, {"--resume", "s1"}}, recordedNulInvocations(t, argsDir))
}
