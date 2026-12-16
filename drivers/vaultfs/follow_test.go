package vaultfs_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
)

const eightLines = "alpha\nbeta\ngamma\ndelta\nepsilon\nzeta\neta\ntheta\n"

func (r rig) commitEverything(t *testing.T, message string) string {
	t.Helper()
	r.git(t, "add", "-A")
	r.git(t, "commit", "-q", "-m", message)
	return r.head(t)
}

func commits(revisions []records.Revision) []string {
	var out []string
	for _, revision := range revisions {
		out = append(out, revision.Commit)
	}
	return out
}

func TestDiff_ACommitThatTouchedOnlyAnotherRecordIsNotFoundForThisRecordAndTheOtherWayRound(t *testing.T) {
	r := newRig(t)
	first := r.writeNote(t, "Alpha plan about caches")
	firstCommit := r.head(t)
	second := r.writeNote(t, "Zebra notes on queues")
	secondCommit := r.head(t)
	r.editByHand(t, first.ID+".md", func(s string) string { return s + "an owner line\n" })
	firstEdit := r.head(t)

	for name, c := range map[string]struct{ path, commit string }{
		"second record, first record's creation": {second.ID + ".md", firstCommit},
		"second record, first record's edit":     {second.ID + ".md", firstEdit},
		"first record, second record's creation": {first.ID + ".md", secondCommit},
	} {
		diff, err := r.vault.Diff(t.Context(), c.path, c.commit)

		require.ErrorIs(t, err, domain.ErrNotFound, name)
		require.Empty(t, diff.Text, name)
	}
	for _, own := range []struct{ path, commit string }{{first.ID + ".md", firstCommit}, {first.ID + ".md", firstEdit}, {second.ID + ".md", secondCommit}} {
		_, err := r.vault.Diff(t.Context(), own.path, own.commit)
		require.NoError(t, err, own.path+" "+own.commit)
	}
}

func TestDiff_ANoteThatGitSeesAsACopyOfAnotherStartsItsOwnHistoryAndShowsTheWholeFileAsNew(t *testing.T) {
	r := newRig(t)
	alpha := r.writeNote(t, "Alpha plan")
	alphaCommit := r.head(t)
	beta := r.writeNote(t, "Beta plan")
	betaCommit := r.head(t)
	require.Contains(t, r.git(t, "log", "--follow", "--name-status", "--format=%H", "--", beta.ID+".md"), "C0", "git does report the second note as a copy of the first")

	_, early := r.vault.Diff(t.Context(), beta.ID+".md", alphaCommit)
	diff, err := r.vault.Diff(t.Context(), beta.ID+".md", betaCommit)
	revisions, logErr := r.vault.Log(t.Context(), beta.ID+".md", 10)
	alphaRevisions, alphaErr := r.vault.Log(t.Context(), alpha.ID+".md", 10)

	require.ErrorIs(t, early, domain.ErrNotFound, "the first note's commit is not in the second note's log")
	require.NoError(t, err)
	require.Contains(t, diff.Text, "new file mode")
	require.Contains(t, diff.Text, "+title: \"Beta plan\"")
	require.NotContains(t, diff.Text, "-title")
	require.NoError(t, logErr)
	require.Equal(t, []string{betaCommit}, commits(revisions), "the History of the second note is its own")
	require.NoError(t, alphaErr)
	require.Equal(t, []string{alphaCommit}, commits(alphaRevisions))
}

func TestDiff_ACopyCutsTheFollowedLogAtItsCreationEvenWhenTheNoteWasEditedBeforeAndAfter(t *testing.T) {
	r := newRig(t)
	alpha := r.writeNote(t, "Alpha plan")
	r.editByHand(t, alpha.ID+".md", func(s string) string { return s + "alpha owner line\n" })
	beta := r.writeNote(t, "Beta plan")
	creation := r.head(t)
	r.editByHand(t, beta.ID+".md", func(s string) string { return s + "beta owner line\n" })
	edit := r.head(t)

	revisions, err := r.vault.Log(t.Context(), beta.ID+".md", 10)

	require.NoError(t, err)
	require.Equal(t, []string{edit, creation}, commits(revisions))
	for _, commit := range commits(revisions) {
		_, err := r.vault.Diff(t.Context(), beta.ID+".md", commit)
		require.NoError(t, err, commit)
	}
}

func TestDiff_AFileNameWithAControlByteCannotForgeAChunkOrMakeAnotherFileReadable(t *testing.T) {
	r := newRig(t)
	rec := "decisions/2026-11-27-a.md"
	r.write(t, "secret.txt", "s1\n")
	r.write(t, "secret.txt\x01x", eightLines)
	r.commitEverything(t, "setup")
	require.NoError(t, os.Rename(filepath.Join(r.dir, "secret.txt\x01x"), filepath.Join(r.dir, rec)))
	r.write(t, "secret.txt", "TOPSECRET\n")
	moved := r.commitEverything(t, "move")

	diff, err := r.vault.Diff(t.Context(), rec, moved)

	require.NoError(t, err)
	require.NotContains(t, diff.Text, "TOPSECRET")
	require.NotContains(t, diff.Text, "s1")
	require.Equal(t, []string{"--- /dev/null", "+++ b/" + rec, "+alpha", "+beta", "+gamma", "+delta", "+epsilon", "+zeta", "+eta", "+theta"}, lines(diff.Text), "a file that is not a record, renamed into one, is where the record begins")
	revisions, err := r.vault.Log(t.Context(), rec, 10)
	require.NoError(t, err)
	require.Equal(t, []string{moved}, commits(revisions))
}

