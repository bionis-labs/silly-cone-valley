package records_test

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/fakeclock"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
)

const goalUUID = "5a1c3e7b-2d4f-4a60-9b8c-1e2f3a4b5c6d"

type rig struct {
	v     *vault
	h     *history
	clock *fakeclock.Clock
	svc   *records.Service
}

func newRig(t *testing.T) rig {
	t.Helper()
	v, h, c := newVault(), &history{}, clock()
	svc := records.New(v, h, c)
	t.Cleanup(svc.Close)
	return rig{v: v, h: h, clock: c, svc: svc}
}

func (r rig) start(t *testing.T) {
	t.Helper()
	r.svc.Start()
	select {
	case <-r.svc.Ready():
	case <-time.After(10 * time.Second):
		t.Fatal("the first build never finished")
	}
}

func noteInput(id, title, author, body string, at time.Time) domain.RecordInput {
	stamp := at.UTC().Format(time.RFC3339)
	return domain.RecordInput{ID: id, Type: "note", Title: title, Status: "accepted", Author: author, Item: "none", Run: "none", Created: stamp, Updated: stamp, Body: body}
}

func decisionInput(id, title, body string, at time.Time) domain.RecordInput {
	stamp := at.UTC().Format(time.RFC3339)
	return domain.RecordInput{
		ID: id, Type: "decision", Title: title, Status: "accepted", Author: "erlich", DecidedBy: "owner", Item: goalUUID, Run: "none", Created: stamp, Updated: stamp, Body: body,
	}
}

func (r rig) note(t *testing.T, name, title, body string, at time.Time) string {
	t.Helper()
	id := "personas/dinesh/notes/" + name
	r.v.plant(t, noteInput(id, title, "dinesh", body, at))
	return id
}

func titles(l records.Listing) []string {
	var out []string
	for _, e := range l.Records {
		out = append(out, e.Title)
	}
	return out
}

func ids(l records.Listing) []string {
	var out []string
	for _, e := range l.Records {
		out = append(out, e.ID)
	}
	return out
}

func list(t *testing.T, svc *records.Service, in records.ListInput) records.Listing {
	t.Helper()
	l, err := svc.List(t.Context(), in)
	require.NoError(t, err)
	return l
}

func TestSync_TheFirstBuildSyncsOnceAndReadsWithinFiveSecondsDoNotSyncAgain(t *testing.T) {
	r := newRig(t)
	r.start(t)
	require.Equal(t, 1, r.h.syncCount())

	list(t, r.svc, records.ListInput{})
	list(t, r.svc, records.ListInput{Query: "x"})
	_, err := r.svc.Get(t.Context(), "decisions/none")
	require.ErrorIs(t, err, domain.ErrNotFound)
	r.clock.Advance(4999 * time.Millisecond)
	list(t, r.svc, records.ListInput{})

	require.Equal(t, 1, r.h.syncCount(), "two reads within 5 s share one sync")
}

func TestSync_AReadAfterFiveSecondsSyncsAgainBeforeItAnswersAndThenTheClockStartsOver(t *testing.T) {
	r := newRig(t)
	r.start(t)
	r.h.set(records.Changes{Head: "a"}, nil)
	list(t, r.svc, records.ListInput{})
	require.Equal(t, 1, r.h.syncCount())

	r.clock.Advance(5 * time.Second)
	list(t, r.svc, records.ListInput{})
	list(t, r.svc, records.ListInput{})

	require.Equal(t, 2, r.h.syncCount(), "after 5 s the next read syncs, the one right after it does not")
	r.clock.Advance(5 * time.Second)
	_, err := r.svc.Get(t.Context(), "standups/none")
	require.ErrorIs(t, err, domain.ErrNotFound)
	require.Equal(t, 3, r.h.syncCount())
}

func TestSync_ARunningSyncIsSkippedAndTheReadUsesTheCatalogueAsItIsWithoutWaiting(t *testing.T) {
	r := newRig(t)
	r.note(t, "20261127-093000-first", "First", "x", morning)
	r.start(t)
	entered, release := r.h.blockNextSync()
	r.clock.Advance(5 * time.Second)
	slow := make(chan records.Listing, 1)
	go func() {
		l, _ := r.svc.List(t.Context(), records.ListInput{})
		slow <- l
	}()
	<-entered

	during := list(t, r.svc, records.ListInput{})

	require.Equal(t, []string{"First"}, titles(during), "the read answers from the catalogue while git is busy")
	require.Equal(t, 2, r.h.syncCount(), "the second read did not start another sync")
	release <- struct{}{}
	require.Equal(t, []string{"First"}, titles(<-slow))
}

