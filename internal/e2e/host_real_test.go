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
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

const tinyService = `package main

import "net/http"

func main() {
	http.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })
	http.ListenAndServe(":8080", nil)
}
`

func TestRealClaude_TheHostPlansInACopyOfTheRepositoryAndHandsInAValidPlanThroughPlanPropose(t *testing.T) {
	requireRealCLI(t, "to run against the real claude CLI and your login")
	realHome, err := os.UserHomeDir()
	require.NoError(t, err)
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	source := filepath.Join(base, "source")
	require.NoError(t, os.MkdirAll(source, 0o755))
	shell(t, source, "git", "init", "--quiet", "--initial-branch=main")
	shell(t, source, "git", "config", "user.name", "Owner")
	shell(t, source, "git", "config", "user.email", "owner@example.com")
	writeFile(t, source, "README.md", "# Tiny service\n\nA small HTTP service with one /health endpoint.\n")
	writeFile(t, source, "main.go", tinyService)
	shell(t, source, "git", "add", ".")
	shell(t, source, "git", "commit", "--quiet", "-m", "base")
	ownerBefore := freezeOwnerFiles(t, source)
	gitBefore := gitFacts(t, source)

	root := filepath.Join(base, "scv-e2e-real-host")
	env := []string{"HOME=" + realHome, "PATH=" + os.Getenv("PATH"), "USER=" + os.Getenv("USER"), "LOGNAME=" + os.Getenv("LOGNAME")}
	cfg := realConfig(root, realHome, env)
	b, err := bridges.New(t.Context(), cfg, testLogger(), bridges.WithStore(memory.NewStore()))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	project, err := b.Task.AddProject(t.Context(), task.AddProjectInput{Name: "Tiny", Repository: source, BaseBranch: "main"})
	require.NoError(t, err)

	submitted, err := b.Goal.Submit(t.Context(), project.ID, "Add a /version endpoint to this service that answers with the version string 1.0.0.")
	require.NoError(t, err)
	var view goal.GoalView
	eventually.Until(t, func() bool {
		view, err = b.Goal.Get(t.Context(), submitted.ID)
		return err == nil && (view.State == "proposed" || view.Problem != "")
	}, 6*time.Minute, 500*time.Millisecond)

	desk, err := everyRun(t, b.Run)
	require.NoError(t, err)
	for _, r := range desk.Runs {
		t.Cleanup(func() { removeCliFolders(t, realHome, r.Workspace) })
		detail, detailErr := b.Run.Detail(t.Context(), r.ID, 0, 1000)
		require.NoError(t, detailErr)
		for _, e := range detail.Events {
			switch ev := e.Event.(type) {
			case domain.RunInitValidated:
				t.Logf("the CLI's init message lists these tools: %q", ev.Tools)
			case domain.ToolRequested:
				t.Logf("the host called: %s", ev.Tool)
			case domain.RunMessage:
				if ev.Role == domain.RoleAssistant {
					t.Logf("host said: %s", strings.TrimSpace(ev.Text))
				}
			}
		}
	}
	require.Equal(t, "proposed", view.State, "the host did not produce a plan: %s", view.Problem)
	require.NotEmpty(t, view.Plan.Items)
	require.LessOrEqual(t, len(view.Plan.Items), 12)
	for _, item := range view.Plan.Items {
		t.Logf("plan item %s [%s] %s, after %v: %s", item.Key, item.Size, item.Title, item.DependsOnKeys, item.Criteria)
		require.NotEmpty(t, item.Criteria, item.Key)
		require.Equal(t, "builder", item.Role)
	}

	require.Len(t, desk.Runs, 1)
	detail, err := b.Run.Detail(t.Context(), desk.Runs[0].ID, 0, 1000)
	require.NoError(t, err)
	var announced, requested []string
	for _, e := range detail.Events {
		switch ev := e.Event.(type) {
		case domain.RunInitValidated:
			announced = ev.Tools
		case domain.ToolRequested:
			requested = append(requested, ev.Tool)
		}
	}
	require.Contains(t, announced, "mcp__scv__plan_propose", "the gateway gave the host its hand-in")
	require.Contains(t, requested, "mcp__scv__plan_propose", "the plan came in through plan_propose: %v", requested)
	require.Equal(t, filepath.Join(source, ".scv", "worktrees", "host-"+desk.Runs[0].ID), desk.Runs[0].Workspace, "the host planned in a detached worktree of the repository")
	eventually.Until(t, func() bool { _, err := os.Stat(desk.Runs[0].Workspace); return os.IsNotExist(err) }, time.Minute, 500*time.Millisecond, "the copy goes when planning ends")
	require.Equal(t, ownerBefore, freezeOwnerFiles(t, source), "the owner's files are byte for byte what they were")
	require.Equal(t, gitBefore, gitFacts(t, source), "the host made no commit, branch, tag, stash or ref, moved no HEAD and changed no setting of the repository")
}

func gitFacts(t *testing.T, repo string) []string {
	t.Helper()
	return []string{
		shell(t, repo, "git", "symbolic-ref", "HEAD"),
		shell(t, repo, "git", "rev-parse", "HEAD"),
		shell(t, repo, "git", "for-each-ref", "--format=%(refname) %(objectname)"),
		shell(t, repo, "git", "config", "--local", "--list"),
		shell(t, repo, "git", "cat-file", "--batch-all-objects", "--batch-check=%(objecttype) %(objectname)"),
	}
}
