package httpapi_test

import (
	"context"
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const redAddress = "https://github.com/o/r/pull/12"

type openPulls struct{ head domain.GitHash }

func (openPulls) PullRequestPhase(context.Context, string) (string, error) { return "open", nil }

func (p openPulls) PullRequestHead(context.Context, string) (domain.PullHead, error) {
	return domain.PullHead{Address: redAddress, Repo: "o/r", Number: 12, HeadBranch: "fix/it", HeadCommit: p.head, Open: true, SameRepo: true, ByViewer: true}, nil
}

func (openPulls) FetchCommit(context.Context, domain.Repository, domain.Branch, domain.GitHash) error {
	return nil
}

func (openPulls) FailedChecks(context.Context, string) ([]domain.PullCheck, error) {
	return []domain.PullCheck{{Name: "test", Result: "failure"}}, nil
}

func TestGithub_ARedPullRequestIsListedAndFixItAnswersTheGoal(t *testing.T) {
	h := start(t)
	h.login(t)
	h.pulls.looks = [][]domain.PullSight{{{Ref: domain.PullRef{Repo: "o/r", Number: 12}, Address: redAddress, Title: "Add it", Author: "zhad", State: domain.PullOpen, Checks: domain.ChecksFailing, Head: "c1"}}}
	require.Equal(t, http.StatusOK, h.command(t, "red-on", `{"type":"github.set","payload":{"watch":true,"host_acts":false,"personas_act":false,"delivery":"draft_pr"}}`).StatusCode)
	require.NoError(t, h.watch.Poll(t.Context()))

	resp := h.do(t, http.MethodGet, "/api/v1/snapshot/github", "", nil)
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Contains(t, string(body), `"red":[{"address":"`+redAddress+`","repo":"o/r","number":12,"title":"Add it","tries":0,"reason":"host_off"}]`)

	h.addProject(t)
	fix := `{"type":"pull.fix","payload":{"address":"` + redAddress + `"}}`
	require.Equal(t, http.StatusConflict, h.command(t, "fix-refused", fix).StatusCode, "no git host yet")

	head, err := domain.ParseGitHash(baseCommit)
	require.NoError(t, err)
	h.floor.clones.remote = "git@github.com:o/r.git"
	h.floor.goals.WithPullRequests(openPulls{head: head})
	first := h.command(t, "fix-1", fix)
	require.Equal(t, http.StatusOK, first.StatusCode)
	answered, err := io.ReadAll(first.Body)
	require.NoError(t, err)
	require.Contains(t, string(answered), redAddress)
	require.Equal(t, http.StatusOK, h.command(t, "fix-1", fix).StatusCode)
	require.Len(t, h.goals(t).Goals, 1)
}
