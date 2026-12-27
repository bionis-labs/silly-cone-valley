package review_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/review"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

func TestReview_AnApprovalBecomesTheReviewAndTheRunIsStoppedTheToolsClosedAndTheLookWorktreeRemoved(t *testing.T) {
	r := newRig(t)
	tk := r.standalone(t, 1, "dinesh")
	r.answers(approval())

	got, err := r.svc.Review(t.Context(), r.request(t, tk, domain.Goal{}))

	require.NoError(t, err)
	require.Equal(t, domain.ReviewApproved, got.Verdict())
	require.Len(t, got.Results(), 4)
	started, stopped, closed := r.runs.snapshot()
	require.Len(t, started, 1)
	require.Equal(t, []domain.RunID{started[0].RunID}, stopped)
	require.Equal(t, []domain.RunID{started[0].RunID}, closed)
	dir := r.project.Home().Repository().Look(review.LookPrefix + tk.ID().String() + "-" + tk.Submitted().Commit().String())
	require.Equal(t, dir, started[0].Workspace, "the reviewer works in a look worktree of the submitted commit")
	require.Equal(t, []string{repoPath + "@" + tk.Submitted().Commit().String() + " as " + dir}, r.git.looked)
	require.Equal(t, []string{dir}, r.git.discards())
}

func TestReview_TheReviewerRunGetsTheFreshReviewerAPromptWithTheMarkerAndItselfAsTheAgent(t *testing.T) {
	r := newRig(t)
	tk := r.standalone(t, 1, "dinesh")
	r.answers(approval())

	_, err := r.svc.Review(t.Context(), r.request(t, tk, domain.Goal{}))

	require.NoError(t, err)
	started, _, _ := r.runs.snapshot()
	require.True(t, started[0].FreshReviewer)
	require.Contains(t, started[0].Prompt, review.PromptMarker)
	require.Contains(t, started[0].Prompt, "Task 1")
	require.Equal(t, review.Agent(r.svc), started[0].Agent)
	require.Equal(t, domain.PersonaID("gilfoyle"), started[0].Persona)
}

func TestReview_ChangesRequestedKeepsTheFindingsAndCountsTheOnesWithoutAPlace(t *testing.T) {
	r := newRig(t)
	tk := r.standalone(t, 1, "dinesh")
	r.answers(bug())

	got, err := r.svc.Review(t.Context(), r.request(t, tk, domain.Goal{}))

	require.NoError(t, err)
	require.Equal(t, domain.ReviewChangesRequested, got.Verdict())
	require.Len(t, got.Findings(), 1)
	require.Equal(t, 1, got.Dropped())
}

func TestReview_TheReviewerIsNeverTheAuthorOfTheTask(t *testing.T) {
	r := newRig(t, persona("gilfoyle", domain.RoleReviewer), persona("monica", domain.RoleReviewer), persona("dinesh", domain.RoleBuilder))
	tk := r.standalone(t, 1, "gilfoyle")
	r.answers(approval())

	_, err := r.svc.Review(t.Context(), r.request(t, tk, domain.Goal{}))

	require.NoError(t, err)
	started, _, _ := r.runs.snapshot()
	require.Equal(t, domain.PersonaID("monica"), started[0].Persona)
}

func TestReview_WhenTheOnlyReviewerIsTheAuthorTheReviewWaitsForAHireAndStartsNothing(t *testing.T) {
	r := newRig(t, persona("gilfoyle", domain.RoleReviewer))
	tk := r.standalone(t, 1, "gilfoyle")

	waiting := r.reviewAsync(t.Context(), r.request(t, tk, domain.Goal{}))

	eventually.Until(t, func() bool { return len(r.svc.WaitingForReviewer()) == 1 }, time.Minute, time.Millisecond, "the review waits")
	require.Equal(t, map[domain.TaskID]domain.Role{tk.ID(): domain.RoleReviewer}, r.svc.WaitingForReviewer())
	started, _, _ := r.runs.snapshot()
	require.Empty(t, started)
	select {
	case got := <-waiting.out:
		t.Fatalf("a review with nobody to read it ended: %v", got.err)
	default:
	}
}

