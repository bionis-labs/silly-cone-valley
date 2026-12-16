package gitrepo_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/gitrepo"
	"github.com/bionis-labs/silly-cone-valley/usecases/gate"
)

var _ gate.Tree = (*gitrepo.Git)(nil)

func hostileCommit(t *testing.T, f fixture) (string, domain.GitHash) {
	t.Helper()
	wt := f.prepare(t)
	outside := t.TempDir()
	secret := filepath.Join(outside, "secret.md")
	require.NoError(t, os.WriteFile(secret, []byte("OUTSIDE SECRET\n"), 0o644))
	write(t, wt.Root, "docs/real.md", "# Real\n")
	write(t, wt.Root, "docs/run.md", "#!/bin/sh\n")
	require.NoError(t, os.Chmod(filepath.Join(wt.Root, "docs", "run.md"), 0o755))
	write(t, wt.Root, "docs/big.md", strings.Repeat("a", 2<<20))
	write(t, wt.Root, "docs/empty.md", "")
	write(t, wt.Root, "docs/image.png", onePixelPNG)
	write(t, wt.Root, "weird name.md", "spaces\n")
	write(t, wt.Root, ":colon.md", "magic\n")
	write(t, wt.Root, "glob[1].md", "star\n")
	write(t, wt.Root, "line\nbreak.md", "newline\n")
	require.NoError(t, os.Symlink(secret, filepath.Join(wt.Root, "docs", "link.md")))
	require.NoError(t, os.Symlink("docs", filepath.Join(wt.Root, "linkdir")))
	require.NoError(t, os.Symlink("../README.md", filepath.Join(wt.Root, "docs", "rel.md")))
	gitIn(t, wt.Root, "add", "-A")
	gitIn(t, wt.Root, "update-index", "--add", "--cacheinfo", "160000,"+strings.Repeat("9a", 20)+",docs/sub.md")
	gitIn(t, wt.Root, "commit", "--quiet", "-m", "hostile")
	return wt.Root, head(t, f, wt).Commit()
}

func TestListing_EveryKindOfEntryIsToldApartWithItsSizeAndFolders(t *testing.T) {
	f := newFixture(t)
	root, commit := hostileCommit(t, f)

	got, err := f.git.Listing(t.Context(), root, commit)

	require.NoError(t, err)
	kinds := map[string]gate.EntryKind{
		"docs": gate.EntryFolder, "docs/real.md": gate.EntryFile, "docs/run.md": gate.EntryFile, "docs/big.md": gate.EntryFile, "docs/empty.md": gate.EntryFile,
		"docs/link.md": gate.EntrySymlink, "docs/rel.md": gate.EntrySymlink, "linkdir": gate.EntrySymlink, "docs/sub.md": gate.EntrySubmodule,
		"README.md": gate.EntryFile, "src": gate.EntryFolder, "src/x.go": gate.EntryFile,
	}
	for path, want := range kinds {
		require.Equal(t, want, got[path].Kind, path)
	}
	require.EqualValues(t, 7, got["docs/real.md"].Size)
	require.EqualValues(t, 2<<20, got["docs/big.md"].Size)
	require.EqualValues(t, 0, got["docs/empty.md"].Size)
	require.EqualValues(t, len(onePixelPNG), got["docs/image.png"].Size)
}

func TestListing_AFolderBehindASymlinkIsNotThereSoNoLinkIsFollowed(t *testing.T) {
	f := newFixture(t)
	root, commit := hostileCommit(t, f)

	got, err := f.git.Listing(t.Context(), root, commit)

	require.NoError(t, err)
	require.NotContains(t, got, "linkdir/real.md")
	require.NotContains(t, got, "docs/link.md/x")
}

func TestListing_NamesWithSpacesAColonGlobCharactersAndALineBreakAreKeptAsTheyAre(t *testing.T) {
	f := newFixture(t)
	root, commit := hostileCommit(t, f)

	got, err := f.git.Listing(t.Context(), root, commit)

	require.NoError(t, err)
	for _, path := range []string{"weird name.md", ":colon.md", "glob[1].md", "line\nbreak.md"} {
		require.Contains(t, got, path)
	}
	require.NotContains(t, got, "glob[0-9].md")
}

