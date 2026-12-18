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
	readied  []string
	merged   []string
	head     domain.PullHead
	headErr  error
	fetched  []string
	fetchErr error
}

func (f *fakePulls) PullRequestHead(context.Context, string) (domain.PullHead, error) {
	return f.head, f.headErr
}

func (f *fakePulls) FetchCommit(_ context.Context, repository domain.Repository, branch domain.Branch, commit domain.GitHash) error {
	f.fetched = append(f.fetched, repository.String()+" "+branch.String()+" "+commit.String())
	return f.fetchErr
}

func (f *fakePulls) PullRequestPhase(context.Context, string) (string, error) { return f.phase, f.err }

func (f *fakePulls) MarkPullRequestReady(_ context.Context, address string) error {
	f.readied = append(f.readied, address)
	return f.err
}

func (f *fakePulls) MergePullRequest(_ context.Context, address string) error {
	f.merged = append(f.merged, address)
	return f.err
}

func (r *rig) pushedGoal(t *testing.T) string {
	t.Helper()
	approved := r.runningGoal(t)
	r.readyToShip(t, approved)
	goalID, _ := domain.ParseGoalID(approved.ID)
	stored, err := r.store.GetGoal(t.Context(), goalID)
	require.NoError(t, err)
	landing, err := domain.ParseLanding(stored.Branch(), "https://github.com/o/r/pull/9", "")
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

func TestReadyAndMergePullRequest_ActOnTheRecordedAddressAndRefuseWhatHasNone(t *testing.T) {
	r := newRig(t)
	id := r.pushedGoal(t)
	pulls := &fakePulls{}
	r.svc.WithPullRequests(pulls)

	require.NoError(t, r.svc.ReadyPullRequest(t.Context(), id, "repo"))
	require.NoError(t, r.svc.MergePullRequest(t.Context(), id, "repo"))
	require.Equal(t, []string{"https://github.com/o/r/pull/9"}, pulls.readied)
	require.Equal(t, []string{"https://github.com/o/r/pull/9"}, pulls.merged)

	require.ErrorIs(t, r.svc.MergePullRequest(t.Context(), id, "web"), domain.ErrConflict)
	require.ErrorIs(t, r.svc.MergePullRequest(t.Context(), "nope", "repo"), domain.ErrInvalid)
	require.Len(t, pulls.merged, 1)

	pulls.err = errors.New("Pull request is still a draft")
	err := r.svc.MergePullRequest(t.Context(), id, "repo")
	require.ErrorIs(t, err, domain.ErrConflict)
	require.ErrorContains(t, err, "still a draft")

	r.svc.WithPullRequests(nil)
	require.ErrorIs(t, r.svc.MergePullRequest(t.Context(), id, "repo"), domain.ErrConflict)
}
