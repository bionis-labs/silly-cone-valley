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

func TestRealClaude_TheHostAnswersAGoalThatOnlyAsksAQuestionWithGoalReplyAndPlansNothing(t *testing.T) {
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

	root := filepath.Join(base, "scv-e2e-real-reply")
	env := []string{"HOME=" + realHome, "PATH=" + os.Getenv("PATH"), "USER=" + os.Getenv("USER"), "LOGNAME=" + os.Getenv("LOGNAME")}
	b, err := bridges.New(t.Context(), realConfig(root, realHome, env), testLogger(), bridges.WithStore(memory.NewStore()))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	project, err := b.Task.AddProject(t.Context(), task.AddProjectInput{Name: "Tiny", Repository: source, BaseBranch: "main"})
	require.NoError(t, err)

	submitted, err := b.Goal.Submit(t.Context(), project.ID, "Question, no change wanted: which port does this service listen on, and which path answers its health check?")
	require.NoError(t, err)
	var view goal.GoalView
	eventually.Until(t, func() bool {
		view, err = b.Goal.Get(t.Context(), submitted.ID)
		return err == nil && (view.Answered || view.State != "planning" || view.Problem != "")
	}, 6*time.Minute, 500*time.Millisecond)

	desk, err := everyRun(t, b.Run)
	require.NoError(t, err)
	var announced, requested []string
	for _, r := range desk.Runs {
		t.Cleanup(func() { removeCliFolders(t, realHome, r.Workspace) })
		detail, detailErr := b.Run.Detail(t.Context(), r.ID, 0, 1000)
		require.NoError(t, detailErr)
		for _, e := range detail.Events {
			switch ev := e.Event.(type) {
			case domain.RunInitValidated:
				announced = ev.Tools
			case domain.ToolRequested:
				requested = append(requested, ev.Tool)
				t.Logf("the host called: %s", ev.Tool)
			case domain.RunMessage:
				if ev.Role == domain.RoleAssistant {
					t.Logf("host said: %s", strings.TrimSpace(ev.Text))
				}
			}
		}
	}
	t.Logf("the answer: %s", view.Answer)
	require.True(t, view.Answered, "the host did not answer: state %s, problem %q", view.State, view.Problem)
	require.Equal(t, "planning", view.State)
	require.Empty(t, view.Problem)
	require.Empty(t, view.Plan.Items)
	require.Contains(t, view.Answer, "8080")
	require.Contains(t, view.Answer, "/health")
	require.Len(t, desk.Runs, 1)
	require.Contains(t, announced, "mcp__scv__goal_reply", "the gateway gave the host goal_reply")
	require.Contains(t, requested, "mcp__scv__goal_reply")
	require.NotContains(t, requested, "mcp__scv__plan_propose")

	closed, err := b.Goal.Cancel(t.Context(), submitted.ID)
	require.NoError(t, err)
	require.Equal(t, "cancelled", closed.State)
	require.Equal(t, view.Answer, closed.Answer)
	require.Equal(t, ownerBefore, freezeOwnerFiles(t, source), "the owner's files are byte for byte what they were")
	require.Equal(t, gitBefore, gitFacts(t, source), "answering made no commit, branch or ref in the repository")
}
