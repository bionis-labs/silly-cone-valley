package vaultfs_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/vaultfs"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
)

const runUUID = "7d0b1a52-6c1f-4f5e-9d0e-3b1c2a4f8e61"

var morning = time.Date(2026, 11, 27, 9, 30, 0, 0, time.UTC)

type testEnv struct{}

func (testEnv) Now() time.Time { return morning }

type rig struct {
	dir   string
	vault *vaultfs.Vault
}

func newRig(t *testing.T) rig {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "vault")
	vault, err := vaultfs.Open(dir, gitFor(t))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, vault.Close()) })
	return rig{dir: dir, vault: vault}
}

func gitFor(t *testing.T) vaultfs.Git {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed; the vault is a git repository")
	}
	return vaultfs.Git{PathEnv: os.Getenv("PATH"), Scratch: filepath.Join(t.TempDir(), "scratch")}
}

func (r rig) write(t *testing.T, rel, content string) string {
	t.Helper()
	full := filepath.Join(r.dir, filepath.FromSlash(rel))
	require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
	require.NoError(t, os.WriteFile(full, []byte(content), 0o644))
	return full
}

func noteRecord(t *testing.T, author, title, body string, at time.Time) domain.Record {
	t.Helper()
	stamp := at.UTC().Format(time.RFC3339)
	record, err := domain.ParseRecord(domain.RecordInput{
		ID: domain.NewRecordID(domain.RecordNote, domain.RecordAuthor(author), at, title).String(), Type: "note", Title: title, Status: "accepted",
		Author: author, Item: "none", Run: runUUID, Created: stamp, Updated: stamp, Body: body,
	})
	require.NoError(t, err)
	return record
}

func scanAll(t *testing.T, v *vaultfs.Vault, folder string) []records.Found {
	t.Helper()
	var found []records.Found
	require.NoError(t, v.Scan(t.Context(), folder, func(f records.Found) error {
		found = append(found, f)
		return nil
	}))
	return found
}

func scan(t *testing.T, v *vaultfs.Vault, folder string) []records.Found {
	t.Helper()
	return slices.DeleteFunc(scanAll(t, v, folder), func(f records.Found) bool { return f.NotRecord })
}

func legacyNote(title, persona, savedAt, text string) string {
	return "---\ntitle: " + `"` + title + `"` + "\npersona: " + persona + "\nsaved_at: " + savedAt + "\n---\n\n" + text + "\n"
}

func TestVault_AnOldThreeFieldNoteReadsAsANoteRecordAndIsNeverRewritten(t *testing.T) {
	r := newRig(t)
	old := legacyNote("Shapes", "dinesh", "2026-11-27T09:30:00Z", "Keep one name per line.\n\nAnd run the tests.")
	oldPath := r.write(t, "personas/dinesh/notes/20261127-093000-shapes.md", old)
	past := time.Date(2026, 11, 27, 9, 30, 0, 0, time.UTC)
	require.NoError(t, os.Chtimes(oldPath, past, past))

	found := scan(t, r.vault, "personas/dinesh/notes")
	_, err := r.vault.Create(t.Context(), noteRecord(t, "dinesh", "Shapes", "a new note with the same name", morning))
	require.NoError(t, err)
	again := scan(t, r.vault, "personas/dinesh/notes")

	require.Len(t, found, 1)
	require.True(t, found[0].Readable(), found[0].Problem)
	front := found[0].Record.Front()
	require.Equal(t, domain.RecordID("personas/dinesh/notes/20261127-093000-shapes"), found[0].ID)
	require.Equal(t, found[0].ID, front.ID, "the id comes from the path")
	require.Equal(t, domain.RecordNote, front.Type)
	require.Equal(t, domain.RecordAccepted, front.Status)
	require.Equal(t, domain.RecordAuthor("dinesh"), front.Author)
	require.Equal(t, "Shapes", front.Title)
	require.Equal(t, morning, front.Created)
	require.Equal(t, morning, front.Updated)
	require.Equal(t, "Keep one name per line.\n\nAnd run the tests.", found[0].Record.Body())
	raw, err := os.ReadFile(oldPath)
	require.NoError(t, err)
	require.Equal(t, old, string(raw), "the old file is byte for byte what it was")
	info, err := os.Stat(oldPath)
	require.NoError(t, err)
	require.True(t, info.ModTime().Equal(past), "and was not even touched")
	require.Len(t, again, 2, "the new note took the next name instead of replacing it")
}

