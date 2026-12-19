package e2e_test

import (
	"context"
	"fmt"
	"os"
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
	realGoalBrief = `Add a Version() string function returning "1.0.0" with a test, and document it in the README.`

	realGoalModule = "module example.com/tiny\n\ngo 1.24\n"

	realGoalSource = `package tiny

func Add(a, b int) int {
	return a + b
}
`

	realGoalTest = `package tiny

import "testing"

func TestAdd(t *testing.T) {
	t.Parallel()
	if Add(2, 3) != 5 {
		t.Fatal("2 + 3 should be 5")
	}
}
`

	realGoalReadme = "# Tiny\n\nA tiny Go package with one function, Add.\n"
)

func logRunsOfTheGoal(t *testing.T, b *bridges.Bridges) {
	t.Helper()
	desk, err := everyRun(t, b.Run)
	if err != nil {
		t.Logf("could not read the desk: %v", err)
		return
	}
	for _, r := range desk.Runs {
		t.Logf("run %s persona=%s state=%s ended=%s", r.ID, r.PersonaID, r.State, r.EndedAs)
		detail, err := b.Run.Detail(context.Background(), r.ID, 0, 1000)
		if err != nil {
			continue
		}
		for _, e := range detail.Events {
			switch ev := e.Event.(type) {
			case domain.ToolRequested:
				t.Logf("  %s asked for %s", r.PersonaID, ev.Tool)
			case domain.RunMessage:
				if ev.Role == domain.RoleAssistant {
					t.Logf("  %s said: %s", r.PersonaID, strings.TrimSpace(ev.Text))
				}
			}
		}
	}
}

