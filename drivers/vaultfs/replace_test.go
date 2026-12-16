package vaultfs_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/vaultfs"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
)

const (
	shapesID   = "personas/dinesh/notes/20261127-093000-shapes"
	shapesPath = shapesID + ".md"
	shapesHead = "---\n" +
		"id: \"" + shapesID + "\"\n" +
		"type: \"note\"\n" +
		"title: \"Shapes\"\n" +
		"status: \"accepted\"\n" +
		"author: \"dinesh\"\n" +
		"item: \"none\"\n" +
		"run: \"none\"\n" +
		"created: \"2026-11-27T09:30:00Z\"\n" +
		"updated: \"2026-11-27T09:30:00Z\"\n" +
		"tags: [one, two]\n" +
		"aliases:\n" +
		"  - Shapes note\n" +
		"# a comment the owner left\n" +
		"---\n"
	editedAt = "2026-11-28T10:00:00Z"
)

func shapesFile(body string) string { return shapesHead + "\n" + body + "\n" }

func hashOf(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

func replacement(title, body string) records.Replacement {
	return records.Replacement{Title: title, Body: body, Updated: time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)}
}

func (r rig) onDisk(t *testing.T, rel string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(r.dir, filepath.FromSlash(rel)))
	require.NoError(t, err)
	return string(raw)
}

func (r rig) leftovers(t *testing.T) []string {
	t.Helper()
	var found []string
	require.NoError(t, filepath.WalkDir(r.dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.Name() != ".git" && strings.HasPrefix(d.Name(), ".tmp-") {
			found = append(found, p)
		}
		if err == nil && d.IsDir() && d.Name() == ".git" {
			return fs.SkipDir
		}
		return err
	}))
	return found
}

func (r rig) hashOfFile(t *testing.T, rel string) string {
	t.Helper()
	return hashOf(r.onDisk(t, rel))
}

func TestReplace_AnEditChangesOnlyTheTitleTheUpdatedTimeAndTheBodyAndKeepsEveryOtherByteOfTheFrontMatter(t *testing.T) {
	r := newRig(t)
	original := shapesFile("Keep one name per line.")
	r.write(t, shapesPath, original)

	replaced, err := r.vault.Replace(t.Context(), shapesID, hashOf(original), replacement("Shapes, revised", "Keep one name per line.\n\nAnd run the tests."))

	require.NoError(t, err)
	want := strings.NewReplacer(
		`title: "Shapes"`, `title: "Shapes, revised"`,
		`updated: "2026-11-27T09:30:00Z"`, `updated: "`+editedAt+`"`,
	).Replace(shapesHead) + "\nKeep one name per line.\n\nAnd run the tests.\n"
	require.Equal(t, want, r.onDisk(t, shapesPath))
	require.Equal(t, hashOf(want), replaced.Hash)
	require.Equal(t, "Shapes, revised", replaced.Record.Front().Title)
	require.Equal(t, "Keep one name per line.\n\nAnd run the tests.", replaced.Record.Body())
	read, err := r.vault.Read(t.Context(), shapesPath)
	require.NoError(t, err)
	require.Equal(t, replaced.Hash, read.Hash)
	require.Equal(t, replaced.Record, read.Record)
	require.Empty(t, r.leftovers(t))
}

func TestReplace_ATitleWithQuotesAndNonASCIITextRoundTrips(t *testing.T) {
	r := newRig(t)
	original := shapesFile("text")
	r.write(t, shapesPath, original)

	replaced, err := r.vault.Replace(t.Context(), shapesID, hashOf(original), replacement(`The "limiter": ñandú \ ✓`, "---\nnot a header\n---\nbody"))

	require.NoError(t, err)
	read, err := r.vault.Read(t.Context(), shapesPath)
	require.NoError(t, err)
	require.Equal(t, `The "limiter": ñandú \ ✓`, read.Record.Front().Title)
	require.Equal(t, "---\nnot a header\n---\nbody", read.Record.Body())
	require.Equal(t, replaced.Record, read.Record)
	require.Contains(t, r.onDisk(t, shapesPath), "tags: [one, two]\n")
}

