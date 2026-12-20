package e2e_test

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/bridges"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/room"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

const (
	realRoomDeadline    = 14 * time.Minute
	realRecordDeadline  = 2 * time.Minute
	realBuilderDeadline = 6 * time.Minute
)

var realRoomWordLimits = map[string]int{"statement": 150, "summary": 80, "proposal": 150, "no_agreement": 80, "answer": 80}

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *lockedBuffer) warnings() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	var lines []string
	for line := range strings.SplitSeq(l.buf.String(), "\n") {
		if strings.Contains(line, "level=WARN") || strings.Contains(line, "level=ERROR") {
			lines = append(lines, line)
		}
	}
	return lines
}

type realRooms struct {
	t      *testing.T
	b      *bridges.Bridges
	store  *memory.Store
	root   string
	source string
	logs   *lockedBuffer
}

func newRealRooms(t *testing.T, name string) *realRooms {
	t.Helper()
	realHome, err := os.UserHomeDir()
	require.NoError(t, err)
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	source := filepath.Join(base, "source")
	require.NoError(t, os.MkdirAll(source, 0o755))
	shell(t, source, "git", "init", "--quiet", "--initial-branch=main")
	shell(t, source, "git", "config", "user.name", "Owner")
	shell(t, source, "git", "config", "user.email", "owner@example.com")
	writeFile(t, source, "README.md", "a tiny rate limit helper\n")
	writeFile(t, source, "go.mod", "module limit\n\ngo 1.21\n")
	shell(t, source, "git", "add", ".")
	shell(t, source, "git", "commit", "--quiet", "-m", "base")

	root := filepath.Join(base, name)
	t.Cleanup(func() { removeCliFolders(t, realHome, base) })
	env := []string{"HOME=" + realHome, "PATH=" + os.Getenv("PATH"), "USER=" + os.Getenv("USER"), "LOGNAME=" + os.Getenv("LOGNAME")}
	logs := &lockedBuffer{}
	store := memory.NewStore()
	b, err := bridges.New(t.Context(), realConfig(root, realHome, env), slog.New(slog.NewTextHandler(logs, nil)), bridges.WithStore(store))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	t.Cleanup(func() { _ = b.Drain(context.Background()) })
	t.Cleanup(func() {
		if t.Failed() {
			for _, line := range logs.warnings() {
				t.Log(line)
			}
		}
	})
	return &realRooms{t: t, b: b, store: store, root: root, source: source, logs: logs}
}

func (w *realRooms) recoverWithARoomAlreadyOpen() {
	w.t.Helper()
	err := w.b.Recover(w.t.Context())
	if err != nil {
		require.ErrorContains(w.t, err, "a live session uses it", "the only error Recover may return here is the sweep of a room's folder that the room's first turn already holds")
		w.t.Logf("Recover swept past the folder of a room that opened before it: %v", err)
	}
}

func (w *realRooms) awaitEnded(id string) room.RoomView {
	w.t.Helper()
	var view room.RoomView
	eventually.Until(w.t, func() bool {
		var err error
		view, err = w.b.Room.Get(w.t.Context(), id)
		require.NoError(w.t, err)
		return view.State != "open" && view.State != "deciding"
	}, realRoomDeadline, 2*time.Second, "the war room ends: decided, sent to the owner or closed (is claude logged in and not at its usage limit?)")
	return view
}

type roomCall struct {
	id    string
	words int
	size  int
	input string
}

type runFacts struct {
	reads     []string
	approvals int
	calls     []roomCall
}

func wordsOfInput(raw string) int {
	var fields map[string]any
	if err := json.Unmarshal([]byte(raw), &fields); err != nil {
		return -1
	}
	total := 0
	for _, key := range []string{"text", "decision", "rationale"} {
		if text, ok := fields[key].(string); ok {
			total += wordsOf(text)
		}
	}
	return total
}

