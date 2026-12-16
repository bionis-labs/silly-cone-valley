package e2e_test

import (
	"encoding/json/v2"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/footprint"
)

const realCLIGate = "SCV_E2E_REAL_CLAUDE"

func requireRealCLI(t *testing.T, what string, args ...any) {
	t.Helper()
	if os.Getenv(realCLIGate) != "1" {
		t.Skipf("set %s=1 "+what, append([]any{realCLIGate}, args...)...)
	}
}

func realConfig(root, home string, env []string) config.Config {
	cfg := config.Defaults(root, home)
	cfg.Team = config.TeamFull
	cfg.Standup.Off = true
	cfg.Claude.Env = env
	return cfg
}

func (e *engine) lastReply(id string) string {
	e.t.Helper()
	replies := e.replies(id)
	if len(replies) == 0 {
		return ""
	}
	return replies[len(replies)-1]
}

func (e *engine) turnDone(id string, finished int) {
	e.t.Helper()
	eventually.Until(e.t, func() bool { return e.turns(id) >= finished }, 3*time.Minute, 250*time.Millisecond, "the turn does not finish; is claude logged in?")
}

func removeCliFolders(t *testing.T, home, workspace string) {
	t.Helper()
	prefix := footprint.FolderName(workspace)
	if !strings.Contains(prefix, "scv-e2e-real") && !strings.Contains(prefix, "TestRealClaude") && !strings.Contains(prefix, "TestRealCodex") && !strings.Contains(prefix, "TestRealAntigravity") {
		t.Fatalf("refusing to clean up folders for %q", workspace)
	}
	for _, dir := range []string{filepath.Join(home, ".claude", "projects"), filepath.Join(home, "Library", "Caches", "claude-cli-nodejs")} {
		found, err := filepath.Glob(filepath.Join(dir, prefix+"*"))
		require.NoError(t, err)
		for _, folder := range found {
			require.NoError(t, os.RemoveAll(folder))
		}
	}
}

func TestRealClaude_TheWholeDemoAgainstTheRealCLI(t *testing.T) {
	t.Parallel()
	requireRealCLI(t, "to run against the real claude CLI and your login")
	realHome, err := os.UserHomeDir()
	require.NoError(t, err)
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	root := filepath.Join(base, "scv-e2e-real")
	login := []string{"USER=" + os.Getenv("USER"), "LOGNAME=" + os.Getenv("LOGNAME")}
	e := startEngineWith(t, root, realHome, login)

	id := e.startRun("erlich", "Reply with exactly the word pong and nothing else.")
	workspace := e.runOf(id).Workspace
	t.Cleanup(func() { removeCliFolders(t, realHome, workspace) })
	e.turnDone(id, 1)
	require.Contains(t, strings.ToLower(e.lastReply(id)), "pong")

	e.say(id, "Remember the code word tangerine. Reply with only: OK")
	e.turnDone(id, 2)

	e.say(id, "Count from 1 to 400, one number per line, with no tools and no other text.")
	eventually.Until(t, func() bool { return e.runOf(id).Running }, time.Minute, 100*time.Millisecond)
	time.Sleep(1500 * time.Millisecond)
	var result struct {
		Result struct {
			Cancelled bool `json:"cancelled"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal(e.ok("run.interrupt", `{"run_id":"`+id+`"}`), &result))
	require.True(t, result.Result.Cancelled)
	eventually.Until(t, func() bool { return !e.runOf(id).Running }, time.Minute, 100*time.Millisecond)
	require.Equal(t, "live", e.runOf(id).State)

	e.crash()
	e = startEngineWith(t, root, realHome, login)
	require.Equal(t, "interrupted", e.runOf(id).State)
	before := e.turns(id)
	e.ok("run.resume", `{"run_id":"`+id+`"}`)
	e.await("the resumed run goes live", func() bool { return e.runOf(id).State == "live" })
	e.turnDone(id, before+1)
	e.say(id, "What was the code word? Reply with only the word.")
	e.turnDone(id, before+2)
	require.Contains(t, strings.ToLower(e.lastReply(id)), "tangerine")

	status, body := e.do(http.MethodGet, "/api/v1/snapshot/footprint", "", false)
	require.Equal(t, http.StatusOK, status, string(body))
	var fp struct {
		Checked []struct {
			Title string `json:"title"`
			Found int    `json:"found"`
		} `json:"checked"`
	}
	require.NoError(t, json.Unmarshal(body, &fp))
	require.Equal(t, "Claude transcripts", fp.Checked[0].Title)
	require.Positive(t, fp.Checked[0].Found, "the CLI left no transcript folder named after the run folder")

	e.ok("run.stop", `{"run_id":"`+id+`"}`)
	require.Equal(t, "ended", e.runOf(id).State)
	require.NoError(t, e.terminate())
}
