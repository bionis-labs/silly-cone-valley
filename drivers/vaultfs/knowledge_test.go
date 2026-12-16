package vaultfs_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/offerfs"
	"github.com/bionis-labs/silly-cone-valley/internal/fakeclock"
	"github.com/bionis-labs/silly-cone-valley/usecases/knowledge"
)

const (
	storefront = "0b6f2c1e-4a7d-4c55-9a1e-2f8d5e7c9a10"
	otherShop  = "5b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"
	taskRun    = "22222222-2222-4222-8222-222222222222"
)

type shopPlaces struct{}

func (shopPlaces) Projects(context.Context) ([]knowledge.Project, error) {
	return []knowledge.Project{{ID: storefront, Name: "Storefront", Roots: []domain.RootID{"api", "web"}}, {ID: otherShop, Name: "Back office", Roots: []domain.RootID{"office"}}}, nil
}

func (shopPlaces) Name(_ context.Context, p domain.PersonaID) string {
	return strings.ToUpper(p.String()[:1]) + p.String()[1:]
}

func (shopPlaces) Researched(_ context.Context, task string) bool { return task == "research-task" }

func knowledgeRig(t *testing.T) (rig, *knowledge.Service, *fakeclock.Clock) {
	t.Helper()
	r := newRig(t)
	clock := fakeclock.New(morning)
	svc := knowledge.New(r.vault, r.vault, shopPlaces{}, clock).WithZone(time.UTC).WithCopies(offerfs.New(domain.KnowledgeCopiesFolder), filepath.Join(t.TempDir(), "runs"))
	return r, svc, clock
}

var dinesh = knowledge.Writer{Author: "dinesh", Run: taskRun, Item: "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"}

func portEntry() knowledge.SaveInput {
	return knowledge.SaveInput{Level: "root", Project: storefront, Root: "api", Title: "API tests need Postgres on port 5433", When: "Running the API tests", Text: "Use the `pg-test` container."}
}

func TestKnowledge_AnEntryIsOneFileAndOneCommitAtItsLevelWithTheRunsTrailers(t *testing.T) {
	r, svc, _ := knowledgeRig(t)
	count := r.commitCount(t)

	saved, err := svc.Save(t.Context(), dinesh, portEntry())

	require.NoError(t, err)
	require.Empty(t, saved.Uncommitted)
	require.Equal(t, knowledge.Created, saved.Change)
	id := "knowledge/" + storefront + "/api/api-tests-need-postgres-on-port-5433"
	require.Equal(t, id, saved.Entry.ID.String())
	require.Equal(t, count+1, r.commitCount(t))
	require.Equal(t, "dinesh: kept knowledge API tests need Postgres on port 5433", r.last(t, "%s"))
	require.Equal(t, trailers("dinesh", dinesh.Item, taskRun), strings.TrimSpace(r.last(t, "%(trailers:only,unfold)")))
	require.Equal(t, []string{id + ".md"}, r.changedIn(t, "HEAD"))
	file, err := os.ReadFile(filepath.Join(r.dir, filepath.FromSlash(id)+".md"))
	require.NoError(t, err)
	require.Contains(t, string(file), "when: \"Running the API tests\"\n")
	require.Contains(t, string(file), "root: \"api\"\n")
	require.Contains(t, string(file), "updated_by: \"dinesh\"\n")
	require.True(t, strings.HasSuffix(string(file), "\n\nUse the `pg-test` container.\n"))

	_, err = svc.Save(t.Context(), knowledge.Writer{Author: "gilfoyle"}, portEntry())
	refused, ok := errors.AsType[*knowledge.RefusedError](err)
	require.True(t, ok, "the same title at the same place is refused: %v", err)
	require.Equal(t, "An entry with this title is already kept here; change it instead. Its id is "+id+".", refused.Reason)
	require.Equal(t, "Use the `pg-test` container.", refused.Current.Text)
	require.Equal(t, count+1, r.commitCount(t))

	other := portEntry()
	other.Root = "web"
	_, err = svc.Save(t.Context(), dinesh, other)
	require.NoError(t, err, "the same title at another root is another entry")
}