func (f runFacts) refused() int { return max(len(f.calls)-1, 0) }

func (w *realRooms) factsOfRun(id domain.RunID) runFacts {
	w.t.Helper()
	history, err := w.store.RunHistory(w.t.Context(), id, 0, 5000)
	require.NoError(w.t, err)
	var facts runFacts
	at := map[string]int{}
	for _, entry := range history {
		switch e := entry.Event.(type) {
		case domain.ToolRequested:
			switch {
			case slices.Contains([]string{domain.ToolRead, domain.ToolGrep, domain.ToolGlob}, e.Tool) && (e.Verdict == domain.VerdictAllow || e.Verdict == domain.VerdictLeftToRuntime):
				facts.reads = append(facts.reads, e.Tool+" "+e.Input)
			case strings.HasSuffix(e.Tool, "room_say") || strings.HasSuffix(e.Tool, "room_moderate"):
				at[e.ToolUseID] = len(facts.calls)
				facts.calls = append(facts.calls, roomCall{id: e.ToolUseID, words: wordsOfInput(e.Input), input: e.Input})
			}
		case domain.ToolCompleted:
			if i, found := at[e.ToolUseID]; found {
				facts.calls[i].size = e.Size
			}
		case domain.ApprovalOpened:
			facts.approvals++
		}
	}
	return facts
}

type roomLedger struct {
	said     []domain.RoomSaid
	runs     []domain.RunID
	failures []domain.RoomTurnFailed
}

func (w *realRooms) ledgerOf(id string) roomLedger {
	w.t.Helper()
	history, err := w.store.RoomHistory(w.t.Context(), domain.RoomID(id), 0, 1000)
	require.NoError(w.t, err)
	var ledger roomLedger
	for _, entry := range history {
		switch e := entry.Event.(type) {
		case domain.RoomSaid:
			ledger.said = append(ledger.said, e)
			ledger.runs = append(ledger.runs, e.Run)
		case domain.RoomTurnFailed:
			ledger.failures = append(ledger.failures, e)
			ledger.runs = append(ledger.runs, e.Run)
		}
	}
	return ledger
}

func wordsOf(s string) int { return len(strings.Fields(s)) }

func (w *realRooms) requireWithinLimits(ledger roomLedger) {
	w.t.Helper()
	for _, said := range ledger.said {
		part := string(said.Part)
		limit, limited := realRoomWordLimits[part]
		if !limited {
			continue
		}
		require.LessOrEqual(w.t, wordsOf(said.Text), limit, "turn %d (%s) is over its limit of %d words", said.Turn, part, limit)
		if part == "proposal" {
			require.LessOrEqual(w.t, wordsOf(said.Rationale), 80, "turn %d: the rationale of the proposal is over 80 words", said.Turn)
		}
		if part == "answer" {
			require.Empty(w.t, said.Refs, "turn %d: an answer takes no refs", said.Turn)
		}
		require.LessOrEqual(w.t, len(said.Refs), 5, "turn %d has more than 5 refs", said.Turn)
	}
}

func (w *realRooms) logTranscript(view room.RoomView, ledger roomLedger) {
	w.t.Helper()
	w.t.Logf("room %s ended %s (ending: %q)", view.ID, view.State, view.Ending)
	for _, said := range ledger.said {
		w.t.Logf("turn %d %s by %s round %d stance %q: %d words, %d refs %v", said.Turn, said.Part, said.Persona, said.Round, said.Stance, wordsOf(said.Text), len(said.Refs), said.Refs)
		w.t.Logf("    %s", domain.OneLine(said.Text))
		if said.Rationale != "" {
			w.t.Logf("    why: %s", domain.OneLine(said.Rationale))
		}
	}
	for _, failure := range ledger.failures {
		w.t.Logf("turn %d failed: %s", failure.Turn, failure.Reason)
	}
	if view.Decision != nil {
		w.t.Logf("decision by %s: %s", view.Decision.By, domain.OneLine(view.Decision.Text))
	}
	refused, calls := 0, 0
	for _, id := range ledger.runs {
		facts := w.factsOfRun(id)
		refused += facts.refused()
		calls += len(facts.calls)
		w.t.Logf("run %s: %d room tool calls, %d refused before the accepted one", id, len(facts.calls), facts.refused())
		for _, call := range facts.calls[:facts.refused()] {
			w.t.Logf("run %s: a refused room tool call (%d words): %s", id, call.words, call.input)
		}
	}
	w.t.Logf("room tool calls over %d turn runs: %d, refused before the accepted one: %d, failed turns: %d", len(ledger.runs), calls, refused, len(ledger.failures))
}

