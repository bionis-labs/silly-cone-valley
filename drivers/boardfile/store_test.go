package boardfile

import (
	"bytes"
	"encoding/json/v2"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

var testDay = time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)

type rig struct {
	dir   string
	path  string
	log   *bytes.Buffer
	store *Store
}

func newRig(t *testing.T) rig {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "scv")
	require.NoError(t, os.MkdirAll(dir, 0o700))
	logs := &bytes.Buffer{}
	path := filepath.Join(dir, "always-blue.json")
	store := New(path, func() time.Time { return testDay }, slog.New(slog.NewTextHandler(logs, nil)))
	return rig{dir: dir, path: path, log: logs, store: store}
}

func (r rig) names(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(r.dir)
	require.NoError(t, err)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func boardWithOneGame(t *testing.T) domain.Board {
	t.Helper()
	g, err := domain.ParseGame("game-1", []string{"dinesh", "gilfoyle"}, []domain.CatchInput{
		{Persona: "dinesh", Colour: "blue"}, {Persona: "gilfoyle", Colour: "blue"}, {Persona: "dinesh", Colour: "yellow"},
	})
	require.NoError(t, err)
	board, got, err := domain.EmptyBoard().Record(g, testDay)
	require.NoError(t, err)
	require.True(t, got.New)
	return board
}

func TestLoad_AMissingFileIsAnEmptyBoardAndIsNotCreated(t *testing.T) {
	r := newRig(t)

	board, err := r.store.Load(t.Context())

	require.NoError(t, err)
	require.Equal(t, domain.EmptyBoard(), board)
	require.Empty(t, r.names(t))
}

func TestLoad_AMissingAppFolderIsAnEmptyBoardToo(t *testing.T) {
	store := New(filepath.Join(t.TempDir(), "nowhere", "always-blue.json"), time.Now, slog.New(slog.DiscardHandler))

	board, err := store.Load(t.Context())

	require.NoError(t, err)
	require.Equal(t, domain.EmptyBoard(), board)
}

func TestSave_WritesTheFileInTheDocumentedFormatAndLoadReadsItBack(t *testing.T) {
	r := newRig(t)
	board := boardWithOneGame(t)

	require.NoError(t, r.store.Save(t.Context(), board))

	text, err := os.ReadFile(r.path)
	require.NoError(t, err)
	require.Equal(t, `{
  "version": 1,
  "games": 1,
  "blue": 2,
  "yellow": 1,
  "longest": {
    "streak": 2,
    "players": [
      "dinesh",
      "gilfoyle"
    ],
    "at": "2026-12-02T10:00:00Z"
  },
  "personas": {
    "dinesh": {
      "best": 1,
      "games": 1,
      "blue": 1,
      "yellow": 1
    },
    "gilfoyle": {
      "best": 1,
      "games": 1,
      "blue": 1,
      "yellow": 0
    }
  },
  "seen": [
    "game-1"
  ]
}
`, string(text))
	back, err := r.store.Load(t.Context())
	require.NoError(t, err)
	require.Equal(t, board, back)
	require.Equal(t, []string{"always-blue.json"}, r.names(t))
}

func TestSave_AnEmptyBoardIsAValidFileWithNoLongestGame(t *testing.T) {
	r := newRig(t)

	require.NoError(t, r.store.Save(t.Context(), domain.EmptyBoard()))

	var parsed map[string]any
	data, err := os.ReadFile(r.path)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(data, &parsed))
	require.Nil(t, parsed["longest"])
	require.Equal(t, map[string]any{}, parsed["personas"])
	require.Equal(t, []any{}, parsed["seen"])
	back, err := r.store.Load(t.Context())
	require.NoError(t, err)
	require.Equal(t, domain.EmptyBoard(), back)
}

func TestSave_TheFileIsPrivateToTheOwnerAndTheFolderIsMadeWhenMissing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fresh", "always-blue.json")
	store := New(path, time.Now, slog.New(slog.DiscardHandler))

	require.NoError(t, store.Save(t.Context(), domain.EmptyBoard()))

	info, err := os.Stat(path)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	dir, err := os.Stat(filepath.Dir(path))
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o700), dir.Mode().Perm())
}

