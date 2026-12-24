package httpapi_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type oneIssue struct{ failure error }

func (o oneIssue) OpenIssues(_ context.Context, repo string) ([]domain.Issue, error) {
	return []domain.Issue{domain.NewIssue(domain.IssueRef{Repo: repo, Number: 7}, "Login breaks", "Steps", "stranger", []string{"bug"}, time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC))}, o.failure
}

type unreadIssues struct{ t *testing.T }

func (u unreadIssues) OpenIssues(context.Context, string) ([]domain.Issue, error) {
	u.t.Error("asking only for the repositories read the issues")
	return nil, nil
}

func TestIssues_AreListedAndSubmittingOneAnswersTheGoalWithItOrASentence(t *testing.T) {
	h := start(t)
	h.login(t)
	project := h.addProject(t)
	read := func(resp *http.Response) string {
		t.Helper()
		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		return string(body)
	}
	list := func() string {
		t.Helper()
		resp := h.do(t, http.MethodGet, "/api/v1/snapshot/project/"+project.ID+"/issues", "", nil)
		require.Equal(t, http.StatusOK, resp.StatusCode)
		return read(resp)
	}
	submit := func(key, address string) *http.Response {
		t.Helper()
		return h.command(t, key, fmt.Sprintf(`{"type":"goal.submit","payload":{"project_id":%q,"brief":"Login breaks","issue":%q}}`, project.ID, address))
	}
	const address = "https://github.com/o/r/issues/7"

	require.JSONEq(t, `{"repos":[],"issues":[],"failure":"","more":false}`, list())
	refused := submit("no-repo", address)
	require.Equal(t, http.StatusConflict, refused.StatusCode)
	require.Contains(t, read(refused), "No repository of this project is o/r on GitHub. Choose the project that has it.")
	invalid := submit("bad", "o/r#7")
	require.Equal(t, http.StatusBadRequest, invalid.StatusCode)
	require.Contains(t, read(invalid), "is not an address like https://github.com/owner/repository/issues/12")

	h.floor.clones.remote = "git@github.com:o/r.git"
	h.floor.goals.WithIssues(unreadIssues{t})
	only := h.do(t, http.MethodGet, "/api/v1/snapshot/project/"+project.ID+"/issues?repos=only", "", nil)
	require.Equal(t, http.StatusOK, only.StatusCode)
	require.Regexp(t, `^\{"repos":\[\{"root":"[^"]+","repo":"o/r"\}\],"issues":\[\],"failure":"","more":false\}\s*$`, read(only))
	h.floor.goals.WithIssues(nil)
	require.Contains(t, list(), `"failure":"GitHub cannot be reached from here."`)
	h.floor.goals.WithIssues(oneIssue{failure: errors.New("GitHub cannot be reached. Check the network and try again.")})
	require.Contains(t, list(), `"issues":[],"failure":"GitHub cannot be reached. Check the network and try again."`)
	h.floor.goals.WithIssues(oneIssue{})
	require.Contains(t, list(), `"issues":[{"address":"`+address+`","repo":"o/r","number":7,"title":"Login breaks","body":"Steps","labels":["bug"],"author":"stranger","updated_at":"2026-12-24T10:00:00Z","goal_id":""}]`)

	first := submit("issue-1", address)
	require.Equal(t, http.StatusOK, first.StatusCode)
	answered := read(first)
	require.Contains(t, answered, `"issue":{"address":"`+address+`","repo":"o/r","number":7}`)
	require.NotContains(t, answered, `"existing"`)
	second := read(submit("issue-2", address))
	require.Contains(t, second, `"existing":true`)
	require.JSONEq(t, second, read(submit("issue-2", address)))
	require.JSONEq(t, answered, read(submit("issue-1", address)))
	goals := h.goals(t).Goals
	require.Len(t, goals, 1)
	require.Contains(t, list(), `"goal_id":"`+goals[0].ID+`"`)
}
