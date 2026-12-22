package domain_test

import (
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestSnoozeUntil_HourAndFourHours(t *testing.T) {
	loc := santiago(t)
	now := time.Date(2026, 12, 21, 10, 15, 0, 0, loc)

	require.Equal(t, now.Add(time.Hour), domain.SnoozeUntil(now, domain.SnoozeHour, domain.StandupOff, loc))
	require.Equal(t, now.Add(4*time.Hour), domain.SnoozeUntil(now, domain.SnoozeFourHours, domain.StandupOff, loc))
}

func TestSnoozeUntil_TomorrowUsesTheStandupTime(t *testing.T) {
	loc := santiago(t)
	now := time.Date(2026, 12, 21, 23, 30, 0, 0, loc)

	got := domain.SnoozeUntil(now, domain.SnoozeTomorrow, domain.StandupAt(tod(t, 8, 30)), loc)

	require.Equal(t, time.Date(2026, 12, 22, 8, 30, 0, 0, loc), got)
}

func TestSnoozeUntil_TomorrowIsCountedInTheLocationEvenWhenNowIsInUTC(t *testing.T) {
	loc := santiago(t)
	now := time.Date(2026, 12, 22, 2, 30, 0, 0, time.UTC)

	got := domain.SnoozeUntil(now, domain.SnoozeTomorrow, domain.StandupAt(tod(t, 8, 30)), loc)

	require.Equal(t, time.Date(2026, 12, 22, 8, 30, 0, 0, loc), got)
}

func TestSnoozes_SnoozeStoresTheTimeInUTC(t *testing.T) {
	loc := santiago(t)
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, loc)
	until := now.Add(time.Hour)

	snoozed, events := domain.Snoozes{}.Snooze("ask:b2", until, now)

	require.Equal(t, map[string]time.Time{"ask:b2": until.UTC()}, snoozed.Rows())
	require.Equal(t, []domain.Event{domain.NeedSnoozed{Key: "ask:b2", Until: until.UTC(), At: now}}, events)
}

func TestSnoozeUntil_TomorrowWithStandupOffIsNine(t *testing.T) {
	loc := santiago(t)
	now := time.Date(2026, 12, 21, 14, 0, 0, 0, loc)

	got := domain.SnoozeUntil(now, domain.SnoozeTomorrow, domain.StandupOff, loc)

	require.Equal(t, time.Date(2026, 12, 22, 9, 0, 0, 0, loc), got)
}

func TestSnoozeUntil_TomorrowAcrossDST(t *testing.T) {
	loc := santiago(t)
	now := time.Date(2026, 9, 5, 12, 0, 0, 0, loc)

	got := domain.SnoozeUntil(now, domain.SnoozeTomorrow, domain.StandupAt(tod(t, 8, 30)), loc)

	require.Equal(t, time.Date(2026, 9, 6, 8, 30, 0, 0, loc), got)
	require.Equal(t, 8, got.In(loc).Hour())
	require.Equal(t, 30, got.In(loc).Minute())
	require.Equal(t, 19*time.Hour+30*time.Minute, got.Sub(now), "the clocks moved forward an hour in between")
}

func TestSnoozeUntil_TomorrowIsNeverWithinTheHour(t *testing.T) {
	loc := santiago(t)
	now := time.Date(2026, 12, 21, 23, 30, 0, 0, loc)

	got := domain.SnoozeUntil(now, domain.SnoozeTomorrow, domain.StandupAt(tod(t, 0, 15)), loc)

	require.Equal(t, now.Add(time.Hour), got)
}