func TestReplace_ATitleThatWasFoldedOverSeveralLinesLosesItsOrphanedContinuation(t *testing.T) {
	r := newRig(t)
	original := strings.Replace(shapesFile("text"), `title: "Shapes"`, "title: Shapes\n  and a continuation", 1)
	r.write(t, shapesPath, original)

	_, err := r.vault.Replace(t.Context(), shapesID, hashOf(original), replacement("Plain", "text"))

	require.NoError(t, err)
	require.NotContains(t, r.onDisk(t, shapesPath), "continuation")
	require.Contains(t, r.onDisk(t, shapesPath), "title: \"Plain\"\nstatus:")
	require.Contains(t, r.onDisk(t, shapesPath), "aliases:\n  - Shapes note\n", "an indented line after another key is kept")
}

func TestReplace_AFileWithWindowsLineEndingsKeepsThemInTheHeaderAndTheBody(t *testing.T) {
	r := newRig(t)
	original := strings.ReplaceAll(shapesFile("one\ntwo"), "\n", "\r\n")
	r.write(t, shapesPath, original)

	_, err := r.vault.Replace(t.Context(), shapesID, hashOf(original), replacement("Shapes", "one\ntwo\nthree"))

	require.NoError(t, err)
	want := strings.ReplaceAll(strings.Replace(shapesFile("one\ntwo\nthree"), `updated: "2026-11-27T09:30:00Z"`, `updated: "`+editedAt+`"`, 1), "\n", "\r\n")
	require.Equal(t, want, r.onDisk(t, shapesPath))
}

func TestReplace_AFileKeepsItsPermissions(t *testing.T) {
	r := newRig(t)
	original := shapesFile("text")
	full := r.write(t, shapesPath, original)
	require.NoError(t, os.Chmod(full, 0o640))

	_, err := r.vault.Replace(t.Context(), shapesID, hashOf(original), replacement("Shapes", "new"))

	require.NoError(t, err)
	info, err := os.Stat(full)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o640), info.Mode().Perm())
}

func TestReplace_AFileThatChangedSinceTheEditorOpenedIsAConflictThatCarriesTheCurrentVersionAndIsNotWritten(t *testing.T) {
	r := newRig(t)
	original := shapesFile("what the editor loaded")
	r.write(t, shapesPath, original)
	byHand := strings.Replace(original, "what the editor loaded", "what Obsidian saved", 1)
	r.write(t, shapesPath, byHand)

	_, err := r.vault.Replace(t.Context(), shapesID, hashOf(original), replacement("Mine", "my text"))

	conflict, ok := errors.AsType[*records.EditConflict](err)
	require.True(t, ok, "%v", err)
	require.ErrorIs(t, err, domain.ErrConflict)
	require.Equal(t, hashOf(byHand), conflict.Hash)
	require.True(t, conflict.Readable)
	require.Equal(t, "what Obsidian saved", conflict.Record.Body())
	require.Equal(t, byHand, r.onDisk(t, shapesPath))
	require.Empty(t, r.leftovers(t))
}

func TestReplace_ABaseHashThatIsNotTheFilesHashIsAConflictEvenWhenTheTextIsTheSame(t *testing.T) {
	r := newRig(t)
	original := shapesFile("text")
	r.write(t, shapesPath, original)

	_, err := r.vault.Replace(t.Context(), shapesID, hashOf("something else"), replacement("Shapes", "text"))

	require.ErrorIs(t, err, domain.ErrConflict)
	require.Equal(t, original, r.onDisk(t, shapesPath))
}

func TestReplace_AFileThatNoLongerParsesIsAConflictWithoutItsTextAndIsNotWritten(t *testing.T) {
	r := newRig(t)
	original := shapesFile("text")
	r.write(t, shapesPath, original)
	broken := "no front matter any more\n"
	r.write(t, shapesPath, broken)

	_, err := r.vault.Replace(t.Context(), shapesID, hashOf(original), replacement("Shapes", "text"))

	conflict, ok := errors.AsType[*records.EditConflict](err)
	require.True(t, ok, "%v", err)
	require.False(t, conflict.Readable)
	require.Equal(t, hashOf(broken), conflict.Hash)
	require.Equal(t, broken, r.onDisk(t, shapesPath))
}

