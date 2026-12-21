package standup_test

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
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/internal/fakeclock"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
	"github.com/bionis-labs/silly-cone-valley/usecases/standup"
)

type recordingClock struct {
	*fakeclock.Clock
	mu     sync.Mutex
	delays []time.Duration
}

func (c *recordingClock) After(d time.Duration) <-chan time.Time {
	c.mu.Lock()
	c.delays = append(c.delays, d)
	c.mu.Unlock()
	return c.Clock.After(d)
}

func (c *recordingClock) waits() []time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]time.Duration(nil), c.delays...)
}

func (c *recordingClock) lastWait() time.Duration {
	waits := c.waits()
	return waits[len(waits)-1]
}

type dailyWriter struct {
	mu          sync.Mutex
	clock       *fakeclock.Clock
	created     []time.Time
	writes      []time.Time
	hidden      bool
	latestErr   error
	writeErr    error
	latestCalls int
	entered     chan struct{}
	release     chan struct{}
}

func (w *dailyWriter) WriteScheduled(context.Context) (standup.Result, error) {
	if w.entered != nil {
		w.entered <- struct{}{}
		<-w.release
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.writeErr != nil {
		w.writes = append(w.writes, time.Time{})
		return standup.Result{}, w.writeErr
	}
	now := w.clock.Now()
	w.writes = append(w.writes, now)
	if !w.hidden {
		w.created = append(w.created, now)
	}
	return standup.Result{RecordID: "standups/x"}, nil
}

func (w *dailyWriter) Latest(context.Context) (time.Time, bool, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.latestCalls++
	if w.latestErr != nil {
		return time.Time{}, false, w.latestErr
	}
	var newest time.Time
	for _, c := range w.created {
		if !c.After(w.clock.Now()) && c.After(newest) {
			newest = c
		}
	}
	return newest, !newest.IsZero(), nil
}

func (w *dailyWriter) ownerWrites(at time.Time) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.created = append(w.created, at)
}

func (w *dailyWriter) written() []time.Time {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]time.Time(nil), w.writes...)
}

func (w *dailyWriter) set(update func(*dailyWriter)) {
	w.mu.Lock()
	defer w.mu.Unlock()
	update(w)
}

type dailyHarness struct {
	t      *testing.T
	clock  *recordingClock
	writer *dailyWriter
	daily  *standup.Daily
	log    *lockedBuffer
}

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func newDaily(t *testing.T, start time.Time, slot domain.StandupSlot, quiet domain.QuietHours) *dailyHarness {
	t.Helper()
	base := fakeclock.New(start)
	h := &dailyHarness{t: t, clock: &recordingClock{Clock: base}, writer: &dailyWriter{clock: base}, log: &lockedBuffer{}}
	h.daily = standup.NewDaily(h.writer, h.clock, slot, quiet).WithLogger(slog.New(slog.NewTextHandler(h.log, nil)))
	t.Cleanup(h.daily.Close)
	return h
}

func (h *dailyHarness) settled(calls int) {
	h.t.Helper()
	eventually.Until(h.t, func() bool { return h.clock.Calls() > calls }, 10*time.Second, time.Millisecond, "the loop asked the clock for its next wake")
}

func (h *dailyHarness) start() {
	h.t.Helper()
	h.daily.Start()
	h.settled(0)
}

func (h *dailyHarness) wake() {
	h.t.Helper()
	h.jump(h.clock.lastWait())
}

func (h *dailyHarness) jump(by time.Duration) {
	h.t.Helper()
	calls := h.clock.Calls()
	h.clock.Advance(by)
	h.settled(calls)
}

func (h *dailyHarness) wakeUntil(target time.Time) {
	h.t.Helper()
	for h.clock.Now().Before(target) {
		h.wake()
	}
}

func nineAM() domain.StandupSlot {
	at, _ := domain.NewTimeOfDay(9 * 60)
	return domain.StandupAt(at)
}