func TestSync_RunsBeforeAnEngineWriteButNotMoreThanOncePerFiveSeconds(t *testing.T) {
	r := newRig(t)
	r.start(t)
	_, err := r.svc.Write(t.Context(), draft())
	require.NoError(t, err)
	require.Equal(t, 1, r.h.syncCount(), "the start sync is recent")

	r.clock.Advance(6 * time.Second)
	d := draft()
	d.Title = "Second"
	_, err = r.svc.Write(t.Context(), d)

	require.NoError(t, err)
	require.Equal(t, 2, r.h.syncCount())
	require.Len(t, r.v.created, 2)
}

func TestSync_ASyncThatReportsAnOwnersEditIsInTheCatalogueBeforeTheReadAnswers(t *testing.T) {
	r := newRig(t)
	r.h.set(records.Changes{Head: "a"}, nil)
	r.start(t)
	id := r.note(t, "20261127-093000-edited-in-obsidian", "Edited in Obsidian", "x", morning)
	r.h.set(records.Changes{Head: "b", Paths: []string{id + ".md"}}, nil)
	r.clock.Advance(5 * time.Second)

	got := list(t, r.svc, records.ListInput{})

	require.Equal(t, []string{"Edited in Obsidian"}, titles(got))
	require.Equal(t, []string{"", "a"}, r.h.syncs[:2], "the first sync knows no head, the next one sends the head the catalogue saw")
}

func TestCatalogue_AWriteIsInTheCatalogueAtOnceWithoutAScanOrASync(t *testing.T) {
	r := newRig(t)
	r.start(t)
	scans := len(r.v.scanned)

	view, err := r.svc.Write(t.Context(), draft())
	require.NoError(t, err)
	got := list(t, r.svc, records.ListInput{Type: "note"})

	require.Equal(t, []string{view.ID}, ids(got))
	require.Equal(t, 1, got.Counts.Note)
	require.Len(t, r.v.scanned, scans, "no rescan")
	require.Empty(t, r.v.readPaths(), "no read of the disk either")
}

func TestCatalogue_AWriteThatArrivesWhileTheFirstBuildScansIsNotLost(t *testing.T) {
	r := newRig(t)
	r.v.scanGate, r.v.scanTaken = make(chan struct{}), make(chan struct{})
	r.svc.Start()
	<-r.v.scanTaken
	view, err := r.svc.Write(t.Context(), draft())
	require.NoError(t, err)
	close(r.v.scanGate)
	<-r.svc.Ready()

	require.Equal(t, []string{view.ID}, ids(list(t, r.svc, records.ListInput{})), "the scan had already taken its snapshot, so only the replay can have kept it")
}

func TestCatalogue_ASyncAddsTheChangedFileDropsTheDeletedOneAndFollowsARename(t *testing.T) {
	r := newRig(t)
	oldName := r.note(t, "20261127-093000-old-name", "Old name", "x", morning)
	gone := r.note(t, "20261127-093100-doomed", "Doomed", "x", morning.Add(time.Minute))
	r.h.set(records.Changes{Head: "a"}, nil)
	r.start(t)
	require.Equal(t, []string{"Doomed", "Old name"}, titles(list(t, r.svc, records.ListInput{})))

	r.v.remove(gone + ".md")
	r.v.remove(oldName + ".md")
	renamed := r.note(t, "20261127-093000-new-name", "New name", "x", morning)
	fresh := r.note(t, "20261127-093200-fresh", "Fresh", "x", morning.Add(2*time.Minute))
	r.h.set(records.Changes{Head: "b", Paths: []string{gone + ".md", oldName + ".md", renamed + ".md", fresh + ".md"}}, nil)
	r.clock.Advance(5 * time.Second)

	got := list(t, r.svc, records.ListInput{})

	require.Equal(t, []string{"Fresh", "New name"}, titles(got), "the deleted file is gone, the renamed one is listed once under its new name")
	require.Equal(t, 2, got.Counts.Note)
}

func TestCatalogue_ARescanRebuildsEverythingFromAFullScan(t *testing.T) {
	r := newRig(t)
	r.note(t, "20261127-093000-kept", "Kept", "x", morning)
	r.h.set(records.Changes{Head: "a"}, nil)
	r.start(t)
	r.note(t, "20261127-093100-found-by-rescan", "Found by rescan", "x", morning.Add(time.Minute))
	r.v.notRecords["Loose.md"] = true
	scans := len(r.v.scanned)
	r.h.set(records.Changes{Head: "c", Rescan: true}, nil)
	r.clock.Advance(5 * time.Second)

	got := list(t, r.svc, records.ListInput{})

	require.Equal(t, []string{"Found by rescan", "Kept"}, titles(got))
	require.Equal(t, 1, got.NotRecords)
	require.Len(t, r.v.scanned, scans+1)
	require.Empty(t, r.v.readPaths(), "a rescan scans, it does not read file by file")
}