func TestDiff_AForgedHeaderInsideAFileNameNeverMakesAnotherCommitPartOfTheRecordsLog(t *testing.T) {
	r := newRig(t)
	rec := "decisions/2026-11-27-b.md"
	r.write(t, "other.txt", "o1\n")
	r.commitEverything(t, "base")
	r.write(t, "other.txt", "OTHERCHANGE\n")
	foreign := r.commitEverything(t, "foreign")
	forged := "z\x01" + foreign + "\x00" + "1\x00" + "x\x00" + "y"
	r.write(t, strings.ReplaceAll(forged, "\x00", "_"), eightLines)
	r.write(t, "z\x01"+foreign, eightLines)
	r.commitEverything(t, "z")
	require.NoError(t, os.Rename(filepath.Join(r.dir, "z\x01"+foreign), filepath.Join(r.dir, rec)))
	r.commitEverything(t, "move")

	diff, err := r.vault.Diff(t.Context(), rec, foreign)
	revisions, logErr := r.vault.Log(t.Context(), rec, 10)

	require.ErrorIs(t, err, domain.ErrNotFound)
	require.Empty(t, diff.Text)
	require.NoError(t, logErr)
	require.NotContains(t, commits(revisions), foreign)
}

func TestDiff_ADirectoryThatHadTheRecordsNameIsNeverPartOfItsHistory(t *testing.T) {
	r := newRig(t)
	rec := "decisions/2026-11-27-d.md"
	r.write(t, rec+"/secret.txt", "hidden\n")
	dirCommit := r.commitEverything(t, "dir")
	r.git(t, "rm", "-q", "-r", rec)
	removed := r.commitEverything(t, "rm dir")
	r.write(t, rec, "the record\n")
	created := r.commitEverything(t, "record")

	for name, commit := range map[string]string{"the directory's creation": dirCommit, "the directory's removal": removed} {
		diff, err := r.vault.Diff(t.Context(), rec, commit)

		require.ErrorIs(t, err, domain.ErrNotFound, name)
		require.NotContains(t, diff.Text, "hidden", name)
	}
	revisions, err := r.vault.Log(t.Context(), rec, 10)
	require.NoError(t, err)
	require.Equal(t, []string{created}, commits(revisions))
	own, err := r.vault.Diff(t.Context(), rec, created)
	require.NoError(t, err)
	require.NotContains(t, own.Text, "secret.txt")
	require.Equal(t, []string{"--- /dev/null", "+++ b/" + rec, "+the record"}, lines(own.Text))
}

func TestDiff_ANonRecordFileRenamedIntoTheRecordShowsOnlyTheRecordsOwnLinesAndEndsTheFollowedLog(t *testing.T) {
	r := newRig(t)
	rec := "decisions/2026-11-27-n.md"
	r.write(t, "scratch.txt", eightLines+"PRIVATE LINE\n")
	before := r.commitEverything(t, "scratch")
	require.NoError(t, os.Rename(filepath.Join(r.dir, "scratch.txt"), filepath.Join(r.dir, rec)))
	r.write(t, rec, eightLines)
	moved := r.commitEverything(t, "move")
	r.editByHand(t, rec, func(s string) string { return s + "iota\n" })
	edited := r.head(t)

	diff, err := r.vault.Diff(t.Context(), rec, moved)
	revisions, logErr := r.vault.Log(t.Context(), rec, 10)
	_, early := r.vault.Diff(t.Context(), rec, before)

	require.NoError(t, err)
	require.NotContains(t, diff.Text, "PRIVATE")
	require.Equal(t, "+theta", lines(diff.Text)[len(lines(diff.Text))-1])
	require.NoError(t, logErr)
	require.Equal(t, []string{edited, moved}, commits(revisions))
	require.ErrorIs(t, early, domain.ErrNotFound)
}

func TestDiff_AMergeCommitThatChangedTheRecordIsInNeitherLogSoItIsNeverOffered(t *testing.T) {
	r := newRig(t)
	rec := "decisions/2026-11-27-m.md"
	r.write(t, rec, "a\nb\nc\nd\ne\nf\n")
	base := r.commitEverything(t, "base")
	r.git(t, "checkout", "-q", "-b", "side")
	r.write(t, rec, "a\nB\nc\nd\ne\nf\n")
	side := r.commitEverything(t, "side")
	r.git(t, "checkout", "-q", "main")
	r.write(t, rec, "a\nb\nc\nd\ne\nF\n")
	mainEdit := r.commitEverything(t, "main")
	r.git(t, "merge", "-q", "--no-ff", "--no-commit", "side")
	r.write(t, rec, "a\nB\nc\nd\nEVIL\nF\n")
	merge := r.commitEverything(t, "merge")

	_, mergeErr := r.vault.Diff(t.Context(), rec, merge)
	revisions, err := r.vault.Log(t.Context(), rec, 10)

	require.ErrorIs(t, mergeErr, domain.ErrNotFound)
	require.NoError(t, err)
	require.NotContains(t, commits(revisions), merge)
	require.Subset(t, commits(revisions), []string{base, mainEdit, side}, "the ordinary commits on either side are still there")
	for _, commit := range commits(revisions) {
		_, err := r.vault.Diff(t.Context(), rec, commit)
		require.NoError(t, err, commit)
	}
}

