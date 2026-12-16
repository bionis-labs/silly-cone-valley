package e2e_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const shellStartTimeout = 15 * time.Second

func TestRuntimeCheckHang_AClaudeThatNeverAnswersDoesNotStopTheEngineFromStartingAndBlocksRuns(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("builds and runs the engine")
	}
	root, home := newRoot(t)
	setFakeCheck(t, home, "hang")

	started := time.Now()
	e := startEngine(t, root, home)

	require.Less(t, time.Since(started), shellStartTimeout, "the first check is cut at its own deadline, well inside the shell's wait for the engine")
	require.Equal(t, "unknown_version", e.claude().State)
	e.queuedFor("erlich")

	setFakeCheck(t, home, "ok")
	e.ok("runtime.check", `{}`)
	require.Equal(t, "ok", e.claude().State)
}
