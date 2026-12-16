package bridges

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/review"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

func startedIn(t *testing.T, b *Bridges, persona, dir string) domain.RunID {
	t.Helper()
	require.NoError(t, os.MkdirAll(dir, 0o755))
	id, err := domain.ParseRunID(b.Environment.NewID())
	require.NoError(t, err)
	_, err = b.Run.StartIn(t.Context(), run.StartInRequest{RunID: id.String(), PersonaID: persona, Workspace: dir, Prompt: "hello", Detached: true, Task: run.TaskRun{Regular: true}})
	require.NoError(t, err)
	t.Cleanup(func() { _ = b.Run.Stop(context.Background(), id.String()) })
	return id
}

func TestReviewRuns_ARunTheEngineNoLongerTracksInAReviewWorktreeResumesAsTheRegularSessionAndNoOtherRunIsTakenForAReviewer(t *testing.T) {
	b := envRecordingBridges(t)
	reviews := reviewRuns{runs: b.Run}
	worktrees := filepath.Join(t.TempDir(), "repo", domain.WorkFolder, "worktrees")
	reviewer := startedIn(t, b, "jared", filepath.Join(worktrees, review.LookPrefix+"task-commit"))
	room := startedIn(t, b, "dinesh", filepath.Join(worktrees, "room-a-1"))

	got, found, err := reviews.LeftReviewer(t.Context(), reviewer)

	require.NoError(t, err)
	require.True(t, found)
	require.True(t, got.Regular, "a reviewer is a regular session on every review path, this one included")
	_, found, err = reviews.LeftReviewer(t.Context(), room)
	require.NoError(t, err)
	require.False(t, found, "a war room turn's worktree is not a review")
	_, found, err = reviews.LeftReviewer(t.Context(), "00000000-0000-4000-8000-0000000000bb")
	require.NoError(t, err)
	require.False(t, found, "a run the engine never had")
}

type reviewAccess struct{}

func (reviewAccess) OpenReview(context.Context, domain.RunID, review.Agent) (run.GatewayAccess, error) {
	return run.GatewayAccess{MCPConfig: "review"}, nil
}

func (reviewAccess) OpenResearchReview(context.Context, domain.RunID, review.ResearchAgent) (run.GatewayAccess, error) {
	return run.GatewayAccess{MCPConfig: "research-review"}, nil
}

func (reviewAccess) Close(domain.RunID) {}

func TestReviewRuns_AReopenedReviewGetsTheFreshReviewerOnlyWhenAskedSoAResumedResearchReviewHasNoneAsAtItsStart(t *testing.T) {
	reviews := reviewRuns{toolbox: reviewAccess{}, model: "opus"}

	research, err := reviews.Reopen(t.Context(), "run-1", nil, domain.CitedWeb(), false)
	require.NoError(t, err)
	code, err := reviews.Reopen(t.Context(), "run-2", nil, domain.WebAccess{}, true)
	require.NoError(t, err)

	require.Equal(t, "research-review", research.MCPConfig)
	require.Empty(t, research.Agents)
	require.Equal(t, "review", code.MCPConfig)
	require.Equal(t, []run.AgentSpec{review.FreshReviewer("opus")}, code.Agents)
}
