package bridges

import (
	"context"
	"fmt"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/internal/fakeclock"
	"github.com/bionis-labs/silly-cone-valley/usecases/standup"
)

func clockTime(t *testing.T, hour, minute int) domain.TimeOfDay {
	t.Helper()
	at, err := domain.NewTimeOfDay(hour*60 + minute)
	require.NoError(t, err)
	return at
}

func TestStandupPlan_EveryValueTheConfigAcceptsBecomesTheSameSlotAndQuietHoursInTheDomain(t *testing.T) {
	tests := []struct {
		name   string
		values map[string]string
		on     bool
		at     string
		quiet  []string
		loud   []string
	}{
		{"the defaults", nil, true, "09:00", nil, []string{"00:00", "12:00", "23:59"}},
		{"a slot", map[string]string{"SCV_STANDUP_AT": "07:30"}, true, "07:30", nil, nil},
		{"off", map[string]string{"SCV_STANDUP_AT": "off"}, false, "", nil, nil},
		{"quiet hours in one day", map[string]string{"SCV_QUIET_HOURS": "12:00-13:30"}, true, "09:00", []string{"12:00", "13:29"}, []string{"11:59", "13:30"}},
		{"quiet hours across midnight", map[string]string{"SCV_QUIET_HOURS": "22:00-07:00"}, true, "09:00", []string{"22:00", "23:59", "00:00", "06:59"}, []string{"07:00", "21:59", "12:00"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			values := map[string]string{"SCV_ROOT": "/data/scv", "HOME": "/Users/u"}
			for k, v := range tt.values {
				values[k] = v
			}
			cfg, err := config.Load(func(key string) string { return values[key] })
			require.NoError(t, err)

			slot, quiet, err := standupPlan(cfg.Standup)

			require.NoError(t, err)
			require.Equal(t, tt.on, slot.On())
			if tt.on {
				require.Equal(t, tt.at, slot.At().String())
			}
			for _, inside := range tt.quiet {
				require.True(t, quiet.Contains(timeOfDay(t, inside)), inside)
			}
			for _, outside := range tt.loud {
				require.False(t, quiet.Contains(timeOfDay(t, outside)), outside)
			}
		})
	}
}

func timeOfDay(t *testing.T, hhmm string) domain.TimeOfDay {
	t.Helper()
	var hour, minute int
	_, err := fmt.Sscanf(hhmm, "%d:%d", &hour, &minute)
	require.NoError(t, err)
	return clockTime(t, hour, minute)
}

func TestStandupPlan_AValueTheDomainRefusesIsAnErrorNotASilentDefault(t *testing.T) {
	_, _, slotErr := standupPlan(config.Standup{At: 24 * 60})
	_, _, fromErr := standupPlan(config.Standup{At: 9 * 60, Quiet: true, QuietFrom: -1, QuietTo: 60})
	_, _, toErr := standupPlan(config.Standup{At: 9 * 60, Quiet: true, QuietFrom: 60, QuietTo: 2000})
	_, _, sameErr := standupPlan(config.Standup{At: 9 * 60, Quiet: true, QuietFrom: 60, QuietTo: 60})
	_, _, offIgnoresTheSlot := standupPlan(config.Standup{Off: true, At: 99999})

	require.ErrorIs(t, slotErr, domain.ErrInvalid)
	require.ErrorIs(t, fromErr, domain.ErrInvalid)
	require.ErrorIs(t, toErr, domain.ErrInvalid)
	require.ErrorIs(t, sameErr, domain.ErrInvalid)
	require.NoError(t, offIgnoresTheSlot)
}

func TestNew_ABadStandupSettingStopsTheEngineBeforeItStartsInsteadOfSilentlyNeverWritingOne(t *testing.T) {
	cfg := teamConfig(t, t.TempDir())
	cfg.Standup = config.Standup{At: 5000}

	_, err := New(t.Context(), cfg, slog.New(slog.DiscardHandler), WithStore(memory.NewStore()))

	require.ErrorIs(t, err, domain.ErrInvalid)
}

type heldDaily struct {
	entered chan struct{}
	release chan struct{}
}

func (h heldDaily) WriteScheduled(context.Context) (standup.Result, error) {
	h.entered <- struct{}{}
	<-h.release
	return standup.Result{}, nil
}

func (heldDaily) Latest(context.Context) (time.Time, bool, error) { return time.Time{}, false, nil }

type quickState struct{}

