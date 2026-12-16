package wrap_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
	"github.com/bionis-labs/silly-cone-valley/usecases/wrap"
)

const (
	taskA = "11111111-1111-4111-8111-111111111111"
	taskB = "22222222-2222-4222-8222-222222222222"
	goalA = "33333333-3333-4333-8333-333333333333"
	goalB = "44444444-4444-4444-8444-444444444444"
)

type log struct {
	entries []feed.Entry
	served  int
	err     error
}

func (l *log) After(_ context.Context, seq uint64, limit int) ([]feed.Entry, error) {
	if l.err != nil {
		return nil, l.err
	}
	var out []feed.Entry
	for _, e := range l.entries {
		if e.Seq > seq && len(out) < limit {
			out = append(out, e)
		}
	}
	l.served += len(out)
	return out, nil
}

func (l *log) add(e domain.Event) {
	l.entries = append(l.entries, feed.Entry{Seq: uint64(len(l.entries) + 1), Event: e})
}

type goals []goal.GoalView

func (g goals) List(context.Context) (goal.GoalList, error) { return goal.GoalList{Goals: g}, nil }

type receipts map[string][]task.ReceiptView

func (r receipts) Receipts(_ context.Context, id string) ([]task.ReceiptView, error) {
	return r[id], nil
}

type recs []records.Entry

func (r recs) List(context.Context, records.ListInput) (records.Listing, error) {
	return records.Listing{Records: r}, nil
}

type board struct{ board domain.Board }

func (b board) Snapshot(context.Context) (domain.Board, error) { return b.board, nil }

type fixture struct {
	log      *log
	goals    goals
	receipts receipts
	recs     recs
	board    domain.Board
	now      time.Time
}

func (f fixture) service() *wrap.Service {
	return wrap.New(wrap.Sources{Events: f.log, Goals: f.goals, Receipts: f.receipts, Records: f.recs, Board: board{f.board}}, func() time.Time { return f.now })
}

func zone(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("America/Santiago")
	if err != nil {
		t.Skipf("no zone database: %v", err)
	}
	return loc
}

func newFixture(t *testing.T) (fixture, domain.Week, *time.Location) {
	z := zone(t)
	week, err := domain.ParseWeek("2026-W50", z)
	require.NoError(t, err)
	return fixture{log: &log{}, board: domain.EmptyBoard(), now: time.Date(2026, 12, 14, 9, 0, 0, 0, z)}, week, z
}

func TestOf_CountsTheWeeksShipmentsVerifiedTasksPeopleAndRooms(t *testing.T) {
	f, week, z := newFixture(t)
	at := func(day, hour int) time.Time { return time.Date(2026, 12, day, hour, 0, 0, 0, z) }
	f.log.add(domain.TaskVerified{TaskScope: domain.TaskScope{TaskID: taskA}, At: at(1, 10)})
	f.log.add(domain.TaskStarted{TaskScope: domain.TaskScope{TaskID: taskA}, PersonaID: "dinesh", At: at(8, 9)})
	f.log.add(domain.TaskStarted{TaskScope: domain.TaskScope{TaskID: taskB}, PersonaID: "dinesh", At: at(9, 9)})
	f.log.add(domain.TaskStarted{TaskScope: domain.TaskScope{TaskID: taskB}, PersonaID: "gilfoyle", At: at(9, 9)})
	f.log.add(domain.TaskVerified{TaskScope: domain.TaskScope{TaskID: taskB}, At: at(9, 12)})
	f.log.add(domain.GoalShipped{GoalScope: domain.GoalScope{GoalID: goalA}, At: at(10, 12)})
	f.log.add(domain.GoalPublished{GoalScope: domain.GoalScope{GoalID: goalB}, At: at(11, 12)})
	f.log.add(domain.ReceiptRecorded{TaskScope: domain.TaskScope{TaskID: taskB}, ReceiptID: "r1", Gate: "review", At: at(9, 11)})
	f.log.add(domain.ReceiptRecorded{TaskScope: domain.TaskScope{TaskID: taskB}, ReceiptID: "r0", Gate: "review", At: at(2, 11)})
	f.log.add(domain.TaskVerified{TaskScope: domain.TaskScope{TaskID: taskA}, At: at(15, 10)})
	f.goals = goals{{ID: goalA, Brief: "Ship the thing\nmore", Total: 5, Cancelled: 1}, {ID: goalB, Brief: "Research it", Total: 2}}
	f.receipts = receipts{taskB: {{ID: "r1", Review: &task.ReviewReceiptView{Reviewer: "jared"}}, {ID: "r0", Review: &task.ReviewReceiptView{Reviewer: "erlich"}}}}

	got, err := f.service().Of(t.Context(), week)

	require.NoError(t, err)
	require.False(t, got.Current)
	require.Equal(t, 1, got.Verified)
	require.Equal(t, []wrap.Shipment{
		{Goal: goalA, Title: "Ship the thing", Tasks: 4, At: at(10, 12)},
		{Goal: goalB, Title: "Research it", Tasks: 2, At: at(11, 12), Published: true},
	}, got.Shipments)
	require.Equal(t, 0, got.Biggest)
	require.Equal(t, wrap.Leaders{Count: 2, Persona: []domain.PersonaID{"dinesh"}}, got.Busiest)
	require.Equal(t, wrap.Leaders{Count: 1, Persona: []domain.PersonaID{"jared"}}, got.Reviewers)
}

