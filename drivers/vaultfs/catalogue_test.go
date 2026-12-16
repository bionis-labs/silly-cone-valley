package vaultfs_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/vaultfs"
	"github.com/bionis-labs/silly-cone-valley/internal/fakeclock"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
)

func startedService(t *testing.T, r rig) (*records.Service, *fakeclock.Clock) {
	t.Helper()
	clock := fakeclock.New(morning)
	svc := records.New(r.vault, r.vault, clock)
	t.Cleanup(svc.Close)
	svc.Start()
	<-svc.Ready()
	return svc, clock
}

func titlesOf(t *testing.T, svc *records.Service, in records.ListInput) []string {
	t.Helper()
	listing, err := svc.List(t.Context(), in)
	require.NoError(t, err)
	var out []string
	for _, e := range listing.Records {
		out = append(out, e.Title)
	}
	return out
}

func TestCatalogue_AnOwnersEditADeleteARenameAndAnotherClientsCommitAreFollowedThroughGit(t *testing.T) {
	r := newRig(t)
	svc, clock := startedService(t, r)
	var written []records.View
	for i, title := range []string{"Edited", "Deleted", "Renamed", "Untouched"} {
		view, err := svc.Write(t.Context(), records.Draft{Type: "note", Author: "dinesh", Title: title, Body: "text of " + title, At: morning.Add(time.Duration(i) * time.Minute)})
		require.NoError(t, err)
		written = append(written, view)
	}
	require.Equal(t, []string{"Untouched", "Renamed", "Deleted", "Edited"}, titlesOf(t, svc, records.ListInput{}))
	file := func(v records.View) string { return filepath.Join(r.dir, filepath.FromSlash(v.ID)+".md") }
	raw, err := os.ReadFile(file(written[0]))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(file(written[0]), []byte(strings.Replace(string(raw), `title: "Edited"`, `title: "Edited by hand"`, 1)), 0o644))
	require.NoError(t, os.Remove(file(written[1])))
	renamed := filepath.Join(filepath.Dir(file(written[2])), "20261127-093200-renamed-in-obsidian.md")
	require.NoError(t, os.Rename(file(written[2]), renamed))
	r.write(t, "Projects/Big Idea.md", "# an Obsidian page that is not a record")

	beforeTheSync, err := svc.List(t.Context(), records.ListInput{})
	require.NoError(t, err)
	clock.Advance(5 * time.Second)
	afterTheSync, err := svc.List(t.Context(), records.ListInput{})

	require.NoError(t, err)
	require.Len(t, beforeTheSync.Records, 4, "within 5 s the catalogue is as it was")
	require.Equal(t, []string{"Untouched", "Renamed", "Edited by hand"}, titlesOf(t, svc, records.ListInput{}))
	require.Equal(t, 3, afterTheSync.Counts.Note)
	require.Equal(t, 1, afterTheSync.NotRecords, "the Obsidian page is counted, not listed, and the vault's own README is neither")
	hits, err := svc.List(t.Context(), records.ListInput{Query: "by hand"})
	require.NoError(t, err)
	require.Equal(t, []string{"Edited by hand"}, titlesOf(t, svc, records.ListInput{Query: "by hand"}))
	require.Empty(t, hits.Records[0].Problem)

	gitIn(t, r.dir, "mv", filepath.ToSlash(strings.TrimPrefix(renamed, r.dir+"/")), "personas/dinesh/notes/20261127-093300-moved-by-another-client.md")
	gitIn(t, r.dir, "-c", "user.name=Other", "-c", "user.email=o@example.com", "commit", "--quiet", "-m", "another client")
	clock.Advance(5 * time.Second)

	require.Equal(t, []string{"Untouched", "Renamed", "Edited by hand"}, titlesOf(t, svc, records.ListInput{}), "a commit by another git client is followed; the header id still names the record")
	detail, err := svc.Get(t.Context(), written[0].ID)
	require.NoError(t, err)
	require.Equal(t, "owner", detail.History[0].Author, "the owner's edit is the newest commit of the record")
	require.Equal(t, "dinesh", detail.History[1].Author)
	require.Len(t, detail.History, 2)
}

