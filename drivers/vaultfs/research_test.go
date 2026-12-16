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
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
)

const researchTaskUUID = "11111111-1111-4111-8111-111111111111"

func researchDocument(t *testing.T) string {
	t.Helper()
	opened, err := domain.ParseWebAddress("https://example.org/a/docs/limits")
	require.NoError(t, err)
	report, err := domain.ParseResearchReportFrom(domain.ResearchInput{
		Summary:   "Token bucket is simplest.",
		Claims:    []domain.ClaimInput{{ID: "c1", Label: "observed", Text: "Library A implements a token bucket.", Sources: []string{"s1"}}},
		Sources:   []domain.SourceInput{{ID: "s1", URL: "https://example.org/a/docs/limits", Title: "Library A: limits"}},
		Checklist: []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "c1"}},
	}, domain.ResearchEvidence{Opened: []domain.WebAddress{opened}})
	require.NoError(t, err)
	return domain.RenderResearch("Which algorithm?", "Laurie", report)
}

func researchInput(t *testing.T) records.ResearchDraft {
	return records.ResearchDraft{Task: researchTaskUUID, Run: runUUID, Title: "Compare libraries", Author: "laurie", Body: researchDocument(t), At: morning}
}

func TestResearch_ARecordIsWrittenIntoTheResearchFolderWithTheUntrustedLineAndCommittedAsTheResearcherWithTheThreeTrailers(t *testing.T) {
	r := newRig(t)
	before := r.commitCount(t)

	view, written, err := r.service().WriteResearch(t.Context(), researchInput(t))

	require.NoError(t, err)
	require.True(t, written)
	require.Equal(t, "research/2026-11-27-compare-libraries", view.ID)
	raw, err := os.ReadFile(filepath.Join(r.dir, "research", "2026-11-27-compare-libraries.md"))
	require.NoError(t, err)
	require.Equal(t, "---\n"+
		"id: \"research/2026-11-27-compare-libraries\"\n"+
		"type: \"research\"\n"+
		"title: \"Compare libraries\"\n"+
		"status: \"accepted\"\n"+
		"author: \"laurie\"\n"+
		"untrusted: \"true\"\n"+
		"item: \""+researchTaskUUID+"\"\n"+
		"run: \""+runUUID+"\"\n"+
		"created: \"2026-11-27T09:30:00Z\"\n"+
		"updated: \"2026-11-27T09:30:00Z\"\n"+
		"---\n\n"+researchDocument(t)+"\n", string(raw))
	require.Equal(t, before+1, r.commitCount(t))
	require.Equal(t, "laurie", r.last(t, "%an"))
	require.Equal(t, "research: Compare libraries", r.last(t, "%s"))
	require.Equal(t, trailers("laurie", researchTaskUUID, runUUID), strings.TrimSpace(r.last(t, "%(trailers:only,unfold)")))
	require.Equal(t, []string{"research/2026-11-27-compare-libraries.md"}, r.changedIn(t, "HEAD"))
	require.Empty(t, r.git(t, "status", "--porcelain"))
}

func TestResearch_TheBodyOnDiskIsTheDocumentByteForByteAndItReadsBackAsTheSameDocumentAndAsUntrusted(t *testing.T) {
	r := newRig(t)
	view, _, err := r.service().WriteResearch(t.Context(), researchInput(t))
	require.NoError(t, err)

	read, err := r.vault.Read(t.Context(), domain.RecordID(view.ID).Path())

	require.NoError(t, err)
	require.True(t, read.Readable(), read.Problem)
	require.Equal(t, researchDocument(t), read.Record.Body())
	_, err = domain.ParseResearchMarkdown(read.Record.Body())
	require.NoError(t, err)
	front := read.Record.Front()
	require.True(t, front.Untrusted)
	require.Equal(t, domain.RecordResearch, front.Type)
	require.Equal(t, domain.RecordAuthor("laurie"), front.Author)
	require.Equal(t, researchTaskUUID, front.Item)
	require.Equal(t, domain.RecordID(view.ID), front.ID)
}

func TestResearch_AReplayAfterARestartOfTheEngineFindsTheRecordInTheFolderAndWritesNothingMore(t *testing.T) {
	r := newRig(t)
	first, _, err := r.service().WriteResearch(t.Context(), researchInput(t))
	require.NoError(t, err)
	require.NoError(t, r.vault.Close())
	v := openAt(t, r.dir, gitFor(t))
	svc := startService(t, v)
	commits := rig{dir: r.dir, vault: v}.commitCount(t)

	again, written, err := svc.WriteResearch(t.Context(), researchInput(t))

	require.NoError(t, err)
	require.False(t, written)
	require.Equal(t, first.ID, again.ID)
	require.Len(t, filesIn(t, filepath.Join(r.dir, "research")), 1)
	require.Equal(t, commits, rig{dir: r.dir, vault: v}.commitCount(t))
}

