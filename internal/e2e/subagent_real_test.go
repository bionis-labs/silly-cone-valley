package e2e_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/bridges"
	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/review"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

func TestRealClaude_AReviewerSessionHandsAReadToTheEnginesFreshSubagentAndTheEnginesHookSeesBothCalls(t *testing.T) {
	t.Parallel()
	requireRealCLI(t, "to run against the real claude CLI and your login")
	model := modelFromEnv(floorModelReviewerEnv, "opus")
	realHome, err := os.UserHomeDir()
	require.NoError(t, err)
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	root := filepath.Join(base, "scv-e2e-real-subagent")
	t.Cleanup(func() { removeCliFolders(t, realHome, base) })
	env := []string{"HOME=" + realHome, "PATH=" + os.Getenv("PATH"), "USER=" + os.Getenv("USER"), "LOGNAME=" + os.Getenv("LOGNAME")}
	cfg := realConfig(root, realHome, env)
	cfg.Models = config.Models{Host: model, Builder: model, Reviewer: model}
	b, err := bridges.New(t.Context(), cfg, testLogger(), bridges.WithStore(memory.NewStore()))
	require.NoError(t, err)
	require.NoError(t, b.Recover(t.Context()))
	t.Cleanup(func() { require.NoError(t, b.Close()) })

	id := uuid.NewString()
	folder, err := b.Workspaces.Create(t.Context(), "subagent-"+id)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(folder, "notes.txt"), []byte("the fruit in the basket is quince\n"), 0o644))
	_, err = b.Run.StartIn(t.Context(), run.StartInRequest{
		RunID: id, PersonaID: "gilfoyle", Workspace: folder,
		Prompt: "Use the Agent tool exactly once, with subagent_type fresh-reviewer, and ask it to read notes.txt in your working folder and report what the file says. Do not read the file yourself. Then answer with the name of the fruit and nothing else.",
		Task:   run.TaskRun{Model: model, Regular: true, InPlace: true, Agents: []run.AgentSpec{review.FreshReviewer(model)}},
	})
	require.NoError(t, err)
	eventually.Until(t, func() bool {
		detail, err := b.Run.Detail(t.Context(), id, 0, 1)
		require.NoError(t, err)
		return detail.Run.Turns >= 1 && !detail.Run.TurnRunning
	}, 5*time.Minute, time.Second, "the reviewer never finished; is claude logged in?")

	detail, err := b.Run.Detail(t.Context(), id, 0, 1000)
	require.NoError(t, err)
	var requested []string
	var reply string
	for _, e := range detail.Events {
		switch ev := e.Event.(type) {
		case domain.ToolRequested:
			requested = append(requested, ev.Tool)
		case domain.RunMessage:
			if ev.Role == domain.RoleAssistant {
				reply = ev.Text
			}
		}
	}
	t.Logf("the engine's hook saw: %v", requested)
	require.True(t, slices.ContainsFunc(requested, func(tool string) bool { return tool == domain.ToolAgent || tool == "Task" }), "the hook never saw the delegation")
	require.Contains(t, requested, domain.ToolRead, "the hook never saw the subagent read the file")
	require.Contains(t, strings.ToLower(reply), "quince")
	require.Empty(t, detail.Run.Approvals, "nothing asked the owner")
	for _, e := range detail.Events {
		_, asked := e.Event.(domain.ApprovalOpened)
		require.False(t, asked, "an approval opened")
	}
}
