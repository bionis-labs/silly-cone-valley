package bridges

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

type fixedBoard struct{ projects []domain.Project }

func (b fixedBoard) Board(context.Context) (task.Snapshot, error) {
	return task.Snapshot{Projects: b.projects}, nil
}

func boardOfProjects(t *testing.T, names ...string) (fixedBoard, []domain.ProjectID) {
	t.Helper()
	home, err := domain.ParseRepository("/home/me/repo")
	require.NoError(t, err)
	branch, err := domain.ParseBranch("main")
	require.NoError(t, err)
	var board fixedBoard
	var ids []domain.ProjectID
	for i, text := range names {
		name, err := domain.ParseName(text)
		require.NoError(t, err)
		id, err := domain.ParseProjectID([]string{"5b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b", "6c2d3c4b-2e5f-4061-9bac-1d2e3f4a5b6c"}[i])
		require.NoError(t, err)
		project, _ := domain.AddProject(id, name, domain.NewRepositoryRoot("repo", home, branch), time.Time{})
		board.projects = append(board.projects, project)
		ids = append(ids, id)
	}
	return board, ids
}

func TestSuggestGoal_AProjectNamedByNameOrIDIsChosenAndAStrangerIsRefusedWithTheNames(t *testing.T) {
	board, ids := boardOfProjects(t, "portfolio", "_ops")
	agent := personaAgent{projects: board}

	byName, err := agent.projectNamed(t.Context(), " _OPS ")
	require.NoError(t, err)
	require.Equal(t, ids[1], byName)
	byID, err := agent.projectNamed(t.Context(), ids[0].String())
	require.NoError(t, err)
	require.Equal(t, ids[0], byID)
	none, err := agent.projectNamed(t.Context(), "")
	require.NoError(t, err)
	require.Empty(t, none, "no project named leaves the choice to the owner")

	_, err = agent.projectNamed(t.Context(), "marketing")
	require.ErrorIs(t, err, domain.ErrInvalid)
	require.ErrorContains(t, err, "the projects are portfolio, _ops")
}