func TestCatalogue_ASyncThatFailsKeepsTheCatalogueAndTheNextOneTriesAgain(t *testing.T) {
	r := newRig(t)
	r.note(t, "20261127-093000-kept", "Kept", "x", morning)
	r.h.set(records.Changes{Head: "a"}, nil)
	r.start(t)
	r.h.set(records.Changes{}, errors.New("git is busy"))
	r.clock.Advance(5 * time.Second)

	failed := list(t, r.svc, records.ListInput{})
	r.h.set(records.Changes{Head: "b"}, nil)
	r.clock.Advance(5 * time.Second)
	list(t, r.svc, records.ListInput{})

	require.Equal(t, []string{"Kept"}, titles(failed), "a failed sync is not a failed read")
	require.Equal(t, []string{"", "a", "a"}, r.h.syncs, "the head the catalogue knows is still the old one after a failure")
}

func TestCatalogue_AStartWhoseSyncFailedStillListsTheFilesAndRebuildsWhenGitComesBack(t *testing.T) {
	r := newRig(t)
	r.h.set(records.Changes{}, errors.New("git is busy"))
	r.note(t, "20261127-093000-on-disk", "On disk", "x", morning)
	r.start(t)
	require.Equal(t, []string{"On disk"}, titles(list(t, r.svc, records.ListInput{})))
	r.note(t, "20261127-093100-added-meanwhile", "Added meanwhile", "x", morning.Add(time.Minute))
	r.h.set(records.Changes{Head: "a"}, nil)
	r.clock.Advance(5 * time.Second)

	got := list(t, r.svc, records.ListInput{})

	require.Equal(t, []string{"Added meanwhile", "On disk"}, titles(got), "with no known head the first good sync reads everything again")
}

func TestList_IsIndexingUntilTheFirstBuildFinishes(t *testing.T) {
	r := newRig(t)
	r.note(t, "20261127-093000-kept", "Kept", "x", morning)
	r.v.scanGate = make(chan struct{})
	r.svc.Start()

	during := list(t, r.svc, records.ListInput{})
	close(r.v.scanGate)
	<-r.svc.Ready()
	after := list(t, r.svc, records.ListInput{})

	require.True(t, during.Indexing)
	require.Empty(t, during.Records)
	require.False(t, after.Indexing)
	require.Equal(t, []string{"Kept"}, titles(after))
	require.Equal(t, "/vaults/test", after.Vault)
}

func TestList_FiltersByTypeAuthorItemAndStatusNewestFirst(t *testing.T) {
	r := newRig(t)
	r.note(t, "20261127-093000-old", "Old", "x", morning)
	r.note(t, "20261127-100000-new", "New", "x", morning.Add(time.Hour))
	r.v.plant(t, noteInput("personas/gilfoyle/notes/20261127-110000-theirs", "Theirs", "gilfoyle", "x", morning.Add(2*time.Hour)))
	r.v.plant(t, decisionInput("decisions/2026-11-27-plan", "Plan approved", "y", morning.Add(3*time.Hour)))
	draft := decisionInput("decisions/2026-11-27-draft", "A draft", "y", morning.Add(4*time.Hour))
	draft.Status, draft.Item = "draft", "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"
	r.v.plant(t, draft)
	r.start(t)

	require.Equal(t, []string{"A draft", "Plan approved", "Theirs", "New", "Old"}, titles(list(t, r.svc, records.ListInput{})))
	require.Equal(t, []string{"Theirs", "New", "Old"}, titles(list(t, r.svc, records.ListInput{Type: "note"})))
	require.Equal(t, []string{"New", "Old"}, titles(list(t, r.svc, records.ListInput{Author: "dinesh"})))
	require.Equal(t, []string{"Plan approved"}, titles(list(t, r.svc, records.ListInput{Item: goalUUID})))
	require.Equal(t, []string{"A draft"}, titles(list(t, r.svc, records.ListInput{Status: "draft"})))
	require.Equal(t, []string{"Plan approved"}, titles(list(t, r.svc, records.ListInput{Type: "decision", Status: "accepted"})))
	require.Equal(t, []string{"A draft", "Plan approved"}, titles(list(t, r.svc, records.ListInput{Limit: 2})))
}

