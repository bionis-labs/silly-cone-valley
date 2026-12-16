package config_test

import (
	"log/slog"
	"maps"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/config"
)

func bare(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func env(values map[string]string) func(string) string {
	withHome := maps.Clone(values)
	if withHome == nil {
		withHome = map[string]string{}
	}
	if withHome["HOME"] == "" && withHome["USERPROFILE"] == "" {
		withHome["USERPROFILE"] = "/Users/u"
	}
	return bare(withHome)
}

func TestLoad_Defaults(t *testing.T) {
	cfg, err := config.Load(env(map[string]string{"SCV_ROOT": "/data/scv"}))

	require.NoError(t, err)
	require.Equal(t, slog.LevelInfo, cfg.LogLevel)
	require.Equal(t, "/data/scv", cfg.Root)
}

func TestDefaults_ItIsTheConfigLoadGivesWhenNothingIsSet(t *testing.T) {
	loaded, err := config.Load(bare(map[string]string{"SCV_ROOT": "/data/scv", "HOME": "/Users/u"}))

	require.NoError(t, err)
	loaded.Claude.Env = nil
	require.Equal(t, map[string]bool{"SCV_ROOT": true}, loaded.Set, "only the variables that were set are named")
	loaded.Set = nil
	require.Equal(t, config.Defaults("/data/scv", "/Users/u"), loaded)
	require.True(t, loaded.BuilderMemory)
	require.True(t, loaded.BuilderCompact)
	require.True(t, loaded.ReviewerMemory)
	require.Equal(t, 200000, loaded.Windows.Builder)
	require.Equal(t, "sonnet", loaded.Models.Builder)
}

func TestLoad_HomeComesFromHomeOrTheWindowsProfile(t *testing.T) {
	unix, err := config.Load(env(map[string]string{"SCV_ROOT": "/data/scv", "HOME": "/Users/u", "USERPROFILE": `C:\Users\z`}))
	require.NoError(t, err)
	windows, err := config.Load(env(map[string]string{"SCV_ROOT": "/data/scv", "USERPROFILE": `C:\Users\z`}))
	require.NoError(t, err)

	require.Equal(t, "/Users/u", unix.Home)
	require.Equal(t, `C:\Users\z`, windows.Home)
}

func TestLoad_WithoutAHomeFolderItFailsBecauseTheSecretLocationRuleNeedsIt(t *testing.T) {
	_, err := config.Load(bare(map[string]string{"SCV_ROOT": "/data/scv"}))

	require.ErrorContains(t, err, "HOME")
}

func TestLoad_ReadsValues(t *testing.T) {
	cfg, err := config.Load(env(map[string]string{"SCV_LOG_LEVEL": "debug", "SCV_ROOT": "/data/scv"}))

	require.NoError(t, err)
	require.Equal(t, slog.LevelDebug, cfg.LogLevel)
}

func TestLoad_FailsClosedAndReportsEveryProblem(t *testing.T) {
	_, err := config.Load(env(map[string]string{"SCV_LOG_LEVEL": "loud", "SCV_ROOT": "relative/path"}))

	require.ErrorContains(t, err, "SCV_LOG_LEVEL")
	require.ErrorContains(t, err, "SCV_ROOT")
}

func TestPaths_AreDerivedFromTheRoot(t *testing.T) {
	cfg := config.Config{Root: "/data/scv"}

	require.Equal(t, filepath.FromSlash("/data/scv/run"), cfg.RunDir())
	require.Equal(t, filepath.FromSlash("/data/scv/logs"), cfg.LogsDir())
	require.Equal(t, filepath.FromSlash("/data/scv/ws"), cfg.WorkspacesDir())
	require.Equal(t, filepath.FromSlash("/data/scv/shared"), cfg.SharedDir())
	require.Equal(t, filepath.FromSlash("/data/scv/engine/scv.db"), cfg.DatabasePath())
	require.Equal(t, filepath.FromSlash("/data/scv/skills/runs"), cfg.SkillRunsDir())
	require.Equal(t, filepath.FromSlash("/data/scv/gitscratch"), cfg.GitScratchDir())
}

func TestResolveRoot_UsesTheOperatingSystemDefault(t *testing.T) {
	tests := []struct {
		name   string
		goos   string
		values map[string]string
		want   string
	}{
		{"macOS", "darwin", map[string]string{"HOME": "/Users/u"}, "/Users/u/.scv"},
		{"linux with XDG", "linux", map[string]string{"XDG_DATA_HOME": "/xdg", "HOME": "/home/u"}, "/xdg/scv"},
		{"linux without XDG", "linux", map[string]string{"HOME": "/home/u"}, "/home/u/.scv"},
		{"windows", "windows", map[string]string{"LOCALAPPDATA": `C:\Users\z\AppData\Local`}, filepath.Join(`C:\Users\z\AppData\Local`, "scv")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := config.ResolveRoot(env(tt.values), tt.goos)
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestResolveRoot_FailsWithoutAnyHint(t *testing.T) {
	_, err := config.ResolveRoot(env(nil), "darwin")
	require.Error(t, err)
}

func TestLoad_PassesOnlyTheClaudeAllowlistAndAnOptionalBinary(t *testing.T) {
	cfg, err := config.Load(env(map[string]string{
		"SCV_ROOT": "/data/scv", "SCV_CLAUDE_BIN": "/opt/claude", "HOME": "/home/owner", "USER": "owner",
		"ANTHROPIC_API_KEY": "secret", "GITHUB_TOKEN": "secret", "CLAUDE_CONFIG_DIR": "/cfg",
	}))

	require.NoError(t, err)
	require.Equal(t, "/opt/claude", cfg.Claude.Binary)
	require.True(t, cfg.Claude.Explicit)
	require.ElementsMatch(t, []string{"HOME=/home/owner", "USER=owner", "CLAUDE_CONFIG_DIR=/cfg"}, cfg.Claude.Env)
}

func TestLoad_ClaudeBinaryDefaultsToTheOneOnPath(t *testing.T) {
	cfg, err := config.Load(env(map[string]string{"SCV_ROOT": "/data/scv"}))

	require.NoError(t, err)
	require.Equal(t, "claude", cfg.Claude.Binary)
	require.False(t, cfg.Claude.Explicit)
	require.Empty(t, cfg.Claude.Env)
}

func TestLoad_ABareNameSetByTheOwnerIsStillExplicit(t *testing.T) {
	cfg, err := config.Load(env(map[string]string{"SCV_ROOT": "/data/scv", "SCV_CLAUDE_BIN": "claude"}))

	require.NoError(t, err)
	require.Equal(t, "claude", cfg.Claude.Binary)
	require.True(t, cfg.Claude.Explicit)
}

func TestLoad_RejectsARelativeClaudeBinaryPath(t *testing.T) {
	_, err := config.Load(env(map[string]string{"SCV_ROOT": "/data/scv", "SCV_CLAUDE_BIN": "bin/claude"}))

	require.ErrorContains(t, err, "SCV_CLAUDE_BIN")
}

func TestLoad_EachRoleHasADefaultModelTheOwnerCanOverride(t *testing.T) {
	defaults, err := config.Load(env(map[string]string{"SCV_ROOT": "/data/scv"}))
	require.NoError(t, err)
	changed, err := config.Load(env(map[string]string{"SCV_ROOT": "/data/scv", "SCV_MODEL_HOST": "sonnet", "SCV_MODEL_BUILDER": "haiku"}))
	require.NoError(t, err)

	require.Equal(t, config.Models{Host: "opus", Builder: "sonnet", Reviewer: "opus", Fast: "haiku", Deep: "opus"}, defaults.Models)
	require.Equal(t, config.Models{Host: "sonnet", Builder: "haiku", Reviewer: "opus", Fast: "haiku", Deep: "opus"}, changed.Models)
	fast, err := config.Load(env(map[string]string{"SCV_ROOT": "/data/scv", "SCV_MODEL_FAST": "sonnet"}))
	require.NoError(t, err)
	require.Equal(t, "sonnet", fast.Models.Fast, "the fast tier, used for the standup's lede, can be overridden")
}

func TestLoad_TheDeepModelAndWhichModelsTheOwnerSetThemselves(t *testing.T) {
	defaults, err := config.Load(env(map[string]string{"SCV_ROOT": "/data/scv"}))
	require.NoError(t, err)
	chosen, err := config.Load(env(map[string]string{"SCV_ROOT": "/data/scv", "SCV_MODEL_DEEP": "opus-next", "SCV_MODEL_REVIEWER": "opus"}))
	require.NoError(t, err)

	require.Equal(t, map[string]bool{"SCV_ROOT": true}, defaults.Set, "no model was chosen, so every model is the app's default")
	require.Equal(t, "opus-next", chosen.Models.Deep)
	require.Equal(t, map[string]bool{"SCV_ROOT": true, "SCV_MODEL_DEEP": true, "SCV_MODEL_REVIEWER": true}, chosen.Set, "a value set to what the default already is still counts as chosen")
}

func TestLoad_TheCompactionWindowDefaultsToTheCLIsOwnForHostAndReviewerAndTwoHundredThousandForBuilders(t *testing.T) {
	cfg, err := config.Load(env(map[string]string{"SCV_ROOT": "/data/scv"}))

	require.NoError(t, err)
	require.Equal(t, config.Windows{Host: 0, Builder: 200000, Reviewer: 0}, cfg.Windows)

	custom, err := config.Load(env(map[string]string{"SCV_ROOT": "/data/scv", "SCV_WINDOW_HOST": "300000", "SCV_WINDOW_BUILDER": "0"}))
	require.NoError(t, err)
	require.Equal(t, config.Windows{Host: 300000, Builder: 0, Reviewer: 0}, custom.Windows)
}

func TestLoad_ACompactionWindowBelowTheCLIsMinimumOrNotANumberIsRefused(t *testing.T) {
	for _, bad := range []string{"50000", "lots", "-1"} {
		_, err := config.Load(env(map[string]string{"SCV_ROOT": "/data/scv", "SCV_WINDOW_BUILDER": bad}))
		require.ErrorContains(t, err, "SCV_WINDOW_BUILDER", bad)
	}
}

func TestLoad_EveryPersonaKeepsOneConversationAndBuildersCompactItAfterEachTask(t *testing.T) {
	def, err := config.Load(env(map[string]string{"SCV_ROOT": "/data/scv"}))
	require.NoError(t, err)
	off, err := config.Load(env(map[string]string{"SCV_ROOT": "/data/scv", "SCV_BUILDER_MEMORY": "off", "SCV_REVIEWER_MEMORY": "off", "SCV_BUILDER_COMPACT": "off"}))
	require.NoError(t, err)
	_, bad := config.Load(env(map[string]string{"SCV_ROOT": "/data/scv", "SCV_BUILDER_MEMORY": "maybe"}))

	require.True(t, def.BuilderMemory)
	require.True(t, def.BuilderCompact)
	require.True(t, def.ReviewerMemory)
	require.False(t, off.BuilderMemory)
	require.False(t, off.BuilderCompact)
	require.False(t, off.ReviewerMemory)
	require.ErrorContains(t, bad, "SCV_BUILDER_MEMORY")
}

func TestVaultDir_IsAFolderDirectlyInTheAppFolder(t *testing.T) {
	cfg, err := config.Load(env(map[string]string{"SCV_ROOT": "/data/scv"}))

	require.NoError(t, err)
	require.Equal(t, cfg.Root, filepath.Dir(cfg.VaultDir()))
}

func TestAlwaysBluePath_IsOneFileDirectlyInTheAppFolder(t *testing.T) {
	cfg, err := config.Load(env(map[string]string{"SCV_ROOT": "/data/scv"}))

	require.NoError(t, err)
	require.Equal(t, filepath.FromSlash("/data/scv/always-blue.json"), cfg.AlwaysBluePath())
}

func TestPersonaDir_IsAFolderOfItsOwnBesideTheWorkspacesAndNotInsideThem(t *testing.T) {
	cfg := config.Config{Root: "/data/scv"}

	require.Equal(t, filepath.FromSlash("/data/scv/persona"), cfg.PersonaDir())
	require.NotContains(t, cfg.PersonaDir(), cfg.WorkspacesDir()+string(filepath.Separator))
}

func TestWithLoginEnvironment_KeepsTheOwnersLoginEnvironmentAndNeitherTheEnginesOwnNorItsFiles(t *testing.T) {
	cfg := config.Config{Root: "/data/scv"}.WithLoginEnvironment([]string{
		"PATH=/usr/bin:/opt/bin", "HOME=/home/owner", "CLAUDE_CONFIG_DIR=/home/owner/.claude", "HTTPS_PROXY=http://proxy:3128", "FIGMA_API_KEY=abc",
		"SCV_ROOT=/data/scv", "SCV_CLAUDE_BIN=/opt/claude", "SOME_DIR=/data/scv/run", "OTHER_DIR=/data/scv", "NEAR=/data/scv-other/x",
		"ANTHROPIC_API_KEY=sk-x", "ANTHROPIC_AUTH_TOKEN=t", "ANTHROPIC_BASE_URL=http://gateway", "NOEQUALS",
	})

	require.ElementsMatch(t, []string{
		"PATH=/usr/bin:/opt/bin", "HOME=/home/owner", "CLAUDE_CONFIG_DIR=/home/owner/.claude", "HTTPS_PROXY=http://proxy:3128", "FIGMA_API_KEY=abc",
		"NEAR=/data/scv-other/x", "ANTHROPIC_BASE_URL=http://gateway",
	}, cfg.Claude.Login)
}

func TestLoad_LeavesTheLoginEnvironmentEmptySoTheRegularSessionFallsBackToTheAllowlist(t *testing.T) {
	cfg, err := config.Load(env(map[string]string{"SCV_ROOT": "/data/scv", "HOME": "/home/owner"}))

	require.NoError(t, err)
	require.Empty(t, cfg.Claude.Login)
}

func TestWithLoginPath_ReplacesOnlyThePathOfTheLoginEnvironmentAndNothingElseIsCopied(t *testing.T) {
	cfg := config.Config{Root: "/data/scv"}.WithLoginEnvironment([]string{"PATH=/usr/bin", "HOME=/home/owner", "FIGMA_API_KEY=abc"})

	got := cfg.WithLoginPath("/opt/homebrew/bin:/usr/bin")

	require.ElementsMatch(t, []string{"HOME=/home/owner", "FIGMA_API_KEY=abc", "PATH=/opt/homebrew/bin:/usr/bin"}, got.Claude.Login)
	require.ElementsMatch(t, []string{"PATH=/usr/bin", "HOME=/home/owner", "FIGMA_API_KEY=abc"}, cfg.Claude.Login, "the original is not changed")
}

func TestWithLoginPath_GivesGitAndTheHostTheSamePathWhenTheirEnvironmentHoldsOne(t *testing.T) {
	cfg, err := config.Load(func(key string) string {
		return map[string]string{"SCV_ROOT": "/data/scv", "HOME": "/home/owner", "PATH": "/usr/bin:/bin"}[key]
	})
	require.NoError(t, err)

	got := cfg.WithLoginPath("/opt/homebrew/bin:/usr/bin")

	require.Contains(t, got.Claude.Env, "PATH=/opt/homebrew/bin:/usr/bin")
	require.NotContains(t, got.Claude.Env, "PATH=/usr/bin:/bin")
	require.Contains(t, cfg.Claude.Env, "PATH=/usr/bin:/bin", "the original is not changed")
}

func TestWithLoginPath_LeavesAnEmptyLoginEnvironmentAndAnEmptyPathAlone(t *testing.T) {
	require.Empty(t, config.Config{Root: "/data/scv"}.WithLoginPath("/usr/bin").Claude.Login)
	cfg := config.Config{Root: "/data/scv"}.WithLoginEnvironment([]string{"PATH=/usr/bin"})
	require.Equal(t, cfg.Claude.Login, cfg.WithLoginPath("").Claude.Login)
}
