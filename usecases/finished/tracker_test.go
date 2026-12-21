package finished_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/finished"
)

type clock struct{ at time.Time }

func (c *clock) now() time.Time { return c.at }

func newTracker() (*finished.Tracker, *clock) {
	c := &clock{at: time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)}
	return finished.New(c.now), c
}

func TestTracker_KeepsAnEntryTwelveHoursThenDropsIt(t *testing.T) {
	tracker, c := newTracker()
	tracker.Record("done:a", "A was pushed.", "#/goals/a")
	c.at = c.at.Add(time.Hour)
	tracker.Record("done:b", "B was pushed.", "#/goals/b")

	c.at = c.at.Add(11*time.Hour - time.Second)
	require.Equal(t, []domain.NeedDoneFact{
		{Key: "done:a", Line: "A was pushed.", Href: "#/goals/a"},
		{Key: "done:b", Line: "B was pushed.", Href: "#/goals/b"},
	}, tracker.Fresh())

	c.at = c.at.Add(time.Second)
	require.Equal(t, []domain.NeedDoneFact{{Key: "done:b", Line: "B was pushed.", Href: "#/goals/b"}}, tracker.Fresh())

	c.at = c.at.Add(time.Hour)
	require.Empty(t, tracker.Fresh())
}

func TestTracker_RecordingTheSameKeyTwiceKeepsOne(t *testing.T) {
	tracker, c := newTracker()
	tracker.Record("done:a", "A was pushed.", "#/goals/a")
	c.at = c.at.Add(6 * time.Hour)
	tracker.Record("done:a", "A was pushed again.", "#/goals/a")

	require.Equal(t, []domain.NeedDoneFact{{Key: "done:a", Line: "A was pushed.", Href: "#/goals/a"}}, tracker.Fresh())
	c.at = c.at.Add(6 * time.Hour)
	require.Empty(t, tracker.Fresh(), "the first record sets the age")
}

func goalOf(t *testing.T, brief string) domain.Goal {
	t.Helper()
	id, err := domain.ParseGoalID("9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	require.NoError(t, err)
	parsed, err := domain.ParseBrief(brief)
	require.NoError(t, err)
	projectID, err := domain.ParseProjectID("5b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	require.NoError(t, err)
	goal, _ := domain.SubmitGoal(id, projectID, parsed, nil, time.Now())
	return goal
}

func TestGoalShipped_RecordsAFinishedEntry(t *testing.T) {
	goal := goalOf(t, "Change the shared file twice\nand then some more detail")
	href := "#/goals/9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"
	for name, tc := range map[string]struct {
		record func(*finished.Tracker)
		want   domain.NeedDoneFact
	}{
		"a pushed goal": {
			record: func(tr *finished.Tracker) { tr.Pushed(goal) },
			want:   domain.NeedDoneFact{Key: "done:" + goal.ID().String(), Line: "Change the shared file twice was pushed.", Href: href},
		},
		"a published goal": {
			record: func(tr *finished.Tracker) { tr.Published(goal) },
			want:   domain.NeedDoneFact{Key: "done:" + goal.ID().String(), Line: "Change the shared file twice was published.", Href: href},
		},
		"an engine push that failed": {
			record: func(tr *finished.Tracker) { tr.PushFailed(goal) },
			want:   domain.NeedDoneFact{Key: "done:" + goal.ID().String() + ":push-failed", Line: "Change the shared file twice could not be pushed.", Href: href},
		},
	} {
		t.Run(name, func(t *testing.T) {
			tracker, _ := newTracker()
			tc.record(tracker)
			require.Equal(t, []domain.NeedDoneFact{tc.want}, tracker.Fresh())
		})
	}
}

func TestGoalShipped_ACleanedAndShortenedBriefIsTheTitle(t *testing.T) {
	long := goalOf(t, "\u202eMake the very long running background synchronisation of every single project folder much faster and safer on slow disks\u202c")
	tracker, _ := newTracker()
	tracker.Pushed(long)

	got := tracker.Fresh()
	require.Len(t, got, 1)
	require.NotContains(t, got[0].Line, "\u202e")
	require.LessOrEqual(t, len([]rune(got[0].Line)), 100)
	require.Contains(t, got[0].Line, " was pushed.")
}

func TestTracker_BriefedAppearsOnceAndExpiresAfterTwelveHours(t *testing.T) {
	tracker, c := newTracker()
	day := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	tracker.Briefed(day)
	tracker.Briefed(day)
	want := []domain.NeedDoneFact{{Key: "brief:2026-12-22", Line: "Your morning brief is ready.", Href: "#/brief"}}

	require.Equal(t, want, tracker.FreshBriefs())

	c.at = c.at.Add(12*time.Hour - time.Second)
	require.Equal(t, want, tracker.FreshBriefs())

	c.at = c.at.Add(time.Second)
	require.Empty(t, tracker.FreshBriefs())

	tracker.Briefed(day.AddDate(0, 0, 1))
	require.Equal(t, "brief:2026-12-23", tracker.FreshBriefs()[0].Key)
}

func TestTracker_FreshOmitsBriefs(t *testing.T) {
	tracker, _ := newTracker()
	tracker.Briefed(time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC))
	tracker.Record("done:a", "A was pushed.", "#/goals/a")

	require.Equal(t, []domain.NeedDoneFact{{Key: "done:a", Line: "A was pushed.", Href: "#/goals/a"}}, tracker.Fresh())
	require.Len(t, tracker.FreshBriefs(), 1)
}