func TestVault_ANewNoteHasTheFullHeaderAndKeepsItsTitleTextAndTimeAcrossASaveAndAList(t *testing.T) {
	r := newRig(t)
	title := `Shapes: "registry" habits`
	text := "Keep one name per line.\n\nAnd run the tests."
	want := noteRecord(t, "dinesh", title, text, morning)

	id, err := r.vault.Create(t.Context(), want)

	require.NoError(t, err)
	require.Equal(t, want.ID(), id)
	raw, err := os.ReadFile(filepath.Join(r.dir, "personas", "dinesh", "notes", "20261127-093000-shapes-registry-habits.md"))
	require.NoError(t, err)
	require.Equal(t, "---\n"+
		`id: "personas/dinesh/notes/20261127-093000-shapes-registry-habits"`+"\n"+
		`type: "note"`+"\n"+
		`title: "Shapes: \"registry\" habits"`+"\n"+
		`status: "accepted"`+"\n"+
		`author: "dinesh"`+"\n"+
		`item: "none"`+"\n"+
		`run: "`+runUUID+`"`+"\n"+
		`created: "2026-11-27T09:30:00Z"`+"\n"+
		`updated: "2026-11-27T09:30:00Z"`+"\n"+
		"---\n\n"+text+"\n", string(raw))
	listed := scan(t, r.vault, "personas/dinesh/notes")
	require.Len(t, listed, 1)
	require.True(t, listed[0].Readable(), listed[0].Problem)
	got := listed[0].Record
	require.Equal(t, title, got.Front().Title)
	require.Equal(t, text, got.Body())
	require.Equal(t, morning, got.Front().Created)
	require.Equal(t, domain.RunID(runUUID), got.Front().Run)
	require.Equal(t, want, got)
	read, err := r.vault.Read(t.Context(), "personas/dinesh/notes/20261127-093000-shapes-registry-habits.md")
	require.NoError(t, err)
	require.Equal(t, want, read.Record)
}

func TestVault_TwoNotesWithTheSameNameBothSurviveAndTheSecondCarriesItsOwnID(t *testing.T) {
	r := newRig(t)
	one := noteRecord(t, "dinesh", "Cache keys", "first", morning)
	two := noteRecord(t, "dinesh", "Cache keys", "second", morning)
	three := noteRecord(t, "dinesh", "Cache keys", "third", morning)

	var ids []domain.RecordID
	for _, rec := range []domain.Record{one, two, three} {
		id, err := r.vault.Create(t.Context(), rec)
		require.NoError(t, err)
		ids = append(ids, id)
	}

	base := "personas/dinesh/notes/20261127-093000-cache-keys"
	require.Equal(t, []domain.RecordID{domain.RecordID(base), domain.RecordID(base + "-2"), domain.RecordID(base + "-3")}, ids)
	listed := scan(t, r.vault, "personas/dinesh/notes")
	require.Len(t, listed, 3)
	bodies := map[domain.RecordID]string{}
	for _, f := range listed {
		require.True(t, f.Readable(), f.Problem)
		require.Equal(t, f.ID, f.Record.Front().ID, "the id in the header is the name the file got")
		bodies[f.ID] = f.Record.Body()
	}
	require.Equal(t, map[domain.RecordID]string{ids[0]: "first", ids[1]: "second", ids[2]: "third"}, bodies)
}

func TestVault_AnExistingFileIsNeverReplacedByACreate(t *testing.T) {
	r := newRig(t)
	planted := legacyNote("Mine", "dinesh", "2026-11-27T09:30:00Z", "do not touch")
	path := r.write(t, "personas/dinesh/notes/20261127-093000-cache-keys.md", planted)

	id, err := r.vault.Create(t.Context(), noteRecord(t, "dinesh", "Cache keys", "engine text", morning))

	require.NoError(t, err)
	require.Equal(t, domain.RecordID("personas/dinesh/notes/20261127-093000-cache-keys-2"), id)
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, planted, string(raw))
}