func TestReview_AReviewerHiredWhileTheReviewWaitsTakesItWithNoOtherTrigger(t *testing.T) {
	r := newRig(t, persona("dinesh", domain.RoleBuilder))
	tk := r.standalone(t, 1, "dinesh")
	r.answers(approval())

	waiting := r.reviewAsync(t.Context(), r.request(t, tk, domain.Goal{}))
	eventually.Until(t, func() bool { return len(r.svc.WaitingForReviewer()) == 1 }, time.Minute, time.Millisecond, "the review waits")
	r.roster.hire(persona("gilfoyle", domain.RoleReviewer))
	r.svc.Arrived()

	got := <-waiting.out
	require.NoError(t, got.err, "no failed gate")
	require.Equal(t, domain.ReviewApproved, got.review.Verdict())
	require.Empty(t, r.svc.WaitingForReviewer(), "the wait is over")
	started, _, _ := r.runs.snapshot()
	require.Equal(t, domain.PersonaID("gilfoyle"), started[0].Persona)
}

func reviewWaitingRoles(t *testing.T, r *rig, tk domain.Task) []domain.Role {
	t.Helper()
	history, err := r.store.TaskHistory(t.Context(), tk.ID(), 0, 1000)
	require.NoError(t, err)
	var roles []domain.Role
	for _, e := range history {
		if waiting, ok := e.Event.(domain.TaskReviewWaiting); ok {
			roles = append(roles, waiting.Role)
		}
	}
	return roles
}

func reviewWaitingEvents(t *testing.T, r *rig, tk domain.Task) int {
	t.Helper()
	return len(reviewWaitingRoles(t, r, tk))
}

func TestReview_TheStartOfAWaitForAReviewerIsAnEventOnTheTaskWrittenOncePerWait(t *testing.T) {
	r := newRig(t, persona("dinesh", domain.RoleBuilder))
	tk := r.standalone(t, 1, "dinesh")
	r.answers(approval())

	waiting := r.reviewAsync(t.Context(), r.request(t, tk, domain.Goal{}))
	eventually.Until(t, func() bool { return reviewWaitingEvents(t, r, tk) == 1 }, time.Minute, time.Millisecond, "the wait is on the task's history")
	time.Sleep(50 * time.Millisecond)
	require.Equal(t, 1, reviewWaitingEvents(t, r, tk), "polling does not write it again")
	r.roster.hire(persona("gilfoyle", domain.RoleReviewer))
	r.svc.Arrived()

	require.NoError(t, (<-waiting.out).err)
	require.Equal(t, []domain.Role{domain.RoleReviewer}, reviewWaitingRoles(t, r, tk))
}

func TestReview_AReviewerDismissedBetweenTheRosterReadAndTheStartIsRetriedAtOnceNotStalled(t *testing.T) {
	r := newRig(t)
	tk := r.standalone(t, 1, "dinesh")
	r.runs.blocked = errors.Join(run.ErrPersonaChanged, domain.ErrConflict)
	r.answers(approval())
	waiting := r.reviewAsync(t.Context(), r.request(t, tk, domain.Goal{}))
	eventually.Until(t, func() bool { return r.runs.callsToCanStart() >= 1 }, time.Minute, time.Millisecond, "it asks")
	r.runs.mu.Lock()
	r.runs.blocked = nil
	r.runs.mu.Unlock()
	r.svc.RunEnded("00000000-0000-4000-8000-0000000000ff", domain.OutcomeStopped)

	got := waiting.await(t, r, 5*time.Millisecond, nil)

	require.NoError(t, got.err, "no stalled check")
	require.Equal(t, domain.ReviewApproved, got.review.Verdict())
}

