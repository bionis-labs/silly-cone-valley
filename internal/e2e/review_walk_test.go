package e2e_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
	"github.com/bionis-labs/silly-cone-valley/usecases/thread"
)

func newReviewWorld(t *testing.T, scenario string) *taskWorld {
	t.Helper()
	return newTaskWorldWith(t, "SCV_FAKE_CLAUDE="+scenario)
}

func (w *taskWorld) submitWork(t *testing.T) task.TaskView {
	t.Helper()
	started := w.start(t)
	w.commit(t, "result.txt")
	require.NoError(t, w.b.Run.Send(t.Context(), started.Run, submitMet))
	return started
}

func (w *taskWorld) reviewReceipts(t *testing.T) []task.ReceiptView {
	t.Helper()
	receipts, err := w.b.Task.Receipts(t.Context(), w.task.ID)
	require.NoError(t, err)
	return slices.DeleteFunc(receipts, func(r task.ReceiptView) bool { return r.Gate != "review" })
}

func (w *taskWorld) reviewerRuns(t *testing.T) []run.RunView {
	t.Helper()
	desk, err := everyRun(t, w.b.Run)
	require.NoError(t, err)
	var out []run.RunView
	for _, r := range desk.Runs {
		if r.PersonaID == "gilfoyle" || r.PersonaID == "danny" {
			out = append(out, r)
		}
	}
	return out
}

func (w *taskWorld) runTexts(t *testing.T, id string) (texts []string, tools []string) {
	t.Helper()
	detail, err := w.b.Run.Detail(t.Context(), id, 0, 1000)
	require.NoError(t, err)
	for _, e := range detail.Events {
		switch ev := e.Event.(type) {
		case domain.RunMessage:
			texts = append(texts, ev.Text)
		case domain.RunInitValidated:
			tools = ev.Tools
		}
	}
	return texts, tools
}

func (w *taskWorld) awaitReviewerEnded(t *testing.T) run.RunView {
	t.Helper()
	eventually.Until(t, func() bool {
		runs := w.reviewerRuns(t)
		return len(runs) >= 1 && runs[0].State == "ended"
	}, time.Minute, 50*time.Millisecond, "the reviewer's run ends once it is done")
	return w.reviewerRuns(t)[0]
}

func hasText(texts []string, want string) bool {
	return slices.ContainsFunc(texts, func(s string) bool { return strings.Contains(s, want) })
}

func TestReviewWalk_AnApprovingReviewerLetsTheTaskReachVerifiedWithAReceiptBoundToTheCommit(t *testing.T) {
	t.Parallel()
	w := newReviewWorld(t, "reviewapprove")
	w.submitWork(t)

	verified := w.await(t, "verified")

	receipts := w.reviewReceipts(t)
	require.Len(t, receipts, 1)
	require.Equal(t, "pass", receipts[0].Verdict)
	require.Equal(t, verified.Commit, receipts[0].Commit)
	require.Equal(t, "approved", receipts[0].Review.Verdict)
	require.Len(t, receipts[0].Review.Categories, 4)
	for _, c := range receipts[0].Review.Categories {
		require.NotEmpty(t, c.Evidence, c.Category)
	}
	reviewer := w.awaitReviewerEnded(t)
	texts, tools := w.runTexts(t, reviewer.ID)
	require.False(t, reviewer.Confined, "the reviewer is a regular session")
	require.Subset(t, tools, []string{"mcp__scv__review_context", "mcp__scv__review_diff", "mcp__scv__review_verdict"}, "the gateway gives the reviewer the review tools")
	require.NotContains(t, tools, "mcp__scv__work_submit", "and none of a builder's")
	require.True(t, hasText(texts, "review_verdict accepted"), "%v", texts)
	require.True(t, strings.Contains(texts[0], "[scv-review]"), "the reviewer's first message is the review prompt")

	for _, persona := range []string{"gilfoyle"} {
		view, err := w.b.Thread.Thread(t.Context(), persona)
		require.NoError(t, err)
		var cards []thread.TaskCard
		for _, item := range view.Items {
			if item.Task != nil {
				cards = append(cards, *item.Task)
			}
		}
		require.Len(t, cards, 1, "%s's thread has one card for the task", persona)
		require.Equal(t, w.task.ID, cards[0].Task)
		require.Equal(t, "pass", cards[0].Verdict)
	}
}