func TestVault_WritersRacingForOneNameAllKeepTheirNote(t *testing.T) {
	r := newRig(t)
	const writers = 16
	ids := make([]domain.RecordID, writers)
	errs := make([]error, writers)
	notes := make([]domain.Record, writers)
	for i := range writers {
		notes[i] = noteRecord(t, "dinesh", "Race", strings.Repeat("x", i+1), morning)
	}
	var wg sync.WaitGroup
	for i := range writers {
		wg.Go(func() { ids[i], errs[i] = r.vault.Create(t.Context(), notes[i]) })
	}
	wg.Wait()
	require.NoError(t, errors.Join(errs...))

	slices.Sort(ids)
	require.Len(t, slices.Compact(slices.Clone(ids)), writers, "no two writers got the same name")
	listed := scan(t, r.vault, "personas/dinesh/notes")
	require.Len(t, listed, writers)
	var lengths []int
	for _, f := range listed {
		require.True(t, f.Readable(), f.Problem)
		lengths = append(lengths, len(f.Record.Body()))
	}
	slices.Sort(lengths)
	for i, n := range lengths {
		require.Equal(t, i+1, n, "every body arrived whole")
	}
	entries, err := os.ReadDir(filepath.Join(r.dir, "personas", "dinesh", "notes"))
	require.NoError(t, err)
	for _, e := range entries {
		require.False(t, strings.HasPrefix(e.Name(), "."), "no temporary file is left behind: %s", e.Name())
	}
}

func TestVault_ASymlinkThatLeavesTheVaultIsRefusedForWritesListsAndReads(t *testing.T) {
	outside := t.TempDir()
	secret := legacyNote("Secret", "dinesh", "2026-11-27T09:30:00Z", "outside text")
	require.NoError(t, os.WriteFile(filepath.Join(outside, "20261127-093000-secret.md"), []byte(secret), 0o644))
	for name, target := range map[string]func(vault string) string{
		"an absolute link": func(string) string { return outside },
		"a relative link":  func(vault string) string { return mustRel(t, filepath.Join(vault, "personas"), outside) },
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			require.NoError(t, os.MkdirAll(filepath.Join(r.dir, "personas"), 0o755))
			require.NoError(t, os.Symlink(target(r.dir), filepath.Join(r.dir, "personas", "dinesh")))
			before, err := os.ReadDir(outside)
			require.NoError(t, err)

			_, createErr := r.vault.Create(t.Context(), noteRecord(t, "dinesh", "Planted", "x", morning))
			scanErr := r.vault.Scan(t.Context(), "personas/dinesh", func(f records.Found) error {
				t.Errorf("read %s from outside the vault", f.Path)
				return nil
			})
			_, readErr := r.vault.Read(t.Context(), "personas/dinesh/20261127-093000-secret.md")

			require.Error(t, createErr)
			require.Error(t, scanErr)
			require.Error(t, readErr)
			after, err := os.ReadDir(outside)
			require.NoError(t, err)
			require.Equal(t, len(before), len(after), "nothing was written outside the vault")
		})
	}
}

func mustRel(t *testing.T, base, target string) string {
	t.Helper()
	rel, err := filepath.Rel(base, target)
	require.NoError(t, err)
	return rel
}

func TestVault_ASymlinkedFileIsSkippedByAScanAndRefusedByARead(t *testing.T) {
	r := newRig(t)
	outside := filepath.Join(t.TempDir(), "x.md")
	require.NoError(t, os.WriteFile(outside, []byte(legacyNote("Secret", "dinesh", "2026-11-27T09:30:00Z", "outside text")), 0o644))
	r.write(t, "personas/dinesh/notes/20261127-093000-real.md", legacyNote("Real", "dinesh", "2026-11-27T09:30:00Z", "inside"))
	require.NoError(t, os.Symlink(outside, filepath.Join(r.dir, "personas", "dinesh", "notes", "20261127-093000-link.md")))
	require.NoError(t, os.Symlink("20261127-093000-real.md", filepath.Join(r.dir, "personas", "dinesh", "notes", "20261127-093000-alias.md")))

	listed := scan(t, r.vault, "personas/dinesh/notes")
	_, outsideErr := r.vault.Read(t.Context(), "personas/dinesh/notes/20261127-093000-link.md")
	_, aliasErr := r.vault.Read(t.Context(), "personas/dinesh/notes/20261127-093000-alias.md")

	require.Len(t, listed, 1)
	require.Equal(t, "Real", listed[0].Record.Front().Title)
	require.Error(t, outsideErr)
	require.Error(t, aliasErr)
}

