package verify_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/review"
)

type reviewer struct {
	mu       sync.Mutex
	requests []review.Request
	verdict  domain.Review
	byGate   map[string]domain.Review
	err      error
	during   func()
}

func (r *reviewer) Review(_ context.Context, req review.Request) (domain.Review, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.requests = append(r.requests, req)
	if r.during != nil {
		r.during()
	}
	if verdict, ok := r.byGate[req.Gate.ID().String()]; ok {
		return verdict, r.err
	}
	return r.verdict, r.err
}

func (r *reviewer) calls() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.requests)
}

func approved(t *testing.T) domain.Review {
	t.Helper()
	evidence := []domain.CitationInput{{Path: "api.go", Line: 4, Quote: "return 200"}}
	got, err := domain.ParseVerdict(domain.VerdictInput{Verdict: "approved", Categories: []domain.CategoryInput{
		{Category: "correctness", Result: "pass", Evidence: evidence}, {Category: "tests", Result: "pass", Evidence: evidence},
		{Category: "scope", Result: "pass", Evidence: evidence}, {Category: "conflicts", Result: "pass", Evidence: evidence},
	}}, []string{"correctness", "tests", "scope", "conflicts"})
	require.NoError(t, err)
	return got
}

func changesRequested(t *testing.T) domain.Review {
	t.Helper()
	got, err := domain.ParseVerdict(domain.VerdictInput{Verdict: "changes_requested", Findings: []domain.FindingInput{
		{Severity: "major", Category: "correctness", Path: "api.go", Line: 7, Text: "off by one", Fix: "use <="},
	}}, []string{"correctness", "tests", "scope", "conflicts"})
	require.NoError(t, err)
	return got
}

func consultVerdict(t *testing.T, verdict string) domain.Review {
	t.Helper()
	in := domain.VerdictInput{Verdict: verdict, Categories: []domain.CategoryInput{
		{Category: "question", Result: "pass", Evidence: []domain.CitationInput{{Path: "page.ts", Line: 3, Quote: "Add a project"}}},
	}}
	if verdict == "changes_requested" {
		in = domain.VerdictInput{Verdict: verdict, Findings: []domain.FindingInput{
			{Severity: "major", Category: "question", Path: "page.ts", Line: 3, Text: "the empty state names no next step", Fix: "add an Add a project button"},
		}}
	}
	got, err := domain.ParseVerdict(in, []string{"question"})
	require.NoError(t, err)
	return got
}

func (r *rig) askForConsult(t *testing.T, role, ask string) {
	t.Helper()
	_, err := r.store.UpdateTask(t.Context(), r.task.ID(), func(tk domain.Task) (domain.Task, []domain.Event, error) {
		return tk.AskForConsult(domain.ConsultInput{Role: role, Ask: ask}, at)
	})
	require.NoError(t, err)
}

func TestVerify_AConsultRunsAfterTheReviewWithItsRoleAndItsQuestion(t *testing.T) {
	r := newRig(t)
	r.askForConsult(t, "ux", "Does the empty state say what to do next?")
	r.reviewer.byGate = map[string]domain.Review{"consult-ux": consultVerdict(t, "approved")}

	got, err := r.svc.Verify(t.Context(), r.task.ID())

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateVerified, got.State())
	require.Len(t, r.reviewer.requests, 2)
	require.Equal(t, "review", r.reviewer.requests[0].Gate.ID().String())
	consult := r.reviewer.requests[1].Gate
	require.Equal(t, "consult-ux", consult.ID().String())
	require.Equal(t, domain.RoleUX, consult.Role())
	require.Equal(t, "Does the empty state say what to do next?", consult.Ask())
	require.True(t, consult.Light())
}

func TestVerify_AConsultThatAsksForChangesSendsTheTaskBack(t *testing.T) {
	r := newRig(t)
	r.askForConsult(t, "ux", "Does the empty state say what to do next?")
	r.reviewer.byGate = map[string]domain.Review{"consult-ux": consultVerdict(t, "changes_requested")}

	got, err := r.svc.Verify(t.Context(), r.task.ID())

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateChangesRequested, got.State())
	require.Len(t, r.reviewer.requests, 2)
}

