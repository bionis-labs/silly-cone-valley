package room_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/room"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

func TestDecisions_ListsEveryDecisionOfARoomInOrderWithWhoDecidedAndWhen(t *testing.T) {
	r := newRig(t)
	r.runs.setScript(goodTurn)
	view := r.open("Which helper do we share?")
	agreed := r.await(view.ID, "decided")
	r.clock.Advance(time.Hour)
	_, err := r.svc.Decide(t.Context(), view.ID, "Use the other helper.")
	require.NoError(t, err)

	got, err := r.svc.Decisions(t.Context(), view.ID)

	require.NoError(t, err)
	require.Len(t, got, 2)
	require.Equal(t, "engine", got[0].By)
	require.Equal(t, "Use the shared helper.", got[0].Text)
	require.Equal(t, "Turn 1 and turn 2 both accept the helper.", got[0].Rationale)
	require.True(t, got[0].At.Equal(agreed.Decision.At))
	require.Equal(t, "owner", got[1].By)
	require.Equal(t, "Use the other helper.", got[1].Text)
	require.True(t, got[1].At.After(got[0].At))
}

func TestDecisions_ARoomThatWasNeverDecidedHasNoDecisionsAndAMissingRoomIsNotFound(t *testing.T) {
	r := newRig(t)
	r.runs.setScript(func(c *call) { c.waitUntilStopped() })
	view := r.open("Which helper do we share?")

	got, err := r.svc.Decisions(t.Context(), view.ID)
	_, missing := r.svc.Decisions(t.Context(), "00000000-0000-4000-8000-00000000ffff")

	require.NoError(t, err)
	require.Empty(t, got)
	require.ErrorIs(t, missing, domain.ErrNotFound)
}

func TestRecorded_TheRoomKeepsTheRecordIDOfItsCurrentDecisionAndRefusesTheRecordOfAnyOtherMoment(t *testing.T) {
	r := newRig(t)
	r.runs.setScript(goodTurn)
	view := r.open("Which helper do we share?")
	decided := r.await(view.ID, "decided")

	require.NoError(t, r.svc.Recorded(t.Context(), view.ID, decided.Decision.At, "decisions/2026-11-30-which-helper"))
	require.NoError(t, r.svc.Recorded(t.Context(), view.ID, decided.Decision.At, "decisions/2026-11-30-which-helper"), "the same record twice is fine")
	wrongTime := r.svc.Recorded(t.Context(), view.ID, decided.Decision.At.Add(time.Hour), "decisions/other")
	otherRecord := r.svc.Recorded(t.Context(), view.ID, decided.Decision.At, "decisions/other")

	require.ErrorIs(t, wrongTime, domain.ErrConflict)
	require.ErrorIs(t, otherRecord, domain.ErrConflict)
	require.Equal(t, "decisions/2026-11-30-which-helper", r.state(view.ID).Decision.Record)
}

func TestRecorded_AnOverruleSaysWhichRecordItReplacesOnceTheFirstWasRecorded(t *testing.T) {
	r := newRig(t)
	r.runs.setScript(goodTurn)
	view := r.open("Which helper do we share?")
	decided := r.await(view.ID, "decided")
	require.NoError(t, r.svc.Recorded(t.Context(), view.ID, decided.Decision.At, "decisions/first"))
	r.clock.Advance(time.Hour)

	again, err := r.svc.Decide(t.Context(), view.ID, "Use the other helper.")

	require.NoError(t, err)
	require.Equal(t, "decisions/first", again.Decision.Replaces)
	require.Empty(t, again.Decision.Record)
	got, err := r.svc.Decisions(t.Context(), view.ID)
	require.NoError(t, err)
	require.Equal(t, []string{"", "decisions/first"}, []string{got[0].Replaces, got[1].Replaces})
}

func TestRecorded_ARoomThatIsNotDecidedHasNoRecordAndAMissingRoomIsNotFound(t *testing.T) {
	r := newRig(t)
	r.runs.setScript(func(c *call) { c.waitUntilStopped() })
	view := r.open("Which helper do we share?")

	notDecided := r.svc.Recorded(t.Context(), view.ID, start, "decisions/x")
	missing := r.svc.Recorded(t.Context(), "00000000-0000-4000-8000-00000000ffff", start, "decisions/x")

	require.ErrorIs(t, notDecided, domain.ErrConflict)
	require.ErrorIs(t, missing, domain.ErrNotFound)
}

type folderUsage struct {
	folders []run.FolderUsage
	since   []time.Time
	prefix  []string
	err     error
}

