package httpapi_test

import (
	"encoding/json"
	"net/http"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestProjectGolden_AOneRootProjectCarriesItsFolderBranchAndOnlyInItsOneRoot(t *testing.T) {
	h := start(t)
	h.login(t)
	require.Equal(t, http.StatusOK, h.send(t, "project.add", `{"name":"Kept","repository":"/home/me/nofile","base_branch":"main"}`).StatusCode)
	require.Equal(t, http.StatusOK, h.send(t, "project.add", `{"name":"Filed","repository":"/home/me/repo","base_branch":"main"}`).StatusCode)

	resp := h.do(t, http.MethodGet, "/api/v1/snapshot/board", "", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var board struct {
		Projects []map[string]any `json:"projects"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&board))
	for _, p := range board.Projects {
		delete(p, "id")
		require.NotContains(t, p, "repository")
		require.NotContains(t, p, "base_branch")
	}
	got, err := json.MarshalIndent(board.Projects, "", "  ")
	require.NoError(t, err)
	if *update {
		require.NoError(t, os.WriteFile("testdata/project_one_root.json", append(got, '\n'), 0o644))
	}
	want, err := os.ReadFile("testdata/project_one_root.json")
	require.NoError(t, err, "run: go test ./drivers/httpapi -run ProjectGolden -update")
	require.JSONEq(t, string(want), string(got))
}
