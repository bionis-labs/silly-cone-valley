package vaultfs_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/fakeclock"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
)

const laterMorning = "2026-11-28T11:30:00Z"

func decisionFile(id, title, body string) string {
	return strings.NewReplacer(shapesID, id, `title: "Shapes"`, `title: "`+title+`"`, `type: "note"`, `type: "decision"`, `author: "dinesh"`, "author: \"erlich\"\ndecided_by: \"owner\"", `item: "none"`, `item: "goal-1"`).Replace(shapesFile(body))
}

func plantedService(t *testing.T, files map[string]string) (rig, *records.Service, *fakeclock.Clock) {
	t.Helper()
	r := newRig(t)
	for rel, content := range files {
		r.write(t, rel, content)
	}
	svc, clock := startedService(t, r)
	clock.Advance(26 * time.Hour)
	return r, svc, clock
}

func (r rig) hashFor(t *testing.T, svc *records.Service, id string) string {
	t.Helper()
	detail, err := svc.Get(t.Context(), id)
	require.NoError(t, err)
	return detail.BaseHash
}

func TestEdit_SavesAsOneOwnerCommitOfThatFileOnlyAndAnswersWithTheNewHashAndRevision(t *testing.T) {
	r, svc, _ := plantedService(t, map[string]string{shapesPath: shapesFile("first words"), "decisions/2026-11-27-other.md": decisionFile("decisions/2026-11-27-other", "Other", "other")})
	hash := r.hashFor(t, svc, shapesID)
	other := filepath.Join(r.dir, "decisions", "2026-11-27-other.md")
	require.NoError(t, os.WriteFile(other, []byte(decisionFile("decisions/2026-11-27-other", "Other", "hand-edited, not yet committed")), 0o644))
	count := r.commitCount(t)

	edited, err := svc.Edit(t.Context(), records.EditInput{ID: shapesID, BaseHash: hash, Title: "Shapes, revised", Body: "second words"})

	require.NoError(t, err)
	require.Equal(t, count+1, r.commitCount(t), "one commit")
	require.Equal(t, "owner", r.last(t, "%an"))
	require.Equal(t, "owner@scv.local", r.last(t, "%ae"))
	require.Equal(t, "owner: edited Shapes, revised", r.last(t, "%s"))
	require.Equal(t, trailers("owner", "none", "none"), strings.TrimSpace(r.last(t, "%(trailers:only,unfold)")))
	require.Equal(t, []string{shapesPath}, r.changedIn(t, "HEAD"), "only the edited file is in the commit, not the other file that was dirty")
	require.Contains(t, r.git(t, "status", "--porcelain"), "decisions/2026-11-27-other.md", "the other edit is still the owner's to commit")
	require.Equal(t, r.hashFor(t, svc, shapesID), edited.BaseHash)
	require.Equal(t, r.hashOfFile(t, shapesPath), edited.BaseHash)
	require.NotNil(t, edited.Revision)
	require.Equal(t, r.head(t), edited.Revision.Commit)
	require.Equal(t, "owner", edited.Revision.Author)
	require.Equal(t, morning.Add(26*time.Hour), edited.Updated)
	require.Empty(t, edited.Uncommitted)
	after, err := svc.Get(t.Context(), shapesID)
	require.NoError(t, err)
	require.Equal(t, "Shapes, revised", after.Record.Title)
	require.Equal(t, "second words", after.Body)
	require.Equal(t, edited.Updated, after.Record.Updated)
	require.Equal(t, morning, after.Record.Created, "created never changes")
	require.True(t, after.Editable)
	require.Equal(t, "owner", after.History[0].Author)
	listed := titlesOf(t, svc, records.ListInput{Query: "second words"})
	require.Equal(t, []string{"Shapes, revised"}, listed, "search reads the new text")
}

