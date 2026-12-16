package run_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

const (
	roomOne = "9c1d2e3f-4a5b-4c6d-8e7f-0a1b2c3d4e5f"
	roomTwo = "1f2e3d4c-5b6a-4a79-8b8c-9d0e1f2a3b4c"
)

func (r *rig) detachedTurn(t *testing.T, persona, folder string, in run.Usage) string {
	t.Helper()
	started, err := r.svc.StartIn(t.Context(), run.StartInRequest{RunID: r.env.NewID(), PersonaID: persona, Workspace: "/data/ws/" + folder, Prompt: "turn", Detached: true, Task: run.TaskRun{Tools: []string{}}})
	require.NoError(t, err)
	r.rt.last().emit(run.SessionStarted{SessionID: started.ID, Tools: []string{}, PermissionMode: "default"}, in, run.TurnCompleted{TerminalReason: "completed"})
	r.waitForEvent(t, started.ID, "run.turn.completed")
	return started.ID
}

func TestUsageByFolder_SumsTheTurnsOfTheRunsWhoseFolderStartsWithThePrefixAndLeavesTheOthersOut(t *testing.T) {
	r := newRig(t)
	r.detachedTurn(t, "erlich", "room-"+roomOne+"-1", run.Usage{Input: 10, Output: 20, CacheRead: 3, CacheWrite: 4})
	r.detachedTurn(t, "gilfoyle", "room-"+roomOne+"-2", run.Usage{Input: 1, Output: 2, CacheRead: 5, CacheWrite: 6})
	r.detachedTurn(t, "dinesh", "room-"+roomTwo+"-1", run.Usage{Input: 100, Output: 200})
	r.detachedTurn(t, "laurie", "lede-1", run.Usage{Input: 7, Output: 7})

	got, err := r.svc.UsageByFolder(t.Context(), time.Time{}, "room-")

	require.NoError(t, err)
	require.Equal(t, []run.FolderUsage{
		{Folder: "room-" + roomTwo + "-1", Runs: 1, Turns: 1, Input: 100, Output: 200},
		{Folder: "room-" + roomOne + "-1", Runs: 1, Turns: 1, Input: 10, Output: 20, CacheRead: 3, CacheWrite: 4},
		{Folder: "room-" + roomOne + "-2", Runs: 1, Turns: 1, Input: 1, Output: 2, CacheRead: 5, CacheWrite: 6},
	}, got)
}

func TestUsageByFolder_TheFiguresAreTheSameTurnsThePersonasFiguresCountAndSinceKeepsOnlyTheTurnsFromThenOn(t *testing.T) {
	r := newRig(t)
	r.detachedTurn(t, "erlich", "room-"+roomOne+"-1", run.Usage{Input: 10, Output: 20})
	r.env.advance(time.Hour)
	cut := r.env.at()
	r.detachedTurn(t, "gilfoyle", "room-"+roomOne+"-2", run.Usage{Input: 1, Output: 2})

	everything, err := r.svc.UsageByFolder(t.Context(), time.Time{}, "room-")
	require.NoError(t, err)
	fromCut, err := r.svc.UsageByFolder(t.Context(), cut, "room-")
	require.NoError(t, err)
	afterBoth, err := r.svc.UsageByFolder(t.Context(), cut.Add(time.Minute), "room-")
	require.NoError(t, err)
	usage, err := r.svc.Usage(t.Context(), time.Time{})
	require.NoError(t, err)

	require.Len(t, everything, 2)
	require.Equal(t, []run.FolderUsage{{Folder: "room-" + roomOne + "-2", Runs: 1, Turns: 1, Input: 1, Output: 2}}, fromCut)
	require.Empty(t, afterBoth)
	var personas, folders int
	for _, p := range usage.Personas {
		personas += p.Input + p.Output
	}
	for _, f := range everything {
		folders += f.Input + f.Output
	}
	require.Equal(t, personas, folders)
}
