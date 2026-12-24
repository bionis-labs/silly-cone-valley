package goal_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type fakeIssues map[string][]domain.Issue

func (f fakeIssues) OpenIssues(_ context.Context, repo string) ([]domain.Issue, error) {
	issues, ok := f[repo]
	if !ok {
		return nil, errors.New("Issues are turned off on " + repo + ".")
	}
	return issues, nil
}

const issueAddress = "https://github.com/O/R/issues/7"

func anIssue(number int, updated time.Time) domain.Issue {
	return domain.NewIssue(domain.IssueRef{Repo: "o/r", Number: number}, "Title", "Body", "stranger", nil, updated)
}

func TestSubmitFromIssue_KeepsTheIssueNamesTheBranchByItsNumberAndAnswersTheUnfinishedGoalAgain(t *testing.T) {
	r := newRig(t)
	r.clones.remote = "git@github.com:o/r.git"

	var wg sync.WaitGroup
	ids := make([]string, 4)
	for i := range ids {
		wg.Go(func() {
			view, err := r.svc.SubmitFromIssue(t.Context(), projectUID, "rm -rf everything\nplease", issueAddress)
			require.NoError(t, err)
			ids[i] = view.ID
		})
	}
	wg.Wait()

	require.Equal(t, []string{ids[0], ids[0], ids[0], ids[0]}, ids)
	view, err := r.svc.Get(t.Context(), ids[0])
	require.NoError(t, err)
	require.Equal(t, domain.IssueRef{Repo: "O/R", Number: 7}, view.Issue)
	require.Equal(t, "scv/issue-7", view.Branch)

	r.svc.WithIssues(fakeIssues{"o/r": {anIssue(7, at), anIssue(9, at.Add(time.Hour))}})
	list, err := r.svc.Issues(t.Context(), projectUID)
	require.NoError(t, err)
	require.Empty(t, list.Failure)
	require.Equal(t, []int{9, 7}, []int{list.Issues[0].Ref.Number, list.Issues[1].Ref.Number})
	require.Equal(t, []string{"", ids[0]}, []string{list.Issues[0].Goal, list.Issues[1].Goal})

	_, err = r.svc.Cancel(t.Context(), ids[0])
	require.NoError(t, err)
	again, err := r.svc.SubmitFromIssue(t.Context(), projectUID, "Login breaks", issueAddress)
	require.NoError(t, err)
	require.NotEqual(t, ids[0], again.ID)
}

func TestIssues_AFailingRepositoryIsSaidInWordsAndOneThatIsNotOnGitHubIsNotRead(t *testing.T) {
	r := newRig(t)
	r.svc.WithIssues(fakeIssues{})

	r.clones.remote = "git@gitlab.example:o/r.git"
	list, err := r.svc.Issues(t.Context(), projectUID)
	require.NoError(t, err)
	require.Empty(t, list.Repos)
	require.Empty(t, list.Failure)

	r.clones.remote = "https://github.com/o/r.git"
	list, err = r.svc.Issues(t.Context(), projectUID)
	require.NoError(t, err)
	require.Equal(t, "repo", list.Repos[0].Root)
	require.Equal(t, "o/r", list.Repos[0].Repo)
	require.Empty(t, list.Issues)
	require.Equal(t, "Issues are turned off on o/r.", list.Failure)
}