func TestReview_AWaitForAReviewerEndsWhenTheTaskIsCancelledOrTheEngineStops(t *testing.T) {
	r := newRig(t, persona("dinesh", domain.RoleBuilder))
	tk := r.standalone(t, 1, "dinesh")
	ctx, cancel := context.WithCancel(t.Context())
	waiting := r.reviewAsync(ctx, r.request(t, tk, domain.Goal{}))
	eventually.Until(t, func() bool { return len(r.svc.WaitingForReviewer()) == 1 }, time.Minute, time.Millisecond, "the review waits")

	cancel()

	got := <-waiting.out
	require.ErrorIs(t, got.err, context.Canceled)
	require.Empty(t, r.svc.WaitingForReviewer())
}

func TestReview_OnlyPersonasWithTheReviewerRoleReview(t *testing.T) {
	r := newRig(t, persona("dinesh", domain.RoleBuilder), persona("richard", domain.RoleArchitect))
	tk := r.standalone(t, 1, "dinesh")
	waiting := r.reviewAsync(t.Context(), r.request(t, tk, domain.Goal{}))
	eventually.Until(t, func() bool { return len(r.svc.WaitingForReviewer()) == 1 }, time.Minute, time.Millisecond, "an architect is no reviewer")
	started, _, _ := r.runs.snapshot()
	require.Empty(t, started)
	r.answers(approval())
	r.roster.hire(persona("gilfoyle", domain.RoleReviewer))
	r.svc.Arrived()
	require.NoError(t, (<-waiting.out).err)
}

func TestReview_AReviewerAChangeWaitsForTakesNoNewReview(t *testing.T) {
	leaving, _ := persona("gilfoyle", domain.RoleReviewer).WaitToGoHome(at)
	hosting, _ := persona("gilfoyle", domain.RoleReviewer).WaitToHost(domain.RoleReviewer, at)
	for name, gilfoyle := range map[string]domain.Persona{"going home": leaving, "waiting to be host": hosting} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, persona("dinesh", domain.RoleBuilder), gilfoyle, persona("monica", domain.RoleReviewer))
			tk := r.standalone(t, 1, "dinesh")
			r.answers(approval())

			_, err := r.svc.Review(t.Context(), r.request(t, tk, domain.Goal{}))

			require.NoError(t, err)
			started, _, _ := r.runs.snapshot()
			require.Equal(t, domain.PersonaID("monica"), started[0].Persona)
		})
	}
}

func TestReview_AReviewerThatIsBusyIsWaitedForAndTheReviewStartsWhenItIsFree(t *testing.T) {
	r := newRig(t)
	tk := r.standalone(t, 1, "dinesh")
	r.runs.busy["gilfoyle"] = true
	r.answers(approval())
	waiting := r.reviewAsync(t.Context(), r.request(t, tk, domain.Goal{}))
	eventually.Until(t, func() bool { return r.runs.callsToCanStart() >= 1 }, time.Minute, time.Millisecond, "the review asks for the reviewer")
	r.runs.mu.Lock()
	delete(r.runs.busy, "gilfoyle")
	r.runs.mu.Unlock()
	r.svc.RunEnded("00000000-0000-4000-8000-0000000000ff", domain.OutcomeStopped)

	got := waiting.await(t, r, 5*time.Millisecond, nil)

	require.NoError(t, got.err)
	require.Equal(t, domain.ReviewApproved, got.review.Verdict())
	require.Greater(t, r.runs.callsToCanStart(), 1, "it asked again after waiting")
}

func TestReview_AReviewerTakenBetweenTheAskAndTheStartDoesNotTieTheReviewToThem(t *testing.T) {
	r := newRig(t, persona("gilfoyle", domain.RoleReviewer), persona("danny", domain.RoleReviewer), persona("dinesh", domain.RoleBuilder))
	tk := r.standalone(t, 1, "dinesh")
	r.runs.taken = map[domain.PersonaID]bool{"gilfoyle": true}
	r.runs.busy["danny"] = true
	r.answers(approval())
	free := func(i int) {
		if i != 5 {
			return
		}
		r.runs.mu.Lock()
		delete(r.runs.busy, "danny")
		r.runs.mu.Unlock()
	}

	got := r.reviewAsync(t.Context(), r.request(t, tk, domain.Goal{})).await(t, r, time.Minute, free)

	require.NoError(t, got.err)
	require.Equal(t, domain.PersonaID("danny"), got.review.Reviewer())
}