func TestReplace_ASymlinkIsNeverWrittenThrough(t *testing.T) {
	r := newRig(t)
	outside := filepath.Join(t.TempDir(), "outside.md")
	original := shapesFile("outside text")
	require.NoError(t, os.WriteFile(outside, []byte(original), 0o644))
	inside := filepath.Join(r.dir, "decisions", "kept.md")
	require.NoError(t, os.WriteFile(inside, []byte(original), 0o644))
	for name, target := range map[string]string{"personas/dinesh/notes/20261127-093000-shapes.md": outside, "standups/2026-11-27.md": inside} {
		full := filepath.Join(r.dir, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
		require.NoError(t, os.Symlink(target, full))
		id := domain.RecordID(strings.TrimSuffix(name, ".md"))

		_, err := r.vault.Replace(t.Context(), id, hashOf(original), replacement("Shapes", "overwritten"))

		readOnly, ok := errors.AsType[*records.ReadOnlyError](err)
		require.True(t, ok, "%s: %v", name, err)
		require.Contains(t, readOnly.Reason, "link")
		linked, err := os.Lstat(full)
		require.NoError(t, err)
		require.NotZero(t, linked.Mode()&os.ModeSymlink, "the link is still a link")
	}
	require.Equal(t, original, string(mustRead(t, outside)))
	require.Equal(t, original, r.onDisk(t, "decisions/kept.md"))
	require.Empty(t, r.leftovers(t))
}

func mustRead(t *testing.T, p string) []byte {
	t.Helper()
	raw, err := os.ReadFile(p)
	require.NoError(t, err)
	return raw
}

func TestReplace_ALinkedRecordFolderIsRefusedWithTheFoldersOwnReason(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "vault")
	elsewhere := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(elsewhere, "2026-11-27-planted.md"), []byte(shapesFile("outside")), 0o644))
	require.NoError(t, os.MkdirAll(dir, 0o755))
	require.NoError(t, os.Symlink(elsewhere, filepath.Join(dir, "decisions")))
	vault := openAt(t, dir, gitFor(t))

	_, err := vault.Replace(t.Context(), "decisions/2026-11-27-planted", hashOf(shapesFile("outside")), replacement("Shapes", "overwritten"))

	readOnly, ok := errors.AsType[*records.ReadOnlyError](err)
	require.True(t, ok, "%v", err)
	require.Contains(t, readOnly.Reason, "the folder decisions is a link or a file")
	require.NotErrorIs(t, err, domain.ErrConflict)
	require.Equal(t, shapesFile("outside"), string(mustRead(t, filepath.Join(elsewhere, "2026-11-27-planted.md"))))
}

func TestReplace_AMissingTargetIsNotFoundAndNothingIsCreated(t *testing.T) {
	r := newRig(t)

	_, err := r.vault.Replace(t.Context(), shapesID, hashOf("x"), replacement("Shapes", "text"))

	require.ErrorIs(t, err, fs.ErrNotExist)
	require.NoFileExists(t, filepath.Join(r.dir, filepath.FromSlash(shapesPath)))
	require.NoDirExists(t, filepath.Join(r.dir, "personas", "dinesh"))
	require.Empty(t, r.leftovers(t))
}

func TestReplace_AFolderWhereTheRecordShouldBeAndAMissingFolderAreRefused(t *testing.T) {
	r := newRig(t)
	require.NoError(t, os.MkdirAll(filepath.Join(r.dir, "decisions", "2026-11-27-dir.md"), 0o755))
	r.write(t, "decisions/2026-11-27-file.md", "a file")

	_, asFolder := r.vault.Replace(t.Context(), "decisions/2026-11-27-dir", hashOf("x"), replacement("Shapes", "text"))
	_, underFile := r.vault.Replace(t.Context(), "decisions/2026-11-27-file/inner", hashOf("x"), replacement("Shapes", "text"))

	readOnly, ok := errors.AsType[*records.ReadOnlyError](asFolder)
	require.True(t, ok, "%v", asFolder)
	require.Contains(t, readOnly.Reason, "plain file")
	require.ErrorIs(t, underFile, fs.ErrNotExist)
	require.DirExists(t, filepath.Join(r.dir, "decisions", "2026-11-27-dir.md"))
	require.Empty(t, r.leftovers(t))
}