func TestList_RecordsOfOneSecondThatShareAStemAreNewestFirstByTheirNumberNotByTheirText(t *testing.T) {
	r := newRig(t)
	stamp := morning.Format(time.RFC3339)
	for _, name := range []string{"standups/2026-11-27", "standups/2026-11-27-2", "standups/2026-11-27-10", "standups/2026-11-27-3"} {
		r.v.plant(t, domain.RecordInput{ID: name, Type: "standup", Title: "Title of " + name, Status: "accepted", Author: "engine", Created: stamp, Updated: stamp, Body: "x"})
	}
	r.start(t)

	got := ids(list(t, r.svc, records.ListInput{Type: "standup"}))

	require.Equal(t, []string{"standups/2026-11-27-10", "standups/2026-11-27-3", "standups/2026-11-27-2", "standups/2026-11-27"}, got)
}

func TestList_RefusesAFilterThatIsNotOneAndReadsNothingForIt(t *testing.T) {
	r := newRig(t)
	r.start(t)
	for name, in := range map[string]records.ListInput{
		"an unknown type":           {Type: "memo"},
		"an author that climbs out": {Author: "../x"},
		"an unknown status":         {Status: "final"},
		"a query too long":          {Query: string(make([]byte, 201))},
	} {
		_, err := r.svc.List(t.Context(), records.ListInput(in))
		require.ErrorIs(t, err, domain.ErrInvalid, name)
	}
	require.Empty(t, r.v.readPaths())
}

func TestList_AHeaderThatDoesNotParseIsListedAsUnreadableWithTheTypeOfItsFolder(t *testing.T) {
	r := newRig(t)
	r.note(t, "20261127-093000-fine", "Fine", "x", morning)
	r.v.broken["decisions/2026-11-27-broken.md"] = true
	r.v.broken["personas/dinesh/notes/20261127-093500-broken.md"] = true
	r.start(t)

	all := list(t, r.svc, records.ListInput{})
	decisions := list(t, r.svc, records.ListInput{Type: "decision"})

	require.Len(t, all.Records, 3)
	require.Equal(t, "Fine", all.Records[0].Title, "readable records come first, unreadable ones have no date")
	broken := decisions.Records[0]
	require.Equal(t, records.Entry{
		ID: "decisions/2026-11-27-broken", Type: "decision", Readable: false, Problem: "title: must be 1 to 200 characters on one line",
	}, broken)
	require.Equal(t, records.Counts{Note: 2, Decision: 1}, all.Counts, "an unreadable record counts under its folder's type")
}

func TestList_TwoFilesThatClaimOneIDKeepTheFirstInPathOrderAndListTheSecondAsUnreadable(t *testing.T) {
	r := newRig(t)
	r.v.plantAt(t, "decisions/2026-11-27-a.md", decisionInput("decisions/2026-11-27-a", "The real one", "x", morning))
	r.v.plantAt(t, "decisions/2026-11-27-z.md", decisionInput("decisions/2026-11-27-a", "The copy", "x", morning.Add(time.Hour)))
	r.h.set(records.Changes{Head: "a"}, nil)
	r.start(t)

	got := list(t, r.svc, records.ListInput{})

	require.Len(t, got.Records, 2)
	require.Equal(t, "The real one", got.Records[0].Title)
	require.True(t, got.Records[0].Readable)
	require.Equal(t, "decisions/2026-11-27-a", got.Records[1].ID)
	require.False(t, got.Records[1].Readable)
	require.Contains(t, got.Records[1].Problem, "decisions/2026-11-27-a.md")
	require.Empty(t, got.Records[1].Title, "the copy shows nothing of its header")
	detail, err := r.svc.Get(t.Context(), "decisions/2026-11-27-a")
	require.NoError(t, err)
	require.Equal(t, "The real one", detail.Record.Title, "the id opens the one that kept it")

	r.v.remove("decisions/2026-11-27-a.md")
	r.h.set(records.Changes{Head: "b", Paths: []string{"decisions/2026-11-27-a.md"}}, nil)
	r.clock.Advance(5 * time.Second)
	after := list(t, r.svc, records.ListInput{})

	require.Equal(t, []string{"The copy"}, titles(after), "when the first goes away the copy is the record")
	require.True(t, after.Records[0].Readable)
}

