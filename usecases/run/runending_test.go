package run_test

import (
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
