package shares_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/drivers/sharefs"
	"github.com/bionis-labs/silly-cone-valley/usecases/shares"
)

const shareID = "00000000-0000-4000-9000-000000000001"

var picture = []byte("\x89PNG\r\n\x1a\n")

type disk struct {
	shares.Disk
	files map[string][]byte
	reads int
	open  int
	put   map[string]string
}

type body struct {
	*bytes.Reader
	open *int
}

func (b body) Close() error {
	*b.open--
	return nil
}

func (d *disk) OpenIn(_ context.Context, _ []string, path string) (io.ReadSeekCloser, error) {
	d.reads++
	data, ok := d.files[path]
	if !ok {
		return nil, fmt.Errorf("%w: %s does not exist", domain.ErrNotFound, path)
	}
	d.open++
	return body{bytes.NewReader(data), &d.open}, nil
}

func (d *disk) Put(_ context.Context, _ domain.ShareID, files []shares.Stored) error {
	for _, f := range files {
		if _, err := f.Body.Seek(0, io.SeekStart); err != nil {
			return err
		}
		data, err := io.ReadAll(f.Body)
		if err != nil {
			return err
		}
		d.put[f.File.StoredName()] = string(data)
	}
	return nil
}

type places struct{}

func (places) OriginOf(context.Context, domain.RunID) (domain.AskOrigin, error) {
	return domain.AskOrigin{Persona: "dinesh", In: domain.AskedInTask}, nil
}

func (places) FoldersOf(context.Context, domain.RunID) ([]string, error) { return []string{"/w"}, nil }

type homePlaces struct {
	places
	home string
}

func (p homePlaces) FoldersOf(context.Context, domain.RunID) ([]string, error) {
	return []string{p.home}, nil
}

type env struct{}

func (env) Now() time.Time { return time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC) }

func (env) NewID() string { return shareID }

func rig() (*shares.Service, *memory.Store, *disk) {
	store := memory.NewStore()
	files := map[string][]byte{"plain.txt": []byte("x"), "a/shot.png": append(picture, 1), "b/shot.png": append(picture, 2), "notes.md": []byte("# x")}
	kept := &disk{files: files, put: map[string]string{}}
	return shares.New(store, kept, places{}, env{}), store, kept
}

func TestShare_StoresThePlainFilesAndThenEachPairsBeforeAndAfter(t *testing.T) {
	service, _, kept := rig()

	text, err := service.Share(t.Context(), "run-1", domain.ShareRequest{Title: "t", Files: []string{"plain.txt"}, Pairs: []domain.SharePairPaths{{Label: "Settings", Before: "a/shot.png", After: "b/shot.png"}}})

	require.NoError(t, err)
	require.Equal(t, "Shared 1 file and 1 before and after pair with the owner.", text)
	require.Equal(t, map[string]string{"1-plain.txt": "x", "2-shot.png": string(picture) + "\x01", "3-shot-2.png": string(picture) + "\x02"}, kept.put)
	require.Zero(t, kept.open)
}

func TestShare_RefusesAndWritesNothing(t *testing.T) {
	side := func(before, after string) domain.ShareRequest {
		return domain.ShareRequest{Title: "t", Files: []string{"plain.txt"}, Pairs: []domain.SharePairPaths{{Label: "Settings, dark", Before: before, After: after}}}
	}
	many := domain.ShareRequest{Title: "t"}
	for range 26 {
		many.Pairs = append(many.Pairs, domain.SharePairPaths{Label: "p", Before: "a/shot.png", After: "b/shot.png"})
	}
	cases := map[string]struct {
		in    domain.ShareRequest
		kind  error
		want  string
		reads bool
	}{
		"nothing":        {domain.ShareRequest{Title: "t"}, domain.ErrInvalid, "must have 1 to 50 files, not 0", false},
		"too many pairs": {many, domain.ErrInvalid, "must have 1 to 50 files, not 52", false},
		"no before":      {side("", "b/shot.png"), domain.ErrInvalid, `pairs: "Settings, dark" has no before picture`, true},
		"no after":       {side("a/shot.png", ""), domain.ErrInvalid, `pairs: "Settings, dark" has no after picture`, true},
		"blank after":    {side("a/shot.png", "   "), domain.ErrInvalid, `pairs: "Settings, dark" has no after picture`, true},
		"not a picture":  {side("a/shot.png", "notes.md"), domain.ErrInvalid, `pairs: "Settings, dark": the after file notes.md is not`, true},
		"unreadable":     {side("a/shot.png", "gone.png"), domain.ErrNotFound, `pairs: "Settings, dark": not found: gone.png does not exist`, true},
	}
	for name, c := range cases {
		service, store, kept := rig()

		_, err := service.Share(t.Context(), "run-1", c.in)

		require.ErrorIs(t, err, c.kind, name)
		require.Contains(t, err.Error(), c.want, name)
		require.Equal(t, c.reads, kept.reads > 0, name)
		require.Zero(t, kept.open, name)
		require.Empty(t, kept.put, name)
		listed, err := store.Shares(t.Context(), shares.Filter{})
		require.NoError(t, err)
		require.Empty(t, listed.Shares, name)
	}
}

func TestReference_ServesAPictureFromItsStartAndClosesAnythingElse(t *testing.T) {
	service, _, kept := rig()

	shown, err := service.Reference(t.Context(), "run-1", "a/shot.png")
	require.NoError(t, err)
	data, err := io.ReadAll(shown.Body)
	require.NoError(t, err)
	require.NoError(t, shown.Body.Close())
	require.Equal(t, "image/png", shown.Media)
	require.Equal(t, string(picture)+"\x01", string(data))

	_, err = service.Reference(t.Context(), "run-1", "notes.md")
	require.ErrorIs(t, err, domain.ErrNotFound)
	require.Zero(t, kept.open)
}

func TestShare_ALargeFileIsCopiedWithoutHoldingItInMemory(t *testing.T) {
	const size = 64 << 20
	home, kept := t.TempDir(), t.TempDir()
	path := filepath.Join(home, "movie.bin")
	require.NoError(t, os.WriteFile(path, nil, 0o644))
	require.NoError(t, os.Truncate(path, size))
	service := shares.New(memory.NewStore(), struct {
		*sharefs.Store
		sharefs.Folders
	}{sharefs.New(kept), sharefs.Folders{}}, homePlaces{home: home}, env{})
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)

	_, err := service.Share(t.Context(), "run-1", domain.ShareRequest{Title: "t", Files: []string{"movie.bin"}})

	runtime.ReadMemStats(&after)
	require.NoError(t, err)
	require.Less(t, after.TotalAlloc-before.TotalAlloc, uint64(4<<20))
	info, err := os.Stat(filepath.Join(kept, shareID, "1-movie.bin"))
	require.NoError(t, err)
	require.Equal(t, int64(size), info.Size())
}
