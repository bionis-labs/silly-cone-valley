package gitrepo_test

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
)

func summaryOf(t *testing.T, f fixture) goal.RepoSummary {
	t.Helper()
	req := f.request(t)
	base, err := f.git.BaseCommit(t.Context(), req.Repository, req.BaseBranch)
	require.NoError(t, err)
	summary, err := f.git.Summary(t.Context(), req.Repository, base)
	require.NoError(t, err)
	return summary
}

func TestSummary_ListsTwoLevelsSortedWithFoldersMarkedAndReadsTheReadme(t *testing.T) {
	f := newFixture(t)
	write(t, f.source, "src/deep/inner/x.go", "package x\n")
	commitAll(t, f.source, "more")

	summary := summaryOf(t, f)

	require.Equal(t, []string{"README.md", "a_test.go", "project.json", "src/", "src/deep/", "src/gone.go", "src/x.go"}, summary.Tree)
	require.Equal(t, "hello\n", summary.Readme)
}

func TestSummary_ReadsTheCommitItIsGivenNotTheBranchTip(t *testing.T) {
	f := newFixture(t)
	req := f.request(t)
	old, err := f.git.BaseCommit(t.Context(), req.Repository, req.BaseBranch)
	require.NoError(t, err)
	write(t, f.source, "README.md", "changed\n")
	write(t, f.source, "later.txt", "x\n")
	commitAll(t, f.source, "later")

	summary, err := f.git.Summary(t.Context(), req.Repository, old)

	require.NoError(t, err)
	require.Equal(t, "hello\n", summary.Readme)
	require.NotContains(t, summary.Tree, "later.txt")
}

func TestSummary_AtMostTwoHundredEntriesTopLevelFirstAndTheReadmeIsCappedAtFourThousandBytes(t *testing.T) {
	f := newFixture(t)
	for i := range 150 {
		write(t, f.source, fmt.Sprintf("top%03d.txt", i), "x\n")
	}
	for i := range 30 {
		for j := range 5 {
			write(t, f.source, fmt.Sprintf("dir%02d/f%d.txt", i, j), "x\n")
		}
	}
	write(t, f.source, "README.md", strings.Repeat("é", 3000))
	commitAll(t, f.source, "many")

	summary := summaryOf(t, f)

	require.Len(t, summary.Tree, 200)
	require.Contains(t, summary.Tree, "top149.txt", "every top level entry is listed before any second level one")
	require.Contains(t, summary.Tree, "dir00/")
	require.True(t, utf8.ValidString(summary.Readme))
	require.LessOrEqual(t, len(summary.Readme), 4001)
	require.Greater(t, len(summary.Readme), 3900)
	for i := 1; i < len(summary.Tree); i++ {
		require.Less(t, summary.Tree[i-1], summary.Tree[i], "sorted")
	}
}

func TestSummary_AFolderNamedReadmeAndAMissingReadmeGiveNoReadmeText(t *testing.T) {
	f := newFixture(t)
	gitIn(t, f.source, "rm", "--quiet", "README.md")
	write(t, f.source, "README.md/inner.txt", "x\n")
	commitAll(t, f.source, "readme is a folder")

	summary := summaryOf(t, f)

	require.Empty(t, summary.Readme)
	require.Contains(t, summary.Tree, "README.md/")
}

func TestSummary_NamesAreCleanedOfControlCharactersAndLongOnesAreCut(t *testing.T) {
	f := newFixture(t)
	write(t, f.source, "tab\tname.txt", "x\n")
	write(t, f.source, strings.Repeat("n", 200)+".txt", "x\n")
	commitAll(t, f.source, "odd names")

	summary := summaryOf(t, f)

	require.Contains(t, summary.Tree, "tab?name.txt")
	for _, line := range summary.Tree {
		require.LessOrEqual(t, utf8.RuneCountInString(line), 101)
		require.NotContains(t, line, "\t")
	}
}

func TestSummary_AnUnknownCommitIsAnError(t *testing.T) {
	f := newFixture(t)
	req := f.request(t)

	_, err := f.git.Summary(t.Context(), req.Repository, hashOf("deadbeef"))

	require.Error(t, err)
}

func TestSummary_DoesNotWriteAnythingToTheRepository(t *testing.T) {
	f := newFixture(t)
	before := gitIn(t, f.source, "count-objects", "-v") + gitIn(t, f.source, "status", "--porcelain") + gitIn(t, f.source, "for-each-ref")

	summaryOf(t, f)

	after := gitIn(t, f.source, "count-objects", "-v") + gitIn(t, f.source, "status", "--porcelain") + gitIn(t, f.source, "for-each-ref")
	require.Equal(t, before, after)
}

func hashOf(prefix string) domain.GitHash {
	h, err := domain.ParseGitHash(prefix + strings.Repeat("0", 40-len(prefix)))
	if err != nil {
		panic(err)
	}
	return h
}