func (w *realRooms) requireRecordOf(view room.RoomView) {
	w.t.Helper()
	var record string
	eventually.Until(w.t, func() bool {
		current, err := w.b.Room.Get(w.t.Context(), view.ID)
		require.NoError(w.t, err)
		record = ""
		if current.Decision != nil {
			record = current.Decision.Record
		}
		return record != ""
	}, realRecordDeadline, time.Second, "the room's decision record is written")
	detail, err := w.b.Records.Get(w.t.Context(), record)
	require.NoError(w.t, err)
	require.Equal(w.t, "engine", detail.Record.DecidedBy)
	require.Equal(w.t, view.ID, detail.Record.Item)
	decision := domain.OneLine(view.Decision.Text)
	require.Contains(w.t, detail.Body, decision[:min(len(decision), 40)])
	w.t.Logf("decision record %s: %q, by %s", record, detail.Record.Title, detail.Record.DecidedBy)
}

func TestRealClaude_AnOwnerWarRoomOnAFixtureTopicRunsItsEightTurnsOrGoesToTheOwnerWithEveryStatementWithinItsLimit(t *testing.T) {
	requireRealCLI(t, "to run a war room (up to eight short runs) against the real claude CLI and your login")
	w := newRealRooms(t, "scv-e2e-real-room-owner")
	require.NoError(t, w.b.Recover(t.Context()))

	opened, err := w.b.Room.Open(t.Context(), room.OpenInput{
		PersonaIDs: []string{"dinesh", "gilfoyle"},
		Topic:      "A rate limiter has max 10: is the 10th request allowed or refused? Settle one rule for the helper.",
	})
	require.NoError(t, err)
	require.Equal(t, "owner", opened.Kind)

	view := w.awaitEnded(opened.ID)
	ledger := w.ledgerOf(opened.ID)
	w.logTranscript(view, ledger)

	w.requireWithinLimits(ledger)
	require.LessOrEqual(t, len(ledger.said), 8, "the protocol has eight turns")
	require.Contains(t, []string{"decided", "escalated"}, view.State, "an unprompted owner room ends decided or sent to the owner: %s", view.Ending)
	w.requireApprovalFree(ledger)
	switch view.State {
	case "decided":
		require.Len(t, ledger.said, 8, "an agreement is eight turns")
		require.NotNil(t, view.Decision)
		require.Equal(t, "engine", view.Decision.By)
		require.NotEmpty(t, strings.TrimSpace(view.Decision.Text))
		w.requireRecordOf(view)
	case "escalated":
		require.NotEmpty(t, view.Ending, "a room sent to the owner says why")
	}
}

const (
	seededAllowed = `package limit

func Allowed(requests, max int) bool {
	return requests < max
}
`
	seededAllowedTest = `package limit

import "testing"

func TestAllowed(t *testing.T) {
	t.Parallel()
	if !Allowed(9, 10) {
		t.Fatal("nine requests are under a limit of ten")
	}
	if Allowed(10, 10) {
		t.Fatal("the tenth request is over a limit of ten")
	}
}
`
	seededAllowedTestTable = `package limit

import "testing"

func TestAllowed(t *testing.T) {
	t.Parallel()
	cases := []struct {
		requests, max int
		want          bool
	}{
		{0, 10, true},
		{9, 10, true},
		{10, 10, false},
		{11, 10, false},
		{-1, 10, true},
	}
	for _, c := range cases {
		if got := Allowed(c.requests, c.max); got != c.want {
			t.Fatalf("Allowed(%d, %d) = %v, want %v", c.requests, c.max, got, c.want)
		}
	}
}
`
)

