package gitrepo_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/gate"
)

func TestListing_ATreeExactlyAtTheLimitIsListedAndOneByteOverIsTooLarge(t *testing.T) {
	f := newFixture(t)
	root, commit := hostileCommit(t, f)
	size := len(gitIn(t, root, "ls-tree", "-r", "-t", "-l", "-z", "--full-tree", commit.String()))

	got, err := f.git.WithChangeLimit(size).Listing(t.Context(), root, commit)
	require.NoError(t, err)
	require.NotEmpty(t, got)

	_, err = f.git.WithChangeLimit(size-1).Listing(t.Context(), root, commit)
	require.ErrorIs(t, err, gate.ErrTreeTooLarge)
}

func TestListing_AFileNameThatIsNotUTF8IsKeyedLikeTheChangeListKeysIt(t *testing.T) {
	f := newFixture(t)
	wt := f.prepare(t)
	blob := hashObject(t, wt.Root, "x\n")
	gitIn(t, wt.Root, "update-index", "--add", "--cacheinfo", "100644,"+blob+",docs/x\xff.md")
	gitIn(t, wt.Root, "commit", "--quiet", "-m", "odd name")
	subject := head(t, f, wt)

	listing, err := f.git.Listing(t.Context(), wt.Root, subject.Commit())
	require.NoError(t, err)
	changes, err := f.git.Changes(t.Context(), wt.Root, wt.Base, subject)
	require.NoError(t, err)

	require.Len(t, changes, 1)
	require.Contains(t, listing, changes[0].Path, "the path a change names is a key of the listing")
	require.Contains(t, changes[0].Path, "�")
	require.NotContains(t, listing, "docs/x\xff.md")
}

func TestListing_ATreeLargerThanTheGeneralOutputLimitIsStillListedUnderItsOwnLimit(t *testing.T) {
	f := newFixture(t)
	wt := f.prepare(t)
	blob := hashObject(t, wt.Root, "x\n")
	var index strings.Builder
	const entries = 70000
	folder := strings.Repeat("d", 200)
	for i := range entries {
		fmt.Fprintf(&index, "100644 %s 0\t%s%02d/f%06d.md\n", blob, folder, i%70, i)
	}
	gitWithInput(t, wt.Root, index.String(), "update-index", "--add", "--index-info")
	tree := gitIn(t, wt.Root, "write-tree")
	commit := mustHash(t, gitIn(t, wt.Root, "commit-tree", tree, "-m", "many files"))

	listing, err := f.git.Listing(t.Context(), wt.Root, commit)

	require.NoError(t, err)
	require.GreaterOrEqual(t, len(listing), entries)
	require.Equal(t, gate.EntryFile, listing[folder+"07/f000007.md"].Kind)
	require.Equal(t, gate.EntryFolder, listing[folder+"07"].Kind)
	var _ domain.GitHash = listing[folder+"07/f000007.md"].ID
}
