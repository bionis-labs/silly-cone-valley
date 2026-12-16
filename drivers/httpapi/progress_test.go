package httpapi_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/contract"
)

func TestProgress_TheRosterPersonaBoardAndTaskSnapshotsCarryTheKeptLists(t *testing.T) {
	h := start(t)
	h.login(t)
	set := contract.SampleWorkSet(t)
	require.NoError(t, h.store.SaveProject(t.Context(), set.Project))
	require.NoError(t, h.store.SaveTask(t.Context(), set.Task))
	at := time.Date(2026, 12, 8, 18, 30, 0, 0, time.UTC)
	taskList := []domain.ProgressItem{{Text: "Read the store", State: domain.ProgressDone}, {Text: "Write the cache tests", State: domain.ProgressDoing}}
	require.NoError(t, h.store.SetProgress(t.Context(), domain.ProgressSet{PersonaID: "dinesh", RunID: "run-task", TaskID: set.Task.ID(), Items: taskList, At: at}))
	require.NoError(t, h.store.SetProgress(t.Context(), domain.ProgressSet{PersonaID: "gilfoyle", RunID: "run-chat", Items: []domain.ProgressItem{{Text: "Answer Richard", State: domain.ProgressBlocked}}, At: at}))

	wantTask := map[string]any{"run_id": "run-task", "at": "2026-12-08T18:30:00Z", "items": []any{
		map[string]any{"text": "Read the store", "state": "done"}, map[string]any{"text": "Write the cache tests", "state": "doing"},
	}}
	wantChat := map[string]any{"run_id": "run-chat", "at": "2026-12-08T18:30:00Z", "items": []any{map[string]any{"text": "Answer Richard", "state": "blocked"}}}

	require.Equal(t, wantChat, h.rosterEntry(t, "gilfoyle")["progress"])
	require.Nil(t, h.rosterEntry(t, "dinesh")["progress"], "a task run's list is on its task, not on the persona")
	detail := decode[map[string]any](t, h.do(t, http.MethodGet, "/api/v1/snapshot/persona/gilfoyle", "", nil))
	require.Equal(t, wantChat, detail["progress"])

	board := decode[map[string]any](t, h.do(t, http.MethodGet, "/api/v1/snapshot/board", "", nil))
	tasks := board["tasks"].([]any)
	require.Len(t, tasks, 1)
	require.Equal(t, wantTask, tasks[0].(map[string]any)["progress"])
	one := decode[map[string]any](t, h.do(t, http.MethodGet, "/api/v1/snapshot/task/"+set.Task.ID().String(), "", nil))
	require.Equal(t, wantTask, one["task"].(map[string]any)["progress"])
}

func TestProgress_ASnapshotWithNoListSaysNull(t *testing.T) {
	h := start(t)
	h.login(t)
	set := contract.SampleWorkSet(t)
	require.NoError(t, h.store.SaveProject(t.Context(), set.Project))
	require.NoError(t, h.store.SaveTask(t.Context(), set.Task))

	entry := h.rosterEntry(t, "gilfoyle")
	require.Contains(t, entry, "progress")
	require.Nil(t, entry["progress"])
	one := decode[map[string]any](t, h.do(t, http.MethodGet, "/api/v1/snapshot/task/"+set.Task.ID().String(), "", nil))
	require.Contains(t, one["task"], "progress")
	require.Nil(t, one["task"].(map[string]any)["progress"])
}
