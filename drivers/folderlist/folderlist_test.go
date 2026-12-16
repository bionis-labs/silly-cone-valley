package folderlist_test

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"testing/fstest"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/folderlist"
)

func write(t testing.TB, folder, name, text string) {
	t.Helper()
	path := filepath.Join(folder, filepath.FromSlash(name))
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(text), 0o644))
}

func folderOf(t testing.TB) domain.Repository {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	folder, err := domain.ParseRepository(dir)
	require.NoError(t, err)
	return folder
}

func TestWalk_TheDifferenceAfterAScriptedEditNamesExactlyTheFilesThatChanged(t *testing.T) {
	folder := folderOf(t)
	for _, name := range []string{"plan.md", "notes/a.md", "notes/b.md", "run.sh", "keep/same.txt"} {
		write(t, folder.String(), name, "first")
	}
	write(t, folder.String(), ".scv/shared/cache.bin", "shared")
	write(t, folder.String(), "vendor/lib/.git/HEAD", "ref")
	before, err := folderlist.Walk(t.Context(), folder)
	require.NoError(t, err)
	old := time.Now().Add(-time.Hour)
	require.NoError(t, os.Chtimes(filepath.Join(folder.String(), "plan.md"), old, old))
	before, err = folderlist.Walk(t.Context(), folder)
	require.NoError(t, err)

	write(t, folder.String(), "plan.md", "second")
	require.NoError(t, os.Remove(filepath.Join(folder.String(), "notes", "b.md")))
	write(t, folder.String(), "notes/c.md", "new")
	require.NoError(t, os.Chmod(filepath.Join(folder.String(), "run.sh"), 0o755))
	require.NoError(t, os.Symlink("plan.md", filepath.Join(folder.String(), "latest")))
	write(t, folder.String(), ".scv/backup/t1/notes/b.md", "first")
	write(t, folder.String(), "vendor/lib/.git/HEAD", "moved")
	after, err := folderlist.Walk(t.Context(), folder)
	require.NoError(t, err)

	require.Equal(t, domain.FolderChanges{Added: []string{"latest", "notes/c.md"}, Changed: []string{"plan.md", "run.sh"}, Removed: []string{"notes/b.md"}}, before.Diff(after))
	require.Equal(t, 6, after.Len(), "the .scv area and a .git folder are not listed")
}

func TestWalk_SkipsTheEngineAreaAtEveryDepth(t *testing.T) {
	folder := folderOf(t)
	write(t, folder.String(), "plan.md", "first")
	write(t, folder.String(), "apps/web/.scv/worktrees/t1/main.go", "a worktree of a repository inside the folder")
	write(t, folder.String(), "apps/web/.scv/shared/node_modules/x/index.js", "shared")

	manifest, err := folderlist.Walk(t.Context(), folder)

	require.NoError(t, err)
	require.Equal(t, 1, manifest.Len())
	require.Equal(t, "plan.md", manifest.Entries()[0].Path)
}

func TestWalk_RefusesANameThatIsNotUTF8WithASentenceNamingTheFolder(t *testing.T) {
	files := fstest.MapFS{"plan.md": {Data: []byte("x")}, "notes/r\xe9sum\xe9.md": {Data: []byte("y")}}

	_, err := folderlist.WalkIn(t.Context(), files, "/home/me/notes")

	require.ErrorIs(t, err, domain.ErrInvalid)
	require.EqualError(t, err, `invalid: /home/me/notes holds a name that is not valid UTF-8 text, "notes/r\xe9sum\xe9.md". The engine keeps the list of a folder root's files as text, so rename it or move it out of the folder`)
}

func TestLists_KeepAManifestReadItBackAndPruneTheTasksThatAreOver(t *testing.T) {
	folder := folderOf(t)
	write(t, folder.String(), "a.md", "x")
	manifest, err := folderlist.Walk(t.Context(), folder)
	require.NoError(t, err)
	lists := folderlist.New(filepath.Join(t.TempDir(), "folder-lists"))
	open, done := domain.TaskID("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a01"), domain.TaskID("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a02")

	require.NoError(t, lists.Keep(open, "notes", manifest))
	require.NoError(t, lists.Keep(done, "notes", manifest))
	got, err := lists.Kept(open, "notes")
	require.NoError(t, err)
	require.Equal(t, manifest, got)
	require.NoError(t, lists.Prune(func(id domain.TaskID) bool { return id == open }))

	_, err = lists.Kept(done, "notes")
	require.Error(t, err)
	_, err = lists.Kept(open, "notes")
	require.NoError(t, err)
}

func TestWalk_AHundredThousandFiles(t *testing.T) {
	if testing.Short() {
		t.Skip("writes 100 000 files")
	}
	folder := folderOf(t)
	for d := range 100 {
		dir := filepath.Join(folder.String(), fmt.Sprintf("d%03d", d))
		require.NoError(t, os.MkdirAll(dir, 0o755))
		for f := range 1000 {
			require.NoError(t, os.WriteFile(filepath.Join(dir, fmt.Sprintf("f%04d.txt", f)), nil, 0o644))
		}
	}
	runtime.GC()
	var start runtime.MemStats
	runtime.ReadMemStats(&start)
	began := time.Now()

	manifest, err := folderlist.Walk(t.Context(), folder)

	took := time.Since(began)
	var end runtime.MemStats
	runtime.ReadMemStats(&end)
	require.NoError(t, err)
	require.Equal(t, 100_000, manifest.Len())
	diffBegan := time.Now()
	require.True(t, manifest.Diff(manifest).IsZero())
	diffTook := time.Since(diffBegan)
	lists := folderlist.New(filepath.Join(t.TempDir(), "folder-lists"))
	keepBegan := time.Now()
	require.NoError(t, lists.Keep("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a01", "big", manifest))
	kept, err := lists.Kept("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a01", "big")
	require.NoError(t, err)
	require.Equal(t, manifest.Len(), kept.Len())
	t.Logf("walked 100000 files in %s, allocated %.1f MiB, heap in use %.1f MiB after; compared two lists in %s; wrote and read the list back in %s", took, float64(end.TotalAlloc-start.TotalAlloc)/(1<<20), float64(end.HeapInuse)/(1<<20), diffTook, time.Since(keepBegan))
}