func TestReplace_ABodyOverTheCapIsTooLargeAndTheFileIsNotTouchedWhileTheCapItselfIsAccepted(t *testing.T) {
	r := newRig(t)
	original := shapesFile("text")
	r.write(t, shapesPath, original)

	_, tooBig := r.vault.Replace(t.Context(), shapesID, hashOf(original), replacement("Shapes", strings.Repeat("x", domain.MaxRecordEditBodyBytes+1)))
	require.ErrorIs(t, tooBig, domain.ErrTooLarge)
	require.Equal(t, original, r.onDisk(t, shapesPath))

	replaced, err := r.vault.Replace(t.Context(), shapesID, hashOf(original), replacement("Shapes", strings.Repeat("x", domain.MaxRecordEditBodyBytes)))
	require.NoError(t, err)
	require.Len(t, replaced.Record.Body(), domain.MaxRecordEditBodyBytes)
}

func TestReplace_AnInvalidTitleOrBodyIsRefusedWithItsFieldAndTheFileIsNotTouched(t *testing.T) {
	r := newRig(t)
	original := shapesFile("text")
	r.write(t, shapesPath, original)
	for field, edit := range map[string]records.Replacement{
		"title": replacement("", "text"),
		"body":  replacement("Shapes", "has a NUL \x00 in it"),
	} {
		_, err := r.vault.Replace(t.Context(), shapesID, hashOf(original), edit)

		validation, ok := errors.AsType[*domain.ValidationError](err)
		require.True(t, ok, "%s: %v", field, err)
		require.Equal(t, field, validation.Field)
	}
	for name, title := range map[string]string{"line break": "one\ntwo", "carriage return": "one\rtwo", "line separator": "one two", "direction override": "one‮two", "too long": strings.Repeat("a", 201)} {
		_, err := r.vault.Replace(t.Context(), shapesID, hashOf(original), replacement(title, "text"))

		require.ErrorIs(t, err, domain.ErrInvalid, name)
	}
	require.Equal(t, original, r.onDisk(t, shapesPath))
}

func TestReplace_AFailedWriteLeavesNoTemporaryFileAndTheOriginalAsItWas(t *testing.T) {
	r := newRig(t)
	original := shapesFile("text")
	full := r.write(t, shapesPath, original)
	folder := filepath.Dir(full)
	require.NoError(t, os.Chmod(folder, 0o500))
	t.Cleanup(func() { _ = os.Chmod(folder, 0o755) })
	if probe := filepath.Join(folder, "probe"); os.WriteFile(probe, nil, 0o600) == nil {
		_ = os.Remove(probe)
		t.Skip("the folder can be written although it is read-only (running as root)")
	}

	_, err := r.vault.Replace(t.Context(), shapesID, hashOf(original), replacement("Shapes", "new"))

	require.Error(t, err)
	require.NotErrorIs(t, err, domain.ErrConflict)
	require.NoError(t, os.Chmod(folder, 0o755))
	require.Equal(t, original, r.onDisk(t, shapesPath))
	require.Empty(t, r.leftovers(t))
}

