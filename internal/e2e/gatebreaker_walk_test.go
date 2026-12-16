package e2e_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/work"
)

func (w *taskWorld) awaitNextAttempt(t *testing.T, previousRun string, attempt int) string {
	t.Helper()
	eventually.Until(t, func() bool {
		view := w.state(t)
		return view.State == "active" && view.Run != "" && view.Run != previousRun && view.Attempts == attempt
	}, time.Minute, 50*time.Millisecond, "the task goes back to its persona for attempt %d", attempt)
	run := w.state(t).Run
	eventually.Until(t, func() bool {
		detail, err := w.b.Run.Detail(t.Context(), run, 0, 1)
		return err == nil && detail.Run.State == "live"
	}, time.Minute, 50*time.Millisecond, "the run of attempt %d goes live", attempt)
	return run
}

func (w *taskWorld) failThisAttempt(t *testing.T, run string, n int) {
	t.Helper()
	w.commit(t, fmt.Sprintf("result-%d.txt", n))
	require.NoError(t, w.b.Run.Send(t.Context(), run, submitUnmet))
}

func (w *taskWorld) taskEventNames(t *testing.T) []string {
	t.Helper()
	entries, err := w.b.Task.History(t.Context(), w.task.ID, 0, 1000)
	require.NoError(t, err)
	var names []string
	for _, e := range entries {
		names = append(names, e.Event.EventName())
	}
	return names
}

func countOf(names []string, name string) int {
	n := 0
	for _, got := range names {
		if got == name {
			n++
		}
	}
	return n
}

func TestGateBreakerWalk_TheThirdFailingSubmissionConesTheTaskOffEvenAcrossAnEngineRestartAndTheOwnerUnfreezesIt(t *testing.T) {
	t.Parallel()
	w := newTaskWorldOn(t, true)
	first := w.start(t)
	w.failThisAttempt(t, first.Run, 1)
	second := w.awaitNextAttempt(t, first.Run, 2)
	w.failThisAttempt(t, second, 2)
	third := w.awaitNextAttempt(t, second, 3)
	require.Zero(t, countOf(w.taskEventNames(t), "task.breaker_tripped"), "two failures are not three")

	w.restart(t)
	require.Equal(t, "active", w.state(t).State, "the restart did not freeze a task with two failures")
	_, err := w.b.Work.Resume(t.Context(), w.task.ID)
	require.NoError(t, err)
	eventually.Until(t, func() bool {
		detail, err := w.b.Run.Detail(t.Context(), third, 0, 1)
		return err == nil && detail.Run.State == "live"
	}, time.Minute, 50*time.Millisecond, "the third run is resumed")
	w.failThisAttempt(t, third, 3)
	frozen := w.await(t, "frozen")

	require.Equal(t, "three gate failures in a row", frozen.Frozen)
	require.Equal(t, "frozen", frozen.Attention)
	require.Empty(t, frozen.Run)
	require.Equal(t, 3, frozen.Attempts)
	names := w.taskEventNames(t)
	require.Equal(t, 1, countOf(names, "task.breaker_tripped"))
	require.Equal(t, 1, countOf(names, "task.frozen"))
	require.Equal(t, 2, countOf(names, "task.changes_requested"), "the third failure freezes, it is not also sent back")

	a := serveAPI(t, w)
	var board struct {
		Tasks []breakerTask `json:"tasks"`
	}
	a.get("/api/v1/snapshot/board", &board)
	require.Equal(t, "frozen", board.Tasks[0].Attention, "the Floor reads this to cone the persona off")
	require.Equal(t, "three gate failures in a row", board.Tasks[0].Frozen)

	_, err = w.b.Work.Start(t.Context(), work.StartInput{TaskID: w.task.ID, PersonaID: "erlich"})
	require.ErrorIs(t, err, domain.ErrConflict, "a coned-off task does not start")
	w.restart(t)
	require.Equal(t, "frozen", w.state(t).State, "a restart does not move or freeze it again")
	require.Equal(t, 1, countOf(w.taskEventNames(t), "task.breaker_tripped"))

	unfrozen, err := w.b.Task.Unfreeze(t.Context(), w.task.ID)
	require.NoError(t, err)
	require.Equal(t, "ready", unfrozen.State)
	require.Empty(t, unfrozen.Frozen)
}

func TestGateBreakerWalk_WithSCVBreakersOffThreeFailuresAreRecordedAndTheTaskIsLeftWhereItWas(t *testing.T) {
	t.Parallel()
	w := newTaskWorldTuned(t, true, func(cfg *config.Config) { cfg.Breakers = false })
	first := w.start(t)
	w.failThisAttempt(t, first.Run, 1)
	second := w.awaitNextAttempt(t, first.Run, 2)
	w.failThisAttempt(t, second, 2)
	third := w.awaitNextAttempt(t, second, 3)
	w.failThisAttempt(t, third, 3)

	sentBack := w.await(t, "changes_requested")

	require.Empty(t, sentBack.Frozen)
	require.Equal(t, 3, sentBack.Attempts)
	names := w.taskEventNames(t)
	require.Equal(t, 1, countOf(names, "task.breaker_tripped"))
	require.Zero(t, countOf(names, "task.frozen"))
}