func TestVerify_AReviewThatAsksForChangesRunsNoConsult(t *testing.T) {
	r := newRig(t)
	r.askForConsult(t, "ux", "Does the empty state say what to do next?")
	r.reviewer.verdict = changesRequested(t)

	got, err := r.svc.Verify(t.Context(), r.task.ID())

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateChangesRequested, got.State())
	require.Len(t, r.reviewer.requests, 1)
}

func TestVerify_AConsultThatApprovedAnEarlierCommitIsNotAskedAgain(t *testing.T) {
	r := newRig(t)
	r.askForConsult(t, "ux", "Does the empty state say what to do next?")
	gateID, _ := domain.ParseGateID("consult-ux")
	earlier, _ := domain.ParseSubject(commitA, treeB)
	approvedBefore, err := domain.NewReviewReceipt(r.task.ID(), gateID, earlier, consultVerdict(t, "approved"), at, at.Add(time.Second))
	require.NoError(t, err)
	require.NoError(t, r.store.SaveReceipt(t.Context(), approvedBefore, approvedBefore.Recorded()))

	got, err := r.svc.Verify(t.Context(), r.task.ID())

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateVerified, got.State())
	require.Len(t, r.reviewer.requests, 1)
	require.Equal(t, "review", r.reviewer.requests[0].Gate.ID().String())
}

func (r *rig) reviewReceipts(t *testing.T) []domain.Receipt {
	t.Helper()
	all, err := r.store.Receipts(t.Context(), r.task.ID())
	require.NoError(t, err)
	var out []domain.Receipt
	for _, receipt := range all {
		if receipt.Gate().String() == "review" {
			out = append(out, receipt)
		}
	}
	return out
}

func TestVerify_AnApprovedReviewAfterTheOtherGatesMakesTheTaskVerifiedWithAReceiptBoundToTheCommitAndProfile(t *testing.T) {
	r := newRig(t)

	got, err := r.svc.Verify(t.Context(), r.task.ID())

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateVerified, got.State())
	receipts := r.reviewReceipts(t)
	require.Len(t, receipts, 1)
	require.Equal(t, domain.VerdictPass, receipts[0].Verdict())
	require.Equal(t, r.task.Submitted(), receipts[0].Subject())
	require.Equal(t, domain.ReviewApproved, receipts[0].Review().Verdict())
	require.Len(t, receipts[0].Review().Results(), 4)
	require.Equal(t, []string{"receipt.recorded", "receipt.recorded", "receipt.recorded", "task.verified"}, r.events(t))
	require.Equal(t, []domain.TaskState{domain.TaskStateVerified}, r.observer.states())
}

func TestVerify_TheReviewerIsToldTheTaskTheGateTheSubjectTheRepositoryAndNoGoalForAStandaloneTask(t *testing.T) {
	r := newRig(t)

	_, err := r.svc.Verify(t.Context(), r.task.ID())

	require.NoError(t, err)
	require.Len(t, r.reviewer.requests, 1)
	request := r.reviewer.requests[0]
	require.Equal(t, r.task.ID(), request.Task.ID())
	require.Equal(t, domain.GateReview, request.Gate.Kind())
	require.Equal(t, []string{"correctness", "tests", "scope", "conflicts"}, request.Gate.Categories())
	require.Equal(t, r.task.Submitted(), request.Subject)
	require.Equal(t, "/home/me/repo", request.Repository.String())
	require.Equal(t, domain.GoalID(""), request.Goal.ID())
}