func hours(t *testing.T, from, to int) domain.QuietHours {
	t.Helper()
	f, err := domain.NewTimeOfDay(from * 60)
	require.NoError(t, err)
	e, err := domain.NewTimeOfDay(to * 60)
	require.NoError(t, err)
	q, err := domain.NewQuietHours(f, e)
	require.NoError(t, err)
	return q
}

func at(day, hour, minute int) time.Time {
	return time.Date(2026, time.November, day, hour, minute, 0, 0, time.UTC)
}

func TestDaily_OneStandupIsWrittenAtTheSlotEachDayAndNoOtherOne(t *testing.T) {
	h := newDaily(t, at(27, 7, 0), nineAM(), domain.QuietHours{})
	h.start()

	h.wakeUntil(at(27, 8, 55))
	require.Empty(t, h.writer.written(), "nothing before the slot")

	h.wakeUntil(at(28, 8, 55))
	require.Equal(t, []time.Time{at(27, 9, 0)}, h.writer.written(), "one at the slot and none for the rest of the day")

	h.wakeUntil(at(28, 9, 0))
	require.Equal(t, []time.Time{at(27, 9, 0), at(28, 9, 0)}, h.writer.written())
}

func TestDaily_NoStandupIsWrittenInsideQuietHoursAndTheDayWaitsForThemToEnd(t *testing.T) {
	h := newDaily(t, at(27, 7, 0), nineAM(), hours(t, 8, 10))
	h.start()

	h.wakeUntil(at(27, 9, 55))
	require.Empty(t, h.writer.written(), "the slot is inside quiet hours")

	h.wakeUntil(at(27, 10, 0))
	require.Equal(t, []time.Time{at(27, 10, 0)}, h.writer.written())
}

func TestDaily_ReportsTheWriteOnceAndNotOnAFailedWrite(t *testing.T) {
	h := newDaily(t, at(27, 7, 0), nineAM(), domain.QuietHours{})
	var mu sync.Mutex
	var reported []time.Time
	h.daily.WithOnWritten(func(at time.Time) {
		mu.Lock()
		defer mu.Unlock()
		reported = append(reported, at)
	})
	snapshot := func() []time.Time {
		mu.Lock()
		defer mu.Unlock()
		return append([]time.Time(nil), reported...)
	}
	h.writer.set(func(w *dailyWriter) { w.writeErr = errors.New("busy") })
	h.start()

	h.wakeUntil(at(27, 9, 0))
	require.NotEmpty(t, h.writer.written(), "the slot was tried")
	require.Empty(t, snapshot(), "a failed write reports nothing")

	h.writer.set(func(w *dailyWriter) { w.writeErr = nil })
	h.wake()
	require.Equal(t, []time.Time{h.clock.Now()}, snapshot(), "the write that worked is reported at its time")

	h.wakeUntil(at(28, 8, 55))
	require.Len(t, snapshot(), 1, "once for the day")
}

func TestDaily_QuietHoursAcrossMidnightNeverLetAStandupThroughAndAMissedDayIsNotMadeUp(t *testing.T) {
	h := newDaily(t, at(27, 23, 30), nineAM(), hours(t, 22, 7))
	h.start()

	h.wakeUntil(at(28, 6, 55))
	require.Empty(t, h.writer.written(), "today's slot passed while the laptop was in quiet hours, and quiet hours hold it")

	h.wakeUntil(at(28, 9, 0))
	require.Equal(t, []time.Time{at(28, 9, 0)}, h.writer.written(), "the next morning's own slot, not a catch-up of the night before")
}

func TestDaily_AWallClockJumpOfEightHoursIsHandledOnTheNextWakeWithOneStandup(t *testing.T) {
	h := newDaily(t, at(27, 7, 0), nineAM(), domain.QuietHours{})
	h.start()
	require.Equal(t, []time.Duration{5 * time.Minute}, h.clock.waits(), "a long wait is cut to the five minutes that bound how late a sleeping machine is noticed")

	h.jump(8 * time.Hour)

	require.Equal(t, []time.Time{at(27, 15, 0)}, h.writer.written())
	h.wakeUntil(at(28, 8, 55))
	require.Len(t, h.writer.written(), 1)
}