func TestReview_APausedLaneIsWaitedForAndAnOpenedLaneWakesTheWaitAtOnce(t *testing.T) {
	r := newRig(t)
	r.svc.WithSettings(review.Settings{PollEvery: time.Hour})
	tk := r.standalone(t, 1, "dinesh")
	r.runs.blocked = errors.Join(run.ErrLanePaused, domain.ErrConflict)
	r.answers(approval())
	waiting := r.reviewAsync(t.Context(), r.request(t, tk, domain.Goal{}))
	eventually.Until(t, func() bool { return r.runs.callsToCanStart() >= 1 }, time.Minute, time.Millisecond, "the review asks for the reviewer")
	r.runs.mu.Lock()
	r.runs.blocked = nil
	r.runs.mu.Unlock()
	r.svc.LaneOpened()

	got := <-waiting.out

	require.NoError(t, got.err)
	require.Equal(t, domain.ReviewApproved, got.review.Verdict())
}

func TestReview_ABusyReviewerIsWaitedForPastAnyClockAndTheReviewRunsWhenTheyAreFree(t *testing.T) {
	r := newRig(t)
	tk := r.standalone(t, 1, "dinesh")
	r.runs.busy["gilfoyle"] = true
	r.answers(approval())
	free := func(i int) {
		if i != 29 {
			return
		}
		r.runs.mu.Lock()
		delete(r.runs.busy, "gilfoyle")
		r.runs.mu.Unlock()
	}

	got := r.reviewAsync(t.Context(), r.request(t, tk, domain.Goal{})).await(t, r, 10*time.Minute, free)

	require.NoError(t, got.err, "five hours of waiting for a reviewer is not a failure")
	require.Equal(t, domain.ReviewApproved, got.review.Verdict())
	started, _, _ := r.runs.snapshot()
	require.Len(t, started, 1)
}

func TestReview_ALongPausedLaneIsWaitedForAndTheReviewRunsWhenTheLaneOpens(t *testing.T) {
	r := newRig(t)
	tk := r.standalone(t, 1, "dinesh")
	r.runs.blocked = errors.Join(run.ErrLanePaused, domain.ErrConflict)
	r.answers(approval())
	reopen := func(i int) {
		if i != 29 {
			return
		}
		r.runs.mu.Lock()
		r.runs.blocked = nil
		r.runs.mu.Unlock()
		r.svc.LaneOpened()
	}

	got := r.reviewAsync(t.Context(), r.request(t, tk, domain.Goal{})).await(t, r, 10*time.Minute, reopen)

	require.NoError(t, got.err)
	require.Equal(t, domain.ReviewApproved, got.review.Verdict())
}

func TestReview_ARunThatCannotStartForAnotherReasonFailsAtOnceAndLeavesNothingBehind(t *testing.T) {
	r := newRig(t)
	tk := r.standalone(t, 1, "dinesh")
	r.runs.startErr = errors.New("the claude binary is missing")

	_, err := r.svc.Review(t.Context(), r.request(t, tk, domain.Goal{}))

	require.ErrorContains(t, err, "the claude binary is missing")
	_, stopped, closed := r.runs.snapshot()
	require.Empty(t, stopped, "there was no run to stop")
	require.Len(t, closed, 1, "the tools opened for the attempt are closed")
	require.Len(t, r.git.discards(), 1)
}

func TestReview_AReviewerThatTakesHoursIsNotCutOffAndItsVerdictCounts(t *testing.T) {
	r := newRig(t)
	tk := r.standalone(t, 1, "dinesh")
	release := make(chan struct{})
	r.runs.script = func(req review.StartRun) {
		<-release
		_, _ = req.Agent.Verdict(context.Background(), req.RunID, approval())
	}
	answer := func(i int) {
		if i == 29 {
			close(release)
		}
	}

	got := r.reviewAsync(t.Context(), r.request(t, tk, domain.Goal{})).await(t, r, 10*time.Minute, answer)

	require.NoError(t, got.err)
	require.Equal(t, domain.ReviewApproved, got.review.Verdict())
	started, stopped, closed := r.runs.snapshot()
	require.Equal(t, []domain.RunID{started[0].RunID}, stopped, "the run is stopped once the verdict is in")
	require.Equal(t, []domain.RunID{started[0].RunID}, closed)
	require.Len(t, r.git.discards(), 1)
}

