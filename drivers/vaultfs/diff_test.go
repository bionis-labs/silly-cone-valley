package vaultfs_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/vaultfs"
)

func (r rig) editByHand(t *testing.T, path string, change func(string) string) {
	t.Helper()
	full := filepath.Join(r.dir, filepath.FromSlash(path))
	raw, err := os.ReadFile(full)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(full, []byte(change(string(raw))), 0o644))
	_, err = r.vault.Sync(t.Context(), "")
	require.NoError(t, err)
}

func lines(text string) []string {
	var out []string
	for line := range strings.SplitSeq(text, "\n") {
		if strings.HasPrefix(line, "+") || strings.HasPrefix(line, "-") {
			out = append(out, line)
		}
	}
	return out
}

func TestDiff_AnEditShowsOnlyThatRecordsLinesAgainstItsPreviousRevisionNotTheOtherFilesOfTheSameCommit(t *testing.T) {
	r := newRig(t)
	note := r.writeNote(t, "Tracked")
	path := note.ID + ".md"
	r.write(t, "scratch.txt", "owner file\n")
	r.editByHand(t, path, func(s string) string { return strings.ReplaceAll(s, "text of Tracked", "edited by hand") })

	diff, err := r.vault.Diff(t.Context(), path, r.head(t))

	require.NoError(t, err)
	require.Equal(t, r.head(t), diff.Commit)
	require.False(t, diff.Truncated)
	require.Contains(t, diff.Text, "diff --git a/"+path+" b/"+path)
	require.Equal(t, []string{"--- a/" + path, "+++ b/" + path, "-text of Tracked", "+edited by hand"}, lines(diff.Text))
	require.NotContains(t, diff.Text, "scratch.txt")
	require.Contains(t, r.changedIn(t, "HEAD"), "scratch.txt", "the commit did hold the other file")
}

func TestDiff_TheCommitThatCreatedTheRecordShowsTheWholeFileAsNew(t *testing.T) {
	r := newRig(t)
	note := r.writeNote(t, "Fresh")
	path := note.ID + ".md"

	diff, err := r.vault.Diff(t.Context(), path, r.head(t))

	require.NoError(t, err)
	require.Contains(t, diff.Text, "new file mode")
	body := r.git(t, "show", "HEAD:"+path)
	var added []string
	for _, line := range lines(diff.Text)[2:] {
		added = append(added, strings.TrimPrefix(line, "+"))
	}
	require.Equal(t, strings.TrimSuffix(body, "\n"), strings.Join(added, "\n"))
}

func TestDiff_ARecordThatWasInTheVaultBeforeTheFirstCommitHasARootCommitAndItsDiffIsTheWholeFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "vault")
	path := "personas/dinesh/notes/20261127-093000-shapes.md"
	require.NoError(t, os.MkdirAll(filepath.Join(dir, filepath.Dir(path)), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, path), []byte("one\ntwo\n"), 0o644))
	vault := openAt(t, dir, gitFor(t))
	r := rig{dir: dir, vault: vault}
	require.Equal(t, 1, r.commitCount(t))

	diff, err := vault.Diff(t.Context(), path, r.head(t))

	require.NoError(t, err)
	require.Equal(t, []string{"--- /dev/null", "+++ b/" + path, "+one", "+two"}, lines(diff.Text))
}

func TestDiff_AHashThatIsNotAFullLowercaseHexHashIsInvalidAndNoRevisionNameIsEverPassedToGit(t *testing.T) {
	r := newRig(t)
	note := r.writeNote(t, "Tracked")
	full := r.head(t)

	for _, commit := range []string{"", "HEAD", "HEAD~1", "main", full[:12], strings.ToUpper(full), full + "0", full[:39], "--output=/tmp/x", "-p", full + "^", full + ":" + note.ID + ".md", "../" + full} {
		_, err := r.vault.Diff(t.Context(), note.ID+".md", commit)

		require.ErrorIs(t, err, domain.ErrInvalid, commit)
	}
}

