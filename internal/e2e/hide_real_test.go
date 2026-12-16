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
	"github.com/bionis-labs/silly-cone-valley/usecases/skills"
	"github.com/bionis-labs/silly-cone-valley/usecases/thread"
)

func writeSkillFolder(t *testing.T, dir, name string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, name), 0o755))
	text := "---\nname: " + name + "\ndescription: Use when asked about " + name + ".\n---\nBody of " + name + ".\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, name, "SKILL.md"), []byte(text), 0o644))
}

func TestRealClaude_ASessionListsTheRecommendedSkillsAndNoneOfTheOwnersOthersAndOpensWithLoaded(t *testing.T) {
	t.Parallel()
	requireRealCLI(t, "to run against the real claude CLI and your login; it makes one short conversation turn on the reviewer model in a temporary home")
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	home := filepath.Join(base, "home")
	global := filepath.Join(home, ".claude", "skills")
	for _, name := range []string{"ponytail-review", "zz-hidden-one", "zz-hidden-two"} {
		writeSkillFolder(t, global, name)
	}
	realHome, err := os.UserHomeDir()
	require.NoError(t, err)
	account, err := os.ReadFile(filepath.Join(realHome, ".claude.json"))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(home, ".claude.json"), account, 0o600))
	if _, err := os.Stat(filepath.Join(realHome, "Library", "Keychains")); err == nil {
		require.NoError(t, os.Symlink(filepath.Join(realHome, "Library"), filepath.Join(home, "Library")))
	}
	require.NoError(t, os.WriteFile(filepath.Join(home, ".claude", "settings.json"), []byte(`{"skillOverrides":{"zz-hidden-two":"on"}}`), 0o600))
	cfg := realConfig(filepath.Join(base, "scv-e2e-real-hide"), home, []string{"HOME=" + home, "PATH=" + os.Getenv("PATH"), "USER=" + os.Getenv("USER"), "LOGNAME=" + os.Getenv("LOGNAME")})
	cfg.Models.Reviewer = "haiku"
	b, err := bridges.New(t.Context(), cfg, testLogger(), bridges.WithStore(memory.NewStore()))
	require.NoError(t, err)
	require.NoError(t, b.Recover(t.Context()))
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	review, err := b.Skills.PreviewSkill(t.Context(), skills.SourceInput{Kind: domain.OriginText, Value: codewordSkill()})
	require.NoError(t, err)
	_, err = b.Skills.InstallSkill(t.Context(), skills.InstallInput{SourceInput: skills.SourceInput{Kind: domain.OriginText, Value: codewordSkill()}, Hash: review.Package.Hash()})
	require.NoError(t, err)
	_, err = b.Skills.SetSkillEnabled(t.Context(), "gilfoyle", "review-codeword", true)
	require.NoError(t, err)

	sent, err := b.Thread.Send(t.Context(), "gilfoyle", "Do not use any tool. After your Loaded line, write on one line the exact names of every skill your Skill tool lists, whatever its source, separated by commas.")
	require.NoError(t, err)

	var answer string
	eventually.Until(t, func() bool {
		view, err := b.Thread.Thread(t.Context(), "gilfoyle")
		require.NoError(t, err)
		for _, item := range view.Items {
			if item.Kind == thread.ItemPersona && item.Run == sent.RunID && strings.TrimSpace(item.Text) != "" {
				answer = item.Text
			}
		}
		detail, err := b.Run.Detail(t.Context(), sent.RunID, 0, 1)
		require.NoError(t, err)
		return answer != "" && !detail.Run.TurnRunning
	}, 5*time.Minute, time.Second, "the reviewer did not answer; is claude logged in?")
	require.NoError(t, b.Run.Stop(t.Context(), sent.RunID))
	t.Logf("answer: %q", answer)

	require.True(t, strings.HasPrefix(strings.TrimSpace(answer), "Loaded:"), "the first reply opens with Loaded: %q", answer)
	for _, want := range []string{"ponytail-review", "review-with-the-verdict", "review-codeword"} {
		require.Contains(t, answer, want)
	}
	for _, hidden := range []string{"zz-hidden-one", "zz-hidden-two"} {
		require.NotContains(t, answer, hidden, "the engine's off wins over the owner's own settings")
	}
}
