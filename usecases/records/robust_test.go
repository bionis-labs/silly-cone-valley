package records_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
)

func TestCatalogue_AWriteWhoseSyncFailedAndWhoseFileTheOwnerThenDeletedLeavesOnTheNextSyncWithAnEmptyDiff(t *testing.T) {
	r := newRig(t)
	r.h.set(records.Changes{Head: "a"}, nil)
	r.start(t)
	view, err := r.svc.Write(t.Context(), draft())
	require.NoError(t, err)
	r.h.set(records.Changes{}, errors.New("git is busy"))
	r.clock.Advance(5 * time.Second)
	require.Len(t, list(t, r.svc, records.ListInput{}).Records, 1)
	r.v.remove(view.ID + ".md")
	r.h.set(records.Changes{Head: "b"}, nil)
	r.clock.Advance(5 * time.Second)

	require.Empty(t, list(t, r.svc, records.ListInput{}).Records, "the failed sync gave the written path back, so the next one reads it")
}

func TestCatalogue_ARescanThatFailsHalfWayKeepsTheCatalogueInsteadOfReplacingItWithTheHalf(t *testing.T) {
	r := newRig(t)
	for i := range 4 {
		r.note(t, fmt.Sprintf("20261127-09300%d-n", i), fmt.Sprintf("Note %d", i), "x", morning.Add(time.Duration(i)*time.Minute))
	}
	r.h.set(records.Changes{Head: "a"}, nil)
	r.start(t)
	r.v.mu.Lock()
	r.v.scanErr = errors.New("disk trouble")
	r.v.mu.Unlock()
	r.h.set(records.Changes{Head: "b", Rescan: true}, nil)
	r.clock.Advance(5 * time.Second)

	got := list(t, r.svc, records.ListInput{})

	require.Len(t, got.Records, 4)
	require.Empty(t, got.State.Problem, "the catalogue is whole, only the rescan failed")
}

func TestCatalogue_AFileThatCannotBeReadIsListedAsUnreadableAndReadAgainByTheNextSync(t *testing.T) {
	r := newRig(t)
	r.h.set(records.Changes{Head: "a"}, nil)
	r.start(t)
	id := r.note(t, "20261127-093000-locked", "Locked", "x", morning)
	r.v.readErr[id+".md"] = errors.New("open /Users/someone/vault/x.md: permission denied")
	r.h.set(records.Changes{Head: "b", Paths: []string{id + ".md"}}, nil)
	r.clock.Advance(5 * time.Second)

	locked := list(t, r.svc, records.ListInput{})
	delete(r.v.readErr, id+".md")
	r.h.set(records.Changes{Head: "c"}, nil)
	r.clock.Advance(5 * time.Second)
	unlocked := list(t, r.svc, records.ListInput{})

	require.Equal(t, records.ProblemUnreadable, locked.Records[0].Problem, "no path or system text on the wire")
	require.False(t, locked.Records[0].Readable)
	require.Equal(t, []string{"Locked"}, titles(unlocked), "the empty diff of the next sync did not stop it being tried again")
}

func TestCatalogue_APathThatIsNotARecordIDAndCannotBeReadIsGoneNotAGhostRecord(t *testing.T) {
	r := newRig(t)
	r.h.set(records.Changes{Head: "a"}, nil)
	r.start(t)
	r.v.readErr["attachments/img/photo.png"] = errors.New("not a directory")
	r.v.readErr["personas/dinesh/notes"] = errors.New("not a directory")
	r.h.set(records.Changes{Head: "b", Paths: []string{"attachments/img/photo.png", "personas/dinesh/notes"}}, nil)
	r.clock.Advance(5 * time.Second)

	got := list(t, r.svc, records.ListInput{})

	require.Empty(t, got.Records)
	require.Equal(t, records.Counts{}, got.Counts)
}

func TestCatalogue_ACancelledRequestDoesNotKillTheInlineSyncItStartedBecauseItRunsOnTheService(t *testing.T) {
	r := newRig(t)
	r.h.set(records.Changes{Head: "a"}, nil)
	r.start(t)
	entered, release := r.h.blockNextSync()
	r.clock.Advance(5 * time.Second)
	ctx, cancel := context.WithCancel(t.Context())
	answered := make(chan error, 1)
	go func() {
		_, err := r.svc.List(ctx, records.ListInput{})
		answered <- err
	}()
	<-entered

	cancel()
	require.NoError(t, <-answered, "the request stops waiting")
	release <- struct{}{}
	eventually.Until(t, func() bool { return r.h.endedCount() == 2 }, 10*time.Second, time.Millisecond, "the sync finished")

	require.NoError(t, r.h.ctxError(1), "its context was not the request's")
}

