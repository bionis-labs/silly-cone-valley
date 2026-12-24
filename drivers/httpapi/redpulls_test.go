package httpapi_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const redAddress = "https://github.com/o/r/pull/12"

type openPulls struct {
	head    domain.GitHash
	change  func(*domain.PullHead)
	headErr error
	green   bool
}

func (openPulls) PullRequestPhase(context.Context, string) (string, error) { return "open", nil }

func (p openPulls) PullRequestHead(context.Context, string) (domain.PullHead, error) {
	head := domain.PullHead{Address: redAddress, Repo: "o/r", Number: 12, HeadBranch: "fix/it", HeadCommit: p.head, Open: true, SameRepo: true, ByViewer: true}
	if p.change != nil {
		p.change(&head)
	}
	return head, p.headErr
}

func (openPulls) FetchCommit(context.Context, domain.Repository, domain.Branch, domain.GitHash) error {
	return nil
}

func (p openPulls) PullRequestChecks(context.Context, string) ([]domain.PullCheck, error) {
	if p.green {
		return nil, nil
	}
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

	fix := `{"type":"pull.fix","payload":{"address":"` + redAddress + `"}}`
	refusedWith := func(key, sentence string) {
		t.Helper()
		resp := h.command(t, key, fix)
		require.Equal(t, http.StatusConflict, resp.StatusCode, key)
		said, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		require.Contains(t, string(said), sentence, key)
	}
	refusedWith("no-host", "GitHub cannot be reached from here")

	head, err := domain.ParseGitHash(baseCommit)
	require.NoError(t, err)
	h.addProject(t)
	h.floor.goals.WithPullRequests(openPulls{head: head})
	refusedWith("no-project", "no project has a repository whose origin is o/r")
	h.floor.clones.remote = "git@github.com:o/r.git"
	for key, c := range map[string]struct {
		pulls openPulls
		want  string
	}{
		"closed": {openPulls{change: func(p *domain.PullHead) { p.Open = false }}, "o/r#12 is not open"},
		"fork":   {openPulls{change: func(p *domain.PullHead) { p.SameRepo = false }}, "o/r#12 comes from a fork"},
		"gh":     {openPulls{headErr: errors.New("gh: not logged in")}, "gh: not logged in"},
		"no red": {openPulls{green: true}, "o/r#12 has no red check, so there is nothing to fix"},
	} {
		c.pulls.head = head
		h.floor.goals.WithPullRequests(c.pulls)
		refusedWith(key, c.want)
	}

	h.floor.goals.WithPullRequests(openPulls{head: head})
	first := h.command(t, "fix-1", fix)
	require.Equal(t, http.StatusOK, first.StatusCode)
	answered, err := io.ReadAll(first.Body)
	require.NoError(t, err)
	require.Contains(t, string(answered), redAddress)
	require.Equal(t, http.StatusOK, h.command(t, "fix-1", fix).StatusCode)
	require.Len(t, h.goals(t).Goals, 1)
	refusedWith("in-progress", "already has a goal in progress")
}
