package thread_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/thread"
)

const (
	endedRun = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	otherRun = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
)

func (c *countingReader) detailCalls(id string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.calls[id]
}

func (c *countingReader) endRun(id string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for i := range c.runs {
		if c.runs[i].ID == id {
			c.runs[i].State = string(domain.RunStateEnded)
		}
	}
}

func endedAt(seq uint64, id string, at time.Time) feed.Entry {
	return feed.Entry{Seq: seq, Event: domain.RunEnded{RunScope: domain.RunScope{RunID: domain.RunID(id)}, At: at}}
}

func kindsOf(view thread.View) []string {
	var kinds []string
	for _, it := range view.Items {
		kinds = append(kinds, it.Kind)
	}
	return kinds
}

func TestThread_AnEndedRunIsReadOnceAndNeverAskedAboutAgainOnceTheCompactionWindowHasPassed(t *testing.T) {
	r := newRig(t)
	reader := newCountingReader(
		run.RunView{ID: endedRun, PersonaID: "erlich", State: "ended"},
		run.RunView{ID: longRun, PersonaID: "erlich", State: "live"},
	)
	reader.add(endedRun, said(1, endedRun, domain.RoleOwner, "old words"), endedAt(2, endedRun, startOfTime))
	reader.add(longRun, said(3, longRun, domain.RoleOwner, "new words"))
	r.svc.WithReader(reader, reader)
	r.clock.advance(run.SettleAfter + time.Second)

	for range 3 {
		view, err := r.svc.Thread(t.Context(), "erlich")
		require.NoError(t, err)
		require.Len(t, view.Items, 2)
	}

	require.Equal(t, 1, reader.detailCalls(endedRun))
	require.Equal(t, 3, reader.detailCalls(longRun))
}

func TestThread_ARunThatEndedAMomentAgoIsStillReadSoItsCompactionCanShowAndSettlesLater(t *testing.T) {
	r := newRig(t)
	reader := newCountingReader(run.RunView{ID: longRun, PersonaID: "erlich", State: "live"})
	reader.add(longRun, said(1, longRun, domain.RoleOwner, "do the task"))
	r.svc.WithReader(reader, reader)
	_, err := r.svc.Thread(t.Context(), "erlich")
	require.NoError(t, err)
	reader.add(longRun, endedAt(2, longRun, startOfTime))
	reader.endRun(longRun)
	_, err = r.svc.Thread(t.Context(), "erlich")
	require.NoError(t, err)

	r.clock.advance(90 * time.Second)
	_, err = r.svc.Thread(t.Context(), "erlich")
	require.NoError(t, err)
	r.clock.advance(60 * time.Second)
	reader.add(longRun, feed.Entry{Seq: 3, Event: domain.RunCompacted{RunScope: domain.RunScope{RunID: domain.RunID(longRun)}, Result: "after the task"}})
	view, err := r.svc.Thread(t.Context(), "erlich")
	require.NoError(t, err)
	require.Contains(t, kindsOf(view), thread.ItemCompact, "a compaction saved after the run ended still shows")

	r.clock.advance(run.SettleAfter)
	_, err = r.svc.Thread(t.Context(), "erlich")
	require.NoError(t, err)
	calls := reader.detailCalls(longRun)
	_, err = r.svc.Thread(t.Context(), "erlich")
	require.NoError(t, err)
	require.Equal(t, calls, reader.detailCalls(longRun), "once settled the run is not asked about again")
}

func TestThread_ARunThatEndsIsReadUntilItsEndAndThenSettles(t *testing.T) {
	r := newRig(t)
	reader := newCountingReader(run.RunView{ID: longRun, PersonaID: "erlich", State: "live"})
	reader.add(longRun, said(1, longRun, domain.RoleOwner, "hello"))
	r.svc.WithReader(reader, reader)
	_, err := r.svc.Thread(t.Context(), "erlich")
	require.NoError(t, err)
	reader.add(longRun, said(2, longRun, domain.RoleAssistant, "bye"), endedAt(3, longRun, startOfTime))
	reader.endRun(longRun)
	r.clock.advance(run.SettleAfter + time.Second)

	view, err := r.svc.Thread(t.Context(), "erlich")
	require.NoError(t, err)
	_, err = r.svc.Thread(t.Context(), "erlich")
	require.NoError(t, err)

	require.Len(t, view.Items, 2)
	require.Equal(t, 2, reader.detailCalls(longRun))
}

func TestThread_AThousandEndedRunsCostFiftyReadsForTheNewestPageAndOneReadEachOnceWhenEveryPageIsOpened(t *testing.T) {
	r := newRig(t)
	var views []run.RunView
	for n := range 1000 {
		views = append(views, run.RunView{ID: fmt.Sprintf("%08x-dddd-4ddd-8ddd-dddddddddddd", n), PersonaID: "erlich", State: "ended", Detached: true})
	}
	reader := newCountingReader(views...)
	for _, v := range views {
		reader.add(v.ID, endedAt(1, v.ID, startOfTime))
	}
	r.svc.WithReader(reader, reader)
	r.clock.advance(run.SettleAfter + time.Second)
	total := func() int {
		sum := 0
		for _, v := range views {
			sum += reader.detailCalls(v.ID)
		}
		return sum
	}
	openEverything := func() {
		view, err := r.svc.Thread(t.Context(), "erlich")
		require.NoError(t, err)
		for !view.Next.IsZero() {
			view, err = r.svc.ThreadPage(t.Context(), "erlich", thread.Page{Before: view.Next})
			require.NoError(t, err)
		}
	}

	_, err := r.svc.Thread(t.Context(), "erlich")
	require.NoError(t, err)
	require.Equal(t, thread.DefaultPageRuns, total(), "the first read reads the newest page and nothing else")
	openEverything()
	require.Equal(t, 1000, total(), "opening every older page reads each run once")
	openEverything()
	openEverything()

	require.Equal(t, 1000, total(), "later reads ask about none of them")
}

func TestThread_ARunOfAnotherPersonaIsNeverRead(t *testing.T) {
	r := newRig(t)
	reader := newCountingReader(run.RunView{ID: otherRun, PersonaID: "dinesh", State: "ended"}, run.RunView{ID: endedRun, PersonaID: "erlich", State: "ended"})
	reader.add(otherRun, said(1, otherRun, domain.RoleOwner, "not yours"))
	reader.add(endedRun, said(2, endedRun, domain.RoleOwner, "yours"))
	r.svc.WithReader(reader, reader)

	view, err := r.svc.Thread(t.Context(), "erlich")

	require.NoError(t, err)
	require.Len(t, view.Items, 1)
	require.Zero(t, reader.detailCalls(otherRun))
}
