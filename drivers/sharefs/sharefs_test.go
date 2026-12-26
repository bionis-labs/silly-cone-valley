package sharefs_test

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/sharefs"
	"github.com/bionis-labs/silly-cone-valley/usecases/shares"
)

const id = domain.ShareID("00000000-0000-4000-9000-000000000001")

func storedText(t *testing.T, text string) shares.Stored {
	t.Helper()
	content, err := domain.ReadShareContent(strings.NewReader(text))
	require.NoError(t, err)
	file := domain.ParseShareFile("a.txt", content)
	file.N = 1
	return shares.Stored{File: file, Body: strings.NewReader(text)}
}

func TestStore_AFileThatChangedSinceItWasReadIsRefusedAndLeavesNothing(t *testing.T) {
	for name, now := range map[string]string{"shorter": "hel", "rewritten": "jello"} {
		dir := t.TempDir()
		file := storedText(t, "hello")
		file.Body = strings.NewReader(now)

		err := sharefs.New(dir).Put(t.Context(), id, []shares.Stored{file})

		require.ErrorIs(t, err, domain.ErrInvalid, name)
		require.ErrorContains(t, err, "a.txt changed while it was shared", name)
		entries, err := os.ReadDir(dir)
		require.NoError(t, err)
		require.Empty(t, entries, name)
	}
}

func TestStore_AFileThatGrewIsKeptAsItWasRead(t *testing.T) {
	store := sharefs.New(t.TempDir())
	file := storedText(t, "hello")
	file.Body = strings.NewReader("hello again")

	require.NoError(t, store.Put(t.Context(), id, []shares.Stored{file}))

	body, err := store.Open(t.Context(), id, "1-a.txt")
	require.NoError(t, err)
	defer body.Close()
	data, err := io.ReadAll(body)
	require.NoError(t, err)
	require.Equal(t, "hello", string(data))
}

func TestStore_PutsReadOnlyFilesAndOpensThemAndRemovesThem(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "shared")
	store := sharefs.New(dir)

	require.NoError(t, store.Put(t.Context(), id, []shares.Stored{storedText(t, "hello")}))

	info, err := os.Stat(filepath.Join(dir, id.String(), "1-a.txt"))
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o444), info.Mode().Perm())
	body, err := store.Open(t.Context(), id, "1-a.txt")
	require.NoError(t, err)
	data, err := io.ReadAll(body)
	require.NoError(t, err)
	require.NoError(t, body.Close())
	require.Equal(t, "hello", string(data))
	_, err = store.Open(t.Context(), id, "../x")
	require.ErrorIs(t, err, domain.ErrNotFound)
	_, err = store.Open(t.Context(), id, "2-b.txt")
	require.ErrorIs(t, err, domain.ErrNotFound)

	require.NoError(t, store.Remove(t.Context(), id))
	require.NoError(t, store.Remove(t.Context(), id))
	_, err = os.Stat(filepath.Join(dir, id.String()))
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestStore_ASecondPutOfOneShareIsRefusedAndLeavesTheFirst(t *testing.T) {
	store := sharefs.New(filepath.Join(t.TempDir(), "shared"))
	require.NoError(t, store.Put(t.Context(), id, []shares.Stored{storedText(t, "one")}))

	require.Error(t, store.Put(t.Context(), id, []shares.Stored{storedText(t, "two")}))

	body, err := store.Open(t.Context(), id, "1-a.txt")
	require.NoError(t, err)
	data, _ := io.ReadAll(body)
	require.NoError(t, body.Close())
	require.Equal(t, "one", string(data))
}

func TestFolders_ReadsPlainFilesInsideTheRunsFoldersOnly(t *testing.T) {
	home, extra, outside := t.TempDir(), t.TempDir(), t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(home, "out"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(home, "out", "a.txt"), []byte("A"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(extra, "b.txt"), []byte("B"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("S"), 0o644))
	require.NoError(t, os.Symlink(outside, filepath.Join(home, "linked")))
	require.NoError(t, os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(home, "secret-link.txt")))
	require.NoError(t, os.Symlink(filepath.Join(home, "out", "a.txt"), filepath.Join(home, "inner-link.txt")))
	folders := []string{home, extra}
	read := func(ctx context.Context, folders []string, path string) (string, error) {
		body, err := sharefs.Folders{}.OpenIn(ctx, folders, path)
		if err != nil {
			return "", err
		}
		defer body.Close()
		data, err := io.ReadAll(body)
		return string(data), err
	}

	got, err := read(t.Context(), folders, "out/a.txt")
	require.NoError(t, err)
	require.Equal(t, "A", got)
	got, err = read(t.Context(), folders, filepath.Join(extra, "b.txt"))
	require.NoError(t, err)
	require.Equal(t, "B", got)

	for name, path := range map[string]string{
		"outside, absolute":      filepath.Join(outside, "secret.txt"),
		"dot dot":                "../" + filepath.Base(outside) + "/secret.txt",
		"a link to a folder":     "linked/secret.txt",
		"a link to a file":       "secret-link.txt",
		"a link inside the root": "inner-link.txt",
		"a folder":               "out",
		"the folder itself":      ".",
		"empty":                  "",
	} {
		_, err := read(t.Context(), folders, path)
		require.ErrorIs(t, err, domain.ErrInvalid, name)
	}
	_, err = read(t.Context(), folders, "missing.txt")
	require.ErrorIs(t, err, domain.ErrNotFound)
	_, err = read(t.Context(), nil, "a")
	require.ErrorIs(t, err, domain.ErrNotFound)
}

