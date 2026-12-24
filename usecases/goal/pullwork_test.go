package goal_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
)

const workAddress = "https://github.com/o/r/pull/12"

func openOwnPull() domain.PullHead {
	return domain.PullHead{Address: workAddress, Repo: "o/r", Number: 12, Author: "zed", HeadBranch: "feature/login", HeadCommit: hash(99), Open: true, SameRepo: true, ByViewer: true}
}

func (r *rig) onPulls(pulls *fakePulls) *fakePulls {
	r.svc.WithPullRequests(pulls)
	return pulls
}

func TestSubmitOnPullRequest_FetchesTheHeadStartsTheRootAtItAndRecordsTheTarget(t *testing.T) {
	r := newRig(t)
	pulls := r.onPulls(&fakePulls{head: openOwnPull()})

	view, err := r.svc.SubmitOnPullRequest(t.Context(), workAddress, "Fix the red check.")

	require.NoError(t, err)
	require.Equal(t, []string{"/home/me/repo feature/login " + hash(99).String()}, pulls.fetched)
	require.Equal(t, hash(99).String(), view.RootBase)
	require.Equal(t, workAddress, view.PullRequest)
	goalID, _ := domain.ParseGoalID(view.ID)
	stored, err := r.store.GetGoal(t.Context(), goalID)
	require.NoError(t, err)
	require.Equal(t, "feature/login", stored.PullTarget().Branch().String())
	require.Equal(t, "repo", stored.PullTarget().Root().String())
	require.Equal(t, hash(99), stored.RootBaseOf("repo"))
	require.NotEqual(t, "feature/login", stored.Branch().String())
	require.Equal(t, "Fix the red check.", stored.Brief().String())
}

func TestSubmitOnPullRequest_EachRefusalSaysWhyAndCreatesNoGoal(t *testing.T) {
	cases := map[string]struct {
		change func(*domain.PullHead)
		want   string
	}{
		"closed":             {func(h *domain.PullHead) { h.Open = false }, "is not open"},
		"not mine":           {func(h *domain.PullHead) { h.ByViewer = false }, "not opened by the owner"},
		"from fork":          {func(h *domain.PullHead) { h.SameRepo = false }, "comes from a fork"},
		"unknown repository": {func(h *domain.PullHead) { h.Repo = "other/thing" }, "no project has a repository whose origin is other/thing"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			head := openOwnPull()
			c.change(&head)
			pulls := r.onPulls(&fakePulls{head: head})

			_, err := r.svc.SubmitOnPullRequest(t.Context(), workAddress, "Fix it.")

			require.ErrorIs(t, err, domain.ErrConflict)
			require.ErrorContains(t, err, c.want)
			require.Empty(t, pulls.fetched)
			board, boardErr := r.store.Board(t.Context())
			require.NoError(t, boardErr)
			require.Empty(t, board.Goals)
		})
	}
}

func TestSubmitOnPullRequest_AnAddressThatIsNotAPullRequestOrABriefThatIsEmptyIsInvalid(t *testing.T) {
	r := newRig(t)
	pulls := r.onPulls(&fakePulls{head: openOwnPull()})

	_, err := r.svc.SubmitOnPullRequest(t.Context(), "--help", "Fix it.")
	require.ErrorIs(t, err, domain.ErrInvalid)
	_, err = r.svc.SubmitOnPullRequest(t.Context(), workAddress, "  ")
	require.ErrorIs(t, err, domain.ErrInvalid)
	require.Empty(t, pulls.fetched)
}

func TestSubmitOnPullRequest_WithoutAGitHostOrWhenItFailsNothingIsSubmitted(t *testing.T) {
	r := newRig(t)
	_, err := r.svc.SubmitOnPullRequest(t.Context(), workAddress, "Fix it.")
	require.ErrorIs(t, err, domain.ErrConflict)

	r.onPulls(&fakePulls{headErr: errors.New("gh: not logged in")})
	_, err = r.svc.SubmitOnPullRequest(t.Context(), workAddress, "Fix it.")
	require.ErrorIs(t, err, domain.ErrConflict)
	require.ErrorContains(t, err, "not logged in")

	r.svc.WithPullRequests(&fakePulls{head: openOwnPull(), fetchErr: errors.New("the branch moved")})
	_, err = r.svc.SubmitOnPullRequest(t.Context(), workAddress, "Fix it.")
	require.ErrorContains(t, err, "the branch moved")
	board, boardErr := r.store.Board(t.Context())
	require.NoError(t, boardErr)
	require.Empty(t, board.Goals)
}