func TestDaily_AJumpOverSeveralDaysWritesTodaysStandupOnlyAndNeverTheDaysThatWereMissed(t *testing.T) {
	h := newDaily(t, at(27, 7, 0), nineAM(), domain.QuietHours{})
	h.start()

	h.jump(3*24*time.Hour + 2*time.Hour)

	require.Equal(t, []time.Time{at(30, 9, 0)}, h.writer.written())
	h.wakeUntil(at(31, 8, 55))
	require.Len(t, h.writer.written(), 1, "the three missed days stay missed")
}

func TestDaily_AtStartAPassedSlotWithNoStandupTodayIsCaughtUpOnceAndTodayOnly(t *testing.T) {
	h := newDaily(t, at(27, 14, 0), nineAM(), domain.QuietHours{})

	h.start()

	require.Equal(t, []time.Time{at(27, 14, 0)}, h.writer.written())
	h.wakeUntil(at(28, 8, 55))
	require.Len(t, h.writer.written(), 1)
}

func TestDaily_AtStartInsideQuietHoursTheCatchUpWaitsForThemToEnd(t *testing.T) {
	h := newDaily(t, at(27, 14, 0), nineAM(), hours(t, 13, 15))

	h.start()
	require.Empty(t, h.writer.written())

	h.wakeUntil(at(27, 15, 0))
	require.Equal(t, []time.Time{at(27, 15, 0)}, h.writer.written())
}

func TestDaily_AtStartWithTodaysStandupAlreadyWrittenNothingIsWrittenUntilTomorrow(t *testing.T) {
	h := newDaily(t, at(27, 14, 0), nineAM(), domain.QuietHours{})
	h.writer.ownerWrites(at(27, 9, 5))

	h.start()
	h.wakeUntil(at(28, 8, 55))
	require.Empty(t, h.writer.written())

	h.wakeUntil(at(28, 9, 0))
	require.Equal(t, []time.Time{at(28, 9, 0)}, h.writer.written())
}

func TestDaily_ADayWithAStandupNowGetsNoScheduledOne(t *testing.T) {
	h := newDaily(t, at(27, 7, 0), nineAM(), domain.QuietHours{})
	h.start()

	h.wakeUntil(at(27, 8, 0))
	h.writer.ownerWrites(at(27, 8, 0))
	h.wakeUntil(at(28, 8, 55))
	require.Empty(t, h.writer.written(), "the owner's standup took the day")

	h.wakeUntil(at(28, 9, 0))
	require.Equal(t, []time.Time{at(28, 9, 0)}, h.writer.written())
}

func TestDaily_AStandupTheCatalogueNeverShowsIsStillWrittenOnlyOncePerDay(t *testing.T) {
	h := newDaily(t, at(27, 7, 0), nineAM(), domain.QuietHours{})
	h.writer.set(func(w *dailyWriter) { w.hidden = true })
	h.start()

	h.wakeUntil(at(28, 8, 55))

	require.Equal(t, []time.Time{at(27, 9, 0)}, h.writer.written())
	h.wakeUntil(at(28, 9, 0))
	require.Len(t, h.writer.written(), 2)
}