func TestClose_CancelsAnInFlightInlineSyncAndWaitsForIt(t *testing.T) {
	r := newRig(t)
	r.start(t)
	entered, _ := r.h.blockNextSync()
	r.clock.Advance(5 * time.Second)
	go func() { _, _ = r.svc.List(t.Context(), records.ListInput{}) }()
	<-entered

	r.svc.Close()

	require.Equal(t, 2, r.h.endedCount(), "Close did not return before the sync did")
	require.ErrorIs(t, r.h.ctxError(1), context.Canceled)
	r.clock.Advance(5 * time.Second)
	_, err := r.svc.List(t.Context(), records.ListInput{})
	require.NoError(t, err, "a read after Close answers from the catalogue and starts no sync")
	require.Equal(t, 2, r.h.syncCount())
}

func TestSync_AWriteBeforeTheFirstBuildStartsNoSecondSyncAtOnce(t *testing.T) {
	r := newRig(t)
	entered, release := r.h.blockNextSync()
	r.svc.Start()
	<-entered

	_, err := r.svc.Write(t.Context(), draft())
	require.NoError(t, err)
	release <- struct{}{}
	<-r.svc.Ready()

	require.Equal(t, 1, r.h.peakRunning())
	require.Equal(t, 1, r.h.syncCount(), "the write did not sync: the first build was already doing it")
}

func TestGet_SkipsGitsHistoryWhileASyncRunsAndSaysSo(t *testing.T) {
	r := newRig(t)
	id := r.note(t, "20261127-093000-fine", "Fine", "the body", morning)
	r.h.revs = []records.Revision{{Commit: "abc", Author: "dinesh", Subject: "note: Fine"}}
	r.h.set(records.Changes{Head: "a"}, nil)
	r.start(t)
	entered, release := r.h.blockNextSync()
	r.clock.Advance(5 * time.Second)
	go func() { _, _ = r.svc.List(t.Context(), records.ListInput{}) }()
	<-entered

	during, err := r.svc.Get(t.Context(), id)
	release <- struct{}{}
	var after records.Detail
	var afterErr error
	eventually.Until(t, func() bool {
		after, afterErr = r.svc.Get(t.Context(), id)
		return afterErr != nil || after.HistoryProblem == ""
	}, 10*time.Second, time.Millisecond, "the sync finished")

	require.NoError(t, err)
	require.Equal(t, "the body", during.Body)
	require.Equal(t, "git is busy", during.HistoryProblem)
	require.Empty(t, during.History)
	require.NoError(t, afterErr)
	require.Equal(t, r.h.revs, after.History)
	require.Equal(t, []string{id + ".md"}, r.h.logPathsCopy(), "git was asked for the history only once the sync was over")
}

func TestGet_ARecordWhoseFileCannotBeReadOpensAsUnreadableNotAsAnError(t *testing.T) {
	r := newRig(t)
	id := r.note(t, "20261127-093000-locked", "Locked", "x", morning)
	r.start(t)
	r.v.readErr[id+".md"] = errors.New("open /Users/someone/vault/x.md: permission denied")

	got, err := r.svc.Get(t.Context(), id)

	require.NoError(t, err)
	require.False(t, got.Record.Readable)
	require.Equal(t, records.ProblemUnreadable, got.Record.Problem)
	require.Empty(t, got.Body)
}

func TestGet_ResolvesLinksTheWayObsidianDoesAndASelfLinkIsNoBacklink(t *testing.T) {
	r := newRig(t)
	const self = "personas/dinesh/notes/20261127-093000-n"
	r.note(t, "20261127-093000-n", "Self", "[["+self+"]] [["+self+"#Heading]] [["+self+"^block]] [["+self+".md]] [[ "+self+" ]]", morning)
	r.v.plant(t, decisionInput("decisions/2026-11-27-plan", "Plan", "See [["+self+"#Heading|the note]] and [["+self+".md]].", morning.Add(time.Hour)))
	r.start(t)

	note, err := r.svc.Get(t.Context(), self)
	require.NoError(t, err)

	require.Len(t, note.Links, 4, "the spelling with spaces is the same target as the plain one")
	for _, link := range note.Links {
		require.Equal(t, self, link.ID, link.Target)
	}
	require.Equal(t, []records.Backlink{{ID: "decisions/2026-11-27-plan", Type: "decision", Title: "Plan"}}, note.Backlinks, "the plan links twice and is listed once, the note's links to itself are none")
}

