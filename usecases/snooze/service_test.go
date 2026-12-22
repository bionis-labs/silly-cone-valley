package snooze_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/usecases/snooze"
)

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

var start = time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)

func newService(t *testing.T, needs ...domain.Need) (*snooze.Service, *memory.Store, *clock) {
	t.Helper()
	store, c := memory.NewStore(), &clock{now: start}
	read := func(context.Context) ([]domain.Need, error) { return needs, nil }
	return snooze.New(store, read, domain.StandupOff, c.Now), store, c
}

func approval() domain.Need { return domain.Need{Key: "approval:a1", Kind: domain.NeedApproval} }

func TestSnooze_HidesTheNeedFromActive(t *testing.T) {
	svc, _, c := newService(t, approval())

	until, err := svc.Snooze(t.Context(), "approval:a1", "hour")

	require.NoError(t, err)
	require.Equal(t, start.Add(time.Hour), until)
	active, err := svc.Active(t.Context())
	require.NoError(t, err)
	require.Equal(t, map[string]time.Time{"approval:a1": until}, active.Rows())
	shown, err := svc.Visible(t.Context(), []domain.Need{approval()})
	require.NoError(t, err)
	require.Empty(t, shown)
	c.Advance(time.Hour)
	shown, err = svc.Visible(t.Context(), []domain.Need{approval()})
	require.NoError(t, err)
	require.Equal(t, []domain.Need{approval()}, shown, "the need is back when the hour is over")
}

func TestSnooze_RefusesAKeyThatIsNotANeed(t *testing.T) {
	svc, store, _ := newService(t, approval())

	_, err := svc.Snooze(t.Context(), "approval:gone", "hour")

	require.ErrorIs(t, err, domain.ErrConflict)
	require.ErrorContains(t, err, "that is not waiting for you now")
	saved, err := store.Snoozes(t.Context())
	require.NoError(t, err)
	require.Empty(t, saved.Rows())
}

func TestSnooze_RefusesAnUnknownChoice(t *testing.T) {
	svc, _, _ := newService(t, approval())

	_, err := svc.Snooze(t.Context(), "approval:a1", "next week")

	require.ErrorIs(t, err, domain.ErrInvalid)
	require.ErrorContains(t, err, "is not hour, four_hours or tomorrow")
}

func TestSnooze_RefusesLaneGitHubDoneAndBrief(t *testing.T) {
	for _, kind := range []domain.NeedKind{domain.NeedLane, domain.NeedGitHub, domain.NeedDone, domain.NeedBrief} {
		svc, store, _ := newService(t, domain.Need{Key: "k:" + string(kind), Kind: kind})

		_, err := svc.Snooze(t.Context(), "k:"+string(kind), "hour")

		require.ErrorIs(t, err, domain.ErrConflict, kind)
		require.ErrorContains(t, err, "that cannot be snoozed", kind)
		saved, err := store.Snoozes(t.Context())
		require.NoError(t, err)
		require.Empty(t, saved.Rows(), kind)
	}
}

func TestSnooze_PrunesRowsPastTheirTime(t *testing.T) {
	ask := domain.Need{Key: "ask:b2", Kind: domain.NeedAsk}
	svc, store, c := newService(t, approval(), ask)
	_, err := svc.Snooze(t.Context(), "approval:a1", "hour")
	require.NoError(t, err)
	c.Advance(2 * time.Hour)

	later, err := svc.Snooze(t.Context(), "ask:b2", "hour")

	require.NoError(t, err)
	saved, err := store.Snoozes(t.Context())
	require.NoError(t, err)
	require.Equal(t, map[string]time.Time{"ask:b2": later}, saved.Rows())
}

type meetingStore struct {
	*memory.Store
	mu      sync.Mutex
	arrived int
	met     chan struct{}
}

func (m *meetingStore) Snoozes(ctx context.Context) (domain.Snoozes, error) {
	held, err := m.Store.Snoozes(ctx)
	m.mu.Lock()
	m.arrived++
	if m.arrived == 2 {
		close(m.met)
	}
	m.mu.Unlock()
	select {
	case <-m.met:
	case <-time.After(300 * time.Millisecond):
	}
	return held, err
}