func (quickState) Gather(context.Context, standup.Window) (standup.Gathered, error) {
	return standup.Gathered{}, nil
}

func TestClose_TheDailyScheduleIsClosedFirstAndWaitedForWhileTheStandupAndTheVaultAreStillOpen(t *testing.T) {
	cfg := teamConfig(t, t.TempDir())
	b, err := New(t.Context(), cfg, slog.New(slog.DiscardHandler), WithStore(memory.NewStore()))
	require.NoError(t, err)
	b.Records.Start()
	<-b.Records.Ready()
	b.Standup = standup.New(quickState{}, b.Records, b.Environment)
	clock := fakeclock.New(time.Date(2026, time.November, 27, 10, 0, 0, 0, time.UTC))
	writer := heldDaily{entered: make(chan struct{}), release: make(chan struct{})}
	b.Daily = standup.NewDaily(writer, clock, domain.StandupAt(clockTime(t, 9, 0)), domain.QuietHours{})
	b.Daily.Start()
	<-writer.entered
	closed := make(chan error, 1)
	go func() { closed <- b.Close() }()

	select {
	case <-closed:
		t.Fatal("the bridges closed while the daily standup was still being written")
	case <-time.After(200 * time.Millisecond):
	}
	_, stillOpen := b.Standup.Write(t.Context())
	close(writer.release)

	require.NoError(t, stillOpen, "the standup is closed after the schedule, so a write that the schedule's wait allows is not refused")
	require.NoError(t, <-closed)
}

type lookingDaily struct{ looked atomic.Int32 }

func (l *lookingDaily) WriteScheduled(context.Context) (standup.Result, error) {
	return standup.Result{}, nil
}

func (l *lookingDaily) Latest(context.Context) (time.Time, bool, error) {
	l.looked.Add(1)
	return time.Time{}, false, nil
}

func TestRecover_TheDailyScheduleDoesNotLookAtTheVaultUntilTheDecisionCatchUpHasFinished(t *testing.T) {
	cfg := teamConfig(t, t.TempDir())
	b, err := New(t.Context(), cfg, slog.New(slog.DiscardHandler), WithStore(memory.NewStore()))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	held := make(chan struct{})
	b.decisions = goalDecisions{goals: b.Goal, records: b.Records, log: slog.New(slog.DiscardHandler), caught: held, finish: func() {}}
	writer := &lookingDaily{}
	b.Daily = standup.NewDaily(writer, fakeclock.New(time.Date(2026, time.November, 27, 14, 0, 0, 0, time.UTC)), domain.StandupAt(clockTime(t, 9, 0)), domain.QuietHours{})

	require.NoError(t, b.Recover(t.Context()))
	time.Sleep(100 * time.Millisecond)
	require.Zero(t, writer.looked.Load(), "the catch-up has not finished, so a standup could still miss a decision it is about to write")
	close(held)

	eventually.Until(t, func() bool { return writer.looked.Load() > 0 }, 10*time.Second, time.Millisecond, "the schedule starts once the catch-up is done")
}

func TestDecisionCatchUp_AlwaysClosesItsChannelEvenWhenTheRecordsServiceIsAlreadyClosed(t *testing.T) {
	cfg := teamConfig(t, t.TempDir())
	b, err := New(t.Context(), cfg, slog.New(slog.DiscardHandler), WithStore(memory.NewStore()))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	b.Records.Close()

	b.decisions.catchUp()

	select {
	case <-b.decisions.caught:
	case <-time.After(10 * time.Second):
		t.Fatal("the catch-up channel stayed open, so the daily schedule would never start")
	}
}

func TestClose_AClosedDailyScheduleNeverWakesAgain(t *testing.T) {
	cfg := teamConfig(t, t.TempDir())
	b, err := New(t.Context(), cfg, slog.New(slog.DiscardHandler), WithStore(memory.NewStore()))
	require.NoError(t, err)
	clock := fakeclock.New(time.Date(2026, time.November, 27, 7, 0, 0, 0, time.UTC))
	b.Daily = standup.NewDaily(heldDaily{}, clock, domain.StandupAt(clockTime(t, 9, 0)), domain.QuietHours{})
	b.Daily.Start()
	eventually.Until(t, func() bool { return clock.Calls() == 1 }, 10*time.Second, time.Millisecond)

	require.NoError(t, b.Close())
	clock.Advance(48 * time.Hour)
	time.Sleep(30 * time.Millisecond)

	require.Equal(t, 1, clock.Calls(), "no wake after the bridges closed")
}