func TestVault_AReadAndAScanRefuseNamesThatAreNotRecordPaths(t *testing.T) {
	r := newRig(t)
	for name, path := range map[string]string{
		"climbs out":              "../x.md",
		"climbs out midway":       "personas/../../x.md",
		"is absolute":             "/etc/passwd.md",
		"has a capital letter":    "personas/Dinesh/notes/x.md",
		"is a slash too deep":     "personas/dinesh/notes/a/b.md",
		"has no extension":        "personas/dinesh/notes/x",
		"is not markdown":         "personas/dinesh/notes/x.txt",
		"is another top folder":   "secrets/x.md",
		"is the git folder":       ".git/config.md",
		"has a backslash":         `personas\dinesh\notes\x.md`,
		"has an empty segment":    "personas//dinesh/x.md",
		"is empty":                "",
		"is only the extension":   ".md",
		"holds a NUL":             "personas/dinesh/notes/x\x00.md",
		"holds a percent escape":  "personas/%2e%2e/x.md",
		"is a folder of a record": "personas/dinesh/notes.md",
	} {
		_, err := r.vault.Read(t.Context(), path)
		require.Error(t, err, name)
	}
	for name, folder := range map[string]string{"climbs out": "../x", "is absolute": "/etc", "has an empty segment": "a//b", "is dotted": "./personas"} {
		err := r.vault.Scan(t.Context(), folder, func(records.Found) error { return nil })
		require.ErrorIs(t, err, domain.ErrInvalid, name)
	}
}

func TestVault_AFileThatIsNotARecordIDIsReportedAsNotARecordByAScanAndARead(t *testing.T) {
	r := newRig(t)
	note := legacyNote("Real", "dinesh", "2026-11-27T09:30:00Z", "inside")
	r.write(t, "personas/Gilfoyle/notes/x.md", note)
	r.write(t, "personas/dinesh/notes/a/b.md", note)
	r.write(t, "Projects/Big Idea.md", "# not a record")
	r.write(t, "personas/dinesh/notes/20261127-093000-real.md", note)
	r.write(t, "personas/dinesh/notes/picture.png", "binary")
	r.write(t, ".obsidian/workspace.md", "hidden")
	r.write(t, "personas/dinesh/.hidden.md", "hidden")

	var listed, notRecords []string
	for _, f := range scanAll(t, r.vault, "") {
		if f.NotRecord {
			notRecords = append(notRecords, f.Path)
			require.False(t, f.Readable())
			continue
		}
		listed = append(listed, f.Path)
	}

	require.Equal(t, []string{"personas/dinesh/notes/20261127-093000-real.md"}, listed)
	require.ElementsMatch(t, notRecords, []string{"Projects/Big Idea.md", "personas/Gilfoyle/notes/x.md", "personas/dinesh/notes/a/b.md"})
	for _, hidden := range []string{"README.md", ".obsidian/workspace.md", "personas/dinesh/.hidden.md", "personas/dinesh/notes/picture.png"} {
		require.NotContains(t, notRecords, hidden, hidden)
	}
	found, err := r.vault.Read(t.Context(), "Projects/Big Idea.md")
	require.NoError(t, err)
	require.True(t, found.NotRecord)
	for _, p := range []string{".obsidian/workspace.md", "personas/dinesh/.hidden.md", "personas/dinesh/notes/picture.png"} {
		_, err := r.vault.Read(t.Context(), p)
		require.ErrorIs(t, err, records.ErrNotListed, p)
	}
	_, err = r.vault.Read(t.Context(), "Projects/Gone.md")
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestVault_ReadManyAnswersEachPathLikeReadAndNeverLeavesTheVault(t *testing.T) {
	r := newRig(t)
	outside := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(outside, "20261127-093000-secret.md"), []byte(legacyNote("Secret", "dinesh", "2026-11-27T09:30:00Z", "outside text")), 0o644))
	require.NoError(t, os.Remove(filepath.Join(r.dir, "decisions")))
	require.NoError(t, os.Symlink(outside, filepath.Join(r.dir, "decisions")))
	r.write(t, "personas/dinesh/notes/20261127-093000-real.md", legacyNote("Real", "dinesh", "2026-11-27T09:30:00Z", "inside"))
	r.write(t, "personas/dinesh/notes/20261127-093100-second.md", legacyNote("Second", "dinesh", "2026-11-27T09:31:00Z", "inside too"))
	r.write(t, "personas/dinesh/notes/20261127-093200-broken.md", "no front matter at all")
	r.write(t, "Projects/Big Idea.md", "# not a record")
	r.write(t, "personas/dinesh/.hidden.md", "hidden")
	paths := []string{
		"personas/dinesh/notes/20261127-093000-real.md", "personas/dinesh/notes/20261127-093100-second.md", "personas/dinesh/notes/20261127-093200-broken.md",
		"personas/dinesh/notes/20261127-099999-missing.md", "personas/nobody/notes/x.md", "Projects/Big Idea.md", "personas/dinesh/.hidden.md",
		"../secret.md", "/etc/passwd.md", "personas/../../x.md", "decisions/20261127-093000-secret.md", "README.md", "personas//dinesh/x.md", "x.txt",
	}

	reads := r.vault.ReadMany(t.Context(), paths)

	require.Len(t, reads, len(paths))
	require.NoError(t, reads[0].Err)
	require.Equal(t, "Real", reads[0].Found.Record.Front().Title)
	require.Equal(t, "Second", reads[1].Found.Record.Front().Title)
	require.NoError(t, reads[2].Err)
	require.Contains(t, reads[2].Found.Problem, "front matter")
	require.Equal(t, "no front matter at all", reads[2].Found.Raw)
	require.ErrorIs(t, reads[3].Err, os.ErrNotExist)
	require.ErrorIs(t, reads[4].Err, os.ErrNotExist)
	require.True(t, reads[5].Found.NotRecord)
	for _, i := range []int{6, 7, 8, 9, 12, 13} {
		require.ErrorIs(t, reads[i].Err, records.ErrNotListed, paths[i])
	}
	require.Error(t, reads[10].Err, "a folder that is a link out of the vault is refused")
	require.ErrorIs(t, reads[11].Err, records.ErrNotListed, "the vault's own README is not listed")
	for i, p := range paths {
		single, err := r.vault.Read(t.Context(), p)
		require.Equal(t, err == nil, reads[i].Err == nil, p)
		require.Equal(t, single.NotRecord, reads[i].Found.NotRecord, p)
	}
}

