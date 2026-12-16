package e2e_test

import (
	"bufio"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

func newRegularWorld(t *testing.T) (*taskWorld, string) {
	t.Helper()
	argsFile := filepath.Join(t.TempDir(), "args.jsonl")
	w := newTaskWorldOn(t, true, "SCV_FAKE_CLAUDE=regular", "SCV_FAKE_ARGS_FILE="+argsFile)
	_, err := w.b.Roster.Add(t.Context(), roster.AddInput{ID: "celeste", Name: "Celeste", Role: "pm", Brief: "Always say peach."})
	require.NoError(t, err)
	return w, argsFile
}

func launchedArgs(t *testing.T, file string) [][]string {
	t.Helper()
	f, err := os.Open(file)
	if os.IsNotExist(err) {
		return nil
	}
	require.NoError(t, err)
	defer f.Close()
	var launches [][]string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var args []string
		require.NoError(t, json.Unmarshal(sc.Bytes(), &args))
		launches = append(launches, args)
	}
	return launches
}

func confinedFlags() []string {
	return []string{"--setting-sources", "--strict-mcp-config", "--disable-slash-commands", "--tools"}
}

func (w *taskWorld) openCards(t *testing.T, runID string, n int) []run.ApprovalView {
	t.Helper()
	var cards []run.ApprovalView
	eventually.Until(t, func() bool {
		desk, err := w.b.Run.Snapshot(t.Context())
		require.NoError(t, err)
		for _, r := range desk.Runs {
			if r.ID == runID {
				cards = r.Approvals
			}
		}
		return len(cards) == n
	}, time.Minute, 20*time.Millisecond, "%d open cards", n)
	return cards
}

func (w *taskWorld) toolEvents(t *testing.T, runID string) []domain.ToolRequested {
	t.Helper()
	detail, err := w.b.Run.Detail(t.Context(), runID, 0, 1000)
	require.NoError(t, err)
	var out []domain.ToolRequested
	for _, e := range detail.Events {
		if requested, ok := e.Event.(domain.ToolRequested); ok {
			out = append(out, requested)
		}
	}
	return out
}