func TestVerify_ChangesRequestedFailsTheGateSendsTheTaskBackAndKeepsTheFindingsOnTheReceipt(t *testing.T) {
	r := newRig(t)
	r.reviewer.verdict = changesRequested(t)

	got, err := r.svc.Verify(t.Context(), r.task.ID())

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateChangesRequested, got.State())
	receipts := r.reviewReceipts(t)
	require.Len(t, receipts, 1)
	require.Equal(t, domain.VerdictFail, receipts[0].Verdict())
	require.Equal(t, "off by one", receipts[0].Review().Findings()[0].Text)
	require.Equal(t, []domain.TaskState{domain.TaskStateChangesRequested}, r.observer.states())
	require.Equal(t, "task.changes_requested", r.events(t)[len(r.events(t))-1])
}

func TestVerify_ARejectionByAnEarlierGateMeansNoReviewIsRun(t *testing.T) {
	r := newRig(t)
	r.checker.failing = "checklist"

	got, err := r.svc.Verify(t.Context(), r.task.ID())

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateChangesRequested, got.State())
	require.Zero(t, r.reviewer.calls())
	require.Empty(t, r.reviewReceipts(t))
}

func TestVerify_AReviewerThatCannotAnswerIsNotAVerdictTheTaskStaysVerifyingAndTheOwnerCanSeeWhy(t *testing.T) {
	for name, failure := range map[string]error{
		"no free persona": errors.New("review: no reviewer persona is free"),
		"timeout":         errors.New("review: the reviewer did not give a verdict in time"),
		"no verdict":      errors.New("review: the reviewer's run ended without a verdict"),
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			r.reviewer.err = failure

			_, err := r.svc.Verify(t.Context(), r.task.ID())

			require.ErrorIs(t, err, failure)
			require.Equal(t, domain.TaskStateVerifying, r.stored(t).State())
			require.Empty(t, r.reviewReceipts(t), "an error is not a verdict")
			require.Empty(t, r.observer.states())
			history, err := r.store.TaskHistory(t.Context(), r.task.ID(), 0, 100)
			require.NoError(t, err)
			stalled, ok := history[len(history)-1].Event.(domain.TaskCheckStalled)
			require.True(t, ok, "the task history ends with the stalled check")
			require.Equal(t, "review", stalled.Gate)
			require.Equal(t, r.task.Submitted().Commit().String(), stalled.Commit)
			require.Equal(t, failure.Error(), stalled.Reason)
		})
	}
}

func TestVerify_ARetryAfterAStalledReviewRunsOnlyTheReviewAgain(t *testing.T) {
	r := newRig(t)
	r.reviewer.err = errors.New("no free persona")
	_, err := r.svc.Verify(t.Context(), r.task.ID())
	require.Error(t, err)
	r.reviewer.err = nil

	got, err := r.svc.Verify(t.Context(), r.task.ID())

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateVerified, got.State())
	require.Equal(t, 2, r.reviewer.calls())
	require.Len(t, r.checker.known[1], 2, "guard and checklist were kept, only the review was missing")
	require.Len(t, r.reviewReceipts(t), 1)
}

func TestVerify_AKnownReviewReceiptForTheSameGateProfileAndCommitIsReusedNotRunAgain(t *testing.T) {
	r := newRig(t)
	gateID, _ := domain.ParseGateID("review")
	known, err := domain.NewReviewReceipt(r.task.ID(), gateID, r.task.Submitted(), approved(t), at, at.Add(time.Second))
	require.NoError(t, err)
	require.NoError(t, r.store.SaveReceipt(t.Context(), known, known.Recorded()))

	got, err := r.svc.Verify(t.Context(), r.task.ID())

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateVerified, got.State())
	require.Zero(t, r.reviewer.calls())
	require.Len(t, r.reviewReceipts(t), 1)
}

func TestVerify_AReviewOfAnotherCommitDoesNotCountForThisSubmission(t *testing.T) {
	r := newRig(t)
	gateID, _ := domain.ParseGateID("review")
	other, _ := domain.ParseSubject(commitA, treeB)
	stale, err := domain.NewReviewReceipt(r.task.ID(), gateID, other, changesRequested(t), at, at.Add(time.Second))
	require.NoError(t, err)
	require.NoError(t, r.store.SaveReceipt(t.Context(), stale, stale.Recorded()))

	got, err := r.svc.Verify(t.Context(), r.task.ID())

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateVerified, got.State())
	require.Equal(t, 1, r.reviewer.calls())
}