func TestDiff_APathThatIsNotARecordIsInvalid(t *testing.T) {
	r := newRig(t)
	r.writeNote(t, "Tracked")

	for _, p := range []string{"--output=/tmp/x", "../x.md", "README.md", ".gitignore", "personas/../x.md", "", "personas/dinesh/notes/a b.md", "decisions/x.txt"} {
		_, err := r.vault.Diff(t.Context(), p, r.head(t))

		require.ErrorIs(t, err, domain.ErrInvalid, p)
	}
}

func TestDiff_AWellFormedHashThatIsNotInTheRepositoryIsNotFound(t *testing.T) {
	r := newRig(t)
	note := r.writeNote(t, "Tracked")

	for _, commit := range []string{strings.Repeat("0", 40), strings.Repeat("a", 40), strings.Repeat("f", 64), "4b825dc642cb6eb9a060e54bf8d69288fbee4904"} {
		_, err := r.vault.Diff(t.Context(), note.ID+".md", commit)

		require.ErrorIs(t, err, domain.ErrNotFound, commit)
	}
}

func TestDiff_ARepositoryWhoseBranchHasNoCommitIsNotFoundAndNotAnError(t *testing.T) {
	r := newRig(t)
	note := r.writeNote(t, "Tracked")
	commit := r.head(t)
	require.NoError(t, os.Remove(filepath.Join(r.dir, ".git", "refs", "heads", "main")))

	_, err := r.vault.Diff(t.Context(), note.ID+".md", commit)

	require.ErrorIs(t, err, domain.ErrNotFound)
}

func TestDiff_OutputOverTheCapIsCutAtTheCapWithTheFlagAndStaysValidText(t *testing.T) {
	r := newRig(t)
	note := r.writeNote(t, "Big")
	path := note.ID + ".md"
	big := strings.Repeat("é line of the big record that is long enough to fill the diff\n", 8000)
	r.editByHand(t, path, func(s string) string { return s + big })
	small := r.writeNote(t, "Small")

	diff, err := r.vault.Diff(t.Context(), path, strings.TrimSpace(r.git(t, "log", "-1", "--format=%H", "--", path)))

	require.NoError(t, err)
	require.True(t, diff.Truncated)
	require.LessOrEqual(t, len(diff.Text), 256<<10)
	require.Greater(t, len(diff.Text), 255<<10, "the cap is used, not a smaller number")
	require.True(t, strings.HasPrefix(diff.Text, "diff --git"))
	require.Contains(t, diff.Text, "+é line of the big record")
	require.NotContains(t, diff.Text, "�\n+", "a cut inside a letter becomes at most one replacement mark at the very end")
	whole, err := r.vault.Diff(t.Context(), small.ID+".md", r.head(t))
	require.NoError(t, err)
	require.False(t, whole.Truncated)
}

func TestDiff_ARecordFileWithCarriageReturnsNoFinalNewlineAndBytesThatAreNotTextStillComesBackAsValidText(t *testing.T) {
	r := newRig(t)
	note := r.writeNote(t, "Rough")
	path := note.ID + ".md"
	r.editByHand(t, path, func(string) string { return "---\r\nmixed\r\nline\xff\xfe\r\nno end" })

	diff, err := r.vault.Diff(t.Context(), path, r.head(t))

	require.NoError(t, err)
	require.True(t, utf8.ValidString(diff.Text))
	require.Contains(t, diff.Text, "+line�\r")
	require.Contains(t, diff.Text, "\\ No newline at end of file")
}