func TestOf_ASundayNightEventBelongsToThatWeekWhateverUTCSays(t *testing.T) {
	f, week, z := newFixture(t)
	f.log.add(domain.TaskVerified{TaskScope: domain.TaskScope{TaskID: taskA}, At: time.Date(2026, 12, 13, 23, 30, 0, 0, z).UTC()})
	f.log.add(domain.TaskVerified{TaskScope: domain.TaskScope{TaskID: taskB}, At: time.Date(2026, 12, 14, 0, 30, 0, 0, z).UTC()})

	got, err := f.service().Of(t.Context(), week)

	require.NoError(t, err)
	require.Equal(t, 1, got.Verified)
	require.Equal(t, 1, got.Days[6].Verified)
}

func TestOf_ReadsAFewEventsOfAHugeLogByLookingForTheWeek(t *testing.T) {
	f, week, z := newFixture(t)
	start := time.Date(2026, 10, 1, 0, 0, 0, 0, z)
	for i := range 5000 {
		f.log.add(domain.TaskStarted{TaskScope: domain.TaskScope{TaskID: taskA}, PersonaID: "dinesh", At: start.Add(time.Duration(i) * 30 * time.Minute)})
	}

	got, err := f.service().Of(t.Context(), week)

	require.NoError(t, err)
	require.Equal(t, 336, got.Busiest.Count)
	require.Less(t, f.log.served, 2000)
}

func TestOf_AnEmptyWeekHasNothingToCount(t *testing.T) {
	f, week, _ := newFixture(t)

	got, err := f.service().Of(t.Context(), week)

	require.NoError(t, err)
	require.Equal(t, 0, got.Verified)
	require.Empty(t, got.Shipments)
	require.Empty(t, got.Busiest.Persona)
	require.Empty(t, got.Rooms)
	require.Nil(t, got.Longest)
	require.NotNil(t, got.Decisions)
}

func TestOf_TiesAtTheTopAreAllNamedUpToThree(t *testing.T) {
	f, week, z := newFixture(t)
	for _, who := range []domain.PersonaID{"a", "b", "c", "d"} {
		f.log.add(domain.TaskStarted{TaskScope: domain.TaskScope{TaskID: taskA}, PersonaID: who, At: time.Date(2026, 12, 8, 9, 0, 0, 0, z)})
	}

	got, err := f.service().Of(t.Context(), week)

	require.NoError(t, err)
	require.Equal(t, []domain.PersonaID{"a", "b", "c"}, got.Busiest.Persona)
}