func TestFolders_RefusesAFileOverTheLimitWithItsSize(t *testing.T) {
	home := t.TempDir()
	file, err := os.Create(filepath.Join(home, "big.bin"))
	require.NoError(t, err)
	require.NoError(t, file.Truncate(domain.MaxShareBytes+1))
	require.NoError(t, file.Close())

	_, err = sharefs.Folders{}.OpenIn(t.Context(), []string{home}, "big.bin")

	require.ErrorIs(t, err, domain.ErrInvalid)
	require.Contains(t, err.Error(), "at most 512.0 MiB")
}

type failingReader struct{ sent bool }

func (r *failingReader) Read(p []byte) (int, error) {
	if r.sent {
		return 0, io.ErrUnexpectedEOF
	}
	r.sent = true
	return copy(p, "partial"), nil
}

func saveText(t *testing.T, d sharefs.Downloads, name, text string) string {
	t.Helper()
	saved, err := d.Save(t.Context(), name, strings.NewReader(text))
	require.NoError(t, err)
	return saved
}

func TestDownloads_SavesTheBytesAsAPlainReadableFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Downloads")

	saved := saveText(t, sharefs.Downloads{Dir: dir}, "shot.png", "pixels")

	require.Equal(t, "shot.png", saved)
	data, err := os.ReadFile(filepath.Join(dir, "shot.png"))
	require.NoError(t, err)
	require.Equal(t, "pixels", string(data))
	info, err := os.Stat(filepath.Join(dir, "shot.png"))
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o644), info.Mode().Perm())
}

func TestDownloads_NeverOverwritesAndNumbersTheNewcomer(t *testing.T) {
	dir := t.TempDir()
	d := sharefs.Downloads{Dir: dir}

	require.Equal(t, "shot.png", saveText(t, d, "shot.png", "one"))
	require.Equal(t, "shot (1).png", saveText(t, d, "shot.png", "two"))
	require.Equal(t, "shot (2).png", saveText(t, d, "shot.png", "three"))
	require.Equal(t, "notes", saveText(t, d, "notes", "x"))
	require.Equal(t, "notes (1)", saveText(t, d, "notes", "y"))
	require.Equal(t, ".env", saveText(t, d, ".env", "a"))
	require.Equal(t, ".env (1)", saveText(t, d, ".env", "b"))

	first, err := os.ReadFile(filepath.Join(dir, "shot.png"))
	require.NoError(t, err)
	require.Equal(t, "one", string(first))
	third, err := os.ReadFile(filepath.Join(dir, "shot (2).png"))
	require.NoError(t, err)
	require.Equal(t, "three", string(third))
}

func TestDownloads_ANameWithPathPartsSavesOnlyTheBaseName(t *testing.T) {
	dir := t.TempDir()
	d := sharefs.Downloads{Dir: dir}

	require.Equal(t, "shot.png", saveText(t, d, "out/deep/shot.png", "a"))
	require.Equal(t, "evil.txt", saveText(t, d, "../../evil.txt", "b"))

	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, entries, 2)
	for _, bad := range []string{"", ".", "..", "/"} {
		_, err := d.Save(t.Context(), bad, strings.NewReader("x"))
		require.Error(t, err, bad)
	}
}

func TestDownloads_AFailedCopyLeavesNoPartialFile(t *testing.T) {
	dir := t.TempDir()

	_, err := sharefs.Downloads{Dir: dir}.Save(t.Context(), "big.bin", &failingReader{})

	require.ErrorIs(t, err, io.ErrUnexpectedEOF)
	entries, readErr := os.ReadDir(dir)
	require.NoError(t, readErr)
	require.Empty(t, entries)
}
