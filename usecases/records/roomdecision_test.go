package records_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/fakeclock"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
)

const (
	roomUUID     = "9c1d2e3f-4a5b-4c6d-8e7f-0a1b2c3d4e5f"
	roomTaskUUID = "3b7e5a21-6c4d-4e8f-9a0b-1c2d3e4f5a6b"
)

var agreedAt = time.Date(2026, 12, 1, 10, 15, 20, 700_000_000, time.UTC)

func agreement() records.RoomDecisionInput {
	return records.RoomDecisionInput{
		Room: roomUUID, Task: roomTaskUUID, Goal: goalUUID, Project: projectUUID, Topic: "Where does the limiter live?",
		Opened: "Gilfoyle sent the task back to Dinesh twice for the same kind of finding.", Host: "erlich", HostName: "Erlich",
		Parties: []string{"Dinesh", "Gilfoyle"}, Decision: "Keep the limiter in the middleware package.", Rationale: "Both rounds named the middleware as the one caller.",
		DecidedBy: "engine", DecidedAt: agreedAt,
		Answers: []records.RoomAnswer{{Name: "Dinesh", Stance: "agree", Text: "Fine with that."}, {Name: "Gilfoyle", Stance: "agree", Text: "Agreed, with tests in the same package."}},
	}
}

func overrule(replaces string) records.RoomDecisionInput {
	in := agreement()
	in.Decision, in.Rationale, in.DecidedBy = "Put the limiter in its own package.", "", "owner"
	in.DecidedAt = agreedAt.Add(time.Hour)
	in.Overrules, in.Replaces = true, replaces
	return in
}

func TestWriteRoomDecision_AnAgreementIsOneDecisionByTheEngineAuthoredByTheHostWithTheRoomAsItemAndTheDecisionTimeAsSince(t *testing.T) {
	r := newRig(t)
	r.start(t)

	view, written, err := r.svc.WriteRoomDecision(t.Context(), agreement())

	require.NoError(t, err)
	require.True(t, written)
	require.Equal(t, "decision", view.Type)
	require.Equal(t, "War room: Where does the limiter live?", view.Title)
	require.Equal(t, "erlich", view.Author)
	require.Equal(t, "engine", view.DecidedBy)
	require.Equal(t, roomUUID, view.Item)
	require.Equal(t, projectUUID, view.Project)
	require.Equal(t, "decisions/2026-12-01-where-does-the-limiter-live", view.ID)
	require.Equal(t, agreedAt.Truncate(time.Second), r.v.files[view.ID+".md"].Front().Since)
	require.Equal(t, []records.Commit{{
		ID: domain.RecordID(view.ID), Author: "erlich", Subject: "decision: War room: Where does the limiter live?", Item: roomUUID, Run: "none", Since: agreedAt.Truncate(time.Second),
	}}, r.h.commits)
}

func TestWriteRoomDecision_TheBodyNamesWhyWhoTookPartTheDecisionTheRationaleTheTwoAnswersAndLinksTheTaskTheGoalAndTheRoom(t *testing.T) {
	golden := "The engine recorded this decision on 2026-12-01 07:15 -03:00. Both parties agreed.\n\n" +
		"## Topic\n\n> Where does the limiter live?\n\n" +
		"## Why the room opened\n\n> Gilfoyle sent the task back to Dinesh twice for the same kind of finding.\n\n" +
		"## Who took part\n\n- Dinesh\n- Gilfoyle\n\nErlich moderated.\n\n" +
		"## Decision\n\n> Keep the limiter in the middleware package.\n\n" +
		"## Why this decision\n\n> Both rounds named the middleware as the one caller.\n\n" +
		"## Answers\n\nDinesh answered agree.\n\n> Fine with that.\n\nGilfoyle answered agree.\n\n> Agreed, with tests in the same package.\n\n" +
		"## Links\n\n- Task: #/tasks/" + roomTaskUUID + "\n- Goal: #/goals/" + goalUUID + "\n- Room: #/rooms/" + roomUUID

	in := agreement()
	in.Zone = time.FixedZone("CLT", -3*3600)

	require.Equal(t, golden, records.RenderRoomDecision(in))
}

