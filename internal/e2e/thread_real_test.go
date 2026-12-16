package e2e_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/bridges"
	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
	"github.com/bionis-labs/silly-cone-valley/usecases/thread"
)

func TestRealClaude_AMessageSentWhileTheHostPlansWaitsAndThenTheHostAnswersFromTheSameConversation(t *testing.T) {
	requireRealCLI(t, "to run against the real claude CLI and your login")
	models := config.Models{Host: modelFromEnv(floorModelHostEnv, "opus"), Builder: modelFromEnv(floorModelBuilderEnv, "sonnet"), Reviewer: modelFromEnv(floorModelReviewerEnv, "opus")}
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
	writeFile(t, source, "go.mod", realGoalModule)
	writeFile(t, source, "tiny.go", realGoalSource)
	writeFile(t, source, "tiny_test.go", realGoalTest)
	writeFile(t, source, "README.md", realGoalReadme)
	shell(t, source, "git", "add", ".")
	shell(t, source, "git", "commit", "--quiet", "-m", "base")

	root := filepath.Join(base, "scv-e2e-real-thread")
	t.Cleanup(func() { removeCliFolders(t, realHome, base) })
	env := []string{"HOME=" + realHome, "PATH=" + os.Getenv("PATH"), "USER=" + os.Getenv("USER"), "LOGNAME=" + os.Getenv("LOGNAME")}
	cfg := realConfig(root, realHome, env)
	cfg.Models = models
	b, err := bridges.New(t.Context(), cfg, testLogger(), bridges.WithStore(memory.NewStore()))
	require.NoError(t, err)
	require.NoError(t, b.Recover(t.Context()))
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	project, err := b.Task.AddProject(t.Context(), task.AddProjectInput{Name: "Tiny", Repository: source, BaseBranch: "main"})
	require.NoError(t, err)
	viewOf := func() thread.View {
		view, err := b.Thread.Thread(t.Context(), "erlich")
		require.NoError(t, err)
		return view
	}

	talk, err := b.Thread.Send(t.Context(), "erlich", "Remember the code word plum. Reply with the single word noted.")
	require.NoError(t, err)
	eventually.Until(t, func() bool {
		detail, err := b.Run.Detail(t.Context(), talk.RunID, 0, 1)
		require.NoError(t, err)
		return detail.Run.Turns >= 1 && !detail.Run.TurnRunning
	}, 4*time.Minute, time.Second, "Erlich did not answer; is claude logged in?")
	conversation := viewOf().Conversation
	require.NotEmpty(t, conversation)

	submitted, err := b.Goal.Submit(t.Context(), project.ID, realGoalBrief)
	require.NoError(t, err)
	eventually.Until(t, func() bool { v := viewOf(); return v.Live && !v.Chat }, 2*time.Minute, 100*time.Millisecond, "the host never started planning")
	asked, err := b.Thread.Send(t.Context(), "erlich", "While you plan: what was the code word I gave you at the start? Answer with that word only.")
	require.NoError(t, err)
	require.True(t, asked.Queued, "a message sent while the host plans waits")
	require.Empty(t, asked.RunID)

	eventually.Until(t, func() bool {
		view, err := b.Goal.Get(t.Context(), submitted.ID)
		return err == nil && (view.State == "proposed" || view.Problem != "")
	}, 12*time.Minute, time.Second, "the host never finished planning")
	planned, err := b.Goal.Get(t.Context(), submitted.ID)
	require.NoError(t, err)
	require.Equal(t, "proposed", planned.State, planned.Problem)

	var answer string
	eventually.Until(t, func() bool {
		view := viewOf()
		for _, item := range view.Items {
			if item.Kind == thread.ItemQueued {
				return false
			}
		}
		for i := len(view.Items) - 1; i >= 0; i-- {
			if view.Items[i].Kind == thread.ItemOwner && strings.Contains(view.Items[i].Text, "While you plan") {
				for _, later := range view.Items[i+1:] {
					if later.Kind == thread.ItemPersona {
						answer = later.Text
						return true
					}
				}
			}
		}
		return false
	}, 6*time.Minute, time.Second, "the queued message was never answered")
	require.Contains(t, strings.ToLower(answer), "plum", "the host answered from a different conversation than the one that heard the code word")
	require.Equal(t, conversation, viewOf().Conversation)
}