func TestEdit_KeepsTheFrontMatterTheEngineOwnsByteForByteOnADecisionAndAStandupToo(t *testing.T) {
	decision := decisionFile("decisions/2026-11-27-ship", "Ship", "Ship it.")
	standup := strings.NewReplacer(shapesID, "standups/2026-11-27", `type: "note"`, `type: "standup"`, `author: "dinesh"`, `author: "engine"`).Replace(shapesFile("Done: nothing."))
	r, svc, _ := plantedService(t, map[string]string{"decisions/2026-11-27-ship.md": decision, "standups/2026-11-27.md": standup})

	for id, original := range map[string]string{"decisions/2026-11-27-ship": decision, "standups/2026-11-27": standup} {
		_, err := svc.Edit(t.Context(), records.EditInput{ID: id, BaseHash: r.hashFor(t, svc, id), Title: "A new title", Body: "A new body."})

		require.NoError(t, err)
		want := strings.NewReplacer(`updated: "2026-11-27T09:30:00Z"`, `updated: "`+laterMorning+`"`).Replace(original)
		want = strings.Replace(want, `title: "`+titleOf(original)+`"`, `title: "A new title"`, 1)
		want = want[:strings.Index(want, "---\n\n")] + "---\n\nA new body.\n"
		require.Equal(t, want, r.onDisk(t, id+".md"), id)
	}
}

func titleOf(file string) string {
	_, rest, _ := strings.Cut(file, `title: "`)
	title, _, _ := strings.Cut(rest, `"`)
	return title
}

func TestEdit_ReDerivesTheLinksAndBacklinksFromTheNewBody(t *testing.T) {
	_, svc, _ := plantedService(t, map[string]string{shapesPath: shapesFile("No links yet."), "decisions/2026-11-27-target.md": decisionFile("decisions/2026-11-27-target", "The target", "Target.")})
	detail, err := svc.Get(t.Context(), shapesID)
	require.NoError(t, err)
	require.Empty(t, detail.Links)

	added, err := svc.Edit(t.Context(), records.EditInput{ID: shapesID, BaseHash: detail.BaseHash, Title: "Shapes", Body: "Now see [[decisions/2026-11-27-target]] and [[Nowhere]]."})
	require.NoError(t, err)
	linked, err := svc.Get(t.Context(), shapesID)
	require.NoError(t, err)
	backed, err := svc.Get(t.Context(), "decisions/2026-11-27-target")
	require.NoError(t, err)

	require.Equal(t, []records.Link{{Target: "decisions/2026-11-27-target", ID: "decisions/2026-11-27-target", Title: "The target"}, {Target: "Nowhere"}}, linked.Links)
	require.Equal(t, []records.Backlink{{ID: shapesID, Type: "note", Title: "Shapes"}}, backed.Backlinks)

	_, err = svc.Edit(t.Context(), records.EditInput{ID: shapesID, BaseHash: added.BaseHash, Title: "Shapes", Body: "The link is gone."})
	require.NoError(t, err)
	unlinked, err := svc.Get(t.Context(), shapesID)
	require.NoError(t, err)
	unbacked, err := svc.Get(t.Context(), "decisions/2026-11-27-target")
	require.NoError(t, err)
	require.Empty(t, unlinked.Links)
	require.Empty(t, unbacked.Backlinks)
}

func TestEdit_TheSyncThatFollowsMakesNoSecondCommitOfTheSameChange(t *testing.T) {
	r, svc, clock := plantedService(t, map[string]string{shapesPath: shapesFile("first")})
	_, err := svc.Edit(t.Context(), records.EditInput{ID: shapesID, BaseHash: r.hashFor(t, svc, shapesID), Title: "Shapes", Body: "second"})
	require.NoError(t, err)
	count := r.commitCount(t)

	clock.Advance(10 * time.Second)
	_, err = svc.List(t.Context(), records.ListInput{})
	require.NoError(t, err)
	_, err = r.vault.Sync(t.Context(), r.head(t))
	require.NoError(t, err)

	require.Equal(t, count, r.commitCount(t))
	require.Equal(t, "owner: edited Shapes", r.last(t, "%s"))
	require.Empty(t, r.git(t, "status", "--porcelain"))
}