func TestWriteRoomDecision_TheBodyShowsTheTimeOfTheClocksLocationWithItsOffsetNotUTC(t *testing.T) {
	santiago, err := time.LoadLocation("America/Santiago")
	require.NoError(t, err)
	svc := records.New(newVault(), &history{}, fakeclock.New(time.Date(2026, 12, 1, 9, 0, 0, 0, santiago)))
	t.Cleanup(svc.Close)
	svc.Start()
	<-svc.Ready()
	in := agreement()
	in.DecidedAt = time.Date(2026, 12, 1, 10, 15, 20, 0, time.UTC)

	view, _, err := svc.WriteRoomDecision(t.Context(), in)

	require.NoError(t, err)
	require.True(t, strings.HasPrefix(view.Body, "The engine recorded this decision on 2026-12-01 07:15 -03:00. "), view.Body)
	require.NotContains(t, view.Body, "Z.")
}

func TestWriteRoomDecision_TheOwnersDecisionIsDecidedByTheOwnerAndAnOwnerRoomLinksNoTaskOrGoal(t *testing.T) {
	r := newRig(t)
	r.start(t)
	in := agreement()
	in.Task, in.Goal, in.Project, in.Rationale, in.Answers = "", "", "", "", nil
	in.DecidedBy = "owner"

	view, written, err := r.svc.WriteRoomDecision(t.Context(), in)

	require.NoError(t, err)
	require.True(t, written)
	require.Equal(t, "owner", view.DecidedBy)
	require.Contains(t, view.Body, "The owner decided this on 2026-12-01 10:15 +00:00.")
	require.NotContains(t, view.Body, "## Answers", "a room that never reached its deciding round has no answers to show")
	require.NotContains(t, view.Body, "Task:")
	require.NotContains(t, view.Body, "Goal:")
	require.NotContains(t, view.Body, "Why this decision")
	require.Contains(t, view.Body, "- Room: #/rooms/"+roomUUID)
}

func TestRenderRoomDecision_AnOwnerDecisionThatFollowedAProposalShowsTheProposalAboveTheAnswersToIt(t *testing.T) {
	in := agreement()
	in.DecidedBy = "owner"
	in.Proposal = "Use the shared helper.\n## Not a heading"
	in.Answers = []records.RoomAnswer{{Name: "Gilfoyle", Stance: "object", Text: "It drops a part I need."}}

	body := records.RenderRoomDecision(in)

	require.Contains(t, body, "## Answers\n\nThe host proposed:\n\n> Use the shared helper.\n> ## Not a heading\n\nGilfoyle answered object.\n\n> It drops a part I need.\n")
}

func TestRenderRoomDecision_ALongTopicIsQuotedWholeEvenWhenTheTitleClipsIt(t *testing.T) {
	in := agreement()
	in.Topic = strings.Repeat("x", 200)

	require.Contains(t, records.RenderRoomDecision(in), "## Topic\n\n> "+in.Topic+"\n")
}

func TestWriteRoomDecision_AHistoryThatCannotBeReadLeavesTheSameProblemInTheListingThatPlansDo(t *testing.T) {
	r := newRig(t)
	r.h.decidedAtErr = errors.New("a tree object is missing")
	r.start(t)

	_, _, err := r.svc.WriteRoomDecision(t.Context(), agreement())
	listing, listErr := r.svc.List(t.Context(), records.ListInput{})

	require.Error(t, err)
	require.NoError(t, listErr)
	require.Equal(t, records.ProblemDecisions, listing.State.Problem)
}

func TestWriteRoomDecision_AnOverruleIsASecondRecordThatSaysWhichOneItReplacesAndLinksIt(t *testing.T) {
	r := newRig(t)
	r.start(t)
	first, _, err := r.svc.WriteRoomDecision(t.Context(), agreement())
	require.NoError(t, err)

	second, written, err := r.svc.WriteRoomDecision(t.Context(), overrule(first.ID))

	require.NoError(t, err)
	require.True(t, written)
	require.NotEqual(t, first.ID, second.ID)
	require.Equal(t, "owner", second.DecidedBy)
	require.Contains(t, second.Body, "The owner overruled the room's earlier decision on 2026-12-01 11:15 +00:00. This replaces [["+first.ID+"]].")
	require.Equal(t, []string{first.ID}, r.v.files[second.ID+".md"].Links())
	require.Len(t, r.v.created, 2)
}