func TestReview_ARunThatEndsWithoutAVerdictIsNoVerdictAndNotAnApproval(t *testing.T) {
	r := newRig(t)
	tk := r.standalone(t, 1, "dinesh")
	r.ends()

	_, err := r.svc.Review(t.Context(), r.request(t, tk, domain.Goal{}))

	require.ErrorIs(t, err, review.ErrNoVerdict)
	_, stopped, _ := r.runs.snapshot()
	require.Len(t, stopped, 1)
	require.Len(t, r.git.discards(), 1)
}

func TestReview_AReviewerStoppedByACircuitBreakerIsNoVerdictAndTheReasonCarriesTheTrip(t *testing.T) {
	r := newRig(t)
	tk := r.standalone(t, 1, "dinesh")
	r.runs.script = func(req review.StartRun) {
		r.svc.RunBreakerTripped(req.RunID, domain.BreakerTrip{Breaker: domain.BreakerToolLoop, Action: domain.BreakerStop, Detail: "repeated the same call 8 times"})
		r.svc.RunEnded(req.RunID, domain.OutcomeStopped)
	}

	_, err := r.svc.Review(t.Context(), r.request(t, tk, domain.Goal{}))

	require.ErrorIs(t, err, review.ErrNoVerdict)
	require.ErrorContains(t, err, "Stopped: repeated the same call 8 times")
}

func TestReview_ASteerOfACircuitBreakerDoesNotMarkTheReviewStopped(t *testing.T) {
	r := newRig(t)
	tk := r.standalone(t, 1, "dinesh")
	r.runs.script = func(req review.StartRun) {
		r.svc.RunBreakerTripped(req.RunID, domain.BreakerTrip{Breaker: domain.BreakerToolLoop, Action: domain.BreakerSteer, Detail: "repeated the same call 5 times"})
		r.svc.RunEnded(req.RunID, domain.OutcomeStopped)
	}

	_, err := r.svc.Review(t.Context(), r.request(t, tk, domain.Goal{}))

	require.ErrorIs(t, err, review.ErrNoVerdict)
	require.NotContains(t, err.Error(), "Stopped")
}

func TestReview_AReviewerThatEndsItsTurnWithoutAVerdictIsNoVerdictAtOnce(t *testing.T) {
	r := newRig(t)
	tk := r.standalone(t, 1, "dinesh")
	r.runs.script = func(req review.StartRun) { r.svc.TurnCompleted(req.RunID) }

	_, err := r.svc.Review(t.Context(), r.request(t, tk, domain.Goal{}))

	require.ErrorIs(t, err, review.ErrNoVerdict)
	_, stopped, _ := r.runs.snapshot()
	require.Len(t, stopped, 1)
}

func TestReview_AVerdictThatArrivesJustAsTheRunEndsStillCounts(t *testing.T) {
	r := newRig(t)
	tk := r.standalone(t, 1, "dinesh")
	r.runs.script = func(req review.StartRun) {
		_, _ = req.Agent.Verdict(context.Background(), req.RunID, approval())
		r.svc.RunEnded(req.RunID, domain.OutcomeStopped)
	}

	got, err := r.svc.Review(t.Context(), r.request(t, tk, domain.Goal{}))

	require.NoError(t, err)
	require.Equal(t, domain.ReviewApproved, got.Verdict())
}

