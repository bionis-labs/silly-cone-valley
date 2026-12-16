package config_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/config"
)

func TestLoad_TheTeamStartsAsTheHostAloneAndSCVTeamFullSeedsTheWholeCast(t *testing.T) {
	def, err := config.Load(env(map[string]string{"SCV_ROOT": "/data/scv"}))
	require.NoError(t, err)
	host, err := config.Load(env(map[string]string{"SCV_ROOT": "/data/scv", "SCV_TEAM": "host"}))
	require.NoError(t, err)
	full, err := config.Load(env(map[string]string{"SCV_ROOT": "/data/scv", "SCV_TEAM": "full"}))
	require.NoError(t, err)

	require.Equal(t, config.TeamHost, def.Team)
	require.Equal(t, config.TeamHost, host.Team)
	require.Equal(t, config.TeamFull, full.Team)
	require.Equal(t, config.TeamHost, config.Defaults("/data/scv", "/home/me").Team)
}

func TestLoad_ABadTeamSettingFailsAtLoadNamingTheKey(t *testing.T) {
	_, err := config.Load(env(map[string]string{"SCV_ROOT": "/data/scv", "SCV_TEAM": "everyone"}))

	require.ErrorContains(t, err, "SCV_TEAM")
	require.ErrorContains(t, err, "host or full")
}

func TestDefaultRuntime_IsClaudeUnlessAKnownRuntimeIsNamed(t *testing.T) {
	plain, err := config.Load(env(map[string]string{"SCV_ROOT": "/data/scv"}))
	require.NoError(t, err)
	require.Equal(t, "claude", plain.DefaultRuntime)
	codex, err := config.Load(env(map[string]string{"SCV_ROOT": "/data/scv", "SCV_DEFAULT_RUNTIME": "codex"}))
	require.NoError(t, err)
	require.Equal(t, "codex", codex.DefaultRuntime)
	_, err = config.Load(env(map[string]string{"SCV_ROOT": "/data/scv", "SCV_DEFAULT_RUNTIME": "gemini"}))
	require.ErrorContains(t, err, "SCV_DEFAULT_RUNTIME")
}