func TestDaily_TheDayOfAClockThatJumpsAtMidnightGetsItsStandupAtTheFirstMinuteAfterTheGap(t *testing.T) {
	loc, err := time.LoadLocation("America/Santiago")
	if err != nil {
		t.Skipf("the host has no zone database for America/Santiago: %v", err)
	}
	midnight, err := domain.NewTimeOfDay(0)
	require.NoError(t, err)
	h := newDaily(t, time.Date(2026, time.September, 5, 23, 0, 0, 0, loc), domain.StandupAt(midnight), domain.QuietHours{})
	h.writer.ownerWrites(time.Date(2026, time.September, 5, 12, 0, 0, 0, loc))
	h.start()

	h.wakeUntil(time.Date(2026, time.September, 6, 3, 55, 0, 0, time.UTC))
	require.Empty(t, h.writer.written(), "00:00 on the 6th does not exist")

	h.wakeUntil(time.Date(2026, time.September, 6, 4, 0, 0, 0, time.UTC))
	require.Len(t, h.writer.written(), 1)
	require.True(t, time.Date(2026, time.September, 6, 4, 0, 0, 0, time.UTC).Equal(h.writer.written()[0]))
	require.Equal(t, "01:00", h.writer.written()[0].In(loc).Format("15:04"))
}

func TestDaily_AFailedWriteIsRetriedWithADelayThatDoublesAndIsCappedAndNeverSpinsHot(t *testing.T) {
	h := newDaily(t, at(27, 10, 0), nineAM(), domain.QuietHours{})
	h.writer.set(func(w *dailyWriter) { w.writeErr = errors.New("the vault said no") })

	h.start()
	for range 9 {
		h.wake()
	}

	want := []time.Duration{5 * time.Second, 10 * time.Second, 20 * time.Second, 40 * time.Second, 80 * time.Second, 160 * time.Second, 5 * time.Minute, 5 * time.Minute, 5 * time.Minute, 5 * time.Minute}
	require.Equal(t, want, h.clock.waits())
	require.Len(t, h.writer.written(), 10, "one attempt per wake and no more")
}

func TestDaily_ATimeThatDoesNotAdvanceMakesNoFurtherAttempt(t *testing.T) {
	h := newDaily(t, at(27, 10, 0), nineAM(), domain.QuietHours{})
	h.writer.set(func(w *dailyWriter) { w.writeErr = errors.New("the vault said no") })

	h.start()
	time.Sleep(50 * time.Millisecond)

	require.Len(t, h.writer.written(), 1)
	require.Equal(t, 1, h.clock.Calls())
}

func TestDaily_ARetryThatSucceedsEndsTheBackoffAndTheNextFailureStartsOverFromTheFirstDelay(t *testing.T) {
	h := newDaily(t, at(27, 10, 0), nineAM(), domain.QuietHours{})
	h.writer.set(func(w *dailyWriter) { w.writeErr = errors.New("busy") })
	h.start()
	h.wake()
	h.wake()
	h.writer.set(func(w *dailyWriter) { w.writeErr = nil })

	h.wake()
	require.Len(t, h.writer.written(), 4)
	require.Equal(t, 5*time.Minute, h.clock.lastWait())

	h.wakeUntil(at(28, 8, 55))
	h.writer.set(func(w *dailyWriter) { w.writeErr = errors.New("busy again") })
	h.wakeUntil(at(28, 9, 0))

	require.Equal(t, 5*time.Second, h.clock.lastWait())
}

func TestDaily_AFailureIsLoggedEachTimeWithTheReasonTheAttemptAndTheNextDelay(t *testing.T) {
	h := newDaily(t, at(27, 10, 0), nineAM(), domain.QuietHours{})
	h.writer.set(func(w *dailyWriter) { w.writeErr = errors.New("the vault said no") })

	h.start()
	h.wake()

	logged := h.log.String()
	require.Contains(t, logged, "level=WARN")
	require.Contains(t, logged, "the daily standup could not be written")
	require.Contains(t, logged, "the vault said no")
	require.Contains(t, logged, "attempt=1")
	require.Contains(t, logged, "attempt=2")
	require.Contains(t, logged, "retry_in=10s")
}