func TestSubmitOnPullRequest_APullRequestWithAGoalInProgressIsRefusedAndOneWithAFinishedGoalIsNot(t *testing.T) {
	r := newRig(t)
	r.onPulls(&fakePulls{head: openOwnPull()})
	first, err := r.svc.SubmitOnPullRequest(t.Context(), workAddress, "Fix it.")
	require.NoError(t, err)

	_, err = r.svc.SubmitOnPullRequest(t.Context(), workAddress, "Fix it again.")
	require.ErrorIs(t, err, domain.ErrConflict)
	require.ErrorContains(t, err, "already has a goal in progress")

	firstID, _ := domain.ParseGoalID(first.ID)
	_, err = r.store.UpdateGoal(t.Context(), firstID, func(g domain.Goal) (domain.Goal, []domain.Event, error) { return g.Cancel(at) })
	require.NoError(t, err)
	_, err = r.svc.SubmitOnPullRequest(t.Context(), workAddress, "Fix it again.")
	require.NoError(t, err)
}

func TestSubmit_AGoalOfItsOwnStillStartsEveryRootAtTheBaseBranch(t *testing.T) {
	r := newRig(t)

	view := r.submit(t)

	require.Equal(t, hash(7).String(), view.RootBase)
	require.Empty(t, view.PullRequest)
}

func TestGoalView_CarriesWhyTheEngineCouldNotPushTheWork(t *testing.T) {
	r := newRig(t)
	view := r.submit(t)
	r.svc.WithShips(&fakeShips{held: map[domain.GoalID]bool{}, failure: "the branch moved on"})

	require.Equal(t, "the branch moved on", r.view(t, view.ID).ShipFailure)
}

func TestFixPullRequest_TheGoalCarriesAWrittenBriefAndTheFailedLogsAsData(t *testing.T) {
	r := newRig(t)
	r.onPulls(&fakePulls{head: openOwnPull(), failed: []domain.PullCheck{{Name: "test", Result: "failure", Log: "boom at x.go:3"}}})

	view, err := r.svc.FixPullRequest(t.Context(), workAddress)

	require.NoError(t, err)
	goalID, _ := domain.ParseGoalID(view.ID)
	stored, err := r.store.GetGoal(t.Context(), goalID)
	require.NoError(t, err)
	require.Equal(t, "Make the failing checks of "+workAddress+` pass. Failed checks: "test".`, stored.Brief().String())
	require.Equal(t, domain.CheckLogsOf([]domain.PullCheck{{Name: "test", Log: "boom at x.go:3"}}), stored.CheckLogs())
	prompt := goal.BuildHostPrompt(stored, "p", nil, goal.RepoSummary{}, nil, nil, nil)
	require.Contains(t, prompt, "boom at x.go:3")
	require.Contains(t, prompt, "CHECK LOG")

	working, err := r.svc.PullRequestsInWork(t.Context())
	require.NoError(t, err)
	require.Equal(t, []string{workAddress}, working)
}

func TestSubmitOnPullRequest_TheHostsFixCarriesTheLogsBesideItsBrief(t *testing.T) {
	r := newRig(t)
	r.onPulls(&fakePulls{head: openOwnPull(), failed: []domain.PullCheck{{Name: "test", Log: "boom"}}})

	view, err := r.svc.SubmitOnPullRequest(t.Context(), workAddress, "Fix the red check.")

	require.NoError(t, err)
	goalID, _ := domain.ParseGoalID(view.ID)
	stored, err := r.store.GetGoal(t.Context(), goalID)
	require.NoError(t, err)
	require.Equal(t, "Fix the red check.", stored.Brief().String())
	require.Contains(t, string(stored.CheckLogs()), "boom")
}

func TestSubmitOnPullRequest_AGoalInProgressIsFoundWhateverTheLetterCase(t *testing.T) {
	r := newRig(t)
	r.onPulls(&fakePulls{head: openOwnPull()})
	_, err := r.svc.SubmitOnPullRequest(t.Context(), "https://github.com/O/R/pull/12", "Fix it.")
	require.NoError(t, err)

	_, err = r.svc.SubmitOnPullRequest(t.Context(), workAddress, "Fix it again.")

	require.ErrorContains(t, err, "already has a goal in progress")
}
