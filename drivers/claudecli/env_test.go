package claudecli

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBuildEnv_AParentClaudeSessionLeavesNoTraceInAConfinedRun(t *testing.T) {
	base := []string{
		"HOME=/h", "PATH=/p", "CLAUDE_CONFIG_DIR=/cfg",
		"CLAUDECODE=1", "CLAUDE_CODE_ENTRYPOINT=claude-desktop", "CLAUDE_CODE_HOST_SHORT_TEMP_DIRS=1", "CLAUDE_CODE_SESSION_ID=abc",
		"CLAUDE_CODE_MESSAGING_SOCKET=/tmp/cc-socks/1.sock", "CLAUDE_AGENT_SDK_VERSION=0.3.334", "CLAUDE_PID=43386",
	}

	env := buildEnv(base, []string{"TMPDIR=/run/tmp"})

	require.Contains(t, env, "HOME=/h")
	require.Contains(t, env, "CLAUDE_CONFIG_DIR=/cfg")
	require.Contains(t, env, "TMPDIR=/run/tmp")
	for _, entry := range env {
		require.NotContains(t, entry, "CLAUDECODE=")
		require.NotContains(t, entry, "ENTRYPOINT")
		require.NotContains(t, entry, "SHORT_TEMP_DIRS")
		require.NotContains(t, entry, "SESSION_ID")
		require.NotContains(t, entry, "MESSAGING")
		require.NotContains(t, entry, "AGENT_SDK")
		require.NotContains(t, entry, "CLAUDE_PID")
	}
	require.Subset(t, env, fixedEnv, "the engine's own settings still reach the run")
}
