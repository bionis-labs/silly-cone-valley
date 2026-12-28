package bridges

import (
	"context"
	"slices"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/schedules"
	"github.com/bionis-labs/silly-cone-valley/usecases/standup"
	"github.com/bionis-labs/silly-cone-valley/usecases/thread"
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
	desk := scheduleDesk{Service: b.Schedules, hostDesk: b.hostDesk(w.store), now: clock.Now}
	b.Toolbox.WithSchedules(desk)
	b.Thread.WithSchedules(desk)
	return nil
}

type scheduleDesk struct {
	*schedules.Service
	hostDesk
	now func() time.Time
}

func (d scheduleDesk) Note(ctx context.Context, note domain.ScheduleNote) error {
	note.At = d.now()
	return d.store.NoteSchedule(ctx, note)
}

func (d scheduleDesk) Cards(ctx context.Context, persona domain.PersonaID) ([]thread.ScheduleCard, error) {
	notes, err := d.store.ScheduleNotes(ctx, persona)
	if err != nil || len(notes) == 0 {
		return nil, err
	}
	list, err := d.List(ctx)
	if err != nil {
		return nil, err
	}
	cards := make([]thread.ScheduleCard, len(notes))
	for i, note := range notes {
		cards[i] = thread.ScheduleCard{ScheduleCard: note}
		if at := slices.IndexFunc(list.Entries, func(e schedules.Entry) bool { return e.Schedule.ID() == note.ScheduleID }); at >= 0 {
			cards[i].Current = &list.Entries[at]
		}
	}
	return cards, nil
}
