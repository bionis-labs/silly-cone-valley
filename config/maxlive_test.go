package config_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/config"
)

func TestLoad_LiveRunsHaveNoLimitUnlessSCVMaxLiveNamesOne(t *testing.T) {
	unset, err := config.Load(env(map[string]string{"SCV_ROOT": "/data/scv"}))
	require.NoError(t, err)
	zero, err := config.Load(env(map[string]string{"SCV_ROOT": "/data/scv", "SCV_MAX_LIVE": "0"}))
	require.NoError(t, err)
	six, err := config.Load(env(map[string]string{"SCV_ROOT": "/data/scv", "SCV_MAX_LIVE": "6"}))
	require.NoError(t, err)

	require.Zero(t, unset.MaxLive)
	require.Zero(t, zero.MaxLive)
	require.Equal(t, 6, six.MaxLive)
}

func TestLoad_ABadLiveRunLimitFailsAtLoadNamingTheKey(t *testing.T) {
	for _, raw := range []string{"-1", "four", "2.5"} {
		_, err := config.Load(env(map[string]string{"SCV_ROOT": "/data/scv", "SCV_MAX_LIVE": raw}))

		require.ErrorContains(t, err, "SCV_MAX_LIVE", raw)
	}
}