func TestList_FilesThatAreNotRecordIDsAreCountedAndNotListed(t *testing.T) {
	r := newRig(t)
	r.note(t, "20261127-093000-fine", "Fine", "x", morning)
	r.v.notRecords["README.md"] = true
	r.v.notRecords["Projects/Big Idea.md"] = true
	r.h.set(records.Changes{Head: "a"}, nil)
	r.start(t)

	got := list(t, r.svc, records.ListInput{})

	require.Equal(t, []string{"Fine"}, titles(got))
	require.Equal(t, 2, got.NotRecords)
	require.Equal(t, 1, got.Counts.Note)

	r.v.remove("Projects/Big Idea.md")
	r.v.notRecords["Another.md"] = true
	r.h.set(records.Changes{Head: "b", Paths: []string{"Projects/Big Idea.md", "Another.md"}}, nil)
	r.clock.Advance(5 * time.Second)
	require.Equal(t, 2, list(t, r.svc, records.ListInput{}).NotRecords, "a sync adds and removes them from the count")
}

func TestList_CountsCoverTheWholeVaultWhateverTheFilterOrLimit(t *testing.T) {
	r := newRig(t)
	for i := range 3 {
		r.note(t, fmt.Sprintf("20261127-09300%d-n", i), "N", "x", morning)
	}
	r.v.plant(t, decisionInput("decisions/2026-11-27-plan", "Plan", "y", morning))
	r.start(t)

	got := list(t, r.svc, records.ListInput{Type: "decision", Limit: 1})

	require.Equal(t, records.Counts{Note: 3, Decision: 1}, got.Counts)
	require.Len(t, got.Records, 1)
}

func TestList_ReadsNoFileForAPlainList(t *testing.T) {
	r := newRig(t)
	r.note(t, "20261127-093000-fine", "Fine", "x", morning)
	r.start(t)

	list(t, r.svc, records.ListInput{})
	list(t, r.svc, records.ListInput{Type: "note", Author: "dinesh"})

	require.Empty(t, r.v.readPaths(), "a list is answered from the catalogue")
}

func TestList_CarriesTheStateOfTheVaultAndClearsItWhenTheVaultDoes(t *testing.T) {
	r := newRig(t)
	r.h.state = records.State{Problem: "git is busy", Waiting: 2}
	r.start(t)

	busy := list(t, r.svc, records.ListInput{})
	r.h.mu.Lock()
	r.h.state = records.State{}
	r.h.mu.Unlock()
	cleared := list(t, r.svc, records.ListInput{})

	require.Equal(t, records.State{Problem: "git is busy", Waiting: 2}, busy.State)
	require.Equal(t, records.State{}, cleared.State)
}

func TestList_AFolderThatCouldNotBeScannedIsAProblemAndTheNextGoodSyncClearsIt(t *testing.T) {
	r := newRig(t)
	r.note(t, "20261127-093000-fine", "Fine", "x", morning)
	r.v.scanErr = errors.New("the vault folder is a link")
	r.start(t)

	failed := list(t, r.svc, records.ListInput{})
	r.v.mu.Lock()
	r.v.scanErr = nil
	r.v.mu.Unlock()
	r.h.set(records.Changes{Head: "a"}, nil)
	r.clock.Advance(5 * time.Second)
	fixed := list(t, r.svc, records.ListInput{})

	require.Equal(t, "some records could not be read", failed.State.Problem)
	require.Empty(t, fixed.State.Problem)
	require.Equal(t, []string{"Fine"}, titles(fixed))
}

func TestSearch_FindsATitleOrABodyWhateverTheCaseAndGivesASnippetAroundTheFirstMatch(t *testing.T) {
	r := newRig(t)
	r.note(t, "20261127-093000-title", "Rate Limit for the API", "nothing here", morning)
	r.note(t, "20261127-093100-body", "Cache keys", "Keep one key per line.\nThe API allows 100 REQUESTS a minute, per user.", morning.Add(time.Minute))
	r.note(t, "20261127-093200-other", "Unrelated", "nothing", morning.Add(2*time.Minute))
	r.note(t, "20261127-093300-school", "École", "L'ÉCOLE est fermée", morning.Add(3*time.Minute))
	r.start(t)

	byTitle := list(t, r.svc, records.ListInput{Query: "rate limit"})
	byBody := list(t, r.svc, records.ListInput{Query: "requests A minute"})
	accented := list(t, r.svc, records.ListInput{Query: "école"})

	require.Equal(t, []string{"Rate Limit for the API"}, titles(byTitle))
	require.Equal(t, "Rate Limit for the API", byTitle.Records[0].Snippet)
	require.Equal(t, []string{"Cache keys"}, titles(byBody))
	require.Equal(t, "Keep one key per line. The API allows 100 REQUESTS a minute, per user.", byBody.Records[0].Snippet)
	require.Equal(t, []string{"École"}, titles(accented))
	require.False(t, byTitle.Partial)
}

