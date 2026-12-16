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
	"github.com/bionis-labs/silly-cone-valley/usecases/footprint"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

func transcriptModels(t *testing.T, home, workspace string) string {
	t.Helper()
	folders, err := filepath.Glob(filepath.Join(home, ".claude", "projects", footprint.FolderName(workspace)+"*"))
	require.NoError(t, err)
	require.NotEmpty(t, folders, "the CLI left no transcript folder for %s", workspace)
	var all strings.Builder
	for _, folder := range folders {
		files, err := filepath.Glob(filepath.Join(folder, "*.jsonl"))
		require.NoError(t, err)
		for _, file := range files {
			raw, err := os.ReadFile(file)
			require.NoError(t, err)
			all.Write(raw)
		}
	}
	return all.String()
}

func TestRealClaude_APersonaSetToTheFastTierAnswersOnTheFastModelAndOnePersonaWithoutATierStaysOnTheRolesModel(t *testing.T) {
	t.Parallel()
	requireRealCLI(t, "to run against the real claude CLI and your login; it makes two short conversation turns on the fast and the builder model")
	realHome, err := os.UserHomeDir()
	require.NoError(t, err)
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	root := filepath.Join(base, "scv-e2e-real-tier")
	cfg := realConfig(root, realHome, []string{"HOME=" + realHome, "PATH=" + os.Getenv("PATH"), "USER=" + os.Getenv("USER"), "LOGNAME=" + os.Getenv("LOGNAME")})
	cfg.Models.Builder, cfg.Models.Fast = "sonnet", "haiku"
	b, err := bridges.New(t.Context(), cfg, testLogger(), bridges.WithStore(memory.NewStore()))
	require.NoError(t, err)
	require.NoError(t, b.Recover(t.Context()))
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	fast := "fast"
	_, err = b.Roster.SetModel(t.Context(), "dinesh", &fast, nil)
	require.NoError(t, err)

	ask := func(persona string) string {
		sent, err := b.Thread.Send(t.Context(), persona, "Reply with the single word noted.")
		require.NoError(t, err)
		eventually.Until(t, func() bool {
			detail, err := b.Run.Detail(t.Context(), sent.RunID, 0, 1)
			return err == nil && detail.Run.Turns >= 1
		}, 3*time.Minute, 250*time.Millisecond, "the turn does not finish; is claude logged in?")
		detail, err := b.Run.Detail(t.Context(), sent.RunID, 0, 1)
		require.NoError(t, err)
		t.Cleanup(func() { removeCliFolders(t, realHome, detail.Run.Workspace) })
		require.NoError(t, b.Run.Stop(t.Context(), sent.RunID))
		t.Logf("%s started on %q", persona, detail.Run.Model)
		return transcriptModels(t, realHome, detail.Run.Workspace)
	}

	tiered := ask("dinesh")
	plain := ask("carla")

	require.Contains(t, tiered, `"model":"claude-haiku`, "the CLI answered on the fast model")
	require.NotContains(t, tiered, `"model":"claude-sonnet`)
	require.Contains(t, plain, `"model":"claude-sonnet`, "a persona with no tier uses the builder model")
	require.NotContains(t, plain, `"model":"claude-haiku`)
}

func TestRealClaude_APersonaWithANamedModelAnswersOnThatModelAndAnUnknownNameFailsTheTurnVisibly(t *testing.T) {
	t.Parallel()
	requireRealCLI(t, "to run against the real claude CLI and your login; it makes one short conversation turn on haiku and one turn the CLI refuses")
	realHome, err := os.UserHomeDir()
	require.NoError(t, err)
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	root := filepath.Join(base, "scv-e2e-real-named")
	cfg := realConfig(root, realHome, []string{"HOME=" + realHome, "PATH=" + os.Getenv("PATH"), "USER=" + os.Getenv("USER"), "LOGNAME=" + os.Getenv("LOGNAME")})
	cfg.Models.Builder, cfg.Models.Fast, cfg.Models.Deep = "sonnet", "sonnet", "sonnet"
	b, err := bridges.New(t.Context(), cfg, testLogger(), bridges.WithStore(memory.NewStore()))
	require.NoError(t, err)
	require.NoError(t, b.Recover(t.Context()))
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	haiku, unknown := "haiku", "claude-nope-0"
	_, err = b.Roster.SetModel(t.Context(), "dinesh", nil, &haiku)
	require.NoError(t, err)
	_, err = b.Roster.SetModel(t.Context(), "carla", nil, &unknown)
	require.NoError(t, err)

	ask := func(persona string) run.RunDetail {
		sent, err := b.Thread.Send(t.Context(), persona, "Reply with the single word noted.")
		require.NoError(t, err)
		eventually.Until(t, func() bool {
			detail, err := b.Run.Detail(t.Context(), sent.RunID, 0, 200)
			return err == nil && (detail.Run.Turns >= 1 || detail.Run.State == "ended")
		}, 3*time.Minute, 250*time.Millisecond, "the turn does not finish; is claude logged in?")
		detail, err := b.Run.Detail(t.Context(), sent.RunID, 0, 200)
		require.NoError(t, err)
		t.Cleanup(func() { removeCliFolders(t, realHome, detail.Run.Workspace) })
		if detail.Run.State != "ended" {
			require.NoError(t, b.Run.Stop(t.Context(), sent.RunID))
		}
		t.Logf("%s started on %q, state %s, ended as %q", persona, detail.Run.Model, detail.Run.State, detail.Run.EndedAs)
		return detail
	}

	named := ask("dinesh")
	require.Equal(t, "haiku", named.Run.Model)
	models := transcriptModels(t, realHome, named.Run.Workspace)
	require.Contains(t, models, `"model":"claude-haiku`, "the CLI answered on the named model")
	require.NotContains(t, models, `"model":"claude-sonnet`)

	refused := ask("carla")
	require.Equal(t, "claude-nope-0", refused.Run.Model)
	var failed, told bool
	for _, entry := range refused.Events {
		switch e := entry.Event.(type) {
		case domain.RunTurnCompleted:
			failed = failed || e.IsError
		case domain.RunMessage:
			told = told || e.Role == domain.RoleAssistant && strings.Contains(e.Text, "claude-nope-0")
			t.Logf("carla's thread: %q", e.Text)
		}
	}
	require.True(t, failed, "a model the CLI does not know fails the turn")
	require.True(t, told, "the CLI's own sentence naming the model reaches the thread, where the owner reads it")
}
