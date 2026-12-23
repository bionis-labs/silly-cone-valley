package shares_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/usecases/shares"
)

const shareID = "00000000-0000-4000-9000-000000000001"

var picture = []byte("\x89PNG\r\n\x1a\n")

type disk struct {
	shares.Disk
	files map[string][]byte
	reads *int
	put   *[]shares.Stored
}

func (d disk) Read(_ context.Context, _ []string, path string) ([]byte, error) {
	*d.reads++
	data, ok := d.files[path]
	if !ok {
		return nil, fmt.Errorf("%w: %s does not exist", domain.ErrNotFound, path)
	}
	return data, nil
}

func (d disk) Put(_ context.Context, _ domain.ShareID, files []shares.Stored) error {
	*d.put = append(*d.put, files...)
	return nil
}

type places struct{}

func (places) OriginOf(context.Context, domain.RunID) (domain.AskOrigin, error) {
	return domain.AskOrigin{Persona: "dinesh", In: domain.AskedInTask}, nil
}

func (places) FoldersOf(context.Context, domain.RunID) ([]string, error) { return []string{"/w"}, nil }

type env struct{}

func (env) Now() time.Time { return time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC) }

func (env) NewID() string { return shareID }

func rig() (*shares.Service, *memory.Store, *int, *[]shares.Stored) {
	store, reads, put := memory.NewStore(), new(int), new([]shares.Stored)
	files := map[string][]byte{"plain.txt": []byte("x"), "a/shot.png": append(picture, 1), "b/shot.png": append(picture, 2), "notes.md": []byte("# x")}
	return shares.New(store, disk{files: files, reads: reads, put: put}, places{}, env{}), store, reads, put
}

func TestShare_StoresThePlainFilesAndThenEachPairsBeforeAndAfter(t *testing.T) {
	service, _, _, put := rig()

	text, err := service.Share(t.Context(), "run-1", domain.ShareRequest{Title: "t", Files: []string{"plain.txt"}, Pairs: []domain.SharePairPaths{{Label: "Settings", Before: "a/shot.png", After: "b/shot.png"}}})

	require.NoError(t, err)
	require.Equal(t, "Shared 1 file and 1 before and after pair with the owner.", text)
	require.Equal(t, []shares.Stored{{Name: "1-plain.txt", Data: []byte("x")}, {Name: "2-shot.png", Data: append(picture, 1)}, {Name: "3-shot-2.png", Data: append(picture, 2)}}, *put)
}

func TestShare_RefusesAndWritesNothing(t *testing.T) {
	side := func(before, after string) domain.ShareRequest {
		return domain.ShareRequest{Title: "t", Files: []string{"plain.txt"}, Pairs: []domain.SharePairPaths{{Label: "Settings, dark", Before: before, After: after}}}
	}
	six := domain.ShareRequest{Title: "t"}
	for range 6 {
		six.Pairs = append(six.Pairs, domain.SharePairPaths{Label: "p", Before: "a/shot.png", After: "b/shot.png"})
	}
	cases := map[string]struct {
		in    domain.ShareRequest
		kind  error
		want  string
		reads bool
	}{
		"nothing":       {domain.ShareRequest{Title: "t"}, domain.ErrInvalid, "must have 1 to 10 files, not 0", false},
		"six pairs":     {six, domain.ErrInvalid, "must have 1 to 10 files, not 12", false},
		"no before":     {side("", "b/shot.png"), domain.ErrInvalid, `pairs: "Settings, dark" has no before picture`, true},
		"no after":      {side("a/shot.png", ""), domain.ErrInvalid, `pairs: "Settings, dark" has no after picture`, true},
		"blank after":   {side("a/shot.png", "   "), domain.ErrInvalid, `pairs: "Settings, dark" has no after picture`, true},
		"not a picture": {side("a/shot.png", "notes.md"), domain.ErrInvalid, `pairs: "Settings, dark": the after file notes.md is not`, true},
		"unreadable":    {side("a/shot.png", "gone.png"), domain.ErrNotFound, `pairs: "Settings, dark": not found: gone.png does not exist`, true},
	}
	for name, c := range cases {
		service, store, reads, put := rig()

		_, err := service.Share(t.Context(), "run-1", c.in)

		require.ErrorIs(t, err, c.kind, name)
		require.Contains(t, err.Error(), c.want, name)
		require.Equal(t, c.reads, *reads > 0, name)
		require.Empty(t, *put, name)
		listed, err := store.Shares(t.Context(), shares.Filter{})
		require.NoError(t, err)
		require.Empty(t, listed.Shares, name)
	}
}
