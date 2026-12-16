package e2e_test

import (
	"encoding/json/v2"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
)

const fakeCheckFile = ".fake-claude-check"

type claudeOnDesk struct {
	State   string `json:"state"`
	Blocked bool   `json:"blocked"`
	Found   string `json:"found"`
	Minimum string `json:"minimum"`
	Tested  string `json:"tested"`
}

func (e *engine) claude() claudeOnDesk {
	e.t.Helper()
	status, body := e.do(http.MethodGet, "/api/v1/snapshot/desk", "", false)
	require.Equal(e.t, http.StatusOK, status, string(body))
	var d struct {
		Runtimes struct {
			Claude claudeOnDesk `json:"claude"`
		} `json:"runtimes"`
		Runs []runView `json:"runs"`
	}
	require.NoError(e.t, json.Unmarshal(body, &d))
	return d.Runtimes.Claude
}

func setFakeCheck(t *testing.T, home, state string) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(home, fakeCheckFile), []byte(state), 0o600))
}

func TestRuntimeCheckWalk_EveryFailingStateStartsNoRunAndSaysWhyUntilTheFixAndCheckAgain(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("builds and runs the engine")
	}
	for state, want := range map[string]claudeOnDesk{
		"old":          {State: "too_old", Blocked: true, Found: "2.1.331", Minimum: "2.1.332", Tested: "2.1.335"},
		"garbage":      {State: "unknown_version", Blocked: true, Found: "", Minimum: "2.1.332", Tested: "2.1.335"},
		"versionfails": {State: "unknown_version", Blocked: true, Found: "", Minimum: "2.1.332", Tested: "2.1.335"},
		"unsigned":     {State: "not_signed_in", Blocked: true, Found: "2.1.332", Minimum: "2.1.332", Tested: "2.1.335"},
	} {
		t.Run(state, func(t *testing.T) {
			root, home := newRoot(t)
			setFakeCheck(t, home, state)
			e := startEngine(t, root, home)

			require.Equal(t, want, e.claude())
			e.queuedFor("jared")
			require.Empty(t, e.allRuns(), "no run started, no run was recorded")

			setFakeCheck(t, home, "ok")
			body := e.ok("runtime.check", `{}`)
			var checked struct {
				Result claudeOnDesk `json:"result"`
			}
			require.NoError(t, json.Unmarshal(body, &checked))
			require.Equal(t, claudeOnDesk{State: "ok", Found: "2.1.332", Minimum: "2.1.332", Tested: "2.1.335"}, checked.Result)
			require.Equal(t, checked.Result, e.claude())

			id := e.startRun("erlich", "hello")
			e.await("the run goes live", func() bool { return e.runOf(id).State == "live" })
		})
	}
}

func TestRuntimeCheckWalk_ACLIThatIsNotThereIsMissingUntilItIsInstalled(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("builds and runs the engine")
	}
	root, home := newRoot(t)
	bin := filepath.Join(filepath.Dir(root), "later", "claude")
	require.NoError(t, os.MkdirAll(filepath.Dir(bin), 0o700))
	e := startEngineWith(t, root, home, []string{"SCV_CLAUDE_BIN=" + bin})

	require.Equal(t, claudeOnDesk{State: "missing", Blocked: true, Minimum: "2.1.332", Tested: "2.1.335"}, e.claude())
	e.queuedFor("jared")

	require.NoError(t, os.Symlink(fakeBinary, bin))
	e.await("the engine looks again by itself or when asked", func() bool {
		e.ok("runtime.check", `{}`)
		return e.claude().State == "ok"
	})

	id := e.startRun("erlich", "hello")
	e.await("the run goes live", func() bool { return e.runOf(id).State == "live" })
}

func TestRuntimeCheckWalk_ANewerMinorPassesWithTheNoteAndAnythingSignedOutLaterBlocks(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("builds and runs the engine")
	}
	root, home := newRoot(t)
	setFakeCheck(t, home, "newer")
	e := startEngine(t, root, home)

	require.Equal(t, claudeOnDesk{State: "ok_newer_minor", Found: "2.2.0", Minimum: "2.1.332", Tested: "2.1.335"}, e.claude())
	id := e.startRun("erlich", "hello")
	e.await("the run goes live", func() bool { return e.runOf(id).State == "live" })

	setFakeCheck(t, home, "unsigned")
	e.ok("runtime.check", `{}`)

	require.Equal(t, "not_signed_in", e.claude().State)
	e.queuedFor("jared")
}

func TestRuntimeCheckWalk_TheEngineLooksAgainByItselfWhileBlocked(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("builds and runs the engine")
	}
	root, home := newRoot(t)
	setFakeCheck(t, home, "old")
	e := startEngine(t, root, home)
	require.Equal(t, "too_old", e.claude().State)

	setFakeCheck(t, home, "ok")

	eventually.Until(t, func() bool { return e.claude().State == "ok" }, 90*time.Second, time.Second, "the watch looks again within its interval")
}
