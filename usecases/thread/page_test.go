package thread_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/thread"
)

type goalCards []thread.GoalCard

func (g goalCards) Cards(context.Context) ([]thread.GoalCard, error) { return g, nil }

func runID(n int) string { return fmt.Sprintf("%08x-aaaa-4aaa-8aaa-aaaaaaaaaaaa", n) }

type pagedFixture struct {
	reader   *countingReader
	cards    goalCards
	expected []string
}

func labelOf(item thread.Item) string {
	if item.Goal != nil {
		return fmt.Sprintf("goal:%s@%d", item.Goal.ID, item.Seq)
	}
	return fmt.Sprintf("%s:%s@%d", item.Kind, item.Run, item.Seq)
}

func pagedHistory(runs int) pagedFixture {
	reader := newCountingReader()
	var f pagedFixture
	f.reader = reader
	for i := 1; i <= runs; i++ {
		id := runID(i)
		reader.runs = append(reader.runs, run.RunView{ID: id, PersonaID: "erlich", State: "ended", Detached: true})
		base := uint64(10 * i)
		reader.add(id, said(base+1, id, domain.RoleOwner, fmt.Sprintf("question %d", i)), said(base+2, id, domain.RoleAssistant, fmt.Sprintf("answer %d", i)), endedAt(base+3, id, startOfTime))
		f.expected = append(f.expected, fmt.Sprintf("owner:%s@%d", id, base+1), fmt.Sprintf("persona:%s@%d", id, base+2))
		if i%7 == 0 {
			card := thread.GoalCard{Seq: base + 5, Goal: goal.GoalView{ID: fmt.Sprintf("g%d", i)}}
			f.cards = append(f.cards, card)
			f.expected = append(f.expected, fmt.Sprintf("goal:g%d@%d", i, base+5))
		}
	}
	late := runID(5)
	reader.add(late, said(9000, late, domain.RoleAssistant, "the old run woke up"))
	f.expected = append(f.expected, fmt.Sprintf("persona:%s@9000", late))
	return f
}

func (f pagedFixture) read(t *testing.T, r *rig, runsPerPage int) (pages [][]string, last thread.View) {
	t.Helper()
	r.svc.WithReader(f.reader, f.cards)
	var cursor thread.Cursor
	for range 1000 {
		view, err := r.svc.ThreadPage(t.Context(), "erlich", thread.Page{Before: cursor, Runs: runsPerPage})
		require.NoError(t, err)
		var labels []string
		for _, item := range view.Items {
			if item.Kind != thread.ItemQueued {
				labels = append(labels, labelOf(item))
			}
		}
		pages = append(pages, labels)
		last = view
		if view.Next.IsZero() {
			return pages, last
		}
		cursor = view.Next
	}
	t.Fatal("the pages never ended")
	return nil, thread.View{}
}

func TestThreadPage_TheNewestPageHoldsTheNewestRunsAndOlderPagesTileTheRestWithNothingLostOrRepeated(t *testing.T) {
	r := newRig(t)
	f := pagedHistory(130)

	pages, _ := f.read(t, r, 0)

	require.Len(t, pages, 3, "130 runs at 50 a page")
	var all []string
	for _, page := range pages {
		all = append(all, page...)
	}
	require.ElementsMatch(t, f.expected, all, "every message and card the whole view showed, each once")
	require.Contains(t, pages[0], fmt.Sprintf("owner:%s@%d", runID(130), 1301), "the newest page has the newest run")
	require.NotContains(t, pages[0], fmt.Sprintf("owner:%s@%d", runID(80), 801))
	require.Contains(t, pages[1], fmt.Sprintf("owner:%s@%d", runID(80), 801))
	require.Contains(t, pages[2], fmt.Sprintf("owner:%s@%d", runID(1), 11))
	require.Contains(t, pages[2], fmt.Sprintf("persona:%s@9000", runID(5)), "an old run that woke up is on its own run's page")
}

func TestThreadPage_EveryPageSizeTilesTheSameHistory(t *testing.T) {
	for _, size := range []int{1, 2, 7, 49, 50, 130, 131, 500} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			r := newRig(t)
			f := pagedHistory(130)

			pages, last := f.read(t, r, size)

			var all []string
			for _, page := range pages {
				all = append(all, page...)
			}
			require.ElementsMatch(t, f.expected, all)
			require.True(t, last.Next.IsZero())
			require.Len(t, pages, (130+min(size, thread.MaxPageRuns)-1)/min(size, thread.MaxPageRuns))
		})
	}
}

