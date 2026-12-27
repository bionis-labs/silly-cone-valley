package run_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

type watchObserver struct {
	breakerObserver
	endings []domain.RunID
}

func (o *watchObserver) RunEnding(id domain.RunID) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.endings = append(o.endings, id)
}

func (o *watchObserver) ending() []domain.RunID {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]domain.RunID(nil), o.endings...)
}

func TestRunEnding_TheTokenOfARunIsHandedBackAsSoonAsTheRunStartsEndingForAStopAndForABreaker(t *testing.T) {
	r := newRig(t)
	observer := &watchObserver{}
	stopped := r.taskRun(t, observer)
	require.NoError(t, r.svc.Stop(t.Context(), stopped.runID))
	eventually.Until(t, func() bool { return len(observer.ending()) == 1 }, 5*time.Second, 5*time.Millisecond)
	require.Equal(t, []domain.RunID{domain.RunID(stopped.runID)}, observer.ending())

	r2 := newRig(t)
	loop := &watchObserver{}
	c := r2.taskRun(t, loop)
	c.repeat(8, "git status")
	eventually.Until(t, func() bool { return len(loop.ending()) == 1 }, 5*time.Second, 5*time.Millisecond)
	r2.waitFor(t, c.runID, func(v run.RunView) bool { return v.State == "ended" })
	require.Len(t, loop.ending(), 1, "once, not once per cause")
}

func TestRunEnding_AChatRunThatABreakerOnlyInterruptsKeepsItsToken(t *testing.T) {
	r := newRig(t)
	observer := &watchObserver{}
	r.svc.WithObserver(observer)
	c := r.chat(t)

	c.repeat(8, "git status")
	eventually.Until(t, func() bool { return c.session.interrupts() == 1 }, 5*time.Second, 5*time.Millisecond)
	c.settle()

	require.Empty(t, observer.ending())
}

func TestRunEnding_AStopLetsTheEnginesOwnToolAnswerFirstSoAWorkingHandInIsNotKeptAsFailed(t *testing.T) {
	r := newRig(t)
	c := r.taskRun(t, &watchObserver{})
	c.call(domain.GatewayToolPrefix+"work_submit", []byte(`{}`))
	c.r.waitForCount(t, c.runID, "tool.requested", 1)
	stopped := make(chan error, 1)
	go func() { stopped <- r.svc.Stop(t.Context(), c.runID) }()
	eventually.Until(t, func() bool { return r.svc.Send(t.Context(), c.runID, "hello") != nil }, 5*time.Second, 5*time.Millisecond, "the run is ending")
	require.Empty(t, c.session.stopCalls())

	c.finish(false)

	require.NoError(t, <-stopped)
	require.Len(t, c.session.stopCalls(), 1)
	require.Equal(t, 1, strings.Count(strings.Join(r.names(t, c.runID), " "), "tool.completed"))
}

func TestRunEnding_AStopWaitsForNothingWhenNoToolOfTheEngineIsOpen(t *testing.T) {
	for name, leave := range map[string]func(*caller){
		"a command of the persona": func(c *caller) { c.bash("sleep 600") },
		"an engine tool that answered before": func(c *caller) {
			c.call(domain.GatewayToolPrefix+"commit_read", []byte(`{}`))
			c.finish(false)
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			c := r.taskRun(t, &watchObserver{})
			leave(c)
			timers := r.env.timerCount()

			require.NoError(t, r.svc.Stop(t.Context(), c.runID))

			require.Equal(t, timers, r.env.timerCount())
		})
	}
}

func TestRunEnding_AStopDoesNotWaitForAnEngineToolWhoseAnswerWasSeenBeforeItsRequest(t *testing.T) {
	r := newRig(t)
	c := r.taskRun(t, &watchObserver{})
	id := fmt.Sprintf("toolu_%s_1", c.runID[:4])
	c.session.emit(run.ToolCompleted{ToolUseID: id, Size: 10})
	r.waitForCount(t, c.runID, "tool.completed", 1)
	c.call(domain.GatewayToolPrefix+"work_submit", []byte(`{}`))
	require.Equal(t, id, c.lastID)
	r.waitForCount(t, c.runID, "tool.requested", 1)
	timers := r.env.timerCount()

	require.NoError(t, r.svc.Stop(t.Context(), c.runID))

	require.Equal(t, timers, r.env.timerCount())
}

func TestRunEnding_AStopGivesUpOnAnEngineToolThatNeverAnswers(t *testing.T) {
	r := newRig(t)
	c := r.taskRun(t, &watchObserver{})
	c.call(domain.GatewayToolPrefix+"web_fetch", []byte(`{}`))
	c.r.waitForCount(t, c.runID, "tool.requested", 1)
	timers := r.env.timerCount()
	stopped := make(chan error, 1)
	go func() { stopped <- r.svc.Stop(t.Context(), c.runID) }()
	eventually.Until(t, func() bool { return r.env.timerCount() > timers }, 5*time.Second, 5*time.Millisecond, "the stop waits for the answer")
	require.Empty(t, c.session.stopCalls())

	r.env.fire(timers)

	require.NoError(t, <-stopped)
	require.Len(t, c.session.stopCalls(), 1)
}