func TestOf_TheCurrentWeekIsMarkedAndAFutureWeekIsRefused(t *testing.T) {
	f, _, z := newFixture(t)
	current := domain.WeekOf(f.now, z)

	got, err := f.service().Of(t.Context(), current)
	require.NoError(t, err)
	require.True(t, got.Current)

	_, err = f.service().Of(t.Context(), current.Plus(1))
	require.ErrorIs(t, err, wrap.ErrFuture)
}

func TestOf_TheLongestGameIsSaidToBeThisWeeksOnlyWhenItWasPlayedThisWeek(t *testing.T) {
	f, week, z := newFixture(t)
	game := func(id string, at time.Time) domain.Board {
		g, err := domain.ParseGame(id, []string{"dinesh", "gilfoyle"}, []domain.CatchInput{{Persona: "dinesh", Colour: "blue"}, {Persona: "dinesh", Colour: "blue"}, {Persona: "dinesh", Colour: "yellow"}})
		require.NoError(t, err)
		next, _, err := domain.EmptyBoard().Record(g, at)
		require.NoError(t, err)
		return next
	}
	f.board = game("a", time.Date(2026, 12, 9, 12, 0, 0, 0, z))
	inside, err := f.service().Of(t.Context(), week)
	require.NoError(t, err)
	f.board = game("b", time.Date(2026, 11, 2, 12, 0, 0, 0, z))
	outside, err := f.service().Of(t.Context(), week)
	require.NoError(t, err)

	require.True(t, inside.Longest.ThisWeek)
	require.Equal(t, 2, inside.Longest.Streak)
	require.False(t, outside.Longest.ThisWeek)
	require.Equal(t, []domain.PersonaID{"dinesh", "gilfoyle"}, outside.Longest.Players)
}

func TestOf_DecisionsAreTheReadableRecordsCreatedInTheWeekOldestFirst(t *testing.T) {
	f, week, z := newFixture(t)
	f.recs = recs{
		{ID: "d2", Title: "Second", Created: time.Date(2026, 12, 11, 9, 0, 0, 0, z), Readable: true},
		{ID: "old", Title: "Old", Created: time.Date(2026, 12, 1, 9, 0, 0, 0, z), Readable: true},
		{ID: "d1", Title: "First", Created: time.Date(2026, 12, 8, 9, 0, 0, 0, z), Readable: true},
		{ID: "hidden", Title: "Hidden", Created: time.Date(2026, 12, 9, 9, 0, 0, 0, z)},
	}

	got, err := f.service().Of(t.Context(), week)

	require.NoError(t, err)
	require.Equal(t, []string{"d1", "d2"}, []string{got.Decisions[0].ID, got.Decisions[1].ID})
	require.Len(t, got.Decisions, 2)
}

func TestOf_AReadErrorIsReturnedAndNotACountOfZero(t *testing.T) {
	f, week, _ := newFixture(t)
	f.log.err = errors.New("the log cannot be read")

	_, err := f.service().Of(t.Context(), week)

	require.Error(t, err)
}

func TestOf_AReviewOfATaskThatIsGoneIsLeftOutAndTheRestStillCount(t *testing.T) {
	f, week, z := newFixture(t)
	at := time.Date(2026, 12, 9, 11, 0, 0, 0, z)
	f.log.add(domain.ReceiptRecorded{TaskScope: domain.TaskScope{TaskID: taskA}, ReceiptID: "gone", Gate: "review", At: at})
	f.log.add(domain.ReceiptRecorded{TaskScope: domain.TaskScope{TaskID: taskB}, ReceiptID: "r1", Gate: "review", At: at})
	f.receipts = receipts{taskB: {{ID: "r1", Review: &task.ReviewReceiptView{Reviewer: "jared"}}}}

	got, err := f.service().Of(t.Context(), week)

	require.NoError(t, err)
	require.Equal(t, []domain.PersonaID{"jared"}, got.Reviewers.Persona)
}
