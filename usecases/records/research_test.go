package records_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/fakeclock"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
)

func researchBody(t *testing.T) string {
	t.Helper()
	opened, err := domain.ParseWebAddress("https://example.org/a/docs/limits")
	require.NoError(t, err)
	report, err := domain.ParseResearchReportFrom(domain.ResearchInput{
		Summary: "Token bucket and sliding window both fit; the token bucket is simpler.",
		Claims: []domain.ClaimInput{
			{ID: "c1", Label: "observed", Text: "Library A implements a token bucket.", Sources: []string{"s1"}},
			{ID: "c2", Label: "inferred", Text: "A is enough for 100 requests a minute per key.", From: []string{"c1"}},
		},
		Sources:   []domain.SourceInput{{ID: "s1", URL: "https://example.org/a/docs/limits", Title: "Library A: limits"}},
		Checklist: []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "c1"}},
	}, domain.ResearchEvidence{Opened: []domain.WebAddress{opened}})
	require.NoError(t, err)
	return domain.RenderResearch("Which rate-limiting algorithm should the public API use?", "Laurie", report)
}

func research(t *testing.T) records.ResearchDraft {
	return records.ResearchDraft{
		Task: taskOneUUID, Run: runUUID, Project: projectUUID, Title: "Compare rate-limit libraries", Author: "laurie",
		Body: researchBody(t), At: time.Date(2026, 11, 27, 9, 4, 31, 0, time.FixedZone("CLT", -3*3600)),
	}
}

func TestWriteResearch_PublishesTheDocumentByteForByteAsAnUntrustedRecordOfTheResearcherForTheTaskAndCommitsItAsHer(t *testing.T) {
	r := newRig(t)
	r.start(t)

	view, written, err := r.svc.WriteResearch(t.Context(), research(t))

	require.NoError(t, err)
	require.True(t, written)
	require.Equal(t, "research/2026-11-27-compare-rate-limit-libraries", view.ID)
	require.Equal(t, "research", view.Type)
	require.Equal(t, "Compare rate-limit libraries", view.Title)
	require.Equal(t, "laurie", view.Author)
	require.Equal(t, taskOneUUID, view.Item)
	require.Equal(t, runUUID, view.Run)
	require.Equal(t, projectUUID, view.Project)
	require.Equal(t, "accepted", view.Status)
	require.True(t, view.Untrusted)
	require.Equal(t, researchBody(t), view.Body)
	stored := r.v.files[view.ID+".md"]
	require.Equal(t, researchBody(t), stored.Body(), "the file holds the report as the engine wrote it")
	require.True(t, stored.Front().Untrusted)
	require.Equal(t, []records.Commit{{
		ID: domain.RecordID(view.ID), Author: "laurie", Subject: "research: Compare rate-limit libraries", Item: taskOneUUID, Run: runUUID,
	}}, r.h.commits)
}

func TestWriteResearch_TheNameCarriesTheDateOfTheClocksLocationNotOfUTC(t *testing.T) {
	santiago, err := time.LoadLocation("America/Santiago")
	require.NoError(t, err)
	v := newVault()
	svc := records.New(v, &history{}, fakeclock.New(time.Date(2026, 11, 27, 22, 0, 0, 0, santiago)))
	t.Cleanup(svc.Close)
	svc.Start()
	<-svc.Ready()
	in := research(t)
	in.At = time.Date(2026, 11, 28, 1, 30, 0, 0, time.UTC)

	view, _, err := svc.WriteResearch(t.Context(), in)

	require.NoError(t, err)
	require.Equal(t, "research/2026-11-27-compare-rate-limit-libraries", view.ID)
}

func TestWriteResearch_ARetryForTheSameTaskWritesNothingAndAnswersWithTheRecordItAlreadyHas(t *testing.T) {
	r := newRig(t)
	r.start(t)
	first, _, err := r.svc.WriteResearch(t.Context(), research(t))
	require.NoError(t, err)

	again, written, err := r.svc.WriteResearch(t.Context(), research(t))

	require.NoError(t, err)
	require.False(t, written)
	require.Equal(t, first.ID, again.ID)
	require.Len(t, r.v.created, 1)
	require.Len(t, r.h.commits, 1)
}