func TestResearch_AResearchRecordTheOwnerEditedByHandToLoseItsUntrustedLineStaysReadableAndUntrustedOff(t *testing.T) {
	r := newRig(t)
	view, _, err := r.service().WriteResearch(t.Context(), researchInput(t))
	require.NoError(t, err)
	path := filepath.Join(r.dir, domain.RecordID(view.ID).Path())
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, []byte(strings.Replace(string(raw), "untrusted: \"true\"\n", "", 1)), 0o600))

	read, err := r.vault.Read(t.Context(), domain.RecordID(view.ID).Path())

	require.NoError(t, err)
	require.True(t, read.Readable(), read.Problem)
	require.False(t, read.Record.Front().Untrusted)
}

func TestResearch_AnUntrustedValueThatIsATypoMakesTheRecordUnreadableSoItNeverReadsAsTrusted(t *testing.T) {
	r := newRig(t)
	view, _, err := r.service().WriteResearch(t.Context(), researchInput(t))
	require.NoError(t, err)
	path := filepath.Join(r.dir, domain.RecordID(view.ID).Path())
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, []byte(strings.Replace(string(raw), "untrusted: \"true\"", "untrusted: \"yes\"", 1)), 0o600))

	read, err := r.vault.Read(t.Context(), domain.RecordID(view.ID).Path())

	require.NoError(t, err)
	require.False(t, read.Readable())
	require.Contains(t, read.Problem, "untrusted")
}

func TestResearch_NotesDecisionsAndStandupsAreWrittenWithoutAnUntrustedLineAndBytesThatDidNotChange(t *testing.T) {
	r := newRig(t)
	stamp := morning.UTC().Format(time.RFC3339)
	note := noteRecord(t, "dinesh", "Shapes", "Keep one name per line.", morning)
	decision, err := domain.ParseRecord(domain.RecordInput{
		ID: "decisions/2026-11-27-add-a-limit", Type: "decision", Title: "Plan approved: Add a limit", Status: "accepted", Author: "erlich", DecidedBy: "owner",
		Item: goalUUID, Run: "none", Created: stamp, Updated: stamp, Body: "Why.",
	})
	require.NoError(t, err)
	standup, err := domain.ParseRecord(domain.RecordInput{
		ID: "standups/2026-11-27", Type: "standup", Title: "Standup 2026-11-27 09:30", Status: "accepted", Author: "engine", Item: "none", Run: "none",
		Created: stamp, Updated: stamp, Body: "Nothing.",
	})
	require.NoError(t, err)
	want := map[string]string{
		"decisions/2026-11-27-add-a-limit": "---\nid: \"decisions/2026-11-27-add-a-limit\"\ntype: \"decision\"\ntitle: \"Plan approved: Add a limit\"\nstatus: \"accepted\"\nauthor: \"erlich\"\n" +
			"decided_by: \"owner\"\nitem: \"" + goalUUID + "\"\nrun: \"none\"\ncreated: \"" + stamp + "\"\nupdated: \"" + stamp + "\"\n---\n\nWhy.\n",
		"standups/2026-11-27": "---\nid: \"standups/2026-11-27\"\ntype: \"standup\"\ntitle: \"Standup 2026-11-27 09:30\"\nstatus: \"accepted\"\nauthor: \"engine\"\n" +
			"item: \"none\"\nrun: \"none\"\ncreated: \"" + stamp + "\"\nupdated: \"" + stamp + "\"\n---\n\nNothing.\n",
	}

	for _, record := range []domain.Record{note, decision, standup} {
		id, err := r.vault.Create(t.Context(), record)
		require.NoError(t, err)
		raw, err := os.ReadFile(filepath.Join(r.dir, id.Path()))
		require.NoError(t, err)
		require.NotContains(t, string(raw), "untrusted")
		if expected, pinned := want[id.String()]; pinned {
			require.Equal(t, expected, string(raw), id.String())
		}
	}
}