type seededDispute struct {
	goal   domain.Goal
	task   domain.Task
	clone  string
	commit domain.GitHash
}

func (w *realRooms) seedPingPong() seededDispute {
	t := w.t
	ctx := t.Context()
	project, err := w.b.Task.AddProject(ctx, task.AddProjectInput{Name: "Limit", Repository: w.source, BaseBranch: "main"})
	require.NoError(t, err)
	repository, err := domain.ParseRepository(w.source)
	require.NoError(t, err)
	branch, _ := domain.ParseBranch("main")
	rootBase, err := w.b.Git.BaseCommit(ctx, repository, branch)
	require.NoError(t, err)

	goalID, err := domain.ParseGoalID(uuid.New().String())
	require.NoError(t, err)
	brief, err := domain.ParseBrief("Add limit.Allowed(requests, max int) bool, true only while requests is below max, with a test.")
	require.NoError(t, err)
	submitted, events := domain.SubmitGoal(goalID, domain.ProjectID(project.ID), brief, []domain.RootCommit{{Root: domain.RootIDOf(repository), Commit: rootBase}}, time.Now())
	require.NoError(t, w.store.SaveGoal(ctx, submitted, events...))
	plan, err := domain.ParsePlan(domain.PlanInput{Rationale: "One small task.", Items: []domain.PlanItemInput{{
		Key: "allowed", Kind: "code", Role: "builder", Size: "S",
		Contract: domain.ContractInput{
			Title:     "Add Allowed",
			Objective: "Add limit.Allowed(requests, max int) bool in limit.go: true only while requests is strictly below max, so the max-th request is refused. Add a test in limit_test.go.",
			Criteria:  []string{"Allowed returns true when requests is below max", "Allowed returns false when requests is max or more"},
		},
		Review: domain.ReviewChoiceInput{Level: "full", Reason: "The test plan asks for the whole review."},
	}}})
	require.NoError(t, err)
	_, err = w.store.UpdateGoal(ctx, goalID, func(g domain.Goal) (domain.Goal, []domain.Event, error) { return g.Propose(plan, time.Now()) })
	require.NoError(t, err)
	_, err = w.b.Goal.Approve(ctx, goalID.String())
	require.NoError(t, err)
	goal, err := w.store.GetGoal(ctx, goalID)
	require.NoError(t, err)
	require.Len(t, goal.Tasks(), 1)
	taskID := goal.Tasks()[0]

	profile := domain.ProfileFor(domain.KindCode, []domain.Root{domain.NewRepositoryRoot(domain.RootIDOf(repository), repository, branch)}, domain.ReviewChoice{})
	clone := openWorktree(t, w.b.Git, repository, taskID, rootBase)
	pin := domain.NewPin([]domain.RootCommit{{Root: domain.RootIDOf(repository), Commit: rootBase}})
	gates := profile.Gates()
	require.Equal(t, domain.GateReview, gates[len(gates)-1].Kind(), "the last gate of the project's profile is its review gate")
	categories := gates[len(gates)-1].Categories()

	attempt := func(n int, files map[string]string, message string, review domain.VerdictInput) []domain.Receipt {
		for name, text := range files {
			writeFile(t, clone.Root, name, text)
		}
		shell(t, clone.Root, "git", "add", "-A")
		shell(t, clone.Root, "git", "commit", "--quiet", "-m", message)
		head, err := w.b.Git.Head(ctx, clone.Root, taskID.Branch())
		require.NoError(t, err)
		runID := domain.RunID(uuid.New().String())
		_, err = w.store.UpdateTask(ctx, taskID, func(current domain.Task) (domain.Task, []domain.Event, error) {
			begun, events, err := current.Start("dinesh", runID, pin, time.Now())
			if err != nil {
				return current, nil, err
			}
			entries := []domain.ChecklistEntry{
				{Criterion: "a1", Met: true, Evidence: "limit_test.go checks nine of ten"},
				{Criterion: "a2", Met: true, Evidence: "limit_test.go checks ten of ten"},
			}
			done, more, err := begun.Submit(runID, head, entries, time.Now())
			return done, append(events, more...), err
		})
		require.NoError(t, err)
		verdict, err := domain.ParseVerdict(review, categories)
		require.NoError(t, err)
		var made []domain.Receipt
		for i, gate := range gates {
			started := time.Now()
			if i < len(gates)-1 {
				r, err := domain.NewReceipt(taskID, gate.ID(), head, domain.VerdictPass, []domain.Evidence{{Kind: domain.EvidenceDiff, Summary: "passed"}}, started, started.Add(time.Second))
				require.NoError(t, err)
				made = append(made, r)
				continue
			}
			r, err := domain.NewReviewReceipt(taskID, gate.ID(), head, verdict, started.Add(2*time.Second), started.Add(3*time.Second))
			require.NoError(t, err)
			made = append(made, r)
		}
		for _, r := range made {
			require.NoError(t, w.store.SaveReceipt(ctx, r, r.Recorded()))
		}
		t.Logf("seeded attempt %d at %s", n, head.Commit())
		return made
	}
	settle := func(receipts []domain.Receipt) {
		_, err := w.store.UpdateTask(ctx, taskID, func(current domain.Task) (domain.Task, []domain.Event, error) {
			return current.Settle(profile, receipts, time.Now())
		})
		require.NoError(t, err)
	}

	first := attempt(1, map[string]string{"limit.go": seededAllowed, "limit_test.go": seededAllowedTest}, "Add Allowed", domain.VerdictInput{
		Verdict:   "changes_requested",
		Reasoning: "The function matches the contract, but its test covers only the two values next to the limit.",
		Findings: []domain.FindingInput{{
			Severity: "major", Category: "tests", Path: "limit_test.go", Line: 5,
			Text: "The test checks only 9 and 10 against a limit of 10. Nothing covers 0, a count above the limit, or a negative count.",
			Fix:  "Make it a table test with 0, 9, 10, 11 and -1.",
		}},
	})
	settle(first)
	second := attempt(2, map[string]string{"limit_test.go": seededAllowedTestTable}, "Cover more counts", domain.VerdictInput{
		Verdict:   "changes_requested",
		Reasoning: "The table is better, but it still leaves the limit itself undefined for a limit of zero or less.",
		Findings: []domain.FindingInput{{
			Severity: "major", Category: "tests", Path: "limit_test.go", Line: 6,
			Text: "A limit of zero or a negative limit is not tested, and a negative count is asserted as allowed without the contract saying so.",
			Fix:  "Add cases for max of 0 and max of -1, and drop or justify the -1 count case.",
		}},
	})
	all := slices.Concat(first, second)
	current, err := w.store.GetTask(ctx, taskID)
	require.NoError(t, err)
	require.Equal(t, 2, current.Attempts())
	require.Equal(t, []string{"tests"}, domain.ReviewPingPong(all), "the two seeded reviews share the tests category")
	require.NoError(t, w.b.Room.ReviewSettled(ctx, current, all))
	settle(all)

	found, err := w.b.Room.Rooms(ctx, room.Filter{Task: taskID})
	require.NoError(t, err)
	require.Len(t, found.Rooms, 1, "the ping-pong opened one war room")
	settled, err := w.store.GetTask(ctx, taskID)
	require.NoError(t, err)
	return seededDispute{goal: goal, task: settled, clone: clone.Root, commit: settled.Submitted().Commit()}
}