func TestEdit_ASyncBetweenTheWriteAndTheCommitLeavesTheEditedFileForTheEditsOwnCommit(t *testing.T) {
	r := newRig(t)
	original := shapesFile("first")
	r.write(t, shapesPath, original)
	_, err := r.vault.Sync(t.Context(), "")
	require.NoError(t, err)
	count := r.commitCount(t)

	replaced, err := r.vault.Replace(t.Context(), shapesID, hashOf(original), replacement("Shapes", "second"))
	require.NoError(t, err)
	changes, err := r.vault.Sync(t.Context(), r.head(t))
	require.NoError(t, err)

	require.Equal(t, count, r.commitCount(t), "a sync does not take the edit before its own commit")
	require.Contains(t, r.git(t, "status", "--porcelain"), shapesPath)
	require.NotContains(t, changes.Paths, shapesPath)

	require.NoError(t, r.vault.Commit(t.Context(), records.Commit{ID: shapesID, Author: "owner", Subject: "owner: edited Shapes", Item: "none", Run: "none"}))
	_, err = r.vault.Sync(t.Context(), r.head(t))
	require.NoError(t, err)

	require.Equal(t, count+1, r.commitCount(t))
	require.Equal(t, "owner: edited Shapes", r.last(t, "%s"))
	require.Equal(t, replaced.Hash, r.hashOfFile(t, shapesPath))
	require.Empty(t, r.git(t, "status", "--porcelain"))
}

func TestEdit_ASaveThatFailsBeforeTheWriteReleasesItsClaimSoTheNextSyncCommitsTheOwnersOwnEdit(t *testing.T) {
	r := newRig(t)
	original := shapesFile("first")
	r.write(t, shapesPath, original)
	_, err := r.vault.Sync(t.Context(), "")
	require.NoError(t, err)
	_, err = r.vault.Replace(t.Context(), shapesID, hashOf("not the base"), replacement("Shapes", "second"))
	require.ErrorIs(t, err, domain.ErrConflict)
	r.write(t, shapesPath, shapesFile("second, from Obsidian"))
	count := r.commitCount(t)

	_, err = r.vault.Sync(t.Context(), r.head(t))

	require.NoError(t, err)
	require.Equal(t, count+1, r.commitCount(t))
	require.Equal(t, "owner: 1 file edited", r.last(t, "%s"))
}

func TestEdit_AnOwnerEditMadeInObsidianWhileTheEditorWasOpenIsAConflictAndIsInTheHistoryBeforeAnythingOverwritesIt(t *testing.T) {
	r, svc, _ := plantedService(t, map[string]string{shapesPath: shapesFile("what the editor loaded")})
	hash := r.hashFor(t, svc, shapesID)
	obsidian := shapesFile("what Obsidian saved")
	r.write(t, shapesPath, obsidian)
	count := r.commitCount(t)

	_, err := svc.Edit(t.Context(), records.EditInput{ID: shapesID, BaseHash: hash, Title: "Shapes", Body: "what the editor typed"})

	conflict, ok := errors.AsType[*records.EditConflict](err)
	require.True(t, ok, "%v", err)
	require.Equal(t, hashOf(obsidian), conflict.Hash)
	require.Equal(t, "what Obsidian saved", conflict.Record.Body())
	require.Equal(t, obsidian, r.onDisk(t, shapesPath), "Obsidian's text is still the file")
	require.Equal(t, count+1, r.commitCount(t), "the conflict itself committed what Obsidian saved, with no sync and no clock moving")
	require.Equal(t, "owner: 1 file edited", r.last(t, "%s"))
	require.Equal(t, "owner", r.last(t, "%an"))
	require.Contains(t, r.git(t, "log", "-p", "--", shapesPath), "+what Obsidian saved")

	retried, err := svc.Edit(t.Context(), records.EditInput{ID: shapesID, BaseHash: conflict.Hash, Title: "Shapes", Body: "what the editor typed"})

	require.NoError(t, err, "saving again on top of the new base is the owner's choice and works")
	require.Equal(t, r.hashOfFile(t, shapesPath), retried.BaseHash)
	require.Equal(t, count+2, r.commitCount(t))
	history := r.git(t, "log", "-p", "--", shapesPath)
	require.Contains(t, history, "+what Obsidian saved", "their version is in the history after ours replaced it")
	require.Contains(t, history, "-what Obsidian saved")
	require.Contains(t, history, "+what the editor typed")
	require.Empty(t, r.git(t, "status", "--porcelain"))
}

