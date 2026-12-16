package gitrepo_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/usecases/city"
)

func TestTracked_ListsTrackedFilesWithSizeAndChurnAndSkipsVendoredFolders(t *testing.T) {
	f := newFixture(t)
	write(t, f.source, "app/main.go", lines(10, "a"))
	write(t, f.source, "node_modules/lib/index.js", "x")
	write(t, f.source, ".hidden/secret.txt", "x")
	gitIn(t, f.source, "add", "-f", "-A")
	gitIn(t, f.source, "commit", "--quiet", "-m", "more")
	write(t, f.source, "app/main.go", lines(10, "a")+lines(5, "b"))
	commitAll(t, f.source, "again")

	scan, err := f.git.Tracked(t.Context(), f.source, 90*24*time.Hour, city.MaxFiles)

	require.NoError(t, err)
	byPath := map[string]city.File{}
	for _, file := range scan.Files {
		byPath[file.Path] = file
	}
	require.Contains(t, byPath, "app/main.go")
	require.Equal(t, 15, byPath["app/main.go"].Churn)
	require.Positive(t, byPath["app/main.go"].Size)
	require.NotContains(t, byPath, "node_modules/lib/index.js")
	require.NotContains(t, byPath, ".hidden/secret.txt")
	require.False(t, scan.Truncated)
}

func TestTracked_CutsAtTheLimitAndSaysSo(t *testing.T) {
	f := newFixture(t)
	for _, name := range []string{"a.txt", "b.txt", "c.txt"} {
		write(t, f.source, name, "x")
	}
	commitAll(t, f.source, "three")

	scan, err := f.git.Tracked(t.Context(), f.source, time.Hour, 2)

	require.NoError(t, err)
	require.Len(t, scan.Files, 2)
	require.True(t, scan.Truncated)
}