func TestVault_AReadOfAnIDThatIsNotValidIsNeverParsedAsARecordEvenWhenAFileIsThere(t *testing.T) {
	r := newRig(t)
	note := legacyNote("Real", "dinesh", "2026-11-27T09:30:00Z", "inside")
	r.write(t, "personas/Dinesh/notes/x.md", note)
	r.write(t, "personas/dinesh/notes/a/b.md", note)
	r.write(t, "personas/dinesh/notes/x.md", note)

	for _, path := range []string{"personas/Dinesh/notes/x.md", "personas/dinesh/notes/a/b.md"} {
		found, err := r.vault.Read(t.Context(), path)
		require.NoError(t, err, path)
		require.True(t, found.NotRecord, path)
		require.Empty(t, found.Record.Body(), "the file is not opened as a record")
	}
	_, err := r.vault.Read(t.Context(), "personas/dinesh/notes/x.md")
	require.NoError(t, err)
}

func TestVault_TheIDInTheHeaderWinsWhenAFileWasMoved(t *testing.T) {
	r := newRig(t)
	r.write(t, "personas/dinesh/notes/20261127-093000-moved.md", "---\nid: \"personas/dinesh/notes/20261127-093000-original\"\ntype: \"note\"\ntitle: \"Moved\"\nstatus: \"accepted\"\nauthor: \"dinesh\"\n"+
		"item: \"none\"\nrun: \"none\"\ncreated: \"2026-11-27T09:30:00Z\"\nupdated: \"2026-11-27T09:30:00Z\"\n---\n\nbody\n")

	listed := scan(t, r.vault, "personas/dinesh/notes")

	require.Len(t, listed, 1)
	require.True(t, listed[0].Readable(), listed[0].Problem)
	require.Equal(t, domain.RecordID("personas/dinesh/notes/20261127-093000-moved"), listed[0].ID, "the path names where it is")
	require.Equal(t, domain.RecordID("personas/dinesh/notes/20261127-093000-original"), listed[0].Record.Front().ID, "the header names what it is")
}