func TestDiff_ADeepIDWithDigitsAndHyphensWorksAndGitReadsNoPathMagicInIt(t *testing.T) {
	r := newRig(t)
	path := "decisions/2026-11-27-a-b-0-9-z.md"
	r.write(t, path, "one\n")
	r.write(t, "decisions/2026-11-27-a.md", "other\n")
	_, err := r.vault.Sync(t.Context(), "")
	require.NoError(t, err)
	r.editByHand(t, path, func(s string) string { return s + "two\n" })

	diff, err := r.vault.Diff(t.Context(), path, r.head(t))

	require.NoError(t, err)
	require.Equal(t, []string{"--- a/" + path, "+++ b/" + path, "+two"}, lines(diff.Text))
}

func TestDiff_AMovedRecordShowsTheEditsOfItsOldNameAndTheMoveCommitShowsOnlyWhatChangedInTheText(t *testing.T) {
	r := newRig(t)
	oldPath := "decisions/2026-11-27-old-name.md"
	newPath := "decisions/2026-11-27-new-name.md"
	body := "alpha\nbeta\ngamma\ndelta\nepsilon\nzeta\neta\ntheta\n"
	r.write(t, oldPath, body)
	_, err := r.vault.Sync(t.Context(), "")
	require.NoError(t, err)
	created := r.head(t)
	r.editByHand(t, oldPath, func(s string) string { return strings.Replace(s, "beta", "BETA", 1) })
	beforeMove := r.head(t)
	require.NoError(t, os.Rename(filepath.Join(r.dir, oldPath), filepath.Join(r.dir, newPath)))
	r.editByHand(t, newPath, func(s string) string { return strings.Replace(s, "theta", "THETA", 1) })
	moved := r.head(t)
	r.editByHand(t, newPath, func(s string) string { return s + "iota\n" })
	after := r.head(t)

	cases := map[string]struct {
		commit string
		want   []string
	}{
		"created under the old name":    {created, []string{"--- /dev/null", "+++ b/" + oldPath, "+alpha", "+beta", "+gamma", "+delta", "+epsilon", "+zeta", "+eta", "+theta"}},
		"edited under the old name":     {beforeMove, []string{"--- a/" + oldPath, "+++ b/" + oldPath, "-beta", "+BETA"}},
		"the move and an edit together": {moved, []string{"--- a/" + oldPath, "+++ b/" + newPath, "-theta", "+THETA"}},
		"edited under the new name":     {after, []string{"--- a/" + newPath, "+++ b/" + newPath, "+iota"}},
	}
	for name, c := range cases {
		diff, err := r.vault.Diff(t.Context(), newPath, c.commit)

		require.NoError(t, err, name)
		require.Equal(t, c.want, lines(diff.Text), name)
	}
}

func TestDiff_ATamperedGitFolderIsRefusedBeforeAnyGitRuns(t *testing.T) {
	r := newRig(t)
	note := r.writeNote(t, "Tracked")
	commit := r.head(t)
	require.NoError(t, os.WriteFile(filepath.Join(r.dir, ".git", "commondir"), []byte("../elsewhere\n"), 0o644))

	_, err := r.vault.Diff(t.Context(), note.ID+".md", commit)

	require.ErrorIs(t, err, vaultfs.ErrTampered)
}

func TestDiff_ARecordThatWasDeletedThenWrittenAgainShowsTheDeletionOfTheEarlierFile(t *testing.T) {
	r := newRig(t)
	path := "decisions/2026-11-27-again.md"
	r.write(t, path, "first\n")
	_, err := r.vault.Sync(t.Context(), "")
	require.NoError(t, err)
	require.NoError(t, os.Remove(filepath.Join(r.dir, path)))
	_, err = r.vault.Sync(t.Context(), "")
	require.NoError(t, err)
	deleted := r.head(t)
	r.write(t, path, "second\n")
	_, err = r.vault.Sync(t.Context(), "")
	require.NoError(t, err)

	diff, err := r.vault.Diff(t.Context(), path, deleted)

	require.NoError(t, err)
	require.Contains(t, diff.Text, "deleted file mode")
	require.Equal(t, []string{"--- a/" + path, "+++ /dev/null", "-first"}, lines(diff.Text))
}
