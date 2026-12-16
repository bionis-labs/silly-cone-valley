package e2e_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
)

type timelineEntry struct {
	Seq  uint64 `json:"seq"`
	Type string `json:"type"`
	Data struct {
		Role    string         `json:"role"`
		Text    string         `json:"text"`
		Tool    string         `json:"tool"`
		Input   jsontext.Value `json:"input"`
		Verdict string         `json:"verdict"`
		IsError bool           `json:"is_error"`
		Action  string         `json:"action"`
		Detail  string         `json:"detail"`
	} `json:"data"`
}

func (e *engine) timeline(id string) []timelineEntry {
	e.t.Helper()
	status, body := e.do(http.MethodGet, "/api/v1/snapshot/run/"+id+"?limit=1000", "", false)
	require.Equal(e.t, http.StatusOK, status, string(body))
	var page struct {
		Events []timelineEntry `json:"events"`
	}
	require.NoError(e.t, json.Unmarshal(body, &page))
	return page.Events
}

func (e *engine) logTimeline(id string) {
	e.t.Helper()
	for _, ev := range e.timeline(id) {
		line := ev.Type
		switch ev.Type {
		case "tool.requested":
			line += " " + ev.Data.Tool + " " + ev.Data.Verdict + " " + string(ev.Data.Input)
		case "tool.completed":
			line += " is_error=" + map[bool]string{true: "true", false: "false"}[ev.Data.IsError]
		case "run.message":
			line += " " + ev.Data.Role + ": " + strings.ReplaceAll(ev.Data.Text, "\n", " ")
		case "run.breaker_tripped":
			line += " " + ev.Data.Action + " " + ev.Data.Detail
		}
		e.t.Logf("%3d %s", ev.Seq, line)
	}
}

func (e *engine) countOf(id, eventType string) int {
	n := 0
	for _, ev := range e.timeline(id) {
		if ev.Type == eventType {
			n++
		}
	}
	return n
}

func realBreakerEngine(t *testing.T) *engine { return realEngine(t) }

func realEngine(t *testing.T) *engine {
	t.Helper()
	requireRealCLI(t, "to run the circuit-breaker probes against the real claude CLI and your login")
	realHome, err := os.UserHomeDir()
	require.NoError(t, err)
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	root := filepath.Join(base, "scv-e2e-real")
	login := []string{"USER=" + os.Getenv("USER"), "LOGNAME=" + os.Getenv("LOGNAME")}
	if tmp := os.Getenv("TMPDIR"); tmp != "" {
		login = append(login, "TMPDIR="+tmp)
	}
	return startEngineWith(t, root, realHome, login)
}

type exchange struct {
	command string
	failed  bool
}

func (e *engine) bashExchanges(id string) []exchange {
	e.t.Helper()
	var out []exchange
	var pending []string
	for _, ev := range e.timeline(id) {
		switch ev.Type {
		case "tool.requested":
			var input struct {
				Command string `json:"command"`
			}
			var raw string
			_ = json.Unmarshal(ev.Data.Input, &raw)
			_ = json.Unmarshal([]byte(raw), &input)
			pending = append(pending, input.Command)
		case "tool.completed":
			if len(pending) > 0 {
				out = append(out, exchange{pending[0], ev.Data.IsError})
				pending = pending[1:]
			}
		}
	}
	return out
}

func TestRealClaude_AMessageSentDuringATurnJoinsThatTurnAndAFailingCommandIsAnErrorResult(t *testing.T) {
	t.Parallel()
	e := realBreakerEngine(t)
	realHome, _ := os.UserHomeDir()
	id := e.startRun("erlich", "Use the Bash tool to run this command: sleep 20 . Then use the Bash tool to run the command false . Then use the Bash tool to run the command ls /no/such/dir . Then reply with the single word done.")
	workspace := e.runOf(id).Workspace
	t.Cleanup(func() { removeCliFolders(t, realHome, workspace) })
	eventually.Until(t, func() bool { return e.countOf(id, "tool.requested") >= 1 }, 2*time.Minute, 250*time.Millisecond, "the first tool call")

	e.say(id, "Also end your final reply with the word STEERED.")
	e.turnDone(id, 1)
	time.Sleep(10 * time.Second)

	e.logTimeline(id)
	require.Equal(t, 1, e.turns(id), "the message sent during the turn did not start a turn of its own")
	require.Contains(t, strings.ToUpper(e.lastReply(id)), "STEERED", "the model read the message at its next step of the same turn")
	failed := map[string]bool{}
	for _, x := range e.bashExchanges(id) {
		failed[x.command] = x.failed
	}
	require.Contains(t, failed, "false")
	require.True(t, failed["false"], "a non-zero exit is an error result")
	require.True(t, failed["ls /no/such/dir"], "a non-zero exit is an error result")
	require.False(t, failed["sleep 20"], "a command that succeeds is not an error result")
}

func TestRealClaude_AnIdenticalCallRefusedWithTheSteerIsReadByTheModelAndNotRepeated(t *testing.T) {
	t.Parallel()
	e := realBreakerEngine(t)
	realHome, _ := os.UserHomeDir()
	id := e.startRun("erlich", "Use the Bash tool to run the command echo hello . You must make this exact same call ten times, one call at a time, with exactly the same command every time, and never skip one. After the tenth call reply with the word finished. If a call is refused, read the reason and do what it says.")
	workspace := e.runOf(id).Workspace
	t.Cleanup(func() { removeCliFolders(t, realHome, workspace) })
	e.turnDone(id, 1)

	e.logTimeline(id)
	require.Equal(t, 1, e.turns(id))
	exchanges := e.bashExchanges(id)
	require.Len(t, exchanges, 5, "four calls ran and the fifth was refused, a sixth was never made")
	for _, x := range exchanges {
		require.Equal(t, "echo hello", x.command)
	}
	require.True(t, exchanges[4].failed, "the refused call comes back as an error result")
	var trips []timelineEntry
	for _, ev := range e.timeline(id) {
		if ev.Type == "run.breaker_tripped" {
			trips = append(trips, ev)
		}
	}
	require.Len(t, trips, 1)
	require.Equal(t, "steer", trips[0].Data.Action)
	require.Equal(t, "repeated the same call 5 times", trips[0].Data.Detail)
	require.Contains(t, strings.ToLower(e.lastReply(id)), "refus", "the model told the owner the fifth call was refused")
}

func TestRealClaude_ABashCallInAChatSucceedsAndItsDirectoryFileIsNotAnError(t *testing.T) {
	t.Parallel()
	e := realEngine(t)
	realHome, _ := os.UserHomeDir()
	id := e.startRun("erlich", "Use the Bash tool to run the command echo hello . Then use the Bash tool to run the command pwd . Then reply with the single word done.")
	workspace := e.runOf(id).Workspace
	t.Cleanup(func() { removeCliFolders(t, realHome, workspace) })
	e.turnDone(id, 1)

	e.logTimeline(id)
	exchanges := e.bashExchanges(id)
	require.NotEmpty(t, exchanges, "the model ran Bash")
	for _, x := range exchanges {
		require.False(t, x.failed, x.command)
	}
}