func TestVault_AFileThatCannotBeOpenedIsListedAsUnreadableAndTheRestOfTheScanGoesOn(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("file permissions do not stop this user")
	}
	r := newRig(t)
	r.write(t, "personas/dinesh/notes/20261127-093000-a.md", legacyNote("A", "dinesh", "2026-11-27T09:30:00Z", "ok"))
	locked := r.write(t, "personas/dinesh/notes/20261127-093000-b.md", legacyNote("B", "dinesh", "2026-11-27T09:30:00Z", "locked"))
	r.write(t, "personas/dinesh/notes/20261127-093000-c.md", legacyNote("C", "dinesh", "2026-11-27T09:30:00Z", "ok"))
	require.NoError(t, os.Chmod(locked, 0o000))
	t.Cleanup(func() { _ = os.Chmod(locked, 0o600) })
	sealed := r.write(t, "personas/dinesh/notes/sealed/x.md", "x")
	require.NoError(t, os.Chmod(filepath.Dir(sealed), 0o000))
	t.Cleanup(func() { _ = os.Chmod(filepath.Dir(sealed), 0o700) })

	listed := scan(t, r.vault, "personas/dinesh/notes")

	require.Len(t, listed, 3)
	require.True(t, listed[0].Readable())
	require.False(t, listed[1].Readable())
	require.Equal(t, domain.RecordID("personas/dinesh/notes/20261127-093000-b"), listed[1].ID)
	require.Equal(t, records.ProblemUnreadable, listed[1].Problem, "no system text or path on the wire")
	require.True(t, listed[2].Readable())
}

func TestVault_AScanSkipsWhatIsNotARecordAndListsAnUnreadableHeaderAsUnreadable(t *testing.T) {
	r := newRig(t)
	r.write(t, "personas/dinesh/notes/20261127-093000-good.md", legacyNote("Good", "dinesh", "2026-11-27T09:30:00Z", "ok"))
	r.write(t, "personas/dinesh/notes/stray.md", "no front matter at all")
	r.write(t, "personas/dinesh/notes/20261127-093000-bad-time.md", legacyNote("Bad time", "dinesh", "yesterday", "x"))
	r.write(t, "personas/dinesh/notes/Capital.md", legacyNote("Capital", "dinesh", "2026-11-27T09:30:00Z", "x"))
	r.write(t, "personas/dinesh/notes/.hidden.md", legacyNote("Hidden", "dinesh", "2026-11-27T09:30:00Z", "x"))
	r.write(t, "personas/dinesh/notes/readme.txt", "text")
	r.write(t, "personas/dinesh/notes/.obsidian/x.md", legacyNote("App", "dinesh", "2026-11-27T09:30:00Z", "x"))
	r.write(t, "personas/dinesh/notes/deeper/than/allowed/x.md", legacyNote("Deep", "dinesh", "2026-11-27T09:30:00Z", "x"))
	r.write(t, "personas/dinesh/notes/20261127-093000-huge.md", legacyNote("Huge", "dinesh", "2026-11-27T09:30:00Z", strings.Repeat("x", 1<<20)))

	listed := scan(t, r.vault, "personas/dinesh/notes")

	var names []string
	for _, f := range listed {
		names = append(names, filepath.Base(f.Path))
	}
	require.Equal(t, []string{"20261127-093000-bad-time.md", "20261127-093000-good.md", "stray.md"}, names)
	require.False(t, listed[0].Readable())
	require.Contains(t, listed[0].Problem, "created")
	require.True(t, listed[1].Readable())
	require.False(t, listed[2].Readable())
	require.Contains(t, listed[2].Problem, "front matter")
}

func TestVault_AScanOfAFolderThatDoesNotExistFindsNothing(t *testing.T) {
	r := newRig(t)

	require.Empty(t, scan(t, r.vault, "personas/gilfoyle/notes"))
}

func TestVault_AScanFromTheRootFindsEveryRecordInPathOrder(t *testing.T) {
	r := newRig(t)
	r.write(t, "personas/dinesh/notes/20261127-093000-a.md", legacyNote("A", "dinesh", "2026-11-27T09:30:00Z", "x"))
	r.write(t, "personas/gilfoyle/notes/20261127-093000-b.md", legacyNote("B", "gilfoyle", "2026-11-27T09:30:00Z", "x"))
	r.write(t, "README.md", "not a record")

	listed := scan(t, r.vault, "")

	require.Equal(t, []string{"personas/dinesh/notes/20261127-093000-a.md", "personas/gilfoyle/notes/20261127-093000-b.md"}, []string{listed[0].Path, listed[1].Path})
}