func TestSearch_ASnippetOfALongBodyIsCutOnBothSidesAtWholeCharacters(t *testing.T) {
	r := newRig(t)
	long := ""
	for range 40 {
		long += "ééé "
	}
	r.note(t, "20261127-093000-long", "Long", long+"NEEDLE "+long, morning)
	r.start(t)

	got := list(t, r.svc, records.ListInput{Query: "needle"})

	snippet := got.Records[0].Snippet
	require.Contains(t, snippet, "NEEDLE")
	require.True(t, len([]rune(snippet)) < 2*60+len("NEEDLE")+4, snippet)
	require.Equal(t, "…", string([]rune(snippet)[:1]))
	require.Equal(t, "…", string([]rune(snippet)[len([]rune(snippet))-1:]))
}

func TestSearch_OnlyLooksInTheRecordsThatMatchTheOtherFiltersNewestFirstAndSkipsUnreadableOnes(t *testing.T) {
	r := newRig(t)
	r.note(t, "20261127-093000-a", "Old note", "needle", morning)
	r.note(t, "20261127-100000-b", "New note", "needle", morning.Add(time.Hour))
	r.v.plant(t, decisionInput("decisions/2026-11-27-plan", "A decision", "needle", morning.Add(2*time.Hour)))
	r.v.broken["decisions/2026-11-27-broken.md"] = true
	r.start(t)

	all := list(t, r.svc, records.ListInput{Query: "needle"})
	notes := list(t, r.svc, records.ListInput{Query: "needle", Type: "note"})

	require.Equal(t, []string{"A decision", "New note", "Old note"}, titles(all))
	require.Equal(t, []string{"New note", "Old note"}, titles(notes))
	require.NotContains(t, r.v.readPaths()[len(r.v.readPaths())-2:], "decisions/2026-11-27-plan.md", "a type filter reads no file of another type")
}

func TestSearch_StopsAtTheHitCapAndSaysPartial(t *testing.T) {
	r := newRig(t)
	for i := range 60 {
		r.note(t, fmt.Sprintf("20261127-09%04d-n", i), fmt.Sprintf("Note %02d", i), "needle", morning.Add(time.Duration(i)*time.Minute))
	}
	r.start(t)

	got := list(t, r.svc, records.ListInput{Query: "needle", Limit: 500})
	exact := list(t, r.svc, records.ListInput{Query: "needle", Limit: 60})

	require.Len(t, got.Records, 50)
	require.True(t, got.Partial)
	require.Equal(t, "Note 59", got.Records[0].Title)
	require.Len(t, exact.Records, 50, "the search cap holds whatever the limit says")
}

func TestSearch_StopsAfterTwoSecondsAndSaysPartial(t *testing.T) {
	r := newRig(t)
	for i := range 300 {
		body := "nothing to see"
		if i < 20 {
			body = "needle"
		}
		r.note(t, fmt.Sprintf("20261127-09%04d-n", i), fmt.Sprintf("Note %03d", i), body, morning.Add(time.Duration(i)*time.Minute))
	}
	r.start(t)

	whole := list(t, r.svc, records.ListInput{Query: "needle"})
	r.v.mu.Lock()
	r.v.onRead = func() { r.clock.Advance(10 * time.Millisecond) }
	r.v.mu.Unlock()
	slow := list(t, r.svc, records.ListInput{Query: "needle"})

	require.Len(t, whole.Records, 20, "the matches are all in the older records, past the first batch")
	require.False(t, whole.Partial)
	require.Empty(t, slow.Records, "the first batch alone takes more than 2 s, so the older records are never reached")
	require.True(t, slow.Partial)
}

