package thread_test

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/thread"
)

const longRun = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"

type countingReader struct {
	mu     sync.Mutex
	runs   []run.RunView
	events map[string][]feed.Entry
	read   int
	calls  map[string]int
}

func newCountingReader(runs ...run.RunView) *countingReader {
	return &countingReader{runs: runs, events: map[string][]feed.Entry{}}
}

func (c *countingReader) History(_ context.Context, persona domain.PersonaID, cursor uint64, limit int) (run.HistoryView, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return historyOf(c.runs, persona, cursor, limit), nil
}

func (c *countingReader) Detail(_ context.Context, id string, after uint64, limit int) (run.RunDetail, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.calls == nil {
		c.calls = map[string]int{}
	}
	c.calls[id]++
	var page []feed.Entry
	more := false
	for _, e := range c.events[id] {
		if e.Seq <= after {
			continue
		}
		if len(page) == limit {
			more = true
			break
		}
		page = append(page, e)
	}
	c.read += len(page)
	return run.RunDetail{Events: page, More: more}, nil
}

func (c *countingReader) Cards(context.Context) ([]thread.GoalCard, error) { return nil, nil }

func (c *countingReader) add(id string, entries ...feed.Entry) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.events[id] = append(c.events[id], entries...)
}

func (c *countingReader) eventsRead() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.read
}

func (c *countingReader) resetCount() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.read = 0
}

func quiet(seq uint64) feed.Entry { return feed.Entry{Seq: seq, Event: domain.RunHibernated{}} }

func longHistory(id string, upTo uint64) []feed.Entry {
	events := []feed.Entry{said(1, id, domain.RoleOwner, "first words")}
	for seq := uint64(2); seq <= upTo; seq++ {
		events = append(events, quiet(seq))
	}
	return append(events,
		said(upTo+1, id, domain.RoleAssistant, "the answer"),
		feed.Entry{Seq: upTo + 2, Event: domain.RunTurnCompleted{Context: 91000}},
	)
}

func coldView(t *testing.T, reader *countingReader) thread.View {
	t.Helper()
	cold := newRig(t)
	cold.svc.WithReader(reader, reader)
	view, err := cold.svc.Thread(t.Context(), "erlich")
	require.NoError(t, err)
	return view
}

func TestThread_ASecondReadOfUnchangedHistoryReadsNoOldEvents(t *testing.T) {
	r := newRig(t)
	reader := newCountingReader(run.RunView{ID: longRun, PersonaID: "erlich"})
	reader.add(longRun, longHistory(longRun, 2500)...)
	r.svc.WithReader(reader, reader)
	first, err := r.svc.Thread(t.Context(), "erlich")
	require.NoError(t, err)
	require.Equal(t, 2502, reader.eventsRead())
	reader.resetCount()

	second, err := r.svc.Thread(t.Context(), "erlich")

	require.NoError(t, err)
	require.Zero(t, reader.eventsRead())
	require.Equal(t, first, second)
	require.Equal(t, 91000, second.Context)
}

func TestThread_ALiveRunReadsOnlyTheEventsItGainedAndTheViewMatchesAFreshRead(t *testing.T) {
	r := newRig(t)
	reader := newCountingReader(run.RunView{ID: longRun, PersonaID: "erlich"})
	reader.add(longRun, longHistory(longRun, 1500)...)
	r.svc.WithReader(reader, reader)
	_, err := r.svc.Thread(t.Context(), "erlich")
	require.NoError(t, err)
	reader.resetCount()
	reader.add(longRun,
		said(1503, longRun, domain.RoleOwner, "and then?"),
		feed.Entry{Seq: 1504, Event: domain.RunCompacted{Result: "squeezed"}},
		said(1505, longRun, domain.RoleAssistant, "then this"),
		feed.Entry{Seq: 1506, Event: domain.RunTurnCompleted{Context: 12000}},
	)

	view, err := r.svc.Thread(t.Context(), "erlich")

	require.NoError(t, err)
	require.Equal(t, 4, reader.eventsRead())
	require.Equal(t, 12000, view.Context)
	require.Equal(t, coldView(t, reader), view)
}

func TestThread_TheContextSizeIsTheNewestTurnOfAnyRunOfThePersona(t *testing.T) {
	r := newRig(t)
	older, newer := longRun, "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	reader := newCountingReader(run.RunView{ID: older, PersonaID: "erlich"}, run.RunView{ID: newer, PersonaID: "erlich"})
	reader.add(older, feed.Entry{Seq: 1, Event: domain.RunTurnCompleted{Context: 70000}})
	reader.add(newer, feed.Entry{Seq: 2, Event: domain.RunTurnCompleted{Context: 5000}})
	r.svc.WithReader(reader, reader)
	for range 2 {
		view, err := r.svc.Thread(t.Context(), "erlich")
		require.NoError(t, err)
		require.Equal(t, 5000, view.Context)
	}
	reader.add(older, feed.Entry{Seq: 3, Event: domain.RunTurnCompleted{Context: 71000}})

	view, err := r.svc.Thread(t.Context(), "erlich")

	require.NoError(t, err)
	require.Equal(t, 71000, view.Context)
}

func TestThread_ConcurrentReadsOfAGrowingRunAgreeWithAFreshRead(t *testing.T) {
	r := newRig(t)
	reader := newCountingReader(run.RunView{ID: longRun, PersonaID: "erlich"})
	reader.add(longRun, longHistory(longRun, 1200)...)
	r.svc.WithReader(reader, reader)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 20 {
				_, err := r.svc.Thread(t.Context(), "erlich")
				assert.NoError(t, err)
			}
		})
	}
	wg.Go(func() {
		for seq := uint64(1203); seq < 1263; seq++ {
			reader.add(longRun, said(seq, longRun, domain.RoleAssistant, fmt.Sprintf("line %d", seq)))
		}
	})
	wg.Wait()

	view, err := r.svc.Thread(t.Context(), "erlich")

	require.NoError(t, err)
	require.Equal(t, coldView(t, reader), view)
}

func TestThread_AScheduleSpeaksForItselfAndNotAsTheOwner(t *testing.T) {
	r := newRig(t)
	reader := newCountingReader(run.RunView{ID: longRun, PersonaID: "erlich"})
	reader.add(longRun,
		said(1, longRun, domain.RoleOwner, "Scheduled: Errors\nThe schedule ran.\n\nLook at the logs.\nWhat the schedule read from its watched file.\n===== SCHEDULE DATA MARK BEGIN =====\ncount: 7, holds\n===== SCHEDULE DATA MARK END =====\n"),
		said(2, longRun, domain.RoleOwner, "Scheduled: is this on?"),
	)
	r.svc.WithReader(reader, reader)

	view, err := r.svc.Thread(t.Context(), "erlich")

	require.NoError(t, err)
	require.Equal(t, []string{thread.ItemNotice, thread.ItemOwner}, kinds(view.Items))
	require.Equal(t, "Look at the logs.", view.Items[0].Text)
	require.Equal(t, &domain.ScheduleNotice{Name: "Errors", Text: "Look at the logs.", Read: "count: 7, holds"}, view.Items[0].Notice)
}