func TestVerify_AReviewGateWithNoReviewerSetUpLeavesTheTaskVerifyingWithAClearError(t *testing.T) {
	r := newRig(t)
	r.svc.WithReviewer(nil)

	_, err := r.svc.Verify(t.Context(), r.task.ID())

	require.ErrorContains(t, err, "no reviewer is set up")
	require.Equal(t, domain.TaskStateVerifying, r.stored(t).State())
}

func TestVerify_ADrainWhileTheReviewerWorksLeavesNoStalledNoteAndNoReceipt(t *testing.T) {
	r := newRig(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	r.reviewer.err = context.Canceled

	_, err := r.svc.Verify(ctx, r.task.ID())

	require.ErrorIs(t, err, context.Canceled)
	require.Empty(t, r.reviewReceipts(t))
	for _, name := range r.events(t) {
		require.NotEqual(t, "task.check_stalled", name)
	}
}

func TestVerify_AReviewerRefusedBecauseTheEngineIsShuttingDownLeavesNoStalledNote(t *testing.T) {
	r := newRig(t)
	r.reviewer.err = errors.Join(errors.New("review: the reviewer could not start"), domain.ErrConflict)

	_, err := r.svc.Verify(t.Context(), r.task.ID())

	require.ErrorIs(t, err, domain.ErrConflict)
	require.Empty(t, r.stored(t).Stalled())
	for _, name := range r.events(t) {
		require.NotEqual(t, "task.check_stalled", name)
	}
}

func TestVerify_AReviewAbandonedBecauseTheTaskWasCancelledLogsNothingAboutTheStallNote(t *testing.T) {
	r := newRig(t)
	var logged bytes.Buffer
	r.svc.WithLogger(slog.New(slog.NewTextHandler(&logged, nil)))
	r.reviewer.err = review.ErrReviewAbandoned
	r.reviewer.during = func() {
		_, err := r.store.UpdateTask(t.Context(), r.task.ID(), func(current domain.Task) (domain.Task, []domain.Event, error) {
			return current.Cancel(at)
		})
		require.NoError(t, err)
	}

	_, err := r.svc.Verify(t.Context(), r.task.ID())

	require.ErrorIs(t, err, review.ErrReviewAbandoned)
	require.Equal(t, domain.TaskStateCancelled, r.stored(t).State())
	require.Empty(t, logged.String())
}

func TestVerify_ATaskOfAGoalGivesTheReviewerItsGoal(t *testing.T) {
	r := newRig(t)
	goalID, _ := domain.ParseGoalID("9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	rootBase, _ := domain.ParseGitHash("b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2")
	goal, goalEvents := domain.SubmitGoal(goalID, r.task.ProjectID(), mustBrief(t), []domain.RootCommit{{Root: "repo", Commit: rootBase}}, at)
	require.NoError(t, r.store.SaveGoal(t.Context(), goal, goalEvents...))
	id, _ := domain.ParseTaskID("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a77")
	created, _, err := domain.CreateGoalTask(id, r.task.ProjectID(), goalID, nil, "", domain.KindCode, domain.SizeS, 0, r.task.Contract(), at)
	require.NoError(t, err)
	tip, _ := domain.ParseGitHash(commitA)
	started, _, err := created.Start("erlich", runUID, domain.NewPin([]domain.RootCommit{{Root: "repo", Commit: tip}}), at)
	require.NoError(t, err)
	subject, _ := domain.ParseSubject(commitB, treeB)
	submitted, _, err := started.Submit(runUID, subject, []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "x"}}, at)
	require.NoError(t, err)
	require.NoError(t, r.store.SaveTask(t.Context(), submitted))

	_, err = r.svc.Verify(t.Context(), id)

	require.NoError(t, err)
	require.Equal(t, goalID, r.reviewer.requests[0].Goal.ID())
}