func TestWriteRoomDecision_TheSameDecisionTwiceIsOneRecordAndTheSecondAnswersTheFirstsID(t *testing.T) {
	r := newRig(t)
	r.start(t)
	first, _, err := r.svc.WriteRoomDecision(t.Context(), agreement())
	require.NoError(t, err)
	again := agreement()
	again.DecidedAt = agreedAt.Add(200 * time.Millisecond)

	second, written, err := r.svc.WriteRoomDecision(t.Context(), again)

	require.NoError(t, err)
	require.False(t, written)
	require.Equal(t, first.ID, second.ID)
	require.Len(t, r.v.created, 1)
}

func TestWriteRoomDecision_SixteenWritersOfOneDecisionLeaveExactlyOneRecord(t *testing.T) {
	r := newRig(t)
	r.start(t)
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() { _, _, _ = r.svc.WriteRoomDecision(t.Context(), agreement()) })
	}
	wg.Wait()

	require.Len(t, r.v.created, 1)
}

func TestWriteRoomDecision_ADecisionOfAnotherTimeInTheSameRoomIsAnotherRecordAndAnotherRoomAtTheSameTimeIsToo(t *testing.T) {
	r := newRig(t)
	r.start(t)
	_, _, err := r.svc.WriteRoomDecision(t.Context(), agreement())
	require.NoError(t, err)
	otherRoom := agreement()
	otherRoom.Room = "1f2e3d4c-5b6a-4a79-8b8c-9d0e1f2a3b4c"

	_, otherWritten, err := r.svc.WriteRoomDecision(t.Context(), otherRoom)
	_, laterWritten, laterErr := r.svc.WriteRoomDecision(t.Context(), overrule(""))

	require.NoError(t, err)
	require.NoError(t, laterErr)
	require.True(t, otherWritten)
	require.True(t, laterWritten)
	require.Len(t, r.v.created, 3)
}

func TestWriteRoomDecision_ADecisionTheHistoryShowsWasWrittenIsNotWrittenAgainSoOneTheOwnerDeletedStaysGone(t *testing.T) {
	r := newRig(t)
	r.h.decidedAt = []records.DecidedAt{{Item: roomUUID, Since: agreedAt.Truncate(time.Second)}}
	r.start(t)

	view, written, err := r.svc.WriteRoomDecision(t.Context(), agreement())

	require.NoError(t, err)
	require.False(t, written)
	require.Empty(t, view.ID, "the file is gone, so there is no record to name")
	require.Empty(t, r.v.created)
}

func TestWriteRoomDecision_TheHistoryOfOtherTimesOrOtherRoomsDoesNotHideADecision(t *testing.T) {
	r := newRig(t)
	r.h.decidedAt = []records.DecidedAt{{Item: roomUUID, Since: agreedAt.Add(-time.Hour)}, {Item: goalUUID, Since: agreedAt}}
	r.start(t)

	_, written, err := r.svc.WriteRoomDecision(t.Context(), agreement())

	require.NoError(t, err)
	require.True(t, written)
}

func TestWriteRoomDecision_ADecisionWhoseFileIsInTheVaultIsNotAskedOfTheHistory(t *testing.T) {
	r := newRig(t)
	r.start(t)
	_, _, err := r.svc.WriteRoomDecision(t.Context(), agreement())
	require.NoError(t, err)
	r.h.decidedAtAsked = 0

	_, _, err = r.svc.WriteRoomDecision(t.Context(), agreement())

	require.NoError(t, err)
	require.Zero(t, r.h.decidedAtAsked)
}

func TestWriteRoomDecision_AHistoryThatCannotBeReadWritesNothingAndTheErrorComesBack(t *testing.T) {
	r := newRig(t)
	r.h.decidedAtErr = errors.New("a tree object is missing")
	r.start(t)

	_, written, err := r.svc.WriteRoomDecision(t.Context(), agreement())

	require.ErrorContains(t, err, "a tree object is missing")
	require.False(t, written)
	require.Empty(t, r.v.created)
}

