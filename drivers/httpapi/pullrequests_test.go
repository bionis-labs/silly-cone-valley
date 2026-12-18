package httpapi_test

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type pullRequestShape struct {
	Root    string `json:"root"`
	Address string `json:"address"`
	Phase   string `json:"phase"`
}

type stubPulls struct {
	mu      sync.Mutex
	phase   string
	actions []string
}

func (p *stubPulls) PullRequestHead(context.Context, string) (domain.PullHead, error) {
	return domain.PullHead{}, nil
}

func (p *stubPulls) FetchCommit(context.Context, domain.Repository, domain.Branch, domain.GitHash) error {
	return nil
}

func (p *stubPulls) PullRequestPhase(context.Context, string) (string, error) { return p.phase, nil }

func (p *stubPulls) MarkPullRequestReady(_ context.Context, address string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.actions = append(p.actions, "ready "+address)
	return nil
}

func (p *stubPulls) MergePullRequest(_ context.Context, address string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.actions = append(p.actions, "merge "+address)
	return nil
}

func TestGoalPullRequests_AShippedGoalListsItsPullRequestAndTheOwnerCanOpenItForReviewAndMergeIt(t *testing.T) {
	h := start(t)
	h.login(t)
	project := h.addProject(t)
	pulls := &stubPulls{phase: "draft"}
	h.floor.goals.WithPullRequests(pulls)
	h.floor.lander.pullRequest = "https://github.com/o/r/pull/9"
	ready := h.readyGoal(t, project.ID)
	body := func(root string) string { return fmt.Sprintf(`{"goal_id":%q,"root":%q}`, ready.ID, root) }
	list := func() []pullRequestShape {
		return decode[struct {
			PullRequests []pullRequestShape `json:"pull_requests"`
		}](t, h.do(t, http.MethodGet, "/api/v1/snapshot/goal-pull-requests/"+ready.ID, "", nil)).PullRequests
	}

	require.Equal(t, "conflict", h.code(t, h.send(t, "goal.merge_pull_request", body("repo")), http.StatusConflict), "a goal that was not pushed has no pull request")
	require.Equal(t, http.StatusOK, h.goalCommand(t, "goal.ship", ready.ID).StatusCode)

	got := list()
	require.Len(t, got, 1)
	require.Equal(t, "draft", got[0].Phase)
	require.Equal(t, "https://github.com/o/r/pull/9", got[0].Address)
	require.Equal(t, http.StatusOK, h.send(t, "goal.ready_pull_request", body("repo")).StatusCode)
	require.Equal(t, http.StatusOK, h.send(t, "goal.merge_pull_request", body("repo")).StatusCode)
	require.Equal(t, "conflict", h.code(t, h.send(t, "goal.merge_pull_request", body("web")), http.StatusConflict), "a root the goal did not push has no pull request")
	require.Equal(t, []string{"ready https://github.com/o/r/pull/9", "merge https://github.com/o/r/pull/9"}, pulls.actions)
}