func (f *folderUsage) UsageByFolder(_ context.Context, since time.Time, prefix string) ([]run.FolderUsage, error) {
	f.since, f.prefix = append(f.since, since), append(f.prefix, prefix)
	return f.folders, f.err
}

func folderOf(roomID string, turn int, in, out, cacheRead, cacheWrite int) run.FolderUsage {
	return run.FolderUsage{Folder: fmt.Sprintf("%s%s-%d", room.FolderPrefix, roomID, turn), Runs: 1, Turns: 1, Input: in, Output: out, CacheRead: cacheRead, CacheWrite: cacheWrite}
}

func TestUsage_CountsTheRoomsByWhatBecameOfThemAndAddsUpTheTurnsOfTheirRuns(t *testing.T) {
	r := newRig(t)
	r.runs.setScript(goodTurn)
	decided := r.open("Decided")
	r.await(decided.ID, "decided")
	r.runs.setScript(func(c *call) { c.waitUntilStopped() })
	closed := r.open("Closed")
	r.awaitRuns(9)
	_, err := r.svc.Close(t.Context(), closed.ID)
	require.NoError(t, err)
	r.runs.setScript(func(c *call) {
		if c.Turn == 8 {
			_, _ = c.say("object", "No.")
			return
		}
		goodTurn(c)
	})
	escalated := r.open("Escalated")
	r.await(escalated.ID, "escalated")
	r.runs.setScript(func(c *call) { c.waitUntilStopped() })
	r.open("Still talking")
	usage := &folderUsage{folders: []run.FolderUsage{
		folderOf(decided.ID, 1, 10, 20, 3, 4), folderOf(decided.ID, 2, 1, 2, 5, 6), folderOf(closed.ID, 1, 100, 200, 0, 0),
	}}
	r.svc.WithUsage(usage)

	got, err := r.svc.Usage(t.Context(), time.Time{})

	require.NoError(t, err)
	require.Equal(t, room.Usage{
		Opened: 4, Decided: 1, ToYou: 1, Closed: 1, Runs: 3, Turns: 3, Input: 111, Output: 222, CacheRead: 8, CacheWrite: 10,
	}, got)
	require.Equal(t, []string{room.FolderPrefix}, usage.prefix)
}

func TestUsage_SinceCountsOnlyTheRoomsOpenedFromThenOnAndPassesTheSameMomentToTheRuns(t *testing.T) {
	r := newRig(t)
	r.runs.setScript(func(c *call) { c.waitUntilStopped() })
	r.open("Old")
	r.clock.Advance(time.Hour)
	cut := r.clock.Now()
	r.open("New")
	usage := &folderUsage{}
	r.svc.WithUsage(usage)

	got, err := r.svc.Usage(t.Context(), cut)

	require.NoError(t, err)
	require.Equal(t, 1, got.Opened)
	require.Equal(t, []time.Time{cut}, usage.since)
}

func TestUsage_WithoutRunsToReadItStillCountsTheRoomsAndReportsNoTokens(t *testing.T) {
	r := newRig(t)
	r.runs.setScript(func(c *call) { c.waitUntilStopped() })
	r.open("Talking")

	got, err := r.svc.Usage(t.Context(), time.Time{})

	require.NoError(t, err)
	require.Equal(t, room.Usage{Opened: 1}, got)
}

func TestUsage_ARunThatReadsWrongFailsTheWholeFigureInsteadOfAnsweringHalf(t *testing.T) {
	r := newRig(t)
	r.svc.WithUsage(&folderUsage{err: fmt.Errorf("the runs cannot be read")})

	_, err := r.svc.Usage(t.Context(), time.Time{})

	require.ErrorContains(t, err, "the runs cannot be read")
}

func TestUsage_AFolderThatIsNotARoomTurnIsLeftOut(t *testing.T) {
	r := newRig(t)
	r.svc.WithUsage(&folderUsage{folders: []run.FolderUsage{
		{Folder: room.FolderPrefix + "not-a-room", Runs: 1, Turns: 1, Input: 5},
		{Folder: strings.Repeat("x", 3), Runs: 1, Turns: 1, Input: 5},
		folderOf("00000000-0000-4000-8000-000000000001", 1, 7, 0, 0, 0),
	}})

	got, err := r.svc.Usage(t.Context(), time.Time{})

	require.NoError(t, err)
	require.Equal(t, 7, got.Input)
	require.Equal(t, 1, got.Runs)
}
