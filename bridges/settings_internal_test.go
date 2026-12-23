package bridges

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/usecases/settings"
)

func envOf(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestSettingsFacts_ShowTheValuesTheEngineStartedWith(t *testing.T) {
	cfg, err := config.Load(envOf(map[string]string{
		"HOME": "/home/u", "SCV_ROOT": "/data/scv",
		"SCV_MODEL_BUILDER": "haiku", "SCV_WINDOW_HOST": "150000", "SCV_BREAKERS": "off", "SCV_CHROME": "on", "SCV_CLI_UPDATES": "off", "SCV_SKILL_UPDATES": "off",
		"SCV_STANDUP_AT": "07:30", "SCV_QUIET_HOURS": "22:00-06:00", "SCV_STANDUP_LEDE": "off", "SCV_LOG_LEVEL": "debug",
		"SCV_RESEARCH_MEMORY": "on", "SCV_BUILDER_COMPACT": "off", "SCV_CLAUDE_BIN": "/opt/claude/bin/claude", "SCV_MAX_LIVE": "8",
	}))
	require.NoError(t, err)

	got := map[string]string{}
	for _, e := range settings.New(settingsFacts(cfg), nil).Entries() {
		got[e.Variable] = e.Value
	}

	require.Equal(t, map[string]string{
		"SCV_MODEL_HOST": "opus", "SCV_MODEL_BUILDER": "haiku", "SCV_MODEL_REVIEWER": "opus", "SCV_MODEL_FAST": "haiku", "SCV_MODEL_DEEP": "opus",
		"SCV_WINDOW_HOST": "150000 tokens", "SCV_WINDOW_BUILDER": "200000 tokens", "SCV_WINDOW_REVIEWER": "The CLI's own window",
		"SCV_BUILDER_MEMORY": "on", "SCV_REVIEWER_MEMORY": "on", "SCV_RESEARCH_MEMORY": "on", "SCV_BUILDER_COMPACT": "off",
		"SCV_BREAKERS": "off", "SCV_CHROME": "on", "SCV_CLI_UPDATES": "off", "SCV_SKILL_UPDATES": "off", "SCV_STANDUP_AT": "07:30", "SCV_QUIET_HOURS": "22:00-06:00", "SCV_STANDUP_LEDE": "off",
		"SCV_TEAM": "host", "SCV_DEFAULT_RUNTIME": "claude", "SCV_LOG_LEVEL": "debug", "SCV_MAX_LIVE": "8",
	}, got)
}

func TestSettingsFacts_NeverCarryAnEnvironmentValueOutsideTheClosedList(t *testing.T) {
	secrets := map[string]string{
		"SCV_MCP_TOKEN":       "mcp-token-9f3a",
		"ANTHROPIC_API_KEY":   "sk-ant-secret-1c2d",
		"HTTPS_PROXY":         "http://user:proxy-password-77@proxy.local:3128",
		"CLAUDE_CONFIG_DIR":   "/home/u/.claude-private-dir",
		"SCV_SOMETHING_NEW":   "future-value-55",
		"GITHUB_TOKEN":        "ghp_secret_88",
		"SSL_CERT_FILE":       "/etc/ssl/private-cert-file.pem",
		"NODE_EXTRA_CA_CERTS": "/etc/ssl/extra-ca-file.pem",
		"XDG_DATA_HOME":       "/home/u/xdg-data-marker",
		"SCV_ROOT":            "/data/scv-root-marker",
		"SCV_CLAUDE_BIN":      "/home/u/home-marker/.local/bin/claude-marker",
		"LANG":                "en_US.UTF-8-marker",
		"PATH":                "/usr/bin:/path-marker",
	}
	env := map[string]string{"HOME": "/home/u/home-marker"}
	for key, value := range secrets {
		env[key] = value
	}
	cfg, err := config.Load(envOf(env))
	require.NoError(t, err)

	entries := settings.New(settingsFacts(cfg), nil).Entries()
	text, err := json.Marshal(entries)
	require.NoError(t, err)

	for key, value := range secrets {
		require.NotContains(t, string(text), value, key)
	}
	require.NotContains(t, string(text), "home-marker")
	require.NotContains(t, string(text), "claude-marker")
	for _, e := range entries {
		require.True(t, strings.HasPrefix(e.Variable, "SCV_"), e.Variable)
		require.NotEqual(t, "SCV_MCP_TOKEN", e.Variable)
		require.NotEqual(t, "SCV_ROOT", e.Variable)
		require.NotEqual(t, "SCV_CLAUDE_BIN", e.Variable)
		require.NotEqual(t, "SCV_SOMETHING_NEW", e.Variable)
	}
	require.Len(t, entries, 23)
}
