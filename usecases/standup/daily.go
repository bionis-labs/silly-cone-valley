package standup

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	wakeEvery  = 5 * time.Minute
	firstRetry = 5 * time.Second
	retryRungs = 10
)

type Clock interface {
	Now() time.Time
	After(d time.Duration) <-chan time.Time
}

type Writer interface {
	WriteScheduled(ctx context.Context) (Result, error)
	Latest(ctx context.Context) (created time.Time, found bool, err error)
}

type Daily struct {
	writer  Writer
	clock   Clock
	slot    domain.StandupSlot
	quiet   domain.QuietHours
	log     *slog.Logger
	onWrote func(time.Time)
	ctx     context.Context
	cancel  context.CancelFunc
	wg      sync.WaitGroup
	mu      sync.Mutex
	spent   bool
	wrote   time.Time
	misses  int
}

func NewDaily(writer Writer, clock Clock, slot domain.StandupSlot, quiet domain.QuietHours) *Daily {
	ctx, cancel := context.WithCancel(context.Background())
	return &Daily{writer: writer, clock: clock, slot: slot, quiet: quiet, log: slog.New(slog.DiscardHandler), ctx: ctx, cancel: cancel}
}

func (d *Daily) WithLogger(log *slog.Logger) *Daily {
	d.log = log
	return d
}

func (d *Daily) WithOnWritten(report func(at time.Time)) *Daily {
	d.onWrote = report
	return d
}

var immediately = func() <-chan struct{} {
	c := make(chan struct{})
	close(c)
	return c
}()

func (d *Daily) Start() { d.StartAfter(immediately) }

func (d *Daily) StartAfter(ready <-chan struct{}) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.spent || !d.slot.On() {
		return
	}
	d.spent = true
	d.wg.Go(func() {
		select {
		case <-ready:
			d.loop()
		case <-d.ctx.Done():
		}
	})
}

func (d *Daily) Close() {
	d.mu.Lock()
	d.spent = true
	d.mu.Unlock()
	d.cancel()
	d.wg.Wait()
}

func (d *Daily) loop() {
	for {
		wait := d.step()
		select {
		case <-d.clock.After(wait):
		case <-d.ctx.Done():
			return
		}
	}
}

func (d *Daily) step() time.Duration {
	now := d.clock.Now()
	created, _, err := d.writer.Latest(d.ctx)
	if err != nil {
		return d.failed("the last standup could not be read", err)
	}
	if d.wrote.After(created) && !d.wrote.After(now) {
		created = d.wrote
	}
	at, scheduled := domain.NextStandup(now, d.slot, d.quiet, now.Location(), created)
	if !scheduled {
		return wakeEvery
	}
	if until := at.Sub(now); until > 0 {
		d.misses = 0
		return min(until, wakeEvery)
	}
	if _, err := d.writer.WriteScheduled(d.ctx); err != nil {
		return d.failed("the daily standup could not be written", err)
	}
	d.wrote = now
	d.misses = 0
	if d.onWrote != nil {
		d.onWrote(now)
	}
	return wakeEvery
}

func (d *Daily) failed(what string, err error) time.Duration {
	d.misses++
	delay := min(firstRetry<<min(d.misses-1, retryRungs), wakeEvery)
	if d.ctx.Err() == nil {
		d.log.WarnContext(d.ctx, "standup: "+what, "error", err, "attempt", d.misses, "retry_in", delay)
	}
	return delay
}