func TestBlocked_AResearchFolderThatIsAFileOrALinkRefusesEveryResearchRecordAndWritesNothingAnywhere(t *testing.T) {
	outside := t.TempDir()
	for name, plant := range map[string]func(dir string){
		"file":         func(dir string) { require.NoError(t, os.WriteFile(filepath.Join(dir, "research"), []byte("x"), 0o600)) },
		"outside link": func(dir string) { require.NoError(t, os.Symlink(outside, filepath.Join(dir, "research"))) },
		"inside link": func(dir string) {
			require.NoError(t, os.MkdirAll(filepath.Join(dir, "archive"), 0o700))
			require.NoError(t, os.Symlink("archive", filepath.Join(dir, "research")))
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			v := reopen(t, r, func(dir string) {
				require.NoError(t, os.Remove(filepath.Join(dir, "research")))
				plant(dir)
			})
			svc := startService(t, v)

			_, written, err := svc.WriteResearch(t.Context(), researchInput(t))

			require.ErrorIs(t, err, domain.ErrConflict)
			conflict, typed := errors.AsType[*domain.ConflictError](err)
			require.True(t, typed)
			require.Contains(t, conflict.Reason, "the folder research is a link or a file")
			require.False(t, written)
			require.Empty(t, filesIn(t, outside))
			if name == "inside link" {
				require.Empty(t, filesIn(t, filepath.Join(r.dir, "archive")))
			}
			require.Contains(t, v.State().Problem, "the folder research")
			require.Zero(t, v.State().Waiting)
		})
	}
}

func TestBlocked_ACapitalisedResearchFolderOnACaseInsensitiveDiskRefusesResearchAndWritesNothingInIt(t *testing.T) {
	if !caseInsensitive(t) {
		t.Skip("this disk tells Research and research apart, so one cannot hide the other")
	}
	dir := filepath.Join(t.TempDir(), "vault")
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "Research"), 0o700))
	v := openAt(t, dir, gitFor(t))
	svc := startService(t, v)

	_, _, err := svc.WriteResearch(t.Context(), researchInput(t))

	require.ErrorContains(t, err, "Rename it to research")
	require.Empty(t, filesIn(t, filepath.Join(dir, "Research")))
	require.Contains(t, v.State().Problem, "Rename it to research")
}

func TestBlocked_ABlockedResearchFolderLeavesNotesDecisionsAndStandupsWorking(t *testing.T) {
	r := newRig(t)
	v := reopen(t, r, func(dir string) {
		require.NoError(t, os.Remove(filepath.Join(dir, "research")))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "research"), []byte("x"), 0o600))
	})
	svc := startService(t, v)

	_, noteErr := svc.Write(t.Context(), records.Draft{Type: "note", Author: "dinesh", Title: "Still works", Body: "Other folders are fine.", At: morning})
	_, _, decisionErr := svc.WriteDecision(t.Context(), approval(goalUUID, "Add a rate limit"))

	require.NoError(t, noteErr)
	require.NoError(t, decisionErr)
}

func TestResearch_AFolderTheOwnerDeletedWhileTheEngineWasStoppedComesBackWithTheNextStart(t *testing.T) {
	r := newRig(t)
	require.NoError(t, r.vault.Close())
	require.NoError(t, os.Remove(filepath.Join(r.dir, "research")))

	reopened := openAt(t, r.dir, gitFor(t))

	require.Equal(t, []string{"decisions", "knowledge", "personas", "research", "standups"}, foldersOf(t, r.dir))
	require.Empty(t, reopened.State().Problem)
}

func TestResearch_AVaultThatHadNoResearchFolderOpensWithoutAProblemAndKeepsEveryOldRecordUntouched(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "vault")
	for _, folder := range []string{"personas/dinesh/notes", "decisions", "standups"} {
		require.NoError(t, os.MkdirAll(filepath.Join(dir, filepath.FromSlash(folder)), 0o700))
	}
	old := legacyNote("Shapes", "dinesh", "2026-11-27T09:30:00Z", "Keep one name per line.")
	notePath := filepath.Join(dir, "personas", "dinesh", "notes", "20261127-093000-shapes.md")
	require.NoError(t, os.WriteFile(notePath, []byte(old), 0o600))

	v := openAt(t, dir, gitFor(t))

	require.Empty(t, v.State().Problem)
	require.Contains(t, foldersOf(t, dir), "research")
	raw, err := os.ReadFile(notePath)
	require.NoError(t, err)
	require.Equal(t, old, string(raw))
	found := scan(t, v, "personas/dinesh/notes")
	require.Len(t, found, 1)
	require.True(t, found[0].Readable())
	require.False(t, found[0].Record.Front().Untrusted)
}

func TestResearch_TheReadmeNamesTheResearchFolderAndSaysItIsUntrusted(t *testing.T) {
	r := newRig(t)

	readme, err := os.ReadFile(filepath.Join(r.dir, "README.md"))

	require.NoError(t, err)
	require.Contains(t, string(readme), "`research/`")
	require.Contains(t, string(readme), "untrusted")
}