func TestDaily_AnUnreadableCatalogueIsRetriedAndLoggedAndNothingIsWrittenBlind(t *testing.T) {
	h := newDaily(t, at(27, 10, 0), nineAM(), domain.QuietHours{})
	h.writer.set(func(w *dailyWriter) { w.latestErr = errors.New("the vault is still being read") })

	h.start()
	h.wake()
	require.Empty(t, h.writer.written())
	require.Equal(t, []time.Duration{5 * time.Second, 10 * time.Second}, h.clock.waits())
	require.Contains(t, h.log.String(), "the last standup could not be read")

	h.writer.set(func(w *dailyWriter) { w.latestErr = nil })
	h.wake()
	require.Equal(t, []time.Time{at(27, 10, 0).Add(15 * time.Second)}, h.writer.written())
}

func TestDaily_OffStartsNothing(t *testing.T) {
	h := newDaily(t, at(27, 14, 0), domain.StandupOff, domain.QuietHours{})

	h.daily.Start()
	h.clock.Advance(48 * time.Hour)
	h.daily.Close()

	require.Zero(t, h.clock.Calls())
	require.Empty(t, h.writer.written())
	require.Zero(t, h.writer.latestCalls)
}

func TestDaily_StartingTwiceRunsOneLoop(t *testing.T) {
	h := newDaily(t, at(27, 7, 0), nineAM(), domain.QuietHours{})

	h.start()
	h.daily.Start()
	h.daily.Start()
	time.Sleep(30 * time.Millisecond)

	require.Equal(t, 1, h.clock.Calls())
	require.Equal(t, 1, h.writer.latestCalls)
}

func TestDaily_CloseStopsTheLoopAndWaitsForItSoNothingRunsAfterwards(t *testing.T) {
	h := newDaily(t, at(27, 7, 0), nineAM(), domain.QuietHours{})
	h.start()
	looked := h.writer.latestCalls

	h.daily.Close()
	h.clock.Advance(48 * time.Hour)
	time.Sleep(30 * time.Millisecond)

	require.Equal(t, looked, h.writer.latestCalls)
	require.Empty(t, h.writer.written())
	h.daily.Start()
	require.Equal(t, 1, h.clock.Calls(), "a closed schedule does not start again")
}

func TestDaily_CloseWaitsForAWriteInFlightAndThatWriteEndsBeforeCloseReturns(t *testing.T) {
	h := newDaily(t, at(27, 14, 0), nineAM(), domain.QuietHours{})
	h.writer.entered, h.writer.release = make(chan struct{}), make(chan struct{})
	h.daily.Start()
	<-h.writer.entered

	closed := make(chan struct{})
	go func() {
		h.daily.Close()
		close(closed)
	}()
	select {
	case <-closed:
		t.Fatal("Close returned while a standup was being written")
	case <-time.After(50 * time.Millisecond):
	}
	close(h.writer.release)

	select {
	case <-closed:
	case <-time.After(10 * time.Second):
		t.Fatal("Close did not return after the write ended")
	}
	require.Len(t, h.writer.written(), 1)
	h.clock.Advance(24 * time.Hour)
	time.Sleep(30 * time.Millisecond)
	require.Len(t, h.writer.written(), 1)
}

func TestDaily_CloseBeforeStartIsSafe(t *testing.T) {
	h := newDaily(t, at(27, 7, 0), nineAM(), domain.QuietHours{})

	h.daily.Close()
	h.daily.Close()

	require.Zero(t, h.clock.Calls())
}

func TestDaily_ALateSlotInsideQuietHoursAcrossMidnightIsWrittenOnceEachMorningWhenTheyEnd(t *testing.T) {
	late, err := domain.NewTimeOfDay(23 * 60)
	require.NoError(t, err)
	h := newDaily(t, at(27, 6, 0), domain.StandupAt(late), hours(t, 22, 7))
	h.start()

	h.wakeUntil(at(30, 8, 0))

	require.Equal(t, []time.Time{at(27, 7, 0), at(28, 7, 0), at(29, 7, 0), at(30, 7, 0)}, h.writer.written())
}

