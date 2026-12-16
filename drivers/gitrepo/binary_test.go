package gitrepo_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const onePixelPNG = "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89\x00\x00\x00\rIDATx\x9cc\xf8\x0f\x00\x00\x01\x01\x00\x05\x18\xd8N\x00\x00\x00\x00IEND\xaeB`\x82"

func TestChanges_ABinaryFileIsListedWithNoLineCountsWhetherAddedModifiedOrDeleted(t *testing.T) {
	f := newFixture(t)
	wt := f.prepare(t)
	write(t, wt.Root, "img/old.png", onePixelPNG)
	commitAll(t, wt.Root, "seed")
	seeded, err := f.git.Head(t.Context(), wt.Root, f.branch(t))
	require.NoError(t, err)
	write(t, wt.Root, "img/new.png", onePixelPNG)
	write(t, wt.Root, "img/huge.png", strings.Repeat("\x00\xff", 3<<20))
	write(t, wt.Root, "notes.md", "text\x00with a nul\n")
	require.NoError(t, os.Remove(filepath.Join(wt.Root, "img", "old.png")))
	commitAll(t, wt.Root, "binary work")
	head, err := f.git.Head(t.Context(), wt.Root, f.branch(t))
	require.NoError(t, err)

	got, err := f.git.Changes(t.Context(), wt.Root, seeded.Commit(), head)

	require.NoError(t, err)
	byPath := map[string]domain.FileChange{}
	for _, c := range got {
		byPath[c.Path] = c
	}
	require.Len(t, byPath, 4)
	require.Equal(t, domain.ChangeAdded, byPath["img/new.png"].Kind)
	require.Equal(t, domain.ChangeAdded, byPath["img/huge.png"].Kind)
	require.Equal(t, domain.ChangeAdded, byPath["notes.md"].Kind)
	require.Equal(t, domain.ChangeDeleted, byPath["img/old.png"].Kind)
	for path, change := range byPath {
		require.Zero(t, change.LinesAdded, path)
		require.Zero(t, change.LinesGone, path)
		require.True(t, change.Binary, path)
	}
}

func guardOf(t *testing.T) domain.GuardSpec {
	t.Helper()
	repository, err := domain.ParseRepository("/data/repo")
	require.NoError(t, err)
	branch, err := domain.ParseBranch("main")
	require.NoError(t, err)
	root := domain.NewRepositoryRoot(domain.RootIDOf(repository), repository, branch)
	return domain.ProfileFor(domain.KindCode, []domain.Root{root}, domain.ReviewChoice{}).Gates()[0].Guard()
}

func TestChanges_AProtectedTextFileMadeBinaryIsGuttedAndABinaryUpdateOfAnUnprotectedFileIsNot(t *testing.T) {
	f := newFixture(t)
	wt := f.prepare(t)
	write(t, wt.Root, "assets/logo.png", onePixelPNG)
	commitAll(t, wt.Root, "seed a protected image")
	seeded, err := f.git.Head(t.Context(), wt.Root, f.branch(t))
	require.NoError(t, err)
	write(t, wt.Root, "a_test.go", "x\x00\n")
	write(t, wt.Root, "src/x.go", "x\x00\n")
	write(t, wt.Root, "assets/logo.png", strings.Replace(onePixelPNG, "IEND", "IEN2", 1)+"\n\n")
	commitAll(t, wt.Root, "binary changes")
	head, err := f.git.Head(t.Context(), wt.Root, f.branch(t))
	require.NoError(t, err)

	changes, err := f.git.Changes(t.Context(), wt.Root, seeded.Commit(), head)

	require.NoError(t, err)
	byPath := map[string]domain.FileChange{}
	for _, c := range changes {
		byPath[c.Path] = c
	}
	require.True(t, byPath["a_test.go"].Binary)
	require.Equal(t, 10, byPath["a_test.go"].LinesBefore)
	require.Zero(t, byPath["assets/logo.png"].LinesBefore, "a binary file has no lines, whatever newline bytes it holds")
	onlyTests := domain.CheckDiff(guardOf(t), nil, "", changes)
	require.Len(t, onlyTests, 1)
	require.Equal(t, domain.GuardGutted, onlyTests[0].Rule, "the test file turned into binary content is a gutted protected file")
	require.Empty(t, domain.CheckDiff(guardOf(t), nil, "", []domain.FileChange{byPath["assets/logo.png"], byPath["src/x.go"]}), "making an unprotected file binary is fine")
}