func TestListing_NeverReadsTheWorkingTreeEvenWhenItDiffersFromTheCommit(t *testing.T) {
	f := newFixture(t)
	root, commit := hostileCommit(t, f)
	require.NoError(t, os.WriteFile(filepath.Join(root, "docs", "real.md"), []byte("CHANGED IN THE CHECKOUT, AND LONGER\n"), 0o644))
	require.NoError(t, os.Remove(filepath.Join(root, "docs", "run.md")))
	write(t, root, "docs/untracked.md", "x")

	got, err := f.git.Listing(t.Context(), root, commit)

	require.NoError(t, err)
	require.EqualValues(t, 7, got["docs/real.md"].Size)
	require.Contains(t, got, "docs/run.md")
	require.NotContains(t, got, "docs/untracked.md")
}

func TestListing_ACommitWithoutFilesListsNothingAndAMissingCommitIsAnError(t *testing.T) {
	f := newFixture(t)
	root, _ := hostileCommit(t, f)
	empty := mustHash(t, gitIn(t, root, "commit-tree", "4b825dc642cb6eb9a060e54bf8d69288fbee4904", "-m", "empty"))

	got, err := f.git.Listing(t.Context(), root, empty)
	require.NoError(t, err)
	require.Empty(t, got)

	_, err = f.git.Listing(t.Context(), root, mustHash(t, strings.Repeat("ab", 20)))
	require.Error(t, err)
}

func TestListing_ATreeThatDoesNotFitTheLimitIsTooLargeAndNeverASilentCut(t *testing.T) {
	f := newFixture(t)
	root, commit := hostileCommit(t, f)

	_, err := f.git.WithChangeLimit(200).Listing(t.Context(), root, commit)

	require.ErrorIs(t, err, gate.ErrTreeTooLarge)
}

func TestContents_ReturnsTheBytesOfEachFileInOrderWhateverTheyHold(t *testing.T) {
	f := newFixture(t)
	root, commit := hostileCommit(t, f)
	listing, err := f.git.Listing(t.Context(), root, commit)
	require.NoError(t, err)
	want := []string{"docs/real.md", "docs/empty.md", "docs/image.png", "weird name.md", "docs/big.md", "line\nbreak.md"}
	entries := make([]gate.Entry, len(want))
	for i, path := range want {
		entries[i] = listing[path]
	}

	got, err := f.git.Contents(t.Context(), root, entries)

	require.NoError(t, err)
	require.Len(t, got, len(want))
	require.Equal(t, "# Real\n", string(got[0]))
	require.Empty(t, got[1])
	require.Equal(t, onePixelPNG, string(got[2]))
	require.Equal(t, "spaces\n", string(got[3]))
	require.Len(t, got[4], 2<<20)
	require.Equal(t, "newline\n", string(got[5]))
}

func TestContents_ReadsTheCommitNotTheCheckoutAndNothingThroughASymlink(t *testing.T) {
	f := newFixture(t)
	root, commit := hostileCommit(t, f)
	listing, err := f.git.Listing(t.Context(), root, commit)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(root, "docs", "real.md"), []byte("CHANGED\n"), 0o644))

	got, err := f.git.Contents(t.Context(), root, []gate.Entry{listing["docs/real.md"]})

	require.NoError(t, err)
	require.Equal(t, "# Real\n", string(got[0]))
	for _, path := range []string{"docs/link.md", "docs/rel.md", "linkdir", "docs/sub.md", "docs"} {
		_, err := f.git.Contents(t.Context(), root, []gate.Entry{listing[path]})
		require.ErrorIs(t, err, domain.ErrInvalid, path)
	}
}

func TestContents_NoFilesAskedForIsNoGitProcessAndAWrongSizeOrIdIsAnError(t *testing.T) {
	f := newFixture(t)
	root, commit := hostileCommit(t, f)
	listing, err := f.git.Listing(t.Context(), root, commit)
	require.NoError(t, err)

	none, err := f.git.Contents(t.Context(), root, nil)
	require.NoError(t, err)
	require.Empty(t, none)

	for _, delta := range []int64{1, -1} {
		wrongSize := listing["docs/real.md"]
		wrongSize.Size += delta
		_, err = f.git.Contents(t.Context(), root, []gate.Entry{wrongSize})
		require.Error(t, err, "a size that is %d off", delta)
	}
	missing := gate.Entry{Kind: gate.EntryFile, Size: 3, ID: mustHash(t, strings.Repeat("ab", 20))}
	_, err = f.git.Contents(t.Context(), root, []gate.Entry{missing})
	require.Error(t, err)
}