func TestKnowledge_AChangeFromAnOlderVersionIsRefusedWithTheCurrentTextAndAMoveIsOneCommit(t *testing.T) {
	r, svc, clock := knowledgeRig(t)
	saved, err := svc.Save(t.Context(), dinesh, portEntry())
	require.NoError(t, err)
	old := saved.Entry.Hash

	clock.Advance(time.Hour)
	change := portEntry()
	change.ID, change.BaseHash, change.Text = saved.Entry.ID.String(), old, "Port 5433, and run `make db` first."
	changed, err := svc.Save(t.Context(), knowledge.Writer{Author: "gilfoyle"}, change)
	require.NoError(t, err)
	require.Equal(t, knowledge.Changed, changed.Change)
	require.Equal(t, domain.RecordAuthor("dinesh"), changed.Entry.Author)
	require.Equal(t, domain.RecordAuthor("gilfoyle"), changed.Entry.UpdatedBy)

	stale := change
	stale.Text = "Something else"
	_, err = svc.Save(t.Context(), knowledge.Writer{Author: domain.RecordAuthorOwner}, stale)
	refused, ok := errors.AsType[*knowledge.RefusedError](err)
	require.True(t, ok, "%v", err)
	require.Equal(t, "Gilfoyle changed this entry at 2026-11-27 10:30 +00:00 after you opened it. This is the current text; save again with your change on top of it.", refused.Reason)
	require.Equal(t, "Port 5433, and run `make db` first.", refused.Current.Text)
	require.Equal(t, changed.Entry.Hash, refused.Current.Hash)

	count := r.commitCount(t)
	move := change
	move.BaseHash, move.Level, move.Root = changed.Entry.Hash, "project", ""
	moved, err := svc.Save(t.Context(), knowledge.Writer{Author: domain.RecordAuthorOwner}, move)
	require.NoError(t, err)
	require.Equal(t, knowledge.Moved, moved.Change)
	require.Equal(t, "knowledge/"+storefront+"/api-tests-need-postgres-on-port-5433", moved.Entry.ID.String())
	require.Equal(t, count+1, r.commitCount(t), "the move is one commit")
	require.ElementsMatch(t, []string{saved.Entry.ID.String() + ".md", moved.Entry.ID.String() + ".md"}, r.changedIn(t, "HEAD"))
	require.NoFileExists(t, filepath.Join(r.dir, filepath.FromSlash(saved.Entry.ID.String())+".md"))
	require.Empty(t, strings.TrimSpace(r.git(t, "status", "--porcelain")))
}

func TestKnowledge_RetireDeleteAndRestoreFromTheVaultsHistory(t *testing.T) {
	r, svc, clock := knowledgeRig(t)
	saved, err := svc.Save(t.Context(), dinesh, portEntry())
	require.NoError(t, err)
	id := saved.Entry.ID.String()

	_, err = svc.Retire(t.Context(), knowledge.Writer{Author: "gilfoyle"}, id, "")
	require.ErrorIs(t, err, domain.ErrInvalid, "an agent says why")
	retired, err := svc.Retire(t.Context(), knowledge.Writer{Author: "gilfoyle"}, id, "The tests moved to SQLite")
	require.NoError(t, err)
	require.True(t, retired.Entry.Retired)
	require.Equal(t, "gilfoyle: retired knowledge API tests need Postgres on port 5433", r.last(t, "%s"))
	listing, err := svc.List(t.Context(), knowledge.ListInput{})
	require.NoError(t, err)
	require.Empty(t, listing.Entries, "a retired entry is listed only when asked")
	require.Equal(t, 1, listing.Retired)
	listing, err = svc.List(t.Context(), knowledge.ListInput{Retired: true})
	require.NoError(t, err)
	require.Len(t, listing.Entries, 1)

	restored, err := svc.Restore(t.Context(), id)
	require.NoError(t, err)
	require.False(t, restored.Entry.Retired)

	clock.Advance(time.Minute)
	deleted, err := svc.Delete(t.Context(), id)
	require.NoError(t, err)
	require.Equal(t, "owner: deleted knowledge API tests need Postgres on port 5433", r.last(t, "%s"))
	require.Equal(t, strings.TrimSpace(r.git(t, "rev-parse", "HEAD")), deleted.Commit)
	require.NoFileExists(t, filepath.Join(r.dir, filepath.FromSlash(id)+".md"))
	_, err = svc.Get(t.Context(), id)
	require.ErrorIs(t, err, domain.ErrNotFound)

	back, err := svc.Restore(t.Context(), id)
	require.NoError(t, err)
	require.Equal(t, knowledge.Created, back.Change)
	require.Equal(t, "Use the `pg-test` container.", back.Entry.Text)
	require.Equal(t, domain.RecordAuthor("dinesh"), back.Entry.Author)
	require.Equal(t, "owner: restored knowledge API tests need Postgres on port 5433", r.last(t, "%s"))
	detail, err := svc.Get(t.Context(), id)
	require.NoError(t, err)
	require.Len(t, detail.History, 5)

	_, err = svc.Restore(t.Context(), "knowledge/global/never-kept")
	require.ErrorIs(t, err, domain.ErrNotFound)
}

func TestKnowledge_TheOwnersEditInTheFolderIsReadAtOnce(t *testing.T) {
	r, svc, _ := knowledgeRig(t)
	saved, err := svc.Save(t.Context(), dinesh, portEntry())
	require.NoError(t, err)
	path := filepath.Join(r.dir, filepath.FromSlash(saved.Entry.ID.String())+".md")
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, []byte(strings.Replace(string(data), "Use the `pg-test` container.", "Edited in Obsidian.", 1)), 0o644))

	listing, err := svc.List(t.Context(), knowledge.ListInput{Query: "obsidian"})
	require.NoError(t, err)
	require.Len(t, listing.Entries, 1)
	require.Equal(t, "Edited in Obsidian.", listing.Entries[0].Text)

	change := portEntry()
	change.ID, change.BaseHash, change.Text = saved.Entry.ID.String(), listing.Entries[0].Hash, "Changed after the owner's edit."
	count := r.commitCount(t)
	_, err = svc.Save(t.Context(), knowledge.Writer{Author: domain.RecordAuthorOwner}, change)
	require.NoError(t, err)
	require.Equal(t, count+2, r.commitCount(t), "the owner's hand edit is committed first, then the change")
}

