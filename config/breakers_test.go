package config_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/config"
)

func TestLoad_TheBreakersAreOnByDefaultAndSCVBreakersOffTurnsThemOff(t *testing.T) {
	def, err := config.Load(env(map[string]string{"SCV_ROOT": "/data/scv"}))
	require.NoError(t, err)
	off, err := config.Load(env(map[string]string{"SCV_ROOT": "/data/scv", "SCV_BREAKERS": "off"}))
	require.NoError(t, err)
	on, err := config.Load(env(map[string]string{"SCV_ROOT": "/data/scv", "SCV_BREAKERS": "on"}))
	require.NoError(t, err)

	require.True(t, def.Breakers)
	require.False(t, off.Breakers)
	require.True(t, on.Breakers)
	require.True(t, config.Defaults("/data/scv", "/home/me").Breakers)
}

func TestLoad_ABadBreakersSettingFailsAtLoadNamingTheKey(t *testing.T) {
	_, err := config.Load(env(map[string]string{"SCV_ROOT": "/data/scv", "SCV_BREAKERS": "maybe"}))

	require.ErrorContains(t, err, "SCV_BREAKERS")
}
