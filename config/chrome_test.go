package config_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/config"
)

func TestLoad_ChromeIsOffByDefaultAndSCVChromeOnTurnsItOn(t *testing.T) {
	def, err := config.Load(env(map[string]string{"SCV_ROOT": "/data/scv"}))
	require.NoError(t, err)
	on, err := config.Load(env(map[string]string{"SCV_ROOT": "/data/scv", "SCV_CHROME": "on"}))
	require.NoError(t, err)

	require.False(t, def.Chrome)
	require.True(t, on.Chrome)
	_, err = config.Load(env(map[string]string{"SCV_ROOT": "/data/scv", "SCV_CHROME": "maybe"}))
	require.ErrorContains(t, err, "SCV_CHROME")
}