func TestReview_ApprovalWithoutEvidenceIsRejectedAndTheReviewerCanTryAgainInTheSameRun(t *testing.T) {
	r := newRig(t)
	tk := r.standalone(t, 1, "dinesh")
	var rejected error
	r.runs.script = func(req review.StartRun) {
		bare := approval()
		bare.Categories[1].Evidence = nil
		_, rejected = req.Agent.Verdict(context.Background(), req.RunID, bare)
		_, _ = req.Agent.Verdict(context.Background(), req.RunID, approval())
	}

	got, err := r.svc.Review(t.Context(), r.request(t, tk, domain.Goal{}))

	require.NoError(t, err)
	require.ErrorIs(t, rejected, domain.ErrInvalid)
	require.ErrorContains(t, rejected, "needs evidence for tests")
	require.Equal(t, domain.ReviewApproved, got.Verdict())
	started, _, _ := r.runs.snapshot()
	require.Len(t, started, 1, "one run, not a second one")
}

func TestReview_OnlyTheFirstAcceptedVerdictCountsASecondOneIsRefused(t *testing.T) {
	r := newRig(t)
	tk := r.standalone(t, 1, "dinesh")
	second := make(chan error, 1)
	r.runs.script = func(req review.StartRun) {
		_, _ = req.Agent.Verdict(context.Background(), req.RunID, bug())
		_, err := req.Agent.Verdict(context.Background(), req.RunID, approval())
		second <- err
	}

	got, err := r.svc.Review(t.Context(), r.request(t, tk, domain.Goal{}))

	require.NoError(t, err)
	require.Equal(t, domain.ReviewChangesRequested, got.Verdict(), "the first verdict stands")
	refused := <-second
	require.True(t, errors.Is(refused, domain.ErrConflict) || errors.Is(refused, domain.ErrNotFound), "a second verdict is refused, as a conflict while the session is open or as not found once the review has closed it: %v", refused)
}

func TestReview_AVerdictAfterTheReviewWasCancelledIsRefusedAndNeverBecomesAReview(t *testing.T) {
	r := newRig(t)
	tk := r.standalone(t, 1, "dinesh")
	ctx, cancel := context.WithCancel(t.Context())
	late := make(chan error, 1)
	release := make(chan struct{})
	r.runs.script = func(req review.StartRun) {
		cancel()
		<-release
		_, err := req.Agent.Verdict(context.Background(), req.RunID, approval())
		late <- err
	}

	_, err := r.svc.Review(ctx, r.request(t, tk, domain.Goal{}))
	close(release)

	require.ErrorIs(t, err, context.Canceled)
	require.Error(t, <-late)
}

func TestReview_AVerdictThatArrivesWhileTheRunIsBeingStoppedAfterACancellationIsRefusedAsClosed(t *testing.T) {
	r := newRig(t)
	tk := r.standalone(t, 1, "dinesh")
	ctx, cancel := context.WithCancel(t.Context())
	r.runs.script = func(review.StartRun) { cancel() }
	late := make(chan error, 1)
	r.runs.onStop = func(id domain.RunID) {
		started, _, _ := r.runs.snapshot()
		_, err := started[0].Agent.Verdict(context.Background(), id, approval())
		late <- err
	}

	_, err := r.svc.Review(ctx, r.request(t, tk, domain.Goal{}))

	require.ErrorIs(t, err, context.Canceled)
	lateErr := <-late
	require.ErrorIs(t, lateErr, domain.ErrConflict)
	require.ErrorContains(t, lateErr, "closed")
}

func TestReview_ACancelledContextStopsTheRunRemovesTheLookWorktreeAndReturnsTheCancellation(t *testing.T) {
	r := newRig(t)
	tk := r.standalone(t, 1, "dinesh")
	ctx, cancel := context.WithCancel(t.Context())
	r.runs.script = func(review.StartRun) { cancel() }

	_, err := r.svc.Review(ctx, r.request(t, tk, domain.Goal{}))

	require.ErrorIs(t, err, context.Canceled)
	_, stopped, _ := r.runs.snapshot()
	require.Len(t, stopped, 1)
	require.Len(t, r.git.discards(), 1)
}