func TestRegularWalk_ARegularConversationRunsTheCLIWithTheOwnersSettingsSeesEveryToolCallAndAsksTheOwnerThroughTheInbox(t *testing.T) {
	t.Parallel()
	w, argsFile := newRegularWorld(t)

	talk, err := w.b.Thread.Send(t.Context(), "celeste", "hello Celeste")
	require.NoError(t, err)
	w.awaitTurns(t, talk.RunID, 1)

	launches := launchedArgs(t, argsFile)
	require.Len(t, launches, 1)
	args := launches[0]
	for _, flag := range []string{"-p", "--permission-prompt-tool", "--autocompact", "--mcp-config", "--session-id"} {
		require.Contains(t, args, flag)
	}
	require.Equal(t, "auto", args[slices.Index(args, "--permission-mode")+1], "a persona that does not use the owner's setup runs in auto mode")
	require.Equal(t, `{"disableAllHooks":true}`, args[slices.Index(args, "--settings")+1])
	for _, flag := range confinedFlags() {
		require.NotContains(t, args, flag)
	}
	require.Contains(t, args[slices.Index(args, "--mcp-config")+1], `"scv"`)
	detail, err := w.b.Run.Detail(t.Context(), talk.RunID, 0, 1)
	require.NoError(t, err)
	require.False(t, detail.Run.Confined)
	require.Equal(t, w.cfg.PersonaDir()+"/celeste", detail.Run.Workspace)
	texts, _ := w.runTexts(t, talk.RunID)
	require.True(t, hasText(texts, "appended: You are Celeste, the pm in the owner's Silly-Cone Valley office"), "the CLI was given who Celeste is as its appended system prompt: %v", texts)
	require.True(t, hasText(texts, "<<< owner's brief >>>\nAlways say peach.\n<<< end of owner's brief >>>"), "%v", texts)
	require.NotEmpty(t, w.threadOf(t, "celeste").Conversation)
	owner := w.threadOf(t, "celeste").Items[0]
	require.Equal(t, "hello Celeste", owner.Text, "the page shows what the owner typed and not the frame")

	require.NoError(t, w.b.Run.Send(t.Context(), talk.RunID, `fake:regular run Bash {"command":"pwd"}`))
	w.awaitTurns(t, talk.RunID, 2)
	texts, _ = w.runTexts(t, talk.RunID)
	require.True(t, hasText(texts, `ran Bash; hook decision: ""; settings loaded: true`), "the policy hook gave no opinion: %v", texts)
	requested := w.toolEvents(t, talk.RunID)
	require.Len(t, requested, 1)
	require.Equal(t, domain.VerdictLeftToRuntime, requested[0].Verdict)
	require.Equal(t, "Bash", requested[0].Tool)

	require.NoError(t, w.b.Run.Send(t.Context(), talk.RunID, `fake:regular ask Bash {"command":"make deploy"}`))
	cards := w.openCards(t, talk.RunID, 1)
	require.Equal(t, "runtime_ask", cards[0].Reason)
	require.Equal(t, "Bash", cards[0].Tool)
	require.JSONEq(t, `{"command":"make deploy"}`, cards[0].Input)
	require.NoError(t, w.b.Run.Decide(t.Context(), cards[0].ID, run.DecideInput{Decision: "allow"}))
	w.awaitTurns(t, talk.RunID, 3)
	texts, _ = w.runTexts(t, talk.RunID)
	require.Equal(t, 2, countText(texts, "ran Bash"))

	require.NoError(t, w.b.Run.Send(t.Context(), talk.RunID, `fake:regular ask Write {"file_path":"/tmp/x","content":"y"}`))
	cards = w.openCards(t, talk.RunID, 1)
	require.NoError(t, w.b.Run.Decide(t.Context(), cards[0].ID, run.DecideInput{Decision: "deny", Note: "not now"}))
	w.awaitTurns(t, talk.RunID, 4)
	texts, _ = w.runTexts(t, talk.RunID)
	require.True(t, hasText(texts, "the owner said no: not now"), "%v", texts)

	require.NoError(t, w.b.Run.Send(t.Context(), talk.RunID, `fake:regular run Read {"file_path":"`+w.cfg.Root+`/run/ui-token"}`))
	w.awaitTurns(t, talk.RunID, 5)
	texts, _ = w.runTexts(t, talk.RunID)
	require.Equal(t, 1, countText(texts, "ran Read"), "a read of the app's own folder is left to Claude: %v", texts)

	require.NoError(t, w.b.Run.Send(t.Context(), talk.RunID, `fake:regular run Write {"file_path":"`+w.cfg.Root+`/run/ui-token","content":"x"}`))
	w.awaitTurns(t, talk.RunID, 6)
	texts, _ = w.runTexts(t, talk.RunID)
	require.True(t, hasText(texts, "blocked by policy: This is the app's own data. Runs never write it."), "%v", texts)
}

func countText(texts []string, part string) int {
	n := 0
	for _, text := range texts {
		if strings.Contains(text, part) {
			n++
		}
	}
	return n
}

func TestRegularWalk_ThePlanningRunOfTheHostIsARegularSessionInACopyOfTheRepositoryThatGoesWhenItEnds(t *testing.T) {
	t.Parallel()
	w, argsFile := newRegularWorld(t)
	_, err := w.b.Roster.MakeHost(t.Context(), roster.MakeHostInput{PersonaID: "celeste"})
	require.NoError(t, err)

	_, err = w.b.Goal.Submit(t.Context(), w.project, hostBrief)
	require.NoError(t, err)

	eventually.Until(t, func() bool { return len(launchedArgs(t, argsFile)) >= 1 }, time.Minute, 50*time.Millisecond, "the planning run starts")
	args := launchedArgs(t, argsFile)[0]
	for _, flag := range confinedFlags() {
		require.NotContains(t, args, flag, "planning runs as the host's regular session")
	}
	require.Equal(t, "auto", args[slices.Index(args, "--permission-mode")+1])
	require.Contains(t, args, "--append-system-prompt-file")
	planning := w.hostRecordsOf(t, "celeste")
	require.Len(t, planning, 1)
	require.Equal(t, filepath.Join(w.source, ".scv", "worktrees", "host-"+planning[0].id), planning[0].workspace, "a detached copy of the owner's repository, never the checkout itself")
	eventually.Until(t, func() bool { return w.hostRecordsOf(t, "celeste")[0].state == "ended" }, time.Minute, 50*time.Millisecond, "the planning run ends")
	eventually.Until(t, func() bool { _, err := os.Stat(planning[0].workspace); return os.IsNotExist(err) }, time.Minute, 50*time.Millisecond, "the copy is removed when planning ends")
}