func TestReviewWalk_AnyPersonaReadsAnyCommitFromTheWorkLog(t *testing.T) {
	t.Parallel()
	w := newReviewWorld(t, "reviewapprove")
	started := w.submitWork(t)
	verified := w.await(t, "verified")
	short := verified.Commit[:10]
	owner, other := started.Persona, "dinesh"
	if owner == other {
		other = "bighead"
	}
	ask := func(persona, args string) string {
		talk, err := w.b.Thread.Send(t.Context(), persona, "hello")
		require.NoError(t, err)
		w.awaitTurns(t, talk.RunID, 1)
		require.NoError(t, w.b.Run.Send(t.Context(), talk.RunID, "fake:mcp commit_read "+args))
		w.awaitTurns(t, talk.RunID, 2)
		texts, _ := w.runTexts(t, talk.RunID)
		return strings.Join(texts, "\n")
	}

	mine := ask(owner, `{"commit":"`+short+`"}`)
	require.Contains(t, mine, "result.txt", "a builder reads the patch of its own commit")
	file := ask("gilfoyle", `{"commit":"`+short+`","path":"result.txt"}`)
	require.NotContains(t, file, "not found", "a reviewer reads any commit")
	teammate := ask(other, `{"commit":"`+short+`"}`)
	require.Contains(t, teammate, "result.txt", "a builder reads a teammate's commit")
	short6 := ask("richard", `{"commit":"`+verified.Commit[:6]+`"}`)
	require.Contains(t, short6, "at least 7")
}

func TestReviewWalk_AReviewerWhoFindsABugSendsTheTaskBackAndTheBuildersNextPromptShowsTheFinding(t *testing.T) {
	t.Parallel()
	w := newReviewWorld(t, "reviewbug")
	first := w.submitWork(t)

	var second string
	eventually.Until(t, func() bool {
		view := w.state(t)
		second = view.Run
		return view.State == "active" && view.Run != "" && view.Run != first.Run
	}, time.Minute, 50*time.Millisecond, "the task goes back to its builder in a new run")

	receipts := w.reviewReceipts(t)
	require.Len(t, receipts, 1)
	require.Equal(t, "fail", receipts[0].Verdict)
	require.Equal(t, "changes_requested", receipts[0].Review.Verdict)
	require.Len(t, receipts[0].Review.Findings, 1, "the finding without a line is dropped by the engine")
	require.Equal(t, 1, receipts[0].Review.Dropped)
	require.Equal(t, "major", receipts[0].Review.Findings[0].Severity)
	eventually.Until(t, func() bool {
		detail, err := w.b.Run.Detail(t.Context(), second, 0, 1000)
		if err != nil {
			return false
		}
		for _, e := range detail.Events {
			if m, ok := e.Event.(domain.RunMessage); ok && m.Role == domain.RoleOwner {
				for _, want := range []string{"the limit is off by one", "result.txt:1", "Suggested fix: use <="} {
					require.Contains(t, m.Text, want, "the builder's prompt carries the finding")
				}
				return true
			}
		}
		return false
	}, time.Minute, 50*time.Millisecond, "the builder's second run has its prompt")
	require.Equal(t, 2, w.state(t).Attempts)
}

func TestReviewWalk_AnApprovalWithoutEvidenceIsRejectedAndTheReviewerFixesItInTheSameRun(t *testing.T) {
	t.Parallel()
	w := newReviewWorld(t, "reviewnoevidence")
	w.submitWork(t)

	w.await(t, "verified")

	reviewer := w.awaitReviewerEnded(t)
	require.Len(t, w.reviewerRuns(t), 1, "one reviewer run, not a second one")
	require.Contains(t, reviewer.Workspace, "/review-"+w.task.ID+"-", "the page reads the task from this folder")
	texts, _ := w.runTexts(t, reviewer.ID)
	require.True(t, hasText(texts, "review_verdict rejected"), "%v", texts)
	require.True(t, hasText(texts, "needs evidence for"), "the model is told what is missing: %v", texts)
	require.True(t, hasText(texts, "review_verdict accepted"))
	require.Equal(t, "pass", w.reviewReceipts(t)[0].Verdict)
}

func TestReviewWalk_AReviewerWhoEndsItsTurnWithoutAVerdictLeavesTheTaskVerifyingWithAVisibleNote(t *testing.T) {
	t.Parallel()
	w := newReviewWorld(t, "reviewsilent")
	w.submitWork(t)

	w.awaitReviewerEnded(t)

	eventually.Until(t, func() bool {
		view, err := w.b.Task.Get(t.Context(), w.task.ID)
		return err == nil && view.State == "verifying" && w.stalled(t)
	}, time.Minute, 50*time.Millisecond, "the task waits and says why")
	require.Empty(t, w.reviewReceipts(t), "no verdict, no receipt")
	require.Equal(t, "verifying", w.state(t).State)
}