func TestReview_AShutdownWhileWaitingForAFreeReviewerReturnsTheCancellationAndLeavesNothingBehind(t *testing.T) {
	r := newRig(t)
	tk := r.standalone(t, 1, "dinesh")
	r.runs.busy["gilfoyle"] = true
	ctx, cancel := context.WithCancel(t.Context())
	waiting := r.reviewAsync(ctx, r.request(t, tk, domain.Goal{}))
	eventually.Until(t, func() bool { return r.runs.callsToCanStart() >= 1 }, time.Minute, time.Millisecond, "the review waits for a reviewer")
	cancel()

	err := (<-waiting.out).err

	require.ErrorIs(t, err, context.Canceled)
	started, _, closed := r.runs.snapshot()
	require.Empty(t, started, "no reviewer run was started")
	require.Empty(t, closed)
	require.Len(t, r.git.discards(), 1)
}

func TestReview_AFailedLookIsAnErrorAndNothingStarts(t *testing.T) {
	r := newRig(t)
	tk := r.standalone(t, 1, "dinesh")
	r.git.lookErr = errors.New("git worktree add failed")

	_, err := r.svc.Review(t.Context(), r.request(t, tk, domain.Goal{}))

	require.ErrorContains(t, err, "git worktree add failed")
	started, _, _ := r.runs.snapshot()
	require.Empty(t, started)
}

func TestReview_ARequestThatDoesNotMatchTheTaskIsRefusedBeforeAnythingHappens(t *testing.T) {
	r := newRig(t)
	tk := r.standalone(t, 1, "dinesh")
	notReview := r.profile.Gates()[0]
	other := r.request(t, tk, domain.Goal{})
	other.Subject = subject(999)
	noGate := r.request(t, tk, domain.Goal{})
	noGate.Gate = notReview
	noRepository := r.request(t, tk, domain.Goal{})
	noRepository.Repository = domain.Repository{}
	ready, _ := domain.CreateTask(taskID(2), r.project.ID(), r.contract(t, "x"), at)
	cases := map[string]struct {
		req  review.Request
		want error
	}{
		"another commit": {other, domain.ErrConflict},
		"a command gate": {noGate, domain.ErrInvalid},
		"no repository":  {noRepository, domain.ErrInvalid},
		"not verifying":  {review.Request{Task: ready, Gate: r.gate, Subject: ready.Submitted(), Repository: r.project.Home().Repository()}, domain.ErrConflict},
	}
	for name, c := range cases {
		_, err := r.svc.Review(t.Context(), c.req)
		require.ErrorIs(t, err, c.want, name)
	}
	require.Empty(t, r.git.looked)
}

func TestReview_TwoReviewsWithOneReviewerPersonaTakeTurnsAndNeverShareIt(t *testing.T) {
	r := newRig(t)
	first := r.standalone(t, 1, "dinesh")
	second := r.standalone(t, 2, "dinesh")
	var mu sync.Mutex
	live, peak := 0, 0
	hold := make(chan struct{})
	r.runs.script = func(req review.StartRun) {
		mu.Lock()
		live++
		peak = max(peak, live)
		mu.Unlock()
		<-hold
		mu.Lock()
		live--
		mu.Unlock()
		_, _ = req.Agent.Verdict(context.Background(), req.RunID, approval())
	}
	reviews := []*pending{
		r.reviewAsync(t.Context(), r.request(t, first, domain.Goal{})),
		r.reviewAsync(t.Context(), r.request(t, second, domain.Goal{})),
	}
	eventually.Until(t, func() bool { return r.runs.callsToCanStart() >= 2 }, time.Minute, time.Millisecond, "the second review finds the reviewer busy")
	close(hold)

	for _, waiting := range reviews {
		require.NoError(t, waiting.await(t, r, 5*time.Millisecond, nil).err)
	}
	started, _, _ := r.runs.snapshot()
	require.Len(t, started, 2)
	require.Equal(t, 1, peak)
}