func TestParseSnoozeChoice_KnowsTheThreeChoicesAndRefusesTheRest(t *testing.T) {
	for _, choice := range []domain.SnoozeChoice{domain.SnoozeHour, domain.SnoozeFourHours, domain.SnoozeTomorrow} {
		got, err := domain.ParseSnoozeChoice(string(choice))
		require.NoError(t, err)
		require.Equal(t, choice, got)
	}

	_, err := domain.ParseSnoozeChoice("week")
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestSnoozes_HidesUntilTheTimePasses(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	until := now.Add(time.Hour)

	snoozed, events := domain.Snoozes{}.Snooze("approval:a1", until, now)

	require.Equal(t, []domain.Event{domain.NeedSnoozed{Key: "approval:a1", Until: until, At: now}}, events)
	require.Equal(t, "need.snoozed", events[0].EventName())
	require.True(t, snoozed.Hides("approval:a1", now))
	require.True(t, snoozed.Hides("approval:a1", until.Add(-time.Nanosecond)))
	require.False(t, snoozed.Hides("approval:a1", until))
	require.False(t, snoozed.Hides("ask:b2", now))
	require.Equal(t, map[string]time.Time{"approval:a1": until}, snoozed.Active(now))
	require.Empty(t, snoozed.Active(until))
}

func TestSnoozes_SnoozingAgainReplacesTheTime(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	first, _ := domain.Snoozes{}.Snooze("ask:b2", now.Add(time.Hour), now)

	second, events := first.Snooze("ask:b2", now.Add(4*time.Hour), now)

	require.Equal(t, map[string]time.Time{"ask:b2": now.Add(4 * time.Hour)}, second.Active(now))
	require.Equal(t, []domain.Event{domain.NeedSnoozed{Key: "ask:b2", Until: now.Add(4 * time.Hour), At: now}}, events)
	require.Equal(t, map[string]time.Time{"ask:b2": now.Add(time.Hour)}, first.Active(now), "the earlier value is not changed")

	same, none := second.Snooze("ask:b2", now.Add(4*time.Hour), now)
	require.Empty(t, none, "the same time again records nothing")
	require.Equal(t, second.Active(now), same.Active(now))
}

func TestSnoozes_SnoozingDropsRowsThatAlreadyEndedWithoutAnEvent(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	old := domain.RestoreSnoozes(map[string]time.Time{"ask:old": now.Add(-time.Minute), "ask:kept": now.Add(time.Hour)})

	next, events := old.Snooze("plan:p1", now.Add(time.Hour), now)

	require.Len(t, events, 1)
	require.Equal(t, map[string]time.Time{"ask:kept": now.Add(time.Hour), "plan:p1": now.Add(time.Hour)}, next.Rows())
}

func TestSnoozes_ATimeAlreadyPastSnoozesNothing(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)

	next, events := domain.Snoozes{}.Snooze("ask:b2", now, now)

	require.Empty(t, events)
	require.Empty(t, next.Rows())
}

func TestSnoozes_WakeShowsAgainAndRecordsOnlyWhenSnoozed(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	snoozed, _ := domain.Snoozes{}.Snooze("ask:b2", now.Add(time.Hour), now)

	woken, events := snoozed.Wake("ask:b2", now.Add(time.Minute))

	require.False(t, woken.Hides("ask:b2", now.Add(time.Minute)))
	require.Equal(t, []domain.Event{domain.NeedWoken{Key: "ask:b2", At: now.Add(time.Minute)}}, events)
	require.Equal(t, "need.woken", events[0].EventName())
	require.True(t, snoozed.Hides("ask:b2", now), "the earlier value is not changed")

	again, none := woken.Wake("ask:b2", now.Add(2*time.Minute))
	require.Empty(t, none)
	require.Empty(t, again.Rows())

	_, unknown := snoozed.Wake("ask:other", now)
	require.Empty(t, unknown)
}

func TestSnoozes_WakingARowThatEndedRecordsNothing(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	ended := domain.RestoreSnoozes(map[string]time.Time{"ask:b2": now.Add(-time.Minute)})

	next, events := ended.Wake("ask:b2", now)

	require.Empty(t, events)
	require.Empty(t, next.Rows())
}