func TestEdit_ATextThatWasNeverCommittedWhenTheEditorOpenedIsCommittedAsItsOwnRevisionBeforeTheEdit(t *testing.T) {
	r, svc, _ := plantedService(t, map[string]string{shapesPath: shapesFile("first")})
	r.hashFor(t, svc, shapesID)
	typed := shapesFile("typed in Obsidian, not committed yet")
	r.write(t, shapesPath, typed)
	hash := hashOf(typed)
	count := r.commitCount(t)

	_, err := svc.Edit(t.Context(), records.EditInput{ID: shapesID, BaseHash: hash, Title: "Shapes", Body: "after the edit"})

	require.NoError(t, err)
	require.Equal(t, count+2, r.commitCount(t))
	require.Equal(t, "owner: edited Shapes", r.last(t, "%s"))
	require.Contains(t, r.git(t, "log", "-p", "--", shapesPath), "+typed in Obsidian, not committed yet")
	require.Equal(t, "owner: 1 file edited", strings.Split(r.git(t, "log", "--format=%s", "-2", "--", shapesPath), "\n")[1])
}

func TestEdit_TheOwnerEditsAResearchRecordOrOneFlaggedUntrustedAndItStaysUntrustedWithTheEditInItsHistory(t *testing.T) {
	research := strings.NewReplacer(shapesID, "research/2026-11-26-compare", `type: "note"`, `type: "research"`, `item: "none"`, `item: "11111111-1111-4111-8111-111111111111"`, "tags:", "untrusted: \"true\"\ntags:").Replace(shapesFile("a report"))
	flagged := strings.Replace(decisionFile("decisions/2026-11-26-flagged", "Flagged", "words"), "tags:", "untrusted: \"true\"\ntags:", 1)
	r, svc, _ := plantedService(t, map[string]string{"research/2026-11-26-compare.md": research, "decisions/2026-11-26-flagged.md": flagged})

	for id, content := range map[string]string{"research/2026-11-26-compare": research, "decisions/2026-11-26-flagged": flagged} {
		detail, err := svc.Get(t.Context(), id)
		require.NoError(t, err)
		require.True(t, detail.Editable, id)
		require.Equal(t, hashOf(content), detail.BaseHash)
		_, err = svc.Edit(t.Context(), records.EditInput{ID: id, BaseHash: detail.BaseHash, Title: "Changed", Body: "what is true"})
		require.NoError(t, err, id)

		after, err := svc.Get(t.Context(), id)
		require.NoError(t, err)
		require.True(t, after.Record.Untrusted, id)
		require.Equal(t, "what is true", after.Body)
		require.Equal(t, "owner: edited Changed", r.last(t, "%s"))
		require.Equal(t, "owner", after.History[0].Author, id)

		_, err = svc.Edit(t.Context(), records.EditInput{ID: id, BaseHash: detail.BaseHash, Title: "Stale", Body: "stale"})
		require.ErrorIs(t, err, domain.ErrConflict, "an edit on the old hash is a conflict")
	}
	require.Contains(t, r.onDisk(t, "research/2026-11-26-compare.md"), `type: "research"`)
}

func TestEdit_ARecordThatIsUnreadableOrInTheOldFormatIsNotEditableAndSaysWhy(t *testing.T) {
	old := legacyNote("Old", "dinesh", "2026-11-27T09:30:00Z", "older format")
	r, svc, _ := plantedService(t, map[string]string{"personas/dinesh/notes/20261127-093000-old.md": old, "decisions/2026-11-27-broken.md": "---\ntitle:\n---\nraw\n"})

	legacy, err := svc.Get(t.Context(), "personas/dinesh/notes/20261127-093000-old")
	require.NoError(t, err)
	broken, err := svc.Get(t.Context(), "decisions/2026-11-27-broken")
	require.NoError(t, err)

	require.False(t, legacy.Editable)
	require.False(t, broken.Editable)
	_, err = svc.Edit(t.Context(), records.EditInput{ID: "personas/dinesh/notes/20261127-093000-old", BaseHash: legacy.BaseHash, Title: "New", Body: "new"})
	var readOnly *records.ReadOnlyError
	require.ErrorAs(t, err, &readOnly)
	require.Equal(t, records.ReasonLegacy, readOnly.Reason)
	require.Equal(t, old, r.onDisk(t, "personas/dinesh/notes/20261127-093000-old.md"))
	_, err = svc.Edit(t.Context(), records.EditInput{ID: "decisions/2026-11-27-broken", BaseHash: broken.BaseHash, Title: "New", Body: "new"})
	require.ErrorAs(t, err, &readOnly)
	require.Equal(t, records.ReasonUnreadable, readOnly.Reason)
}

