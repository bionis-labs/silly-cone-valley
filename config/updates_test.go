package config_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/config"
)

func TestLoad_CLIUpdatesAreOnByDefaultAndSCVCLIUpdatesOffTurnsThemOff(t *testing.T) {
	def, err := config.Load(env(map[string]string{"SCV_ROOT": "/data/scv"}))
	require.NoError(t, err)
	off, err := config.Load(env(map[string]string{"SCV_ROOT": "/data/scv", "SCV_CLI_UPDATES": "off"}))
	require.NoError(t, err)

	require.True(t, def.CLIUpdates)
	require.False(t, off.CLIUpdates)
	_, err = config.Load(env(map[string]string{"SCV_ROOT": "/data/scv", "SCV_CLI_UPDATES": "maybe"}))
	require.ErrorContains(t, err, "SCV_CLI_UPDATES")
}

func TestLoad_SkillUpdatesAreOnByDefaultAndSCVSkillUpdatesOffTurnsThemOff(t *testing.T) {
	def, err := config.Load(env(map[string]string{"SCV_ROOT": "/data/scv"}))
	require.NoError(t, err)
	off, err := config.Load(env(map[string]string{"SCV_ROOT": "/data/scv", "SCV_SKILL_UPDATES": "off"}))
	require.NoError(t, err)

	require.True(t, def.SkillUpdates)
	require.False(t, off.SkillUpdates)
	_, err = config.Load(env(map[string]string{"SCV_ROOT": "/data/scv", "SCV_SKILL_UPDATES": "maybe"}))
	require.ErrorContains(t, err, "SCV_SKILL_UPDATES")
}