func TestSnoozes_WithoutKeepsOrderAndDropsOnlySnoozedKeys(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	snoozed := domain.RestoreSnoozes(map[string]time.Time{"b": now.Add(time.Hour), "d": now.Add(-time.Hour)})
	needs := []domain.Need{{Key: "a"}, {Key: "b"}, {Key: "c"}, {Key: "d"}}

	got := snoozed.Without(needs, now)

	require.Equal(t, []domain.Need{{Key: "a"}, {Key: "c"}, {Key: "d"}}, got)
	require.Equal(t, []domain.Need{{Key: "a"}, {Key: "b"}, {Key: "c"}, {Key: "d"}}, needs, "the list given is not changed")
}

func TestSnoozable_EveryKindOfNeedMatchesTheSharedGolden(t *testing.T) {
	raw, err := os.ReadFile("testdata/needs_wire.json")
	require.NoError(t, err)
	var file struct {
		Snoozable []struct {
			Kind      domain.NeedKind `json:"kind"`
			Snoozable bool            `json:"snoozable"`
		} `json:"snoozable"`
	}
	require.NoError(t, json.Unmarshal(raw, &file))
	expected := map[domain.NeedKind]bool{}
	for _, entry := range file.Snoozable {
		_, repeated := expected[entry.Kind]
		require.False(t, repeated, "the golden names %s twice", entry.Kind)
		expected[entry.Kind] = entry.Snoozable
	}
	for _, kind := range domain.NeedKinds {
		want, listed := expected[kind]
		require.True(t, listed, "the golden says nothing about the kind %s", kind)
		require.Equal(t, want, domain.Snoozable(kind), kind)
	}
	require.Len(t, expected, len(domain.NeedKinds), "the golden names a kind the engine does not know")
}

func TestSnoozable_AKindNobodyDecidedOnIsNotSnoozable(t *testing.T) {
	require.False(t, domain.Snoozable("brand_new"))
}

func TestSnoozeBeforeExpiry_NeverWakesLaterThanAnHourBeforeTheCardDies(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	expires := now.Add(3 * time.Hour)

	clamped, ok := domain.SnoozeBeforeExpiry(now.Add(4*time.Hour), expires, now)
	require.True(t, ok)
	require.Equal(t, now.Add(2*time.Hour), clamped)

	early, ok := domain.SnoozeBeforeExpiry(now.Add(time.Hour), expires, now)
	require.True(t, ok)
	require.Equal(t, now.Add(time.Hour), early)

	none, ok := domain.SnoozeBeforeExpiry(now.Add(4*time.Hour), time.Time{}, now)
	require.True(t, ok)
	require.Equal(t, now.Add(4*time.Hour), none, "a need that does not expire is left alone")
}

func TestSnoozeBeforeExpiry_ACardWithUnderAnHourLeftCannotBeSnoozed(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)

	for _, left := range []time.Duration{time.Hour, 30 * time.Minute, -time.Minute} {
		_, ok := domain.SnoozeBeforeExpiry(now.Add(time.Hour), now.Add(left), now)
		require.False(t, ok, left)
	}
	_, ok := domain.SnoozeBeforeExpiry(now.Add(time.Hour), now.Add(time.Hour+time.Second), now)
	require.True(t, ok)
}

func TestSnoozes_DropEndedLetsGoOfASnoozeWhoseNeedIsGoneAndSaysSo(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	held := domain.RestoreSnoozes(map[string]time.Time{"goal:g1:plan": now.Add(time.Hour), "ask:a1": now.Add(time.Hour), "ask:over": now.Add(-time.Minute)})

	next, events := held.DropEnded([]domain.Need{{Key: "ask:a1"}}, now)

	require.Equal(t, []domain.Event{domain.NeedWoken{Key: "goal:g1:plan", At: now}}, events)
	require.Equal(t, map[string]time.Time{"ask:a1": now.Add(time.Hour)}, next.Rows())
	again, none := next.DropEnded([]domain.Need{{Key: "ask:a1"}}, now)
	require.Empty(t, none)
	require.Equal(t, next.Rows(), again.Rows())
}