func requireInsideTheCheckout(t *testing.T, read, room string) {
	t.Helper()
	tool, input, _ := strings.Cut(read, " ")
	var fields map[string]any
	require.NoError(t, json.Unmarshal([]byte(input), &fields), "the input of %s", tool)
	for _, key := range []string{"file_path", "path"} {
		if where, given := fields[key].(string); given {
			if !strings.HasPrefix(where, "/") {
				require.NotContains(t, where, "..", "%s reads %s, a relative path that leaves the turn's own checkout", tool, where)
				continue
			}
			require.Contains(t, where, "/worktrees/room-"+room+"-", "%s reads %s, outside the turn's own checkout", tool, where)
		}
	}
}

func firstOwnerMessage(t *testing.T, store *memory.Store, id domain.RunID) string {
	t.Helper()
	history, err := store.RunHistory(t.Context(), id, 0, 200)
	require.NoError(t, err)
	for _, entry := range history {
		if m, ok := entry.Event.(domain.RunMessage); ok && m.Role == domain.RoleOwner {
			return m.Text
		}
	}
	return ""
}

func TestRealClaude_AReviewPingPongOpensARoomWhosePartiesReadTheCheckoutAndTheBuilderStartsWithTheDecisionOrTheOwnerIsToldWhy(t *testing.T) {
	requireRealCLI(t, "to run a seeded ping-pong, its war room (up to eight short runs) and one builder start against the real claude CLI and your login")
	w := newRealRooms(t, "scv-e2e-real-room-pingpong")
	dispute := w.seedPingPong()
	w.recoverWithARoomAlreadyOpen()
	taskID := dispute.task.ID()

	found, err := w.b.Room.Rooms(t.Context(), room.Filter{Task: taskID})
	require.NoError(t, err)
	opened := found.Rooms[0]
	require.Equal(t, "review_pingpong", opened.Kind)
	require.Equal(t, 2, opened.Attempt)
	require.True(t, opened.Conversed)
	require.Equal(t, []string{"dinesh", "gilfoyle"}, []string{opened.Parties[0].ID, opened.Parties[1].ID})

	view := w.awaitEnded(opened.ID)
	ledger := w.ledgerOf(opened.ID)
	w.logTranscript(view, ledger)
	w.requireWithinLimits(ledger)

	w.requireApprovalFree(ledger)
	w.requireRefsPointAtRealLines(ledger, func(path string) (string, string, string) { return dispute.clone, dispute.commit.String(), path })
	var reads []string
	for _, said := range ledger.said {
		if said.Part == domain.RoomPartStatement {
			reads = append(reads, w.factsOfRun(said.Run).reads...)
		}
	}
	t.Logf("allowed reads made by the arguing turns: %d %v", len(reads), reads)
	require.NotEmpty(t, reads, "the arguing turns read the checkout: at least one allowed Read, Grep or Glob")
	for _, read := range reads {
		requireInsideTheCheckout(t, read, opened.ID)
	}

	if firstMessage := w.requireOutcome(view, ledger, taskID, 2, dineshID); firstMessage != "" {
		require.Contains(t, firstMessage, "and the reviewer decided:")
		_, err := w.b.Goal.Cancel(t.Context(), dispute.goal.ID().String())
		require.NoError(t, err)
	}
}

func startsOf(t *testing.T, store *memory.Store, id domain.TaskID) []domain.TaskStarted {
	t.Helper()
	history, err := store.TaskHistory(t.Context(), id, 0, 1000)
	require.NoError(t, err)
	var starts []domain.TaskStarted
	for _, entry := range history {
		if started, ok := entry.Event.(domain.TaskStarted); ok {
			starts = append(starts, started)
		}
	}
	return starts
}
