package bridges

import (
	"time"

	"github.com/bionis-labs/silly-cone-valley/usecases/schedules"
	"github.com/bionis-labs/silly-cone-valley/usecases/standup"
)

func WithScheduleClock(clock standup.Clock) Option {
	return func(o *options) { o.timers = clock }
}

type scheduleEnvironment struct {
	clock standup.Clock
	newID func() string
}

func (e scheduleEnvironment) Now() time.Time { return e.clock.Now() }

func (e scheduleEnvironment) After(d time.Duration) <-chan time.Time { return e.clock.After(d) }

func (e scheduleEnvironment) NewID() string { return e.newID() }

func (w *wiring) schedules() error {
	b := w.b
	clock := w.o.timers
	if clock == nil {
		clock = b.Environment
	}
	b.Schedules = schedules.New(w.store, b.Signals, b.Goal, scheduleEnvironment{clock: clock, newID: b.Environment.NewID}).
		WithHost(hostTeller{team: w.store, offer: b.Thread.Offer}).
		WithSignalsFolder(w.cfg.SignalsDir()).
		WithLogger(w.logger)
	return nil
}