func TestRealClaude_AOneSentenceGoalIsPlannedBuiltReviewedAndMergedByRealPersonasOnAScratchGoModuleAndReachesReadyToShip(t *testing.T) {
	requireRealCLI(t, "to run against the real claude CLI and your login; add %s=1 to also push the goal branch to a scratch remote", realPushGate)
	realHome, err := os.UserHomeDir()
	require.NoError(t, err)
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	ghDir := filepath.Join(base, "bin")
	writeFile(t, ghDir, "gh", "#!/bin/sh\nexit 1\n")
	require.NoError(t, os.Chmod(filepath.Join(ghDir, "gh"), 0o755))
	t.Setenv("PATH", ghDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	source, origin := filepath.Join(base, "source"), filepath.Join(base, "origin.git")
	require.NoError(t, os.MkdirAll(source, 0o755))
	shell(t, base, "git", "init", "--quiet", "--bare", origin)
	shell(t, source, "git", "init", "--quiet", "--initial-branch=main")
	shell(t, source, "git", "config", "user.name", "Owner")
	shell(t, source, "git", "config", "user.email", "owner@example.com")
	shell(t, source, "git", "remote", "add", "origin", origin)
	writeFile(t, source, "go.mod", realGoalModule)
	writeFile(t, source, "tiny.go", realGoalSource)
	writeFile(t, source, "tiny_test.go", realGoalTest)
	writeFile(t, source, "README.md", realGoalReadme)
	shell(t, source, "git", "add", ".")
	shell(t, source, "git", "commit", "--quiet", "-m", "base")
	ownerTree, ownerHead, ownerIndex := ownerState(t, source)
	ownerRefs := shell(t, source, "git", "for-each-ref")

	root := filepath.Join(base, "scv-e2e-real-goal")
	t.Cleanup(func() { removeCliFolders(t, realHome, base) })
	env := []string{"HOME=" + realHome, "PATH=" + os.Getenv("PATH"), "USER=" + os.Getenv("USER"), "LOGNAME=" + os.Getenv("LOGNAME")}
	cfg := realConfig(root, realHome, env)
	b, err := bridges.New(t.Context(), cfg, testLogger(), bridges.WithStore(memory.NewStore()))
	require.NoError(t, err)
	require.NoError(t, b.Recover(t.Context()))
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	t.Cleanup(func() { logRunsOfTheGoal(t, b) })
	project, err := b.Task.AddProject(t.Context(), task.AddProjectInput{Name: "Tiny", Repository: source, BaseBranch: "main"})
	require.NoError(t, err)

	started := time.Now()
	submitted, err := b.Goal.Submit(t.Context(), project.ID, realGoalBrief)
	require.NoError(t, err)
	var view goal.GoalView
	eventually.Until(t, func() bool {
		view, err = b.Goal.Get(t.Context(), submitted.ID)
		return err == nil && (view.State == "proposed" || view.Problem != "")
	}, 7*time.Minute, time.Second, "the host never answered; is claude logged in?")
	require.Equal(t, "proposed", view.State, "the host did not produce a plan: %s", view.Problem)
	t.Logf("the host planned in %s: %d tasks", time.Since(started).Round(time.Second), len(view.Plan.Items))
	for _, item := range view.Plan.Items {
		t.Logf("plan item %s [%s] %s, after %v: %v", item.Key, item.Size, item.Title, item.DependsOnKeys, item.Criteria)
	}
	require.NotEmpty(t, view.Plan.Items)
	require.LessOrEqual(t, len(view.Plan.Items), 12)
	require.Empty(t, view.Tasks, "the host created no task")

	approved, err := b.Goal.Approve(t.Context(), submitted.ID)
	require.NoError(t, err)
	require.Equal(t, "running", approved.State)
	approvedAt := time.Now()

	var last string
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
			last = now
			t.Logf("%s after approval: %s", time.Since(approvedAt).Round(time.Second), now)
		}
		return view.State == "ready_to_ship"
	}, 20*time.Minute, 2*time.Second, "the goal did not reach ready_to_ship; the logged states show where it stopped")
	t.Logf("ready to ship %s after approval, %s after the goal was typed", time.Since(approvedAt).Round(time.Second), time.Since(started).Round(time.Second))

	for _, p := range view.Tasks {
		require.Equal(t, "done", p.State, p.Key)
		receipts, err := b.Task.Receipts(t.Context(), p.Task)
		require.NoError(t, err)
		reviewed := false
		for _, r := range receipts {
			if r.Gate == "review" && r.Review != nil {
				t.Logf("task %s review: %s, %d findings", p.Key, r.Review.Verdict, len(r.Review.Findings))
				reviewed = reviewed || r.Verdict == "pass"
			}
		}
		require.True(t, reviewed, "task %s has an approving review receipt", p.Key)
	}
	goalRef := "refs/heads/" + submitted.Branch
	awaitRefs(t, source, ownerRefs+"\n"+shell(t, source, "git", "rev-parse", goalRef)+" commit\t"+goalRef, "the owner's refs are untouched before the ship; the goal branch is the one ref added")
	tree, head, index := ownerState(t, source)
	require.Equal(t, ownerTree, tree, "the owner's working tree is byte for byte what it was")
	require.Equal(t, ownerHead, head)
	require.Equal(t, ownerIndex, index)

	integration := source
	branch := submitted.Branch
	checkout := filepath.Join(base, "result")
	shell(t, base, "git", "clone", "--quiet", "--branch", branch, integration, checkout)
	require.NoError(t, versionFunctionReturns(checkout, "1.0.0"), "the goal branch has no function Version that returns 1.0.0")
	require.True(t, someTestCallsVersion(checkout), "no test function on the goal branch calls Version")
	readme, err := os.ReadFile(filepath.Join(checkout, "README.md"))
	require.NoError(t, err)
	require.Contains(t, string(readme), "Version", "the README documents the function")
	if os.Getenv(realPushGate) != "1" {
		t.Logf("stopped at the ship card; set %s=1 to push the goal branch to a scratch remote", realPushGate)
		return
	}
	shipped, err := b.Integrate.Ship(t.Context(), domain.GoalID(submitted.ID), domain.StageDraftPR)
	require.NoError(t, err)
	require.Equal(t, domain.GoalStateShipped, shipped.Goal.State())
	pushed := strings.Fields(shell(t, origin, "git", "for-each-ref", "--format=%(refname) %(objectname)"))
	require.Equal(t, []string{"refs/heads/" + branch, shell(t, integration, "git", "rev-parse", "refs/heads/"+branch)}, pushed, "one branch was pushed and nothing else")
	require.Equal(t, ownerRefs, shell(t, source, "git", "for-each-ref"), "the owner's repository gained no ref from the ship")
}