func TestGet_ResolvesLinksAndBacklinksAndCarriesTheHistoryOfTheRecord(t *testing.T) {
	r := newRig(t)
	r.v.plant(t, decisionInput("decisions/2026-11-27-plan", "Plan approved", "The plan.", morning))
	r.v.plant(t, domain.RecordInput{
		ID: "standups/2026-11-27", Type: "standup", Title: "Standup 27 Nov", Status: "accepted", Author: "engine", Item: "none", Run: "none",
		Created: "2026-11-27T12:00:00Z", Updated: "2026-11-27T12:00:00Z",
		Body: "Decided: [[decisions/2026-11-27-plan]] and [[decisions/2026-11-27-plan|the plan]] and [[Obsidian Page]] and [[personas/dinesh/notes/20261127-093000-n|a note]].",
	})
	r.note(t, "20261127-093000-n", "A note", "See [[decisions/2026-11-27-plan]] and [[standups/2026-11-27]] and [[personas/dinesh/notes/20261127-093000-n]].", morning)
	at := time.Date(2026, 11, 27, 9, 30, 0, 0, time.UTC)
	r.h.revs = []records.Revision{{Commit: "abc", At: at, Author: "erlich", Subject: "decision: Plan approved"}}
	r.start(t)

	plan, err := r.svc.Get(t.Context(), "decisions/2026-11-27-plan")
	require.NoError(t, err)
	standup, err := r.svc.Get(t.Context(), "standups/2026-11-27")
	require.NoError(t, err)

	require.Equal(t, "The plan.", plan.Body)
	require.Equal(t, []records.Backlink{
		{ID: "personas/dinesh/notes/20261127-093000-n", Type: "note", Title: "A note"},
		{ID: "standups/2026-11-27", Type: "standup", Title: "Standup 27 Nov"},
	}, plan.Backlinks, "backlinks come from the outgoing links of every record, in id order, and a record never links to itself")
	require.Equal(t, []records.Link{
		{Target: "decisions/2026-11-27-plan", ID: "decisions/2026-11-27-plan", Title: "Plan approved"},
		{Target: "Obsidian Page"},
		{Target: "personas/dinesh/notes/20261127-093000-n", ID: "personas/dinesh/notes/20261127-093000-n", Title: "A note"},
	}, standup.Links, "a link with a label is one link, an unresolved one has an empty id")
	require.Equal(t, r.h.revs, plan.History)
	require.Equal(t, []string{"decisions/2026-11-27-plan.md"}, r.h.logPaths[:1], "history is asked for with the path the catalogue holds")
	require.Equal(t, "erlich", plan.Record.Author)
	require.Equal(t, "owner", plan.Record.DecidedBy)
	require.True(t, plan.Record.Readable)
}

func TestGet_AnIDThatIsNotInTheCatalogueIsNotFoundAndNothingIsReadFromTheVault(t *testing.T) {
	r := newRig(t)
	r.note(t, "20261127-093000-fine", "Fine", "x", morning)
	r.start(t)
	reads := len(r.v.readPaths())

	for _, id := range []string{"personas/dinesh/notes/20261127-093000-missing", "decisions/2026-11-27-nope", "standups/2099-01-01", "personas/dinesh/notes/20261127-093000-fine.md"} {
		_, err := r.svc.Get(t.Context(), id)

		require.Error(t, err, id)
	}
	_, err := r.svc.Get(t.Context(), "decisions/2026-11-27-nope")
	require.ErrorIs(t, err, domain.ErrNotFound)
	require.Len(t, r.v.readPaths(), reads, "no read reached the vault for an id the catalogue does not hold")
	require.Empty(t, r.h.logPaths, "and git was not asked for its history either")
}

func TestGet_RefusesAnIDThatIsNotARecordIDBeforeTheCatalogueOrTheVaultIsTouched(t *testing.T) {
	r := newRig(t)
	r.start(t)
	syncs := r.h.syncCount()
	r.clock.Advance(time.Hour)

	for _, id := range []string{"", "../x", "personas/../../etc/passwd", "/etc/passwd", "Decisions/x", "decisions//x", `decisions\x`, "decisions/a/b/c/d"} {
		_, err := r.svc.Get(t.Context(), id)

		require.ErrorIs(t, err, domain.ErrInvalid, id)
	}
	require.Empty(t, r.v.readPaths())
	require.Equal(t, syncs, r.h.syncCount(), "a bad id does not even start a sync")
}

func TestGet_TheDiskPathComesFromTheCatalogueNotFromTheIDInTheRequest(t *testing.T) {
	r := newRig(t)
	r.v.plantAt(t, "decisions/2026-11-27-moved-by-hand.md", decisionInput("decisions/2026-11-27-original", "Moved", "x", morning))
	r.start(t)

	detail, err := r.svc.Get(t.Context(), "decisions/2026-11-27-original")

	require.NoError(t, err)
	require.Equal(t, "Moved", detail.Record.Title)
	require.Equal(t, []string{"decisions/2026-11-27-moved-by-hand.md"}, r.v.readPaths(), "the file the catalogue walked to, not the one the id spells")
	_, err = r.svc.Get(t.Context(), "decisions/2026-11-27-moved-by-hand")
	require.ErrorIs(t, err, domain.ErrNotFound, "the path of the file is not its id when the header says otherwise")
}