func TestSnooze_TwoAtOnceBothSurvive(t *testing.T) {
	ask := domain.Need{Key: "ask:b2", Kind: domain.NeedAsk}
	store := &meetingStore{Store: memory.NewStore(), met: make(chan struct{})}
	c := &clock{now: start}
	svc := snooze.New(store, func(context.Context) ([]domain.Need, error) { return []domain.Need{approval(), ask}, nil }, domain.StandupOff, c.Now)
	var wg sync.WaitGroup
	for _, key := range []string{"approval:a1", "ask:b2"} {
		wg.Go(func() {
			_, err := svc.Snooze(t.Context(), key, "hour")
			require.NoError(t, err)
		})
	}
	wg.Wait()

	saved, err := store.Store.Snoozes(t.Context())

	require.NoError(t, err)
	require.Len(t, saved.Rows(), 2, "the second snooze waited for the first to be saved")
}

func TestSnooze_TomorrowComesFromTheStandupTimeInTheClocksZone(t *testing.T) {
	zone := time.FixedZone("CLT", -3*60*60)
	store, c := memory.NewStore(), &clock{now: time.Date(2026, 12, 21, 23, 30, 0, 0, zone)}
	at, err := domain.NewTimeOfDay(8*60 + 30)
	require.NoError(t, err)
	svc := snooze.New(store, func(context.Context) ([]domain.Need, error) { return []domain.Need{approval()}, nil }, domain.StandupAt(at), c.Now)

	until, err := svc.Snooze(t.Context(), "approval:a1", "tomorrow")

	require.NoError(t, err)
	require.True(t, time.Date(2026, 12, 22, 8, 30, 0, 0, zone).Equal(until))
}

func TestWake_ShowsItAgainAndASecondWakeIsANoOp(t *testing.T) {
	svc, store, _ := newService(t, approval())
	_, err := svc.Snooze(t.Context(), "approval:a1", "four_hours")
	require.NoError(t, err)

	require.NoError(t, svc.Wake(t.Context(), "approval:a1"))
	require.NoError(t, svc.Wake(t.Context(), "approval:a1"))
	require.NoError(t, svc.Wake(t.Context(), "approval:never"))

	shown, err := svc.Visible(t.Context(), []domain.Need{approval()})
	require.NoError(t, err)
	require.Equal(t, []domain.Need{approval()}, shown)
	entries, err := store.After(t.Context(), 0, 10)
	require.NoError(t, err)
	require.Len(t, entries, 2, "one snoozed and one woken")
}

func TestSnooze_AnApprovalIsSnoozedNoLaterThanAnHourBeforeItExpires(t *testing.T) {
	card := domain.Need{Key: "approval:a1", Kind: domain.NeedApproval, Expires: start.Add(3 * time.Hour)}
	svc, _, _ := newService(t, card)

	until, err := svc.Snooze(t.Context(), "approval:a1", "four_hours")

	require.NoError(t, err)
	require.Equal(t, start.Add(2*time.Hour), until)
	active, err := svc.Active(t.Context())
	require.NoError(t, err)
	require.Equal(t, map[string]time.Time{"approval:a1": until}, active.Rows())
}

func TestSnooze_AConfirmationOfACardIsClampedTooAndALongerLifeLeavesTheChoiceAlone(t *testing.T) {
	confirmation := domain.Need{Key: "confirmation:c1", Kind: domain.NeedApproval, Expires: start.Add(3 * time.Hour)}
	roomy := domain.Need{Key: "approval:a2", Kind: domain.NeedApproval, Expires: start.Add(24 * time.Hour)}
	svc, _, _ := newService(t, confirmation, roomy)

	clamped, err := svc.Snooze(t.Context(), "confirmation:c1", "tomorrow")
	require.NoError(t, err)
	kept, err := svc.Snooze(t.Context(), "approval:a2", "four_hours")
	require.NoError(t, err)

	require.Equal(t, start.Add(2*time.Hour), clamped)
	require.Equal(t, start.Add(4*time.Hour), kept)
}

func TestSnooze_ARequestThatExpiresInUnderAnHourIsRefused(t *testing.T) {
	card := domain.Need{Key: "approval:a1", Kind: domain.NeedApproval, Expires: start.Add(30 * time.Minute)}
	svc, store, _ := newService(t, card)

	_, err := svc.Snooze(t.Context(), "approval:a1", "hour")

	require.ErrorIs(t, err, domain.ErrConflict)
	require.ErrorContains(t, err, "that request expires too soon to snooze")
	saved, err := store.Snoozes(t.Context())
	require.NoError(t, err)
	require.Empty(t, saved.Rows())
}

