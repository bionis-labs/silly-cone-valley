package goal_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type fakePulls struct {
	phase    string
	err      error
	head     domain.PullHead
	headErr  error
	fetched  []string
	fetchErr error
	failed   []domain.PullCheck
}

func (f *fakePulls) PullRequestHead(context.Context, string) (domain.PullHead, error) {
	return f.head, f.headErr
}

func (f *fakePulls) FetchCommit(_ context.Context, repository domain.Repository, branch domain.Branch, commit domain.GitHash) error {
	f.fetched = append(f.fetched, repository.String()+" "+branch.String()+" "+commit.String())
	return f.fetchErr
}

func (f *fakePulls) PullRequestChecks(context.Context, string) ([]domain.PullCheck, error) {
	return f.failed, nil
}

func (f *fakePulls) PullRequestPhase(context.Context, string) (string, error) { return f.phase, f.err }

func (r *rig) pushedGoal(t *testing.T) string {
	t.Helper()
	approved := r.runningGoal(t)
	r.readyToShip(t, approved)
	goalID, _ := domain.ParseGoalID(approved.ID)
	stored, err := r.store.GetGoal(t.Context(), goalID)
	require.NoError(t, err)
	landing, err := domain.ParseLanding(stored.Branch(), true, "https://github.com/o/r/pull/9", "")
	require.NoError(t, err)
	_, err = r.store.UpdateGoal(t.Context(), goalID, func(g domain.Goal) (domain.Goal, []domain.Event, error) {
		return g.Ship([]domain.RootLanding{{Root: "repo", Landing: landing}}, at)
	})
	require.NoError(t, err)
	return approved.ID
}

func TestPullRequests_AShippedGoalListsItsPullRequestsWithWhereEachStandsAndAnUnreadableOneIsUnknown(t *testing.T) {
	r := newRig(t)
	id := r.pushedGoal(t)
	pulls := &fakePulls{phase: "draft"}
	r.svc.WithPullRequests(pulls)

	views, err := r.svc.PullRequests(t.Context(), id)

	require.NoError(t, err)
	require.Len(t, views, 1)
	require.Equal(t, "repo", views[0].Root)
	require.Equal(t, "https://github.com/o/r/pull/9", views[0].Address)
	require.Equal(t, "draft", views[0].Phase)

	pulls.err = errors.New("gh is not installed")
	views, err = r.svc.PullRequests(t.Context(), id)
	require.NoError(t, err)
	require.Equal(t, "unknown", views[0].Phase)
}

func TestPullRequests_AGoalThatWasNotPushedHasNone(t *testing.T) {
	r := newRig(t)
	approved := r.runningGoal(t)
	r.svc.WithPullRequests(&fakePulls{})

	_, err := r.svc.PullRequests(t.Context(), approved.ID)

	require.ErrorIs(t, err, domain.ErrConflict)
}