func TestReplace_AReaderNeverSeesAHalfWrittenRecordWhileEditsLand(t *testing.T) {
	r := newRig(t)
	body := func(letter string) string { return strings.Repeat(letter, 100_000) }
	hash := hashOf(shapesFile(body("a")))
	r.write(t, shapesPath, shapesFile(body("a")))
	stop := make(chan struct{})
	var wg sync.WaitGroup
	var bad []string
	wg.Go(func() {
		for {
			select {
			case <-stop:
				return
			default:
			}
			read, err := r.vault.Read(t.Context(), shapesPath)
			if err != nil && strings.Contains(err.Error(), "replaced while it was being opened") {
				continue
			}
			if err != nil || !read.Readable() || len(read.Record.Body()) != 100_000 || strings.Trim(read.Record.Body(), read.Record.Body()[:1]) != "" {
				bad = append(bad, "a read saw a partial or mixed record")
				return
			}
		}
	})
	for i := range 60 {
		next := body(string(rune('b' + i%20)))
		replaced, err := r.vault.Replace(t.Context(), shapesID, hash, replacement("Shapes", next))
		require.NoError(t, err)
		hash = replaced.Hash
	}
	close(stop)
	wg.Wait()

	require.Empty(t, bad)
	require.Equal(t, hash, r.hashOfFile(t, shapesPath))
	require.Empty(t, r.leftovers(t))
}

func TestReplace_TwoEditsFromTheSameBaseGiveOneWinnerAndOneConflict(t *testing.T) {
	r := newRig(t)
	original := shapesFile("text")
	r.write(t, shapesPath, original)
	var wg sync.WaitGroup
	errs := make([]error, 8)
	for i := range errs {
		wg.Go(func() {
			_, errs[i] = r.vault.Replace(t.Context(), shapesID, hashOf(original), replacement("Shapes", strings.Repeat("v", i+1)))
		})
	}
	wg.Wait()

	var won, conflicted int
	for _, err := range errs {
		switch {
		case err == nil:
			won++
		case errors.Is(err, domain.ErrConflict):
			conflicted++
		}
	}
	require.Equal(t, 1, won)
	require.Equal(t, 7, conflicted)
	require.Empty(t, r.leftovers(t))
}

func TestReplace_AnIDThatIsNotARecordIDNeverReachesTheDisk(t *testing.T) {
	r := newRig(t)
	outside := filepath.Join(filepath.Dir(r.dir), "escape.md")
	require.NoError(t, os.WriteFile(outside, []byte(shapesFile("outside")), 0o644))
	for _, id := range []string{"", "../escape", "decisions/../../escape", "decisions/UPPER", "decisions/a b", "decisions//x", "decisions/x.md", "/etc/passwd", "decisions/ñ", "personas/a/b/c/d/e", "decisions/-x", "decisions/x\x00y", "other/x", "README"} {
		_, err := r.vault.Replace(t.Context(), domain.RecordID(id), hashOf(shapesFile("outside")), replacement("Shapes", "overwritten"))

		require.ErrorIs(t, err, domain.ErrInvalid, "%q", id)
	}
	require.Equal(t, shapesFile("outside"), string(mustRead(t, outside)))
}

func TestReplace_AnIDWithDigitsAndHyphensEverywhereIsEdited(t *testing.T) {
	r := newRig(t)
	id := "personas/dinesh/notes/20261127-093000-0-0--1-a9-9z"
	full := strings.Replace(shapesFile("text"), shapesID, id, 1)
	r.write(t, id+".md", full)

	_, err := r.vault.Replace(t.Context(), domain.RecordID(id), hashOf(full), replacement("Odd name", "new"))

	require.NoError(t, err)
	require.Contains(t, r.onDisk(t, id+".md"), `title: "Odd name"`)
}

func TestReplace_AResearchRecordAndARecordFlaggedUntrustedAreEditedAndKeepTheirTypeAndUntrustedMark(t *testing.T) {
	r := newRig(t)
	research := strings.NewReplacer(shapesID, "research/2026-11-26-compare", `type: "note"`, `type: "research"`, `item: "none"`, `item: "11111111-1111-4111-8111-111111111111"`).Replace(shapesFile("a report"))
	research = strings.Replace(research, "tags:", "untrusted: \"true\"\ntags:", 1)
	untrustedDecision := strings.NewReplacer(shapesID, "decisions/2026-11-26-trick", `type: "note"`, `type: "decision"`, `author: "dinesh"`, "author: \"erlich\"\ndecided_by: \"owner\"", `item: "none"`, `item: "goal-1"`).Replace(shapesFile("looks like a decision"))
	untrustedDecision = strings.Replace(untrustedDecision, "tags:", "untrusted: \"true\"\ntags:", 1)
	files := map[string]string{"research/2026-11-26-compare": research, "decisions/2026-11-26-trick": untrustedDecision}
	for id, content := range files {
		r.write(t, id+".md", content)
	}

	for id, content := range files {
		replaced, err := r.vault.Replace(t.Context(), domain.RecordID(id), hashOf(content), replacement("Changed", "what is true"))

		require.NoError(t, err, id)
		require.True(t, replaced.Record.Front().Untrusted, id)
		onDisk := r.onDisk(t, id+".md")
		require.Contains(t, onDisk, `untrusted: "true"`, id)
		require.Contains(t, onDisk, `title: "Changed"`, id)
		require.Contains(t, onDisk, "\nwhat is true\n", id)
	}
	require.Contains(t, r.onDisk(t, "research/2026-11-26-compare.md"), `type: "research"`)
}