func TestWriteResearch_AFirstWriteThatFailsLeavesNothingAndTheRetryWritesExactlyOneRecord(t *testing.T) {
	r := newRig(t)
	r.start(t)
	r.v.createErr = errors.New("the disk is full")

	_, written, err := r.svc.WriteResearch(t.Context(), research(t))
	require.Error(t, err)
	require.False(t, written)
	require.Empty(t, r.v.created)
	require.Empty(t, r.h.commits)
	r.v.createErr = nil

	view, written, err := r.svc.WriteResearch(t.Context(), research(t))

	require.NoError(t, err)
	require.True(t, written)
	require.Len(t, r.v.created, 1)
	require.Equal(t, "research/2026-11-27-compare-rate-limit-libraries", view.ID)
}

func TestWriteResearch_ACrashAfterTheWriteIsAnsweredWithTheSameRecordByTheNextEngineThatReadsTheVault(t *testing.T) {
	r := newRig(t)
	r.start(t)
	first, _, err := r.svc.WriteResearch(t.Context(), research(t))
	require.NoError(t, err)
	r.svc.Close()
	next := records.New(r.v, &history{}, clock())
	t.Cleanup(next.Close)
	next.Start()
	<-next.Ready()

	again, written, err := next.WriteResearch(t.Context(), research(t))

	require.NoError(t, err)
	require.False(t, written, "the file is the proof that the task was published")
	require.Equal(t, first.ID, again.ID)
	require.Len(t, r.v.created, 1)
}

func TestWriteResearch_SixteenWritersForOneTaskLeaveExactlyOneRecord(t *testing.T) {
	r := newRig(t)
	r.start(t)
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() { _, _, _ = r.svc.WriteResearch(t.Context(), research(t)) })
	}
	wg.Wait()

	require.Len(t, r.v.created, 1)
}

func TestWriteResearch_TwoTasksWithTheSameTitleOnTheSameDayAreTwoRecordsAndTheSecondTakesTheNextName(t *testing.T) {
	r := newRig(t)
	r.start(t)
	second := research(t)
	second.Task = taskTwoUUID

	first, _, err := r.svc.WriteResearch(t.Context(), research(t))
	require.NoError(t, err)
	other, written, err := r.svc.WriteResearch(t.Context(), second)

	require.NoError(t, err)
	require.True(t, written)
	require.Equal(t, "research/2026-11-27-compare-rate-limit-libraries", first.ID)
	require.Equal(t, "research/2026-11-27-compare-rate-limit-libraries-2", other.ID)
	require.Len(t, r.v.created, 2)
}

func TestWriteResearch_ARecordOfAnotherTypeThatNamesTheTaskIsNotThePublishedReport(t *testing.T) {
	r := newRig(t)
	r.v.plant(t, domain.RecordInput{
		ID: "decisions/2026-11-27-x", Type: "decision", Title: "x", Status: "accepted", Author: "erlich", DecidedBy: "owner", Item: taskOneUUID, Run: "none",
		Created: "2026-11-27T09:30:00Z", Updated: "2026-11-27T09:30:00Z", Body: "x",
	})
	r.start(t)

	_, written, err := r.svc.WriteResearch(t.Context(), research(t))

	require.NoError(t, err)
	require.True(t, written)
}

func TestWriteResearch_ABodyThatIsNotAResearchDocumentTheEngineWroteIsRefusedAndNothingIsWritten(t *testing.T) {
	for name, body := range map[string]string{
		"prose":       "A summary I wrote myself.",
		"empty":       "",
		"hand edited": researchBody(t) + "\n\n- c9 (observed: s1): Smuggled in.",
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			r.start(t)
			in := research(t)
			in.Body = body

			_, written, err := r.svc.WriteResearch(t.Context(), in)

			require.ErrorIs(t, err, domain.ErrInvalid)
			require.False(t, written)
			require.Empty(t, r.v.created)
		})
	}
}

func TestWriteResearch_ACommitThatFailsStillLeavesTheRecordWrittenAndSaysSo(t *testing.T) {
	r := newRig(t)
	r.start(t)
	r.h.fail = &records.CommitFailure{Reason: "git is busy", Cause: errors.New("locked")}

	view, written, err := r.svc.WriteResearch(t.Context(), research(t))

	require.NoError(t, err)
	require.True(t, written)
	require.Equal(t, "git is busy", view.Uncommitted)
	require.Len(t, r.v.created, 1)
}

