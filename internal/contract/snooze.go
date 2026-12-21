package contract

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
)

func Snoozes(t *testing.T, newStore StoreFactory) {
	t.Helper()
	until := at.Add(4 * time.Hour)

	t.Run("a new store has no snoozes", func(t *testing.T) {
		got, err := newStore(t).Snoozes(t.Context())

		require.NoError(t, err)
		require.Equal(t, map[string]time.Time{}, got.Rows())
	})

	t.Run("a snooze made in another zone reads back equal on every store", func(t *testing.T) {
		s := newStore(t)
		zone := time.FixedZone("CLT", -3*60*60)
		local := at.In(zone)
		snoozed, events := domain.Snoozes{}.Snooze("ask:b2", local.Add(time.Hour), local)
		require.NoError(t, s.SaveSnoozes(t.Context(), snoozed, events...))

		got, err := s.Snoozes(t.Context())

		require.NoError(t, err)
		require.Equal(t, map[string]time.Time{"ask:b2": at.Add(time.Hour)}, got.Rows())
		entries, err := s.After(t.Context(), 0, 10)
		require.NoError(t, err)
		require.Len(t, entries, 1)
		require.Equal(t, at.Add(time.Hour), entries[0].Event.(domain.NeedSnoozed).Until)
	})

	t.Run("saved snoozes come back with their time, and the event is in the feed", func(t *testing.T) {
		s := newStore(t)
		snoozed, events := domain.Snoozes{}.Snooze("ask:b2", until, at)
		snoozed, more := snoozed.Snooze("approval:a1", at.Add(time.Hour), at)
		require.NoError(t, s.SaveSnoozes(t.Context(), snoozed, append(events, more...)...))

		got, err := s.Snoozes(t.Context())

		require.NoError(t, err)
		require.Equal(t, map[string]time.Time{"ask:b2": until, "approval:a1": at.Add(time.Hour)}, got.Active(at))
		entries, err := s.After(t.Context(), 0, 10)
		require.NoError(t, err)
		require.Equal(t, []feed.Entry{
			{Seq: 1, Event: domain.NeedSnoozed{Key: "ask:b2", Until: until, At: at}},
			{Seq: 2, Event: domain.NeedSnoozed{Key: "approval:a1", Until: at.Add(time.Hour), At: at}},
		}, entries)
	})

	t.Run("a snooze then a wake appear in the feed in order and leave no row", func(t *testing.T) {
		s := newStore(t)
		snoozed, events := domain.Snoozes{}.Snooze("ask:b2", until, at)
		require.NoError(t, s.SaveSnoozes(t.Context(), snoozed, events...))
		woken, wakeEvents := snoozed.Wake("ask:b2", at.Add(time.Minute))
		require.NoError(t, s.SaveSnoozes(t.Context(), woken, wakeEvents...))

		got, err := s.Snoozes(t.Context())

		require.NoError(t, err)
		require.Empty(t, got.Rows())
		entries, err := s.After(t.Context(), 0, 10)
		require.NoError(t, err)
		require.Equal(t, []feed.Entry{
			{Seq: 1, Event: domain.NeedSnoozed{Key: "ask:b2", Until: until, At: at}},
			{Seq: 2, Event: domain.NeedWoken{Key: "ask:b2", At: at.Add(time.Minute)}},
		}, entries)
	})

	snoozesNoChange(t, newStore)
	snoozesEnded(t, newStore)
}

func snoozesNoChange(t *testing.T, newStore StoreFactory) {
	t.Helper()
	until := at.Add(4 * time.Hour)

	t.Run("a second save with no change records nothing", func(t *testing.T) {
		s := newStore(t)
		snoozed, events := domain.Snoozes{}.Snooze("ask:b2", until, at)
		require.NoError(t, s.SaveSnoozes(t.Context(), snoozed, events...))
		same, none := snoozed.Snooze("ask:b2", until, at)
		require.Empty(t, none)
		require.NoError(t, s.SaveSnoozes(t.Context(), same, none...))

		got, err := s.Snoozes(t.Context())

		require.NoError(t, err)
		require.Equal(t, map[string]time.Time{"ask:b2": until}, got.Rows())
		entries, err := s.After(t.Context(), 0, 10)
		require.NoError(t, err)
		require.Len(t, entries, 1)
	})

}

func snoozesEnded(t *testing.T, newStore StoreFactory) {
	t.Helper()
	until := at.Add(4 * time.Hour)

	t.Run("a snooze that has ended is dropped by the next save without an event", func(t *testing.T) {
		s := newStore(t)
		first, events := domain.Snoozes{}.Snooze("ask:old", at.Add(time.Hour), at)
		require.NoError(t, s.SaveSnoozes(t.Context(), first, events...))
		later := at.Add(2 * time.Hour)
		second, events := first.Snooze("plan:p1", later.Add(time.Hour), later)
		require.NoError(t, s.SaveSnoozes(t.Context(), second, events...))

		got, err := s.Snoozes(t.Context())

		require.NoError(t, err)
		require.Equal(t, map[string]time.Time{"plan:p1": later.Add(time.Hour)}, got.Rows())
		entries, err := s.After(t.Context(), 0, 10)
		require.NoError(t, err)
		require.Len(t, entries, 2)
	})

	t.Run("a snooze that ends is not hidden any more when it is read back", func(t *testing.T) {
		s := newStore(t)
		snoozed, events := domain.Snoozes{}.Snooze("ask:b2", until, at)
		require.NoError(t, s.SaveSnoozes(t.Context(), snoozed, events...))

		got, err := s.Snoozes(t.Context())

		require.NoError(t, err)
		require.True(t, got.Hides("ask:b2", until.Add(-time.Nanosecond)))
		require.False(t, got.Hides("ask:b2", until))
	})
}