func TestLoad_ATemporaryFileLeftByACrashIsRemovedAndTheRealFileIsKept(t *testing.T) {
	r := newRig(t)
	old := boardWithOneGame(t)
	require.NoError(t, r.store.Save(t.Context(), old))
	leftover := filepath.Join(r.dir, "always-blue.json.tmp-crashed")
	require.NoError(t, os.WriteFile(leftover, []byte(`{"version":1,"ga`), 0o600))
	unrelated := filepath.Join(r.dir, "scv.db.tmp-1")
	require.NoError(t, os.WriteFile(unrelated, []byte("x"), 0o600))

	board, err := r.store.Load(t.Context())

	require.NoError(t, err)
	require.Equal(t, old, board)
	require.NoFileExists(t, leftover)
	require.FileExists(t, unrelated)
	require.Empty(t, r.log.String(), "a leftover temporary file is not a problem worth a log line")
}

func TestLoad_AFileThatCannotBeUsedIsMovedAsideOnceAndTheBoardStartsEmpty(t *testing.T) {
	validBoard := func(t *testing.T) string {
		data, err := encode(boardWithOneGame(t))
		require.NoError(t, err)
		return string(data)
	}
	for name, content := range map[string]func(t *testing.T) string{
		"not JSON": func(*testing.T) string { return "this is not json" },
		"empty":    func(*testing.T) string { return "" },
		"another version": func(*testing.T) string {
			return `{"version":2,"games":0,"blue":0,"yellow":0,"longest":null,"personas":{},"seen":[]}`
		},
		"no version":         func(*testing.T) string { return `{}` },
		"larger than 256 KB": func(*testing.T) string { return strings.Repeat(" ", 256<<10+1) },
		"an unknown field": func(t *testing.T) string {
			return strings.Replace(validBoard(t), `"games": 1,`, `"games": 1, "cheat": true,`, 1)
		},
		"a duplicated field": func(t *testing.T) string {
			return strings.Replace(validBoard(t), `"games": 1,`, `"games": 1, "games": 2,`, 1)
		},
		"a number out of range": func(t *testing.T) string { return strings.Replace(validBoard(t), `"blue": 2,`, `"blue": -2,`, 1) },
		"a persona no game explains": func(t *testing.T) string {
			return strings.Replace(validBoard(t), `"gilfoyle": {
      "best": 1,
      "games": 1,`, `"gilfoyle": {
      "best": 1,
      "games": 0,`, 1)
		},
		"a bad time": func(t *testing.T) string {
			return strings.Replace(validBoard(t), "2026-12-02T10:00:00Z", "yesterday", 1)
		},
		"trailing junk": func(t *testing.T) string { return validBoard(t) + "{}" },
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			original := content(t)
			require.NoError(t, os.WriteFile(r.path, []byte(original), 0o600))

			board, err := r.store.Load(t.Context())

			require.NoError(t, err)
			require.Equal(t, domain.EmptyBoard(), board)
			require.Equal(t, 1, strings.Count(r.log.String(), "\n"), "exactly one log line: %q", r.log.String())
			require.Equal(t, []string{"always-blue.json.bad-20261202T100000Z"}, r.names(t))
			kept, err := os.ReadFile(filepath.Join(r.dir, "always-blue.json.bad-20261202T100000Z"))
			require.NoError(t, err)
			require.Equal(t, original, string(kept), "the owner's file is moved, never rewritten or deleted")

			again, err := r.store.Load(t.Context())
			require.NoError(t, err)
			require.Equal(t, domain.EmptyBoard(), again)
			require.Equal(t, 1, strings.Count(r.log.String(), "\n"), "the second load finds no file and logs nothing")
		})
	}
}

func TestLoad_TwoUnreadableFilesInTheSameSecondAreBothKept(t *testing.T) {
	r := newRig(t)
	require.NoError(t, os.WriteFile(r.path, []byte("first"), 0o600))
	_, err := r.store.Load(t.Context())
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(r.path, []byte("second"), 0o600))

	_, err = r.store.Load(t.Context())

	require.NoError(t, err)
	require.Equal(t, []string{"always-blue.json.bad-20261202T100000Z", "always-blue.json.bad-20261202T100000Z-2"}, r.names(t))
	first, err := os.ReadFile(filepath.Join(r.dir, "always-blue.json.bad-20261202T100000Z"))
	require.NoError(t, err)
	require.Equal(t, "first", string(first))
}

func TestSave_AfterAFileWasMovedAsideTheNextSaveWritesAFreshOne(t *testing.T) {
	r := newRig(t)
	require.NoError(t, os.WriteFile(r.path, []byte("junk"), 0o600))
	_, err := r.store.Load(t.Context())
	require.NoError(t, err)

	require.NoError(t, r.store.Save(t.Context(), boardWithOneGame(t)))

	back, err := r.store.Load(t.Context())
	require.NoError(t, err)
	require.Equal(t, 1, back.Games())
	require.Len(t, r.names(t), 2)
}