func TestThreadPage_OnlyTheRunsOfTheNewestPageAreReadFirstAndAnOlderPageReadsItsOwn(t *testing.T) {
	r := newRig(t)
	f := pagedHistory(130)
	r.svc.WithReader(f.reader, f.cards)
	r.clock.advance(run.SettleAfter + time.Second)

	first, err := r.svc.Thread(t.Context(), "erlich")

	require.NoError(t, err)
	require.False(t, first.Next.IsZero())
	read := 0
	for n := 1; n <= 130; n++ {
		read += f.reader.detailCalls(runID(n))
	}
	require.Equal(t, thread.DefaultPageRuns, read, "one read for each run of the newest page, none for the rest")
	older, err := r.svc.ThreadPage(t.Context(), "erlich", thread.Page{Before: first.Next})
	require.NoError(t, err)
	require.False(t, older.Next.IsZero())
	read = 0
	for n := 1; n <= 130; n++ {
		read += f.reader.detailCalls(runID(n))
	}
	require.Equal(t, 2*thread.DefaultPageRuns, read)
	_, err = r.svc.Thread(t.Context(), "erlich")
	require.NoError(t, err)
	read = 0
	for n := 1; n <= 130; n++ {
		read += f.reader.detailCalls(runID(n))
	}
	require.Equal(t, 2*thread.DefaultPageRuns, read, "runs that ended long ago are not asked about again")
}

func TestThreadPage_OnlyTheNewestPageCarriesTheQueueAndAnOlderPageRepeatsTheLiveFieldsTheClientIgnores(t *testing.T) {
	r := newRig(t)
	f := pagedHistory(60)
	r.svc.WithReader(f.reader, f.cards)
	r.runs.hold("erlich", run.LiveRun{RunView: run.RunView{ID: "live-task-run", State: "live"}, Chat: false})
	_, err := r.svc.Send(t.Context(), "erlich", "wait for the task to end")
	require.NoError(t, err)
	require.Equal(t, []string{"wait for the task to end"}, r.queued(t, "erlich"))

	first, err := r.svc.Thread(t.Context(), "erlich")
	require.NoError(t, err)
	older, err := r.svc.ThreadPage(t.Context(), "erlich", thread.Page{Before: first.Next})
	require.NoError(t, err)

	queuedIn := func(v thread.View) int {
		return len(slices.DeleteFunc(slices.Clone(v.Items), func(item thread.Item) bool { return item.Kind != thread.ItemQueued }))
	}
	require.Equal(t, 1, queuedIn(first))
	require.Zero(t, queuedIn(older), "the queue belongs to the newest page")
	require.Empty(t, older.Suggestions)
	require.True(t, first.Live)
	require.Equal(t, "live-task-run", first.LiveRun)
	require.Equal(t, first.Live, older.Live, "an older page repeats the live fields and the page does not read them from it")
	require.Equal(t, first.LiveRun, older.LiveRun)
	require.Equal(t, "erlich", older.Persona)
}

func TestThreadPage_TheContextMeterComesFromTheChatRunEvenWhenOlderThanTheNewestPage(t *testing.T) {
	r := newRig(t)
	reader := newCountingReader()
	chat := runID(1)
	reader.runs = append(reader.runs, run.RunView{ID: chat, PersonaID: "erlich", State: "hibernated"})
	reader.add(chat, said(11, chat, domain.RoleOwner, "hello"), feed.Entry{Seq: 12, Event: domain.RunTurnCompleted{Context: 71000}})
	for i := 2; i <= 70; i++ {
		id := runID(i)
		reader.runs = append(reader.runs, run.RunView{ID: id, PersonaID: "erlich", State: "ended", Detached: true})
		reader.add(id, said(uint64(10*i+1), id, domain.RoleAssistant, "task output"), endedAt(uint64(10*i+2), id, startOfTime))
	}
	r.svc.WithReader(reader, reader)

	first, err := r.svc.Thread(t.Context(), "erlich")

	require.NoError(t, err)
	require.Equal(t, 71000, first.Context)
	require.NotContains(t, kindsOf(first), thread.ItemOwner, "the chat run's own messages are on an older page")
	older, err := r.svc.ThreadPage(t.Context(), "erlich", thread.Page{Before: first.Next})
	require.NoError(t, err)
	require.Contains(t, kindsOf(older), thread.ItemOwner)
}

func TestParseCursor_TakesBackWhatAThreadGaveOutAndRefusesAnythingElse(t *testing.T) {
	given := thread.Cursor{Position: 41, Below: 1307}

	back, err := thread.ParseCursor(given.String())

	require.NoError(t, err)
	require.Equal(t, given, back)
	zero, err := thread.ParseCursor("")
	require.NoError(t, err)
	require.True(t, zero.IsZero())
	for _, bad := range []string{"41", "x-1", "41-x", "-3", "0-5", "41-1-2", "99999999999999999999-1", "41--1"} {
		_, err := thread.ParseCursor(bad)
		require.ErrorIs(t, err, thread.ErrBadCursor, bad)
	}
}