func TestVault_AFileEditedByHandStillReads(t *testing.T) {
	r := newRig(t)
	edited := "---\r\nid: 'personas/dinesh/notes/20261127-093000-hand'\r\ntype: note\r\ntitle: 'It''s edited'\r\nstatus: accepted\r\nauthor: dinesh\r\n" +
		"tags:\r\n  - a\r\n  - b\r\naliases: [x, y]\r\ncolor: blue\r\nitem: none\r\nrun: none\r\ncreated: 2026-11-27T09:30:00Z\r\nupdated: 2026-11-27T10:00:00-03:00\r\n---\r\n\r\nLine one.\r\nLine two with [[decisions/2026-11-27-x|a link]].\r\n"
	r.write(t, "personas/dinesh/notes/20261127-093000-hand.md", edited)

	listed := scan(t, r.vault, "personas/dinesh/notes")

	require.Len(t, listed, 1)
	require.True(t, listed[0].Readable(), listed[0].Problem)
	got := listed[0].Record
	require.Equal(t, "It's edited", got.Front().Title)
	require.Equal(t, time.Date(2026, 11, 27, 13, 0, 0, 0, time.UTC), got.Front().Updated)
	require.Equal(t, "Line one.\nLine two with [[decisions/2026-11-27-x|a link]].", got.Body())
	require.Equal(t, []string{"decisions/2026-11-27-x"}, got.Links())
}

func TestVault_ATitleOfNonLatinLettersStillSavesUnderAValidFileName(t *testing.T) {
	r := newRig(t)
	for _, title := range []string{"日本語のメモ", "a" + strings.Repeat("٣", 30), "Ünïcode ../../ title!"} {
		_, err := r.vault.Create(t.Context(), noteRecord(t, "dinesh", title, "x", morning))
		require.NoError(t, err, title)
	}

	listed := scan(t, r.vault, "personas/dinesh/notes")

	require.Len(t, listed, 3)
	entries, err := os.ReadDir(filepath.Join(r.dir, "personas", "dinesh", "notes"))
	require.NoError(t, err)
	for _, e := range entries {
		require.True(t, utf8.ValidString(e.Name()), e.Name())
		require.True(t, strings.HasSuffix(e.Name(), ".md"), e.Name())
	}
}

func TestVault_ARecordFileIsPrivateToTheOwner(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("windows has no unix permission bits")
	}
	r := newRig(t)
	_, err := r.vault.Create(t.Context(), noteRecord(t, "dinesh", "Private", "x", morning))
	require.NoError(t, err)

	file, err := os.Stat(filepath.Join(r.dir, "personas", "dinesh", "notes", "20261127-093000-private.md"))
	require.NoError(t, err)
	folder, err := os.Stat(filepath.Join(r.dir, "personas", "dinesh"))
	require.NoError(t, err)

	require.Equal(t, os.FileMode(0o600), file.Mode().Perm())
	require.Equal(t, os.FileMode(0o700), folder.Mode().Perm())
}

func TestVault_AStandupWithALedeKeepsWhoWroteItInTheHeaderAndOneWithoutHasNoSuchLine(t *testing.T) {
	r := newRig(t)
	stamp := morning.UTC().Format(time.RFC3339)
	standup := func(ledeBy string) domain.Record {
		record, err := domain.ParseRecord(domain.RecordInput{
			ID: "standups/2026-11-27", Type: "standup", Title: "Standup 2026-11-27 09:30", Status: "accepted", Author: "engine", LedeBy: ledeBy,
			Item: "none", Run: "none", Created: stamp, Updated: stamp, Body: "> A quiet day.\n\nPrevious: none.",
		})
		require.NoError(t, err)
		return record
	}

	id, err := r.vault.Create(t.Context(), standup("erlich"))

	require.NoError(t, err)
	raw, err := os.ReadFile(filepath.Join(r.dir, id.Path()))
	require.NoError(t, err)
	require.Contains(t, string(raw), "\nauthor: \"engine\"\nlede_by: \"erlich\"\nitem: \"none\"\n")
	read, err := r.vault.Read(t.Context(), id.Path())
	require.NoError(t, err)
	require.Equal(t, domain.PersonaID("erlich"), read.Record.Front().LedeBy)

	plainID, err := r.vault.Create(t.Context(), standup(""))
	require.NoError(t, err)
	plain, err := os.ReadFile(filepath.Join(r.dir, plainID.Path()))
	require.NoError(t, err)
	require.NotContains(t, string(plain), "lede_by")
}
