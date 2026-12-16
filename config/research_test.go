package config_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/config"
)

func TestLoad_ResearchRunsAreFreshByDefaultAndOnlyTheOnSwitchResumesTheResearchersConversation(t *testing.T) {
	def, err := config.Load(env(map[string]string{"SCV_ROOT": "/data/scv"}))
	require.NoError(t, err)
	on, err := config.Load(env(map[string]string{"SCV_ROOT": "/data/scv", "SCV_RESEARCH_MEMORY": "on"}))
	require.NoError(t, err)
	off, err := config.Load(env(map[string]string{"SCV_ROOT": "/data/scv", "SCV_RESEARCH_MEMORY": "off"}))
	require.NoError(t, err)

	require.False(t, def.ResearchMemory)
	require.True(t, on.ResearchMemory)
	require.False(t, off.ResearchMemory)
	require.False(t, config.Defaults("/data/scv", "/home/me").ResearchMemory)
}

func TestLoad_AnyOtherValueOfTheResearchMemorySwitchStopsTheEngineWithTheKeyNamed(t *testing.T) {
	for _, value := range []string{"maybe", "1", "true", "ON "} {
		_, err := config.Load(env(map[string]string{"SCV_ROOT": "/data/scv", "SCV_RESEARCH_MEMORY": value}))

		require.ErrorContains(t, err, "SCV_RESEARCH_MEMORY", value)
	}
}