func TestReviewWalk_AReviewerProcessThatDiesLeavesTheTaskVerifyingAtOnceSayingTheProcessStoppedNotATimeout(t *testing.T) {
	t.Parallel()
	w := newReviewWorld(t, "reviewcrash")
	w.submitWork(t)

	eventually.Until(t, func() bool {
		history, err := w.b.Task.History(t.Context(), w.task.ID, 0, 1000)
		require.NoError(t, err)
		for _, e := range history {
			if stalled, ok := e.Event.(domain.TaskCheckStalled); ok {
				return stalled.Gate == "review" && strings.Contains(stalled.Reason, "reviewer process stopped before giving a verdict")
			}
		}
		return false
	}, 30*time.Second, 50*time.Millisecond, "a dead reviewer is reported in seconds, not after the ten minute timeout")
	require.Equal(t, "verifying", w.state(t).State)
	require.Empty(t, w.reviewReceipts(t))
}

func (w *taskWorld) stalled(t *testing.T) bool {
	t.Helper()
	history, err := w.b.Task.History(t.Context(), w.task.ID, 0, 1000)
	require.NoError(t, err)
	for _, e := range history {
		if stalled, ok := e.Event.(domain.TaskCheckStalled); ok {
			return stalled.Gate == "review" && strings.Contains(stalled.Reason, "without a verdict")
		}
	}
	return false
}

func TestReviewWalk_ABuilderRunCannotCallTheReviewTools(t *testing.T) {
	t.Parallel()
	w := newReviewWorld(t, "reviewapprove")
	started := w.start(t)

	require.NoError(t, w.b.Run.Send(t.Context(), started.Run, `fake:mcp review_verdict {"verdict":"approved","reasoning":"I read the diff and checked every category.","categories":[]}`))

	eventually.Until(t, func() bool {
		texts, _ := w.runTexts(t, started.Run)
		return hasText(texts, "unknown tool review_verdict")
	}, time.Minute, 50*time.Millisecond)
}

func forgedInterruptedRun(t *testing.T, w *taskWorld, id, workspace string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(workspace, 0o700))
	dir, err := domain.ParseWorkspace(workspace)
	require.NoError(t, err)
	model, err := domain.ParseModel("haiku")
	require.NoError(t, err)
	started, _ := domain.StartRunInSession(domain.RunID(id), "gilfoyle", dir, model, 0, true, "", false, time.Now())
	live, _, err := started.InitValidated(domain.RuntimeInit{CLIVersion: "2.1.332"}, time.Now())
	require.NoError(t, err)
	interrupted, _, err := live.Interrupted(domain.InterruptEngineRestart, time.Now())
	require.NoError(t, err)
	require.NoError(t, w.store.SaveRun(t.Context(), interrupted))
}

func resumedArguments(t *testing.T, w *taskWorld, id string) []string {
	t.Helper()
	_, err := w.b.Run.Resume(t.Context(), id)
	require.NoError(t, err)
	var args []string
	eventually.Until(t, func() bool {
		detail, err := w.b.Run.Detail(t.Context(), id, 0, 1000)
		require.NoError(t, err)
		for _, e := range detail.Events {
			if m, ok := e.Event.(domain.RunMessage); ok && m.Role != domain.RoleOwner && json.Unmarshal([]byte(m.Text), &args) == nil {
				return true
			}
		}
		return false
	}, time.Minute, 50*time.Millisecond, "the resumed run reports how it was started")
	require.NoError(t, w.b.Run.Stop(t.Context(), id))
	return args
}

func TestReviewWalk_AStrayRunLeftBehindByAnEarlierEngineIsResumedWithNoToolAndNoGateway(t *testing.T) {
	t.Parallel()
	w := newTaskWorldOn(t, true, "SCV_FAKE_CLAUDE=args")
	stray := "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	forgedInterruptedRun(t, w, stray, filepath.Join(w.cfg.WorkspacesDir(), "tasks", "some-old-task"))

	strayArgs := resumedArguments(t, w, stray)

	toolsAt := slices.Index(strayArgs, "--tools")
	require.GreaterOrEqual(t, toolsAt, 0)
	require.Equal(t, "", strayArgs[toolsAt+1], "a run nobody claims in a folder that is not its own gets no tool")
	require.NotContains(t, strayArgs, "--mcp-config")
}

func TestReviewWalk_AStalledReviewIsQueuedAgainTheMomentTheLaneOpensNotAfterTheFiveMinuteBackoff(t *testing.T) {
	t.Parallel()
	w := newReviewWorld(t, "reviewsilent")
	w.submitWork(t)
	eventually.Until(t, func() bool { return w.stalled(t) }, time.Minute, 50*time.Millisecond, "the review stalls")
	require.Len(t, w.reviewerRuns(t), 1)
	w.b.Run.HoldLane()

	require.NoError(t, w.b.Run.ResumeLane(t.Context()))

	eventually.Until(t, func() bool { return len(w.reviewerRuns(t)) == 2 }, time.Minute, 50*time.Millisecond, "a second reviewer run starts at once")
}