func TestWriteRoomDecision_AOwnerRenamedAndEditedRecordStillCountsWhenItsHeaderKeepsItemAndSince(t *testing.T) {
	r := newRig(t)
	r.v.plant(t, domain.RecordInput{
		ID: "decisions/my-own-name", Type: "decision", Title: "Edited by me", Status: "accepted", Author: "erlich", DecidedBy: "engine", Item: roomUUID,
		Since: agreedAt.UTC().Format(time.RFC3339), Run: "none", Created: agreedAt.UTC().Format(time.RFC3339), Updated: agreedAt.UTC().Format(time.RFC3339), Body: "My own words.",
	})
	r.start(t)

	view, written, err := r.svc.WriteRoomDecision(t.Context(), agreement())

	require.NoError(t, err)
	require.False(t, written)
	require.Equal(t, "decisions/my-own-name", view.ID)
	require.Empty(t, r.v.created)
}

func TestWriteRoomDecision_WaitsForTheFirstBuildOfTheCatalogueAndStopsWithItsContextWhenItNeverComes(t *testing.T) {
	r := newRig(t)
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()

	_, written, err := r.svc.WriteRoomDecision(ctx, agreement())

	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.False(t, written)
	require.Empty(t, r.v.created)
}

func TestWriteRoomDecision_AClosedServiceStopsAWriterThatWaitsForABuildThatNeverComes(t *testing.T) {
	r := newRig(t)
	done := make(chan error, 1)
	go func() {
		_, _, err := r.svc.WriteRoomDecision(context.WithoutCancel(t.Context()), agreement())
		done <- err
	}()

	r.svc.Close()

	select {
	case err := <-done:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(10 * time.Second):
		t.Fatal("the writer never stopped")
	}
}

func TestWriteRoomDecision_RefusesAHostThatIsNotAPersonaAndAnEmptyDecisionAndWritesNothing(t *testing.T) {
	for name, mutate := range map[string]func(*records.RoomDecisionInput){
		"a host that climbs out": func(in *records.RoomDecisionInput) { in.Host = "../owner" },
		"no room":                func(in *records.RoomDecisionInput) { in.Room = "" },
		"a room with capitals":   func(in *records.RoomDecisionInput) { in.Room = "Room One" },
		"no decision time":       func(in *records.RoomDecisionInput) { in.DecidedAt = time.Time{} },
		"nobody decided":         func(in *records.RoomDecisionInput) { in.DecidedBy = "" },
	} {
		r := newRig(t)
		r.start(t)
		in := agreement()
		mutate(&in)

		_, written, err := r.svc.WriteRoomDecision(t.Context(), in)

		require.ErrorIs(t, err, domain.ErrInvalid, name)
		require.False(t, written, name)
		require.Empty(t, r.v.created, name)
	}
}

func TestWriteRoomDecision_ATopicWithAControlCharacterIsWrittenAsASpaceInTheTitleAndTheBodyQuotesEveryLine(t *testing.T) {
	r := newRig(t)
	r.start(t)
	in := agreement()
	in.Topic = "Fix \x1b[31mred\x1b[0m output"
	in.Decision = "Line one\n## Not a heading"

	view, written, err := r.svc.WriteRoomDecision(t.Context(), in)

	require.NoError(t, err)
	require.True(t, written)
	require.True(t, strings.HasPrefix(view.Title, "War room: Fix "), view.Title)
	require.NotContains(t, view.Title, "\x1b")
	require.Contains(t, view.Body, "> Line one\n> ## Not a heading")
}

func TestWriteRoomDecision_ACommitThatFailsStillLeavesTheRecordWrittenAndSaysSo(t *testing.T) {
	r := newRig(t)
	r.h.fail = &records.CommitFailure{Reason: "git is busy", Cause: errors.New("index.lock")}
	r.start(t)

	view, written, err := r.svc.WriteRoomDecision(t.Context(), agreement())

	require.NoError(t, err)
	require.True(t, written)
	require.Equal(t, "git is busy", view.Uncommitted)
}