func TestGet_AnIDTheCatalogueDoesNotHoldNeverReachesTheDiskEvenWhenAFileWouldMatchIt(t *testing.T) {
	r := newRig(t)
	svc, _ := startedService(t, r)
	outside := filepath.Join(t.TempDir(), "secret.md")
	require.NoError(t, os.WriteFile(outside, []byte(legacyNote("Secret", "dinesh", "2026-11-27T09:30:00Z", "outside text")), 0o644))
	require.NoError(t, os.Symlink(outside, filepath.Join(r.dir, "decisions-link.md")))
	require.NoError(t, os.MkdirAll(filepath.Join(r.dir, "decisions"), 0o755))
	require.NoError(t, os.Symlink(outside, filepath.Join(r.dir, "decisions", "2026-11-27-link.md")))
	r.write(t, "decisions/2026-11-27-not-listed-yet.md", legacyNote("Planted", "dinesh", "2026-11-27T09:30:00Z", "inside"))

	for _, id := range []string{"decisions/2026-11-27-link", "decisions/2026-11-27-not-listed-yet", "../secret", "decisions/../../secret"} {
		_, err := svc.Get(t.Context(), id)

		require.Error(t, err, id)
	}
}

func TestSearch_OverTenThousandRecordsIsMeasured(t *testing.T) {
	git := gitFor(t)
	git.CallTimeout = time.Minute
	dir := filepath.Join(t.TempDir(), "vault")
	vault, err := vaultfs.Open(dir, git)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, vault.Close()) })
	r := rig{dir: dir, vault: vault}
	const total = 10000
	words := strings.Fields("registry shapes cache keys retries backoff idempotent writer vault catalogue reviewer builder integrate merge branch gate receipt sandbox jail lane usage standup decision")
	for i := range total {
		persona := []string{"dinesh", "gilfoyle", "jared", "erlich"}[i%4]
		at := morning.Add(time.Duration(i) * time.Second)
		var body strings.Builder
		for line := range 12 {
			for w := range 14 {
				body.WriteString(words[(i*7+line*3+w*5)%len(words)] + " ")
			}
			body.WriteString("\n")
		}
		if i%2500 == 0 {
			body.WriteString("The Rate Limit is 100 requests a minute.\n")
		}
		id := domain.NewRecordID(domain.RecordNote, domain.RecordAuthor(persona), at, fmt.Sprintf("note %d", i))
		stamp := at.UTC().Format(time.RFC3339)
		header := fmt.Sprintf("---\nid: %q\ntype: \"note\"\ntitle: \"Note %d about %s\"\nstatus: \"accepted\"\nauthor: %q\nitem: \"none\"\nrun: \"none\"\ncreated: %q\nupdated: %q\n---\n\n", id, i, words[i%len(words)], persona, stamp, stamp)
		r.write(t, id.Path(), header+body.String())
	}
	committing := time.Now()
	_, err = r.vault.Sync(t.Context(), "")
	require.NoError(t, err)
	committed := time.Since(committing)
	started := time.Now()
	svc, _ := startedService(t, r)
	built := time.Since(started)
	var listed, missed, found int
	{
		at := time.Now()
		l, err := svc.List(t.Context(), records.ListInput{Limit: 500})
		require.NoError(t, err)
		listed = int(time.Since(at).Milliseconds())
		require.Equal(t, total, l.Counts.Note)
		require.Len(t, l.Records, 500)
	}
	{
		at := time.Now()
		l, err := svc.List(t.Context(), records.ListInput{Query: "no record says this sentence"})
		require.NoError(t, err)
		missed = int(time.Since(at).Milliseconds())
		require.Empty(t, l.Records)
		require.False(t, l.Partial)
	}
	{
		at := time.Now()
		l, err := svc.List(t.Context(), records.ListInput{Query: "rate LIMIT"})
		require.NoError(t, err)
		found = int(time.Since(at).Milliseconds())
		require.Len(t, l.Records, 4)
		require.NotEmpty(t, l.Records[0].Snippet)
	}

	t.Logf("10,000 records: git commit of the files %d ms, catalogue build %d ms, list %d ms, search with no hit (reads every file) %d ms, search with 4 hits %d ms", committed.Milliseconds(), built.Milliseconds(), listed, missed, found)
	require.Less(t, missed, 10000, "a search that reads every record finishes")
}