func TestDaily_ASuccessEndsTheBackoffAtOnceSoAFailureRightAfterItRetriesInFiveSeconds(t *testing.T) {
	h := newDaily(t, at(27, 10, 0), nineAM(), domain.QuietHours{})
	h.writer.set(func(w *dailyWriter) { w.writeErr = errors.New("busy") })
	h.start()
	h.wake()
	h.writer.set(func(w *dailyWriter) { w.writeErr = nil })
	h.wake()
	require.Equal(t, 5*time.Minute, h.clock.lastWait())
	h.writer.set(func(w *dailyWriter) { w.latestErr = errors.New("still indexing") })

	h.wake()

	require.Equal(t, 5*time.Second, h.clock.lastWait())
}

type manualClock struct {
	*fakeclock.Clock
	fires chan chan time.Time
}

func (c manualClock) After(time.Duration) <-chan time.Time {
	ch := make(chan time.Time, 1)
	c.fires <- ch
	return ch
}

func (c manualClock) moveTo(t *testing.T, wake chan time.Time, to time.Time) chan time.Time {
	t.Helper()
	c.Advance(to.Sub(c.Now()))
	wake <- to
	select {
	case next := <-c.fires:
		return next
	case <-time.After(10 * time.Second):
		t.Fatal("the loop did not ask for its next wake")
		return nil
	}
}

func TestDaily_AClockThatMovesBackADayAfterAWriteDoesNotHideTheEarlierDaysStandupAndWriteAgain(t *testing.T) {
	base := fakeclock.New(at(26, 9, 5))
	clock := manualClock{Clock: base, fires: make(chan chan time.Time, 1)}
	writer := &dailyWriter{clock: base, created: []time.Time{at(26, 9, 0)}}
	daily := standup.NewDaily(writer, clock, nineAM(), domain.QuietHours{})
	t.Cleanup(daily.Close)
	daily.Start()
	wake := <-clock.fires

	wake = clock.moveTo(t, wake, at(27, 9, 0))
	require.Equal(t, []time.Time{at(27, 9, 0)}, writer.written(), "the 27th gets its own")
	clock.moveTo(t, wake, at(26, 12, 0))

	require.Equal(t, []time.Time{at(27, 9, 0)}, writer.written(), "the 26th already had one, and the write of the 27th that the clock has not reached again hides nothing")
}

func TestDaily_StartAfterLooksAtNothingUntilTheChannelClosesAndCloseEndsTheWait(t *testing.T) {
	h := newDaily(t, at(27, 14, 0), nineAM(), domain.QuietHours{})
	ready := make(chan struct{})

	h.daily.StartAfter(ready)
	time.Sleep(50 * time.Millisecond)
	require.Zero(t, h.writer.latestCalls)
	require.Empty(t, h.writer.written())
	close(ready)
	h.settled(0)

	require.Equal(t, []time.Time{at(27, 14, 0)}, h.writer.written())

	waiting := newDaily(t, at(27, 14, 0), nineAM(), domain.QuietHours{})
	waiting.daily.StartAfter(make(chan struct{}))
	waiting.daily.Close()
	require.Zero(t, waiting.writer.latestCalls)
}

func TestLatest_IsTheNewestReadableStandupThatIsNotFromTheFutureAndNoneWhenThereIsNone(t *testing.T) {
	svc, _, store := newService(t, noon)

	_, found, err := svc.Latest(t.Context())
	require.NoError(t, err)
	require.False(t, found)

	broken := entry("standups/2026-11-27", noon.Add(-time.Hour))
	broken.Readable = false
	store.standups = []records.Entry{entry("standups/2026-11-28", noon.Add(24*time.Hour)), broken, entry("standups/2026-11-26", yesterday)}

	created, found, err := svc.Latest(t.Context())

	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, yesterday, created)
}

func TestLatest_AVaultStillIndexingIsUnavailableNotEmptySoNoDayIsMistakenForUnwritten(t *testing.T) {
	svc, _, store := newService(t, noon)
	store.indexing = true

	_, found, err := svc.Latest(t.Context())

	require.ErrorIs(t, err, standup.ErrUnavailable)
	require.False(t, found)
}