func TestThreadPage_ANewestPageOfOnlyRoomTurnsStillHoldsTheNewestCardsAndTheOlderPagesHoldTheRest(t *testing.T) {
	r := newRig(t)
	reader := newCountingReader()
	var expected []string
	for i := 1; i <= 60; i++ {
		id := runID(i)
		workspace := "/data/scratch/chat-" + id
		if i > 10 {
			workspace = fmt.Sprintf("/data/scratch/room-r%d-1", i)
		}
		reader.runs = append(reader.runs, run.RunView{ID: id, PersonaID: "erlich", State: "ended", Workspace: workspace})
		base := uint64(10 * i)
		reader.add(id, said(base+1, id, domain.RoleOwner, "q"), said(base+2, id, domain.RoleAssistant, "a"), endedAt(base+3, id, startOfTime))
		if i <= 10 {
			expected = append(expected, fmt.Sprintf("owner:%s@%d", id, base+1), fmt.Sprintf("persona:%s@%d", id, base+2))
		}
	}
	cards := goalCards{{Seq: 9999, Goal: goal.GoalView{ID: "newest-goal"}}, {Seq: 5, Goal: goal.GoalView{ID: "oldest-goal"}}}
	expected = append(expected, "goal:newest-goal@9999", "goal:oldest-goal@5")
	r.svc.WithReader(reader, cards)
	var shown []string
	var cursor thread.Cursor
	var firstPage []string
	for range 20 {
		view, err := r.svc.ThreadPage(t.Context(), "erlich", thread.Page{Before: cursor})
		require.NoError(t, err)
		var page []string
		for _, item := range view.Items {
			page = append(page, labelOf(item))
		}
		if cursor.IsZero() {
			firstPage = page
		}
		shown = append(shown, page...)
		if view.Next.IsZero() {
			break
		}
		cursor = view.Next
	}

	require.Contains(t, firstPage, "goal:newest-goal@9999", "the newest card is on the newest page though its 50 runs show nothing")
	newestView, err := r.svc.Thread(t.Context(), "erlich")
	require.NoError(t, err)
	require.Equal(t, uint64(11*10+1), newestView.Floor, "the window of the newest page starts at the first event of its oldest run")
	require.ElementsMatch(t, expected, shown, "every item and card once across the pages")
}

func TestThreadPage_ALiveRunOlderThanTheNewestPageIsOnTheNewestPageAndTheMeterFollowsIt(t *testing.T) {
	r := newRig(t)
	f := pagedHistory(130)
	chat := runID(5)
	f.reader.add(chat, feed.Entry{Seq: 9001, Event: domain.RunTurnCompleted{Context: 77000}})
	r.runs.hold("erlich", run.LiveRun{RunView: run.RunView{ID: chat, PersonaID: "erlich", State: "live", Workspace: "/data/scratch/chat-" + chat}, Chat: true})
	r.svc.WithReader(f.reader, f.cards)

	first, err := r.svc.Thread(t.Context(), "erlich")

	require.NoError(t, err)
	var labels []string
	for _, item := range first.Items {
		labels = append(labels, labelOf(item))
	}
	require.Contains(t, labels, fmt.Sprintf("persona:%s@9000", chat), "the live run's late message is on the newest page")
	require.Contains(t, labels, fmt.Sprintf("owner:%s@%d", chat, 51), "so is the rest of the live run")
	require.Equal(t, 77000, first.Context, "the meter follows the live run")
	require.Equal(t, chat, first.LiveRun)
	older, err := r.svc.ThreadPage(t.Context(), "erlich", thread.Page{Before: first.Next})
	require.NoError(t, err)
	for _, item := range older.Items {
		require.NotEqual(t, 0, item.Seq)
	}
}

type scheduleCards []thread.ScheduleCard

func (s scheduleCards) Cards(context.Context, domain.PersonaID) ([]thread.ScheduleCard, error) {
	return s, nil
}

func TestThreadPage_AScheduleItemStandsOnTheOlderPageWhereItWasMade(t *testing.T) {
	r := newRig(t)
	f := pagedHistory(130)
	r.svc.WithSchedules(scheduleCards{{ScheduleCard: domain.ScheduleCard{Seq: 15}}})

	pages, _ := f.read(t, r, 0)

	item := func(page []string) bool {
		return slices.ContainsFunc(page, func(label string) bool { return strings.HasPrefix(label, thread.ItemSchedule+":") })
	}
	require.Len(t, pages, 3)
	require.False(t, item(pages[0]))
	require.False(t, item(pages[1]))
	require.True(t, item(pages[2]))
}
