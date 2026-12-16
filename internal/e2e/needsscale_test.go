package e2e_test

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/sqlite"
)

func TestScale_TheNeedsAndBoardSnapshotsAnswerFromAThousandsOfTasksWithoutReadingTheirHistories(t *testing.T) {
	t.Parallel()
	raw := os.Getenv("SCV_SCALE_TASKS")
	if raw == "" {
		t.Skip("set SCV_SCALE_TASKS to measure the board and the needs snapshot with that many tasks")
	}
	tasks, err := strconv.Atoi(raw)
	require.NoError(t, err)
	root, home := newRoot(t)
	require.NoError(t, os.MkdirAll(filepath.Dir(config.Defaults(root, home).DatabasePath()), 0o700))
	store, err := sqlite.Open(t.Context(), config.Defaults(root, home).DatabasePath())
	require.NoError(t, err)
	repository := filepath.Join(home, "repo")
	name, err := domain.ParseName("Scale")
	require.NoError(t, err)
	repo, err := domain.ParseRepository(repository)
	require.NoError(t, err)
	main, err := domain.ParseBranch("main")
	require.NoError(t, err)
	project, added := domain.AddProject(domain.ProjectID("5c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a00"), name, domain.NewRepositoryRoot(domain.RootIDOf(repo), repo, main), time.Now())
	require.NoError(t, store.SaveProject(t.Context(), project, added...))
	contract := domain.ContractInput{Title: "Scale", Objective: "Fill the board.", Criteria: []string{"It is full."}, Constraints: []string{"None."}, Scope: []string{"x/**"}}
	parsed, err := domain.ParseContract(contract)
	require.NoError(t, err)
	for n := range tasks {
		id, err := domain.ParseTaskID(fmt.Sprintf("7a1c2b3a-1d4e-4f50-8a9b-%012x", 0x1000+n))
		require.NoError(t, err)
		task, events := domain.CreateTask(id, project.ID(), parsed, time.Now())
		require.NoError(t, store.SaveTask(t.Context(), task, events...))
		for edit := range 3 + n%5 {
			task, events, err = task.Edit(parsed, "", time.Now().Add(time.Duration(edit)*time.Second))
			require.NoError(t, err)
			require.NoError(t, store.SaveTask(t.Context(), task, events...))
		}
	}
	require.NoError(t, store.Close())
	e := startEngine(t, root, home)

	for _, path := range []string{"/api/v1/snapshot/board", "/api/v1/snapshot/needs"} {
		var took []time.Duration
		for range 15 {
			started := time.Now()
			status, body := e.do(http.MethodGet, path, "", false)
			took = append(took, time.Since(started))
			require.Equal(t, http.StatusOK, status, string(body))
		}
		slices.Sort(took)
		t.Logf("%s with %d tasks: median %s, best %s", path, tasks, took[len(took)/2], took[0])
	}
}