func TestDiff_AGraftThatChangesAParentDoesNotChangeTheDiff(t *testing.T) {
	r := newRig(t)
	rec := "decisions/2026-11-27-g.md"
	r.write(t, rec, "one\n")
	r.commitEverything(t, "c1")
	r.write(t, rec, "two\n")
	r.commitEverything(t, "c2")
	r.write(t, rec, "three\n")
	c3 := r.commitEverything(t, "c3")
	root := strings.TrimSpace(r.git(t, "rev-list", "--max-parents=0", "HEAD"))
	require.NoError(t, os.MkdirAll(filepath.Join(r.dir, ".git", "info"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(r.dir, ".git", "info", "grafts"), []byte(c3+" "+root+"\n"), 0o644))
	require.True(t, strings.HasSuffix(strings.TrimSpace(r.git(t, "rev-parse", c3+"^")), root), "git itself follows the graft")

	diff, err := r.vault.Diff(t.Context(), rec, c3)

	require.NoError(t, err)
	require.Equal(t, []string{"--- a/" + rec, "+++ b/" + rec, "-two", "+three"}, lines(diff.Text))
}

func TestDiff_TheRepositorysOwnDiffSettingsDoNotChangeTheShapeOfTheText(t *testing.T) {
	r := newRig(t)
	rec := "decisions/2026-11-27-c.md"
	r.write(t, rec, "a\nb\n\nd\ne\nf\ng\nh\ni\nj\nk\nl\n\nn\no\n")
	r.commitEverything(t, "base")
	r.write(t, rec, "a\nb\n\nd\ne\nf\ng\nh\ni\nj\nk\nL\n\nn\no\n")
	edit := r.commitEverything(t, "edit")
	want, err := r.vault.Diff(t.Context(), rec, edit)
	require.NoError(t, err)
	for key, value := range map[string]string{
		"diff.noprefix": "true", "diff.mnemonicPrefix": "true", "diff.srcPrefix": "x/", "diff.dstPrefix": "y/", "diff.context": "100", "diff.interHunkContext": "50",
		"diff.suppressBlankEmpty": "true", "diff.relative": "true", "color.diff": "always", "color.ui": "always", "diff.wsErrorHighlight": "all", "core.quotePath": "false", "diff.algorithm": "patience",
	} {
		r.git(t, "config", key, value)
	}

	got, err := r.vault.Diff(t.Context(), rec, edit)

	require.NoError(t, err)
	require.Equal(t, want.Text, got.Text)
	require.Contains(t, got.Text, "diff --git a/"+rec+" b/"+rec)
	require.Contains(t, got.Text, "\n \n", "a blank context line keeps its space")
	require.NotContains(t, got.Text, "\x1b")
	require.Equal(t, 1, strings.Count(got.Text, "@@ -"), "three lines of context, so one hunk")
}

func slowGit(t *testing.T, partial bool) {
	t.Helper()
	real, err := exec.LookPath("git")
	require.NoError(t, err)
	dir := t.TempDir()
	partialLine := ""
	if partial {
		partialLine = "printf 'diff --git a/x b/x\\n--- a/x\\n'\n"
	}
	script := "#!/bin/sh\nfor a in \"$@\"; do\n  if [ \"$a\" = diff ]; then\n" + partialLine + "    exec sleep 30\n  fi\ndone\nexec " + real + " \"$@\"\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "git"), []byte(script), 0o755))
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestDiff_AGitThatRunsOutOfTimeAfterSomeOutputGivesWhatWasReadAsTruncatedAndAfterNoneSaysBusy(t *testing.T) {
	for name, partial := range map[string]bool{"some output": true, "no output": false} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			note := r.writeNote(t, "Slow")
			commit := r.head(t)
			require.NoError(t, r.vault.Close())
			slowGit(t, partial)
			git := gitFor(t)
			git.CallTimeout = 4 * time.Second
			vault := openAt(t, r.dir, git)

			start := time.Now()
			diff, err := vault.Diff(t.Context(), note.ID+".md", commit)

			require.Less(t, time.Since(start), 25*time.Second)
			if partial {
				require.NoError(t, err)
				require.True(t, diff.Truncated)
				require.Equal(t, commit, diff.Commit)
				require.Equal(t, "diff --git a/x b/x\n--- a/x\n", diff.Text)
				return
			}
			require.ErrorIs(t, err, records.ErrBusy)
			require.ErrorIs(t, err, domain.ErrConflict)
		})
	}
}