func TestWriteResearch_WaitsForTheCatalogueSoARecordWrittenBeforeARestartIsNeverWrittenTwice(t *testing.T) {
	r := newRig(t)
	done := make(chan error, 1)
	go func() {
		_, _, err := r.svc.WriteResearch(t.Context(), research(t))
		done <- err
	}()

	select {
	case err := <-done:
		t.Fatalf("it wrote before the catalogue was built: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	require.Empty(t, r.v.created)
	r.start(t)

	require.NoError(t, <-done)
	require.Len(t, r.v.created, 1)
}

func TestWriteResearch_ACancelledContextBeforeTheCatalogueIsBuiltWritesNothing(t *testing.T) {
	r := newRig(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, written, err := r.svc.WriteResearch(ctx, research(t))

	require.ErrorIs(t, err, context.Canceled)
	require.False(t, written)
	require.Empty(t, r.v.created)
}

func TestWrite_AResearchRecordWithoutTheUntrustedMarkAndAnUntrustedRecordOfAnyOtherTypeAreRefused(t *testing.T) {
	r := newRig(t)
	r.start(t)
	research := records.Draft{Type: "research", Author: "laurie", Title: "x", Body: "x", Item: taskOneUUID, At: morning}
	note := records.Draft{Type: "note", Author: "dinesh", Title: "x", Body: "x", Untrusted: true, At: morning}

	_, errResearch := r.svc.Write(t.Context(), research)
	_, errNote := r.svc.Write(t.Context(), note)

	for _, err := range []error{errResearch, errNote} {
		var bad *domain.ValidationError
		require.ErrorAs(t, err, &bad)
		require.Equal(t, "untrusted", bad.Field)
	}
	require.Empty(t, r.v.created)
}

func TestList_AResearchRecordIsListedWithItsTypeCountedAndFilteredByTypeAndItsDetailSaysItIsUntrusted(t *testing.T) {
	r := newRig(t)
	r.v.plant(t, noteInput("personas/dinesh/notes/20261127-093000-x", "A note", "dinesh", "body", morning))
	r.start(t)
	view, _, err := r.svc.WriteResearch(t.Context(), research(t))
	require.NoError(t, err)

	all := list(t, r.svc, records.ListInput{})
	only := list(t, r.svc, records.ListInput{Type: "research"})
	detail, err := r.svc.Get(t.Context(), view.ID)

	require.NoError(t, err)
	require.Equal(t, 1, all.Counts.Research)
	require.Equal(t, 1, all.Counts.Note)
	require.Equal(t, []string{"research"}, typesOf(only))
	require.Equal(t, "research", detail.Record.Type)
	require.True(t, detail.Record.Untrusted)
	require.Equal(t, researchBody(t), detail.Body)
	require.Equal(t, taskOneUUID, only.Records[0].Item)
}

func typesOf(l records.Listing) []string {
	var out []string
	for _, e := range l.Records {
		out = append(out, e.Type)
	}
	return out
}

func TestList_AnUnreadableResearchRecordIsUntrustedBecauseItsBodyCameFromTheWebAndAnUnreadableNoteIsNot(t *testing.T) {
	r := newRig(t)
	r.v.broken["research/2026-11-26-typo.md"] = true
	r.v.raw["research/2026-11-26-typo.md"] = "---\nuntrusted: \"yes\"\n---\nraw words"
	r.v.broken["personas/dinesh/notes/20261127-093500-broken.md"] = true
	r.start(t)

	research := list(t, r.svc, records.ListInput{Type: "research"})
	notes := list(t, r.svc, records.ListInput{Type: "note"})
	detail, err := r.svc.Get(t.Context(), "research/2026-11-26-typo")

	require.NoError(t, err)
	require.Len(t, research.Records, 1)
	require.False(t, research.Records[0].Readable)
	require.True(t, research.Records[0].Untrusted)
	require.False(t, notes.Records[0].Untrusted)
	require.False(t, detail.Record.Readable)
	require.True(t, detail.Record.Untrusted)
	require.Equal(t, "---\nuntrusted: \"yes\"\n---\nraw words", detail.Body)
}
