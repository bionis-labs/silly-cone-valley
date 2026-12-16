package e2e_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/bridges"
	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/internal/fakeclock"
)

type standupListing struct {
	Indexing bool            `json:"indexing"`
	Records  []decisionEntry `json:"records"`
}

func (c *client) standups() standupListing {
	c.t.Helper()
	var listing standupListing
	c.get("/api/v1/snapshot/records?type=standup", &listing)
	return listing
}

func TestDailyStandupWalk_AScheduledStandupIsWrittenOnceAtTheSlotAndAppearsInTheRecordsList(t *testing.T) {
	t.Parallel()
	for name, daysBack := range map[string]int{"on the real day": 0, "on a day three days before the real one": 3} {
		t.Run(name, func(t *testing.T) {
			w := newHostWorld(t, "hostplan")
			require.NoError(t, w.b.Drain(t.Context()))
			require.NoError(t, w.b.Close())
			w.cfg.Standup = config.Standup{At: 9 * 60}
			real := time.Now().AddDate(0, 0, -daysBack)
			day := func(h, m, plus int) time.Time {
				return time.Date(real.Year(), real.Month(), real.Day()+plus, h, m, 0, 0, real.Location())
			}
			clock := fakeclock.New(day(8, 0, 0))
			w.open(t, bridges.WithStandupClock(clock))
			<-w.b.Records.Ready()
			a := serveAPI(t, w)
			until := func(target time.Time) func() bool {
				return func() bool { return !clock.Now().Before(target) }
			}

			clock.Pump(t, until(day(8, 55, 0)), 5*time.Minute, nil)
			require.Empty(t, a.standups().Records, "nothing before the slot")

			clock.Pump(t, func() bool { return len(a.standups().Records) == 1 }, 5*time.Minute, nil)
			written := a.standups().Records[0]
			require.Equal(t, "engine", written.Author)
			require.Equal(t, "standups/"+day(9, 0, 0).Format("2006-01-02"), written.ID, "the standup is dated by the schedule's own clock")
			require.Equal(t, 9, clock.Now().Hour(), "the standup came at the slot, not before")

			clock.Pump(t, until(day(8, 55, 1)), 5*time.Minute, nil)
			require.Len(t, a.standups().Records, 1, "one for the day, however many wakes")
			require.Equal(t, written.ID, a.standups().Records[0].ID)

			clock.Pump(t, func() bool { return len(a.standups().Records) == 2 }, 5*time.Minute, nil)
			require.Equal(t, 9, clock.Now().Hour(), "the next day's standup came at its own slot")
			require.Equal(t, "standups/"+day(9, 0, 1).Format("2006-01-02"), a.standups().Records[0].ID)
		})
	}
}

func TestDailyStandupWalk_AStandupThatIsDueWhenTheEngineStartsIsWrittenOnceAndARestartWritesNoSecondOne(t *testing.T) {
	t.Parallel()
	now := time.Now()
	if now.Hour() == 0 && now.Minute() == 0 || now.Hour() == 23 && now.Minute() == 59 {
		t.Skip("the slot is the minute before now and the test runs for a minute, which would cross local midnight")
	}
	slot := now.Add(-time.Minute).Format("15:04")
	root, home := newRoot(t)
	extra := []string{"SCV_CLAUDE_BIN=" + fakeBinary, "SCV_STANDUP_AT=" + slot}

	e := startEngineWith(t, root, home, extra)
	e.await("the start catch-up writes today's standup", func() bool { return len(e.standups().Records) == 1 })
	first := e.standups().Records[0]
	require.Equal(t, "engine", first.Author)
	require.Equal(t, fmt.Sprintf("standups/%s", now.Format("2006-01-02")), first.ID)
	require.NoError(t, e.terminate())

	e = startEngineWith(t, root, home, extra)
	e.await("the vault is read again", func() bool { return !e.standups().Indexing && len(e.standups().Records) == 1 })
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		listing := e.standups()
		require.Len(t, listing.Records, 1, "today has its standup, so a new start writes none")
		require.Equal(t, first.ID, listing.Records[0].ID)
		time.Sleep(100 * time.Millisecond)
	}
}