func TestSave_ALinkInPlaceOfTheFileIsReplacedItselfAndItsTargetIsNeverWritten(t *testing.T) {
	r := newRig(t)
	outside := filepath.Join(t.TempDir(), "precious.txt")
	require.NoError(t, os.WriteFile(outside, []byte("precious"), 0o600))
	require.NoError(t, os.Symlink(outside, r.path))

	require.NoError(t, r.store.Save(t.Context(), boardWithOneGame(t)))

	kept, err := os.ReadFile(outside)
	require.NoError(t, err)
	require.Equal(t, "precious", string(kept))
	info, err := os.Lstat(r.path)
	require.NoError(t, err)
	require.True(t, info.Mode().IsRegular(), "the name is now a plain file")
	back, err := r.store.Load(t.Context())
	require.NoError(t, err)
	require.Equal(t, 1, back.Games())
	require.Equal(t, []string{"always-blue.json"}, r.names(t))
}

func TestLoad_ALinkInPlaceOfTheFileIsMovedAsideWithoutFollowingIt(t *testing.T) {
	r := newRig(t)
	outside := filepath.Join(t.TempDir(), "precious.json")
	valid, err := encode(boardWithOneGame(t))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(outside, valid, 0o600))
	require.NoError(t, os.Symlink(outside, r.path))

	board, err := r.store.Load(t.Context())

	require.NoError(t, err)
	require.Equal(t, domain.EmptyBoard(), board, "the linked file is not read")
	require.FileExists(t, outside)
	require.Equal(t, 1, strings.Count(r.log.String(), "\n"))
}

func TestSave_ADirectoryInPlaceOfTheFileFailsAndLeavesItAlone(t *testing.T) {
	r := newRig(t)
	require.NoError(t, os.Mkdir(r.path, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(r.path, "inner"), []byte("x"), 0o600))

	err := r.store.Save(t.Context(), domain.EmptyBoard())

	require.Error(t, err)
	require.FileExists(t, filepath.Join(r.path, "inner"))
	require.Equal(t, []string{"always-blue.json"}, r.names(t), "the failed write cleans its temporary file")
}

func TestLoad_ADirectoryInPlaceOfTheFileIsMovedAsideWholeAndTheBoardStartsEmpty(t *testing.T) {
	r := newRig(t)
	require.NoError(t, os.Mkdir(r.path, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(r.path, "inner"), []byte("x"), 0o600))

	board, err := r.store.Load(t.Context())

	require.NoError(t, err)
	require.Equal(t, domain.EmptyBoard(), board)
	require.Equal(t, []string{"always-blue.json.bad-20261202T100000Z"}, r.names(t))
	require.FileExists(t, filepath.Join(r.dir, "always-blue.json.bad-20261202T100000Z", "inner"))
	require.Equal(t, 1, strings.Count(r.log.String(), "\n"))
}

func TestLoad_AFileTheEngineCannotOpenIsMovedAsideAndTheBoardStartsEmpty(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root opens every file, so there is no unreadable file to try")
	}
	r := newRig(t)
	data, err := encode(boardWithOneGame(t))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(r.path, data, 0o000))

	board, err := r.store.Load(t.Context())

	require.NoError(t, err)
	require.Equal(t, domain.EmptyBoard(), board)
	require.Equal(t, []string{"always-blue.json.bad-20261202T100000Z"}, r.names(t))
	require.Equal(t, 1, strings.Count(r.log.String(), "\n"))
	require.NoError(t, r.store.Save(t.Context(), boardWithOneGame(t)), "the next save starts a fresh file")
}

func TestSave_AFolderTheEngineCannotWriteInFailsAndKeepsTheOldFile(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes anywhere, so there is no folder to refuse it")
	}
	r := newRig(t)
	require.NoError(t, r.store.Save(t.Context(), boardWithOneGame(t)))
	before, err := os.ReadFile(r.path)
	require.NoError(t, err)
	require.NoError(t, os.Chmod(r.dir, 0o500))
	t.Cleanup(func() { require.NoError(t, os.Chmod(r.dir, 0o700)) })

	err = r.store.Save(t.Context(), domain.EmptyBoard())

	require.Error(t, err)
	after, err := os.ReadFile(r.path)
	require.NoError(t, err)
	require.Equal(t, string(before), string(after))
	require.Equal(t, []string{"always-blue.json"}, r.names(t))
}
