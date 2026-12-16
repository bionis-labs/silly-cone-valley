package config_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/config"
)

func TestLoad_ThePortIsRememberedUnlessSCVPortSaysOtherwise(t *testing.T) {
	cases := map[string]config.Port{
		"":      {Remember: true},
		"0":     {},
		"1024":  {Number: 1024},
		"65535": {Number: 65535},
	}
	for raw, want := range cases {
		cfg, err := config.Load(env(map[string]string{"SCV_ROOT": "/data/scv", "SCV_PORT": raw}))
		require.NoError(t, err, raw)
		require.Equal(t, want, cfg.Port, raw)
	}
	require.Equal(t, config.Port{Remember: true}, config.Defaults("/data/scv", "/home/me").Port)
}

func TestLoad_ABadSCVPortFailsAtLoadNamingTheKey(t *testing.T) {
	for _, raw := range []string{"abc", "80", "1023", "65536", "-1", "8080 "} {
		_, err := config.Load(env(map[string]string{"SCV_ROOT": "/data/scv", "SCV_PORT": raw}))

		require.ErrorContains(t, err, "SCV_PORT", raw)
	}
}
