package footprint_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/footprint"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

type fakeDisk map[string]footprint.Stat

func (d fakeDisk) Inspect(_ context.Context, path string) (footprint.Stat, error) {
	return d[path], nil
}

type fakeRuns []domain.Run

func (r fakeRuns) Runs(context.Context) (run.RunsSnapshot, error) {
	return run.RunsSnapshot{Runs: r}, nil
}

func aRun(t *testing.T, id, workspace string) domain.Run {
	t.Helper()
	runID, err := domain.ParseRunID(id)
	require.NoError(t, err)
	ws, err := domain.ParseWorkspace(workspace)
	require.NoError(t, err)
	model, err := domain.ParseModel("haiku")
	require.NoError(t, err)
	r, _ := domain.StartRunInSession(runID, "erlich", ws, model, 0, false, "", false, time.Now())
	return r
}

func TestFolderName_ReplacesEveryNonAlphanumericWithADash(t *testing.T) {
	require.Equal(t, "-Users-alex--claude", footprint.FolderName("/Users/alex/.claude"))
	require.Equal(t, "-data-ws-a1b2", footprint.FolderName("/data/ws/a1b2"))
}

func TestView_CountsTheFoldersTheCliLeftForTheRunsAndAddsTheirSizes(t *testing.T) {
	first, second := "/data/ws/aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", "/data/ws/bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	older, newer := time.Date(2026, 11, 25, 9, 0, 0, 0, time.UTC), time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC)
	transcripts := filepath.Join("/home/u", ".claude", "projects")
	disk := fakeDisk{
		"/data": {Exists: true, Bytes: 4096, LastWrite: newer},
		filepath.Join(transcripts, footprint.FolderName(first)):  {Exists: true, Bytes: 100, LastWrite: older},
		filepath.Join(transcripts, footprint.FolderName(second)): {Exists: true, Bytes: 50, LastWrite: newer},
	}
	svc := footprint.New(fakeRuns{aRun(t, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", first), aRun(t, "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", second)}, disk, footprint.Settings{Home: "/home/u", AppRoot: "/data", OS: "linux"})

	view, err := svc.View(t.Context())

	require.NoError(t, err)
	require.Equal(t, footprint.AppFolder{Path: "/data", Bytes: 4096, LastWrite: newer}, view.App)
	got := view.Checked[0]
	require.Equal(t, "Claude transcripts", got.Title)
	require.Equal(t, 2, got.Expected)
	require.Equal(t, 2, got.Found)
	require.EqualValues(t, 150, got.Bytes)
	require.Equal(t, newer, got.LastWrite)
}

func TestView_AFolderTheCliNeverMadeIsNotCounted(t *testing.T) {
	svc := footprint.New(fakeRuns{aRun(t, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", "/data/ws/x")}, fakeDisk{}, footprint.Settings{Home: "/home/u", AppRoot: "/data", OS: "linux"})

	view, err := svc.View(t.Context())

	require.NoError(t, err)
	require.Equal(t, 1, view.Checked[0].Expected)
	require.Zero(t, view.Checked[0].Found)
}

func TestView_TheCacheIsCheckedOnlyWhereItsLocationWasObserved(t *testing.T) {
	linux, err := footprint.New(fakeRuns{}, fakeDisk{}, footprint.Settings{Home: "/home/u", OS: "linux"}).View(t.Context())
	require.NoError(t, err)
	mac, err := footprint.New(fakeRuns{}, fakeDisk{}, footprint.Settings{Home: "/Users/u", OS: "darwin"}).View(t.Context())
	require.NoError(t, err)

	require.False(t, linux.Checked[1].Supported)
	require.True(t, mac.Checked[1].Supported)
	require.Equal(t, filepath.Join("/Users/u", "Library", "Caches", "claude-cli-nodejs"), mac.Checked[1].Base)
}

func TestView_ListsWhatItDoesNotCheckWithAReasonEach(t *testing.T) {
	keys := filepath.Join("/Users/u", ".ssh", "authorized_keys")
	view, err := footprint.New(fakeRuns{}, fakeDisk{}, footprint.Settings{Home: "/Users/u", OS: "darwin", PhoneKeys: keys}).View(t.Context())

	require.NoError(t, err)
	require.Len(t, view.Unchecked, 4)
	for _, u := range view.Unchecked {
		require.NotEmpty(t, u.Path)
		require.NotEmpty(t, u.Reason)
	}
	require.Equal(t, filepath.Join("/Users/u", ".claude.json"), view.Unchecked[0].Path)
	require.Equal(t, keys, view.Unchecked[2].Path)
}

func TestView_ListsNoPhoneKeyFileWhenTheEngineNamesNone(t *testing.T) {
	view, err := footprint.New(fakeRuns{}, fakeDisk{}, footprint.Settings{Home: "/Users/u", OS: "darwin"}).View(t.Context())

	require.NoError(t, err)
	require.Len(t, view.Unchecked, 3)
}

func TestFolderName_AnEmojiCountsAsTwoLikeTheCliDoes(t *testing.T) {
	require.Equal(t, "-a---b", footprint.FolderName("/a/\U0001F600b")[:6])
	require.Equal(t, "--", footprint.FolderName("\U0001F600"))
}

func TestView_ALongFolderNameIsMatchedByItsFirstTwoHundredCharacters(t *testing.T) {
	workspace := "/" + strings.Repeat("d", 250)
	name := footprint.FolderName(workspace)
	disk := fakeDisk{filepath.Join("/home/u", ".claude", "projects", name[:200]+"-*"): {Exists: true, Bytes: 7}}
	svc := footprint.New(fakeRuns{aRun(t, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", workspace)}, disk, footprint.Settings{Home: "/home/u", AppRoot: "/data", OS: "linux"})

	view, err := svc.View(t.Context())

	require.NoError(t, err)
	require.Equal(t, 1, view.Checked[0].Found)
}

func TestView_ATranscriptIsExpectedOnlyForRunsThatOpenedASessionButACacheFolderForEveryRun(t *testing.T) {
	opening, resuming := "/data/ws/aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", "/data/ws/bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	session, err := domain.ParseSessionID("0b6c3a52-6f0e-4b53-9a53-1d7d2f1c9e01")
	require.NoError(t, err)
	inSession := func(id, workspace string, resumes bool) domain.Run {
		runID, err := domain.ParseRunID(id)
		require.NoError(t, err)
		ws, err := domain.ParseWorkspace(workspace)
		require.NoError(t, err)
		model, err := domain.ParseModel("haiku")
		require.NoError(t, err)
		r, _ := domain.StartRunInSession(runID, "erlich", ws, model, 0, false, session, resumes, time.Now())
		return r
	}
	runs := fakeRuns{inSession("aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", opening, false), inSession("bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", resuming, true)}
	disk := fakeDisk{
		filepath.Join("/Users/u", ".claude", "projects", footprint.FolderName(opening)):                     {Exists: true, Bytes: 10},
		filepath.Join("/Users/u", "Library", "Caches", "claude-cli-nodejs", footprint.FolderName(opening)):  {Exists: true, Bytes: 1},
		filepath.Join("/Users/u", "Library", "Caches", "claude-cli-nodejs", footprint.FolderName(resuming)): {Exists: true, Bytes: 1},
	}

	view, err := footprint.New(runs, disk, footprint.Settings{Home: "/Users/u", AppRoot: "/data", OS: "darwin"}).View(t.Context())

	require.NoError(t, err)
	transcripts, cache := view.Checked[0], view.Checked[1]
	require.Equal(t, 1, transcripts.Expected)
	require.Equal(t, 1, transcripts.Found)
	require.Equal(t, 2, cache.Expected)
	require.Equal(t, 2, cache.Found)
}

func TestView_RunsThatShareOneWorkspaceCountItsCacheFolderOnce(t *testing.T) {
	clone := "/data/tasks/7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"
	cache := filepath.Join("/home/u", "Library", "Caches", "claude-cli-nodejs")
	disk := fakeDisk{
		"/data": {Exists: true, Bytes: 1},
		filepath.Join(cache, footprint.FolderName(clone)): {Exists: true, Bytes: 100, LastWrite: time.Now()},
	}
	runs := fakeRuns{aRun(t, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", clone), aRun(t, "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", clone)}
	svc := footprint.New(runs, disk, footprint.Settings{Home: "/home/u", AppRoot: "/data", OS: "darwin"})

	view, err := svc.View(t.Context())

	require.NoError(t, err)
	got := view.Checked[1]
	require.Equal(t, 1, got.Expected)
	require.Equal(t, 1, got.Found)
	require.EqualValues(t, 100, got.Bytes)
}

func TestView_WorkspacesWhoseFolderNamesCollideCountOneFolder(t *testing.T) {
	dotted, dashed := "/data/ws/a.c", "/data/ws/a-c"
	cache := filepath.Join("/home/u", "Library", "Caches", "claude-cli-nodejs")
	disk := fakeDisk{
		"/data": {Exists: true, Bytes: 1},
		filepath.Join(cache, footprint.FolderName(dotted)): {Exists: true, Bytes: 100, LastWrite: time.Now()},
	}
	runs := fakeRuns{aRun(t, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", dotted), aRun(t, "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", dashed)}
	svc := footprint.New(runs, disk, footprint.Settings{Home: "/home/u", AppRoot: "/data", OS: "darwin"})

	view, err := svc.View(t.Context())

	require.NoError(t, err)
	got := view.Checked[1]
	require.Equal(t, 1, got.Expected)
	require.Equal(t, 1, got.Found)
	require.EqualValues(t, 100, got.Bytes)
}