func TestGet_AnUnreadableRecordCarriesItsProblemAndItsRawText(t *testing.T) {
	r := newRig(t)
	r.v.broken["decisions/2026-11-27-broken.md"] = true
	r.v.raw["decisions/2026-11-27-broken.md"] = "---\ntitle: \n---\nraw words\n"
	r.start(t)

	detail, err := r.svc.Get(t.Context(), "decisions/2026-11-27-broken")

	require.NoError(t, err)
	require.False(t, detail.Record.Readable)
	require.Equal(t, "decision", detail.Record.Type)
	require.Equal(t, "title: must be 1 to 200 characters on one line", detail.Record.Problem)
	require.Equal(t, "---\ntitle: \n---\nraw words\n", detail.Body)
}

func TestGet_ARecordThatVanishedSinceTheLastSyncIsNotFoundInsteadOfAnError(t *testing.T) {
	r := newRig(t)
	id := r.note(t, "20261127-093000-fine", "Fine", "x", morning)
	r.start(t)
	r.v.remove(id + ".md")

	_, err := r.svc.Get(t.Context(), id)

	require.ErrorIs(t, err, domain.ErrNotFound)
}

func TestGet_AHistoryThatCannotBeReadStillShowsTheRecordAndSaysSo(t *testing.T) {
	r := newRig(t)
	id := r.note(t, "20261127-093000-fine", "Fine", "the body", morning)
	r.h.logErr = errors.New("git: index.lock exists")
	r.start(t)

	detail, err := r.svc.Get(t.Context(), id)

	require.NoError(t, err)
	require.Equal(t, "the body", detail.Body)
	require.Equal(t, "the history could not be read", detail.HistoryProblem)
	require.Empty(t, detail.History)
	require.NotNil(t, detail.History)
}

func TestGet_WaitsForTheFirstBuildInsteadOfAnsweringNotFound(t *testing.T) {
	r := newRig(t)
	id := r.note(t, "20261127-093000-fine", "Fine", "x", morning)
	r.v.scanGate = make(chan struct{})
	r.svc.Start()
	answer := make(chan error, 1)
	go func() {
		_, err := r.svc.Get(t.Context(), id)
		answer <- err
	}()

	select {
	case err := <-answer:
		t.Fatalf("answered before the build finished: %v", err)
	default:
	}
	close(r.v.scanGate)

	require.NoError(t, <-answer)
}

func TestWrite_TwoNotesWithOneNameAreTwoCatalogueEntriesNotADuplicate(t *testing.T) {
	r := newRig(t)
	r.start(t)

	first, err := r.svc.Write(t.Context(), draft())
	require.NoError(t, err)
	second, err := r.svc.Write(t.Context(), draft())
	require.NoError(t, err)

	got := list(t, r.svc, records.ListInput{})
	require.ElementsMatch(t, []string{first.ID, second.ID}, ids(got))
	for _, e := range got.Records {
		require.True(t, e.Readable, e.ID)
	}
}

func TestCatalogue_ARecordWrittenAndThenDeletedBeforeTheNextSyncLeavesEvenThoughGitSeesNoNetChange(t *testing.T) {
	r := newRig(t)
	r.h.set(records.Changes{Head: "a"}, nil)
	r.start(t)
	view, err := r.svc.Write(t.Context(), draft())
	require.NoError(t, err)
	r.v.remove(view.ID + ".md")
	r.h.set(records.Changes{Head: "b"}, nil)
	r.clock.Advance(5 * time.Second)

	got := list(t, r.svc, records.ListInput{})

	require.Empty(t, got.Records, "added and deleted since the known head: the diff is empty, the catalogue still drops it")
}

func TestCatalogue_AWriteThatLandsWhileASyncRunsIsCheckedAgainByTheNextSync(t *testing.T) {
	r := newRig(t)
	r.h.set(records.Changes{Head: "a"}, nil)
	r.start(t)
	entered, release := r.h.blockNextSync()
	r.clock.Advance(5 * time.Second)
	slow := make(chan struct{})
	go func() {
		list(t, r.svc, records.ListInput{})
		close(slow)
	}()
	<-entered
	view, err := r.svc.Write(t.Context(), draft())
	require.NoError(t, err)
	release <- struct{}{}
	<-slow
	r.v.remove(view.ID + ".md")
	r.h.set(records.Changes{Head: "b"}, nil)
	r.clock.Advance(5 * time.Second)

	got := list(t, r.svc, records.ListInput{})

	require.Empty(t, got.Records)
}