func TestList_ADuplicateNamesItsOwnPathAndTheOneThatKeptTheID(t *testing.T) {
	r := newRig(t)
	r.v.plantAt(t, "decisions/2026-11-27-a.md", decisionInput("decisions/2026-11-27-a", "The real one", "x", morning))
	r.v.plantAt(t, "decisions/2026-11-27-m.md", decisionInput("decisions/2026-11-27-a", "Copy M", "x", morning))
	r.v.plantAt(t, "decisions/2026-11-27-z.md", decisionInput("decisions/2026-11-27-a", "Copy Z", "x", morning))
	r.h.set(records.Changes{Head: "a"}, nil)
	r.start(t)

	got := list(t, r.svc, records.ListInput{})

	var problems []string
	for _, e := range got.Records {
		problems = append(problems, e.Problem)
	}
	require.ElementsMatch(t, []string{
		"", "decisions/2026-11-27-m.md repeats the id of decisions/2026-11-27-a.md, which comes first and keeps it",
		"decisions/2026-11-27-z.md repeats the id of decisions/2026-11-27-a.md, which comes first and keeps it",
	}, problems)
}

func TestList_RefusesAQueryThatIsNotTextAndCapsTheLimitAtFiveHundred(t *testing.T) {
	r := newRig(t)
	for i := range 600 {
		r.note(t, fmt.Sprintf("20261127-09%04d-n", i), fmt.Sprintf("Note %d", i), "x", morning.Add(time.Duration(i)*time.Second))
	}
	r.start(t)

	_, err := r.svc.List(t.Context(), records.ListInput{Query: "caf\xff"})
	huge := list(t, r.svc, records.ListInput{Limit: 1_000_000})
	negative := list(t, r.svc, records.ListInput{Limit: -5})

	require.ErrorIs(t, err, domain.ErrInvalid)
	require.Len(t, huge.Records, 500)
	require.Len(t, negative.Records, 100, "a limit that is not positive means the default")
}

func TestSearch_ATitleThatMatchesWinsOverABodyThatMatchesToo(t *testing.T) {
	r := newRig(t)
	r.note(t, "20261127-093000-both", "Rate limit decision", "Later we discussed the rate limit again, at length.", morning)
	r.start(t)

	got := list(t, r.svc, records.ListInput{Query: "RATE LIMIT"})

	require.Equal(t, "Rate limit decision", got.Records[0].Snippet)
}

func TestSearch_GivesTheRuneOffsetsOfTheMatchInsideTheSnippet(t *testing.T) {
	r := newRig(t)
	long := strings.Repeat("ééé  \n ", 30)
	r.note(t, "20261127-093000-long", "Long", long+"The NEEDLE here "+long, morning)
	r.note(t, "20261127-093100-short", "Short", "a needle", morning.Add(time.Minute))
	r.note(t, "20261127-093200-title", "Needle in the title", "x", morning.Add(2*time.Minute))
	r.start(t)

	got := list(t, r.svc, records.ListInput{Query: "needle"})

	require.Len(t, got.Records, 3)
	for _, e := range got.Records {
		runes := []rune(e.Snippet)
		require.LessOrEqual(t, e.SnippetTo, len(runes), e.Title)
		require.Equal(t, "needle", strings.ToLower(string(runes[e.SnippetFrom:e.SnippetTo])), e.Title)
	}
	require.Equal(t, 0, got.Records[0].SnippetFrom, "a match at the start of the title")
	require.Equal(t, 2, got.Records[1].SnippetFrom, "after 'a '")
	require.NotContains(t, got.Records[2].Snippet, "  ", "runs of white space are one space, so the offsets are into the collapsed text")
}

func TestSearch_StopsWhenTheRequestIsCancelledAndReadsNothingMore(t *testing.T) {
	r := newRig(t)
	r.note(t, "20261127-093000-a", "Find me", "needle", morning)
	r.start(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	got, err := r.svc.List(ctx, records.ListInput{Query: "needle"})

	require.NoError(t, err)
	require.Empty(t, got.Records)
	require.True(t, got.Partial)
}