func TestReplace_AnOldFormatNoteIsReadOnlyEvenWithTheRightHash(t *testing.T) {
	r := newRig(t)
	old := legacyNote("Old", "dinesh", "2026-11-27T09:30:00Z", "older format")
	r.write(t, "personas/dinesh/notes/20261127-093000-old.md", old)

	_, err := r.vault.Replace(t.Context(), "personas/dinesh/notes/20261127-093000-old", hashOf(old), replacement("Changed", "changed"))

	require.ErrorIs(t, err, records.ErrReadOnly)
	require.Equal(t, old, r.onDisk(t, "personas/dinesh/notes/20261127-093000-old.md"))
	require.Empty(t, r.leftovers(t))
}

func TestReplace_ARecordTheCatalogueCannotReadIsReadOnly(t *testing.T) {
	r := newRig(t)
	broken := "---\ntitle:\n---\nraw words\n"
	r.write(t, "decisions/2026-11-27-broken.md", broken)

	_, err := r.vault.Replace(t.Context(), "decisions/2026-11-27-broken", hashOf(broken), replacement("Fixed", "text"))

	readOnly, ok := errors.AsType[*records.ReadOnlyError](err)
	require.True(t, ok, "%v", err)
	require.Equal(t, records.ReasonUnreadable, readOnly.Reason)
	require.Equal(t, broken, r.onDisk(t, "decisions/2026-11-27-broken.md"))
}

func TestReplace_AFileOverTheReadLimitIsReadOnlyAndNotWritten(t *testing.T) {
	r := newRig(t)
	huge := shapesFile(strings.Repeat("x", 1<<20))
	r.write(t, shapesPath, huge)

	_, err := r.vault.Replace(t.Context(), shapesID, hashOf(huge), replacement("Shapes", "small"))

	require.ErrorIs(t, err, records.ErrReadOnly)
	require.Equal(t, huge, r.onDisk(t, shapesPath))
}

func TestReplace_ACancelledRequestWritesNothing(t *testing.T) {
	r := newRig(t)
	original := shapesFile("text")
	r.write(t, shapesPath, original)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := r.vault.Replace(ctx, shapesID, hashOf(original), replacement("Shapes", "new"))

	require.ErrorIs(t, err, ctx.Err())
	require.Equal(t, original, r.onDisk(t, shapesPath))
}

func TestReplace_AFileThatChangesAfterTheTemporaryFileIsWrittenIsAConflictAndTheTemporaryFileIsRemoved(t *testing.T) {
	r := newRig(t)
	original := shapesFile("text")
	r.write(t, shapesPath, original)
	byHand := shapesFile("saved by hand at the last moment")
	restore := vaultfs.OnBeforeRename(func() {
		require.Len(t, r.leftovers(t), 1, "the temporary file exists at this point")
		r.write(t, shapesPath, byHand)
	})
	defer restore()

	_, err := r.vault.Replace(t.Context(), shapesID, hashOf(original), replacement("Shapes", "mine"))

	conflict, ok := errors.AsType[*records.EditConflict](err)
	require.True(t, ok, "%v", err)
	require.Equal(t, hashOf(byHand), conflict.Hash)
	require.Equal(t, byHand, r.onDisk(t, shapesPath))
	require.Empty(t, r.leftovers(t))
}