func TestEdit_TheBaseHashOnTheDetailIsTheHashOfTheFileTheBodyCameFrom(t *testing.T) {
	file := shapesFile("words")
	r, svc, _ := plantedService(t, map[string]string{shapesPath: file})

	detail, err := svc.Get(t.Context(), shapesID)

	require.NoError(t, err)
	require.Equal(t, hashOf(file), detail.BaseHash)
	require.Equal(t, "words", detail.Body)
	require.True(t, detail.Editable)
	r.write(t, shapesPath, shapesFile("words by hand"))
	again, err := svc.Get(t.Context(), shapesID)
	require.NoError(t, err)
	require.Equal(t, "words by hand", again.Body)
	require.Equal(t, hashOf(shapesFile("words by hand")), again.BaseHash, "body and hash always come from one read")
}

func TestEdit_AnUnknownRecordIsNotFoundAndBadInputIsRefusedBeforeTheDisk(t *testing.T) {
	r, svc, _ := plantedService(t, map[string]string{shapesPath: shapesFile("words")})
	hash := r.hashFor(t, svc, shapesID)
	count := r.commitCount(t)

	_, missing := svc.Edit(t.Context(), records.EditInput{ID: "decisions/2026-11-27-nope", BaseHash: hash, Title: "T", Body: "b"})
	require.ErrorIs(t, missing, domain.ErrNotFound)
	for name, in := range map[string]records.EditInput{
		"id":        {ID: "../escape", BaseHash: hash, Title: "T", Body: "b"},
		"base_hash": {ID: shapesID, BaseHash: strings.ToUpper(hash), Title: "T", Body: "b"},
		"title":     {ID: shapesID, BaseHash: hash, Title: " ", Body: "b"},
		"body":      {ID: shapesID, BaseHash: hash, Title: "T", Body: "a\x00b"},
	} {
		_, err := svc.Edit(t.Context(), in)

		validation, ok := errors.AsType[*domain.ValidationError](err)
		require.True(t, ok, "%s: %v", name, err)
		require.Equal(t, name, validation.Field)
	}
	_, big := svc.Edit(t.Context(), records.EditInput{ID: shapesID, BaseHash: hash, Title: "T", Body: strings.Repeat("x", domain.MaxRecordEditBodyBytes+1)})
	require.ErrorIs(t, big, domain.ErrTooLarge)
	require.Equal(t, shapesFile("words"), r.onDisk(t, shapesPath))
	require.Equal(t, count, r.commitCount(t))
}

func TestEdit_WhileGitIsLockedTheFileIsSavedTheAnswerSaysTheCommitWaitsAndTheNextSyncCommitsItAsTheOwner(t *testing.T) {
	r := newRig(t)
	original := shapesFile("first")
	r.write(t, shapesPath, original)
	require.NoError(t, r.vault.Close())
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	g := gitFor(t)
	g.Now = func() time.Time { return now }
	g.LockRetry = 5 * time.Millisecond
	r.vault = openAt(t, r.dir, g)
	svc, _ := startedService(t, r)
	hash := r.hashFor(t, svc, shapesID)
	lock := lockAt(t, r.dir, now.Add(-5*time.Second))
	count := r.commitCount(t)

	edited, err := svc.Edit(t.Context(), records.EditInput{ID: shapesID, BaseHash: hash, Title: "Shapes", Body: "second"})

	require.NoError(t, err)
	require.Equal(t, "git is busy", edited.Uncommitted)
	require.Nil(t, edited.Revision)
	require.Contains(t, r.onDisk(t, shapesPath), "second")
	require.Equal(t, count, r.commitCount(t))
	require.NoError(t, os.Remove(lock))
	_, err = r.vault.Sync(t.Context(), "")
	require.NoError(t, err)
	require.Equal(t, count+1, r.commitCount(t))
	require.Equal(t, "owner", r.last(t, "%an"))
	require.Equal(t, "owner: edited Shapes", r.last(t, "%s"))
	require.Equal(t, 0, r.vault.State().Waiting)
}