func newReadingService(t *testing.T, needs *[]domain.Need) (*snooze.Service, *memory.Store, *clock) {
	t.Helper()
	store, c := memory.NewStore(), &clock{now: start}
	return snooze.New(store, func(context.Context) ([]domain.Need, error) { return *needs, nil }, domain.StandupOff, c.Now), store, c
}

func eventNames(t *testing.T, store *memory.Store) []string {
	t.Helper()
	entries, err := store.After(t.Context(), 0, 100)
	require.NoError(t, err)
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Event.EventName())
	}
	return names
}

func TestVisible_ASnoozeEndsWithItsNeedSoTheNextNeedWithTheSameKeyIsShown(t *testing.T) {
	plan := domain.Need{Key: "goal:g1:plan", Kind: domain.NeedPlan}
	current := []domain.Need{plan}
	svc, store, _ := newReadingService(t, &current)
	_, err := svc.Snooze(t.Context(), plan.Key, "four_hours")
	require.NoError(t, err)

	shown, err := svc.Visible(t.Context(), nil)
	require.NoError(t, err)
	require.Empty(t, shown)
	active, err := svc.Active(t.Context())
	require.NoError(t, err)
	require.Empty(t, active.Rows(), "the snooze went with the plan the owner sent back")
	require.Equal(t, []string{"need.snoozed", "need.woken"}, eventNames(t, store))

	again, err := svc.Visible(t.Context(), []domain.Need{plan})
	require.NoError(t, err)
	require.Equal(t, []domain.Need{plan}, again, "the new plan with the same key is not hidden")
	require.Equal(t, []string{"need.snoozed", "need.woken"}, eventNames(t, store), "nothing more was written")
}

func TestVisible_WritesNothingWhileTheSnoozedNeedIsStillThere(t *testing.T) {
	svc, store, _ := newService(t, approval())
	_, err := svc.Snooze(t.Context(), "approval:a1", "hour")
	require.NoError(t, err)

	for range 3 {
		shown, err := svc.Visible(t.Context(), []domain.Need{approval(), {Key: "ask:b2", Kind: domain.NeedAsk}})
		require.NoError(t, err)
		require.Equal(t, []domain.Need{{Key: "ask:b2", Kind: domain.NeedAsk}}, shown)
	}

	require.Equal(t, []string{"need.snoozed"}, eventNames(t, store))
}

type failingSave struct{ *memory.Store }

func (failingSave) SaveSnoozes(context.Context, domain.Snoozes, ...domain.Event) error {
	return errors.New("the disk is full")
}

func TestVisible_StillFiltersRightWhenTheWriteFails(t *testing.T) {
	store := memory.NewStore()
	require.NoError(t, store.SaveSnoozes(t.Context(), domain.RestoreSnoozes(map[string]time.Time{"goal:g1:plan": start.Add(time.Hour), "approval:a1": start.Add(time.Hour)})))
	c := &clock{now: start}
	svc := snooze.New(failingSave{store}, func(context.Context) ([]domain.Need, error) { return nil, nil }, domain.StandupOff, c.Now)

	shown, err := svc.Visible(t.Context(), []domain.Need{{Key: "approval:a1"}, {Key: "ask:b2"}})

	require.NoError(t, err)
	require.Equal(t, []domain.Need{{Key: "ask:b2"}}, shown, "the approval that still waits stays asleep though the plan's snooze could not be dropped")
}

func TestSnooze_LetsGoOfSnoozesWhoseNeedIsGoneAndSaysSo(t *testing.T) {
	plan := domain.Need{Key: "goal:g1:plan", Kind: domain.NeedPlan}
	ask := domain.Need{Key: "ask:b2", Kind: domain.NeedAsk}
	current := []domain.Need{plan, ask}
	svc, store, _ := newReadingService(t, &current)
	_, err := svc.Snooze(t.Context(), plan.Key, "four_hours")
	require.NoError(t, err)
	current = []domain.Need{ask}

	later, err := svc.Snooze(t.Context(), ask.Key, "hour")

	require.NoError(t, err)
	saved, err := store.Snoozes(t.Context())
	require.NoError(t, err)
	require.Equal(t, map[string]time.Time{"ask:b2": later}, saved.Rows())
	require.Equal(t, []string{"need.snoozed", "need.woken", "need.snoozed"}, eventNames(t, store))
}