func TestKnowledge_ListFiltersByPlaceAuthorTextAndAge(t *testing.T) {
	_, svc, clock := knowledgeRig(t)
	for _, in := range []knowledge.SaveInput{
		portEntry(),
		{Level: "project", Project: storefront, Title: "Staging deploys need the office VPN", Text: "Connect first."},
		{Level: "global", Title: "Keep pull requests small", Text: "Under 400 changed lines."},
		{Level: "root", Project: otherShop, Root: "office", Title: "Office printer", Text: "Never print."},
	} {
		_, err := svc.Save(t.Context(), dinesh, in)
		require.NoError(t, err)
		clock.Advance(time.Hour)
	}
	titles := func(in knowledge.ListInput) []string {
		listing, err := svc.List(t.Context(), in)
		require.NoError(t, err)
		var out []string
		for _, e := range listing.Entries {
			out = append(out, e.Title)
		}
		return out
	}
	require.Equal(t, []string{"Staging deploys need the office VPN", "API tests need Postgres on port 5433"}, titles(knowledge.ListInput{Project: storefront}))
	require.Equal(t, []string{"Staging deploys need the office VPN"}, titles(knowledge.ListInput{Level: "project", Project: storefront}))
	require.Equal(t, []string{"Keep pull requests small"}, titles(knowledge.ListInput{Level: "global"}))
	require.Equal(t, []string{"Keep pull requests small"}, titles(knowledge.ListInput{Query: "400 CHANGED"}))
	require.Empty(t, titles(knowledge.ListInput{Author: "gilfoyle"}))
	require.Len(t, titles(knowledge.ListInput{Item: dinesh.Item}), 4)
	require.Empty(t, titles(knowledge.ListInput{Item: "another-task"}))
	require.Empty(t, titles(knowledge.ListInput{Stale: true}))
	clock.Advance(domain.KnowledgeStaleAfter)
	require.Len(t, titles(knowledge.ListInput{Stale: true}), 4)
	listing, err := svc.List(t.Context(), knowledge.ListInput{Limit: 1})
	require.NoError(t, err)
	require.Len(t, listing.Entries, 1)
	require.Equal(t, 4, listing.Matched)
	require.Len(t, listing.Counts, 4)
	_, err = svc.List(t.Context(), knowledge.ListInput{Level: "folder"})
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestKnowledge_TheTallyCountsWhatAPeriodKeptChangedAndRetiredAndWhatIsOld(t *testing.T) {
	_, svc, clock := knowledgeRig(t)
	var saved []knowledge.Saved
	for _, in := range []knowledge.SaveInput{
		portEntry(),
		{Level: "project", Project: storefront, Title: "Staging deploys need the office VPN", Text: "Connect first."},
		{Level: "root", Project: otherShop, Root: "office", Title: "Office printer", Text: "Never print."},
	} {
		s, err := svc.Save(t.Context(), dinesh, in)
		require.NoError(t, err)
		saved = append(saved, s)
	}
	clock.Advance(domain.KnowledgeStaleAfter + time.Hour)
	since := clock.Now()
	_, err := svc.Save(t.Context(), dinesh, knowledge.SaveInput{Level: "global", Title: "Keep pull requests small", Text: "Under 400 changed lines."})
	require.NoError(t, err)
	_, err = svc.Save(t.Context(), dinesh, knowledge.SaveInput{ID: saved[1].Entry.ID.String(), Level: "project", Project: storefront, Title: "Staging deploys need the office VPN", Text: "Connect first, then deploy."})
	require.NoError(t, err)
	_, err = svc.Retire(t.Context(), dinesh, saved[2].Entry.ID.String(), "The printer is gone")
	require.NoError(t, err)

	tally, err := svc.Tally(t.Context(), since, clock.Now().Add(time.Second))
	require.NoError(t, err)
	require.Equal(t, knowledge.Tally{Kept: 1, Changed: 1, Retired: 1, Stale: 1}, tally)
	later, err := svc.Tally(t.Context(), clock.Now().Add(time.Hour), clock.Now().Add(2*time.Hour))
	require.NoError(t, err)
	require.Equal(t, knowledge.Tally{Stale: 1}, later, "a retired entry is never counted as old")
}

func TestKnowledge_SaveRefusesAProjectOrRootTheEngineDoesNotKnow(t *testing.T) {
	_, svc, _ := knowledgeRig(t)
	in := portEntry()
	in.Root = "mobile"
	_, err := svc.Save(t.Context(), dinesh, in)
	require.EqualError(t, err, "root: Storefront has no root mobile; its roots are api, web")
	in = portEntry()
	in.Project = "9b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"
	_, err = svc.Save(t.Context(), dinesh, in)
	require.EqualError(t, err, "project: no project has this id")
}