func TestContext_AReviewRunThatIsLiveCanBeOpenedAgainWithItsReviewAccessAndAnUnknownRunIsNot(t *testing.T) {
	r := newRig(t)
	tk := r.standalone(t, 1, "dinesh")
	r.runs.reopened = run.TaskRun{MCPConfig: "cfg"}
	seen := make(chan run.TaskRun, 1)
	r.runs.script = func(req review.StartRun) {
		got, found, err := r.svc.Context(context.Background(), req.RunID)
		if err != nil || !found {
			panic("the live review run is not known")
		}
		seen <- got
		_, _ = req.Agent.Verdict(context.Background(), req.RunID, approval())
	}

	_, err := r.svc.Review(t.Context(), r.request(t, tk, domain.Goal{}))
	_, found, ctxErr := r.svc.Context(t.Context(), "00000000-0000-4000-8000-0000000000ff")

	require.NoError(t, err)
	require.NoError(t, ctxErr)
	require.False(t, found)
	require.Equal(t, "cfg", (<-seen).MCPConfig)
}

func cancelTask(t *testing.T, r *rig, id domain.TaskID) {
	t.Helper()
	_, err := r.store.UpdateTask(t.Context(), id, func(tk domain.Task) (domain.Task, []domain.Event, error) { return tk.Cancel(at) })
	require.NoError(t, err)
}

func TestReview_ATaskCancelledWhileItsReviewerIsStillReadingEndsTheSessionStopsTheRunAndRemovesTheLookWorktree(t *testing.T) {
	r := newRig(t)
	tk := r.standalone(t, 1, "dinesh")
	started := make(chan struct{})
	r.runs.script = func(review.StartRun) { close(started) }
	waiting := r.reviewAsync(context.Background(), r.request(t, tk, domain.Goal{}))
	<-started

	cancelTask(t, r, tk.ID())

	got := waiting.await(t, r, 5*time.Millisecond, nil)
	require.ErrorIs(t, got.err, review.ErrReviewAbandoned, "the review went on for a task that was cancelled")
	_, stopped, closed := r.runs.snapshot()
	require.Len(t, stopped, 1, "the reviewer's run is stopped")
	require.Len(t, closed, 1)
	require.Len(t, r.git.discards(), 1)
}

func TestReview_ATaskCancelledWhileItWaitsForAFreeReviewerNeverStartsOne(t *testing.T) {
	r := newRig(t)
	tk := r.standalone(t, 1, "dinesh")
	r.runs.blocked = run.ErrLanePaused
	waiting := r.reviewAsync(context.Background(), r.request(t, tk, domain.Goal{}))
	eventually.Until(t, func() bool { return r.runs.callsToCanStart() >= 1 }, time.Minute, time.Millisecond, "the review waits for a reviewer")

	cancelTask(t, r, tk.ID())

	got := waiting.await(t, r, 5*time.Millisecond, nil)
	require.ErrorIs(t, got.err, review.ErrReviewAbandoned, "the review kept waiting for a reviewer for a cancelled task")
	started, _, _ := r.runs.snapshot()
	require.Empty(t, started)
}

func TestReview_AReviewerWhoseProcessDiesIsTheReviewerProcessStoppedNotASilentRun(t *testing.T) {
	r := newRig(t)
	tk := r.standalone(t, 1, "dinesh")
	r.runs.script = func(req review.StartRun) { r.svc.RunInterrupted(req.RunID, domain.InterruptProcessExit) }

	_, err := r.svc.Review(t.Context(), r.request(t, tk, domain.Goal{}))

	require.ErrorIs(t, err, review.ErrReviewerStopped)
	require.ErrorContains(t, err, "reviewer process stopped before giving a verdict")
}

func TestContext_AReviewerRunTheEngineNoLongerTracksIsRecognizedByItsFolderAndGetsNoMCPAsTheRegularSessionItIs(t *testing.T) {
	r := newRig(t)
	old := domain.RunID("00000000-0000-4000-8000-0000000000aa")
	r.runs.reviewer = map[domain.RunID]bool{old: true}

	got, found, err := r.svc.Context(t.Context(), old)

	require.NoError(t, err)
	require.True(t, found)
	require.True(t, got.Regular, "a reviewer is a regular session like every other reviewer path, so its hook leaves the tools to the CLI")
	require.Empty(t, got.MCPConfig)
	require.Empty(t, got.Env)
	_, found, err = r.svc.Context(t.Context(), "00000000-0000-4000-8000-0000000000bb")
	require.NoError(t, err)
	require.False(t, found)
}
