package httpapi_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

type rootShape struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Path   string `json:"path"`
	Branch string `json:"branch"`
}

type rootedProject struct {
	ID    string      `json:"id"`
	Roots []rootShape `json:"roots"`
}

func rootIDs(p rootedProject) []string {
	var out []string
	for _, r := range p.Roots {
		out = append(out, r.ID)
	}
	return out
}

func TestProjectRoots_TheOwnerAddsMovesAndRemovesARootAndTheBoardShowsThemInOrder(t *testing.T) {
	h := start(t)
	h.login(t)
	project := decode[commandResult[rootedProject]](t, h.send(t, "project.add", `{"name":"Site","repository":"/home/me/repo","base_branch":"main"}`)).Result.ID

	added := decode[commandResult[rootedProject]](t, h.send(t, "project.root_add", fmt.Sprintf(`{"project_id":%q,"repository":"/home/me/docs-nofile","branch":"trunk"}`, project))).Result

	require.Equal(t, []string{"repo", "docs-nofile"}, rootIDs(added))
	require.Equal(t, "/home/me/repo", added.Roots[0].Path)
	require.Equal(t, rootShape{ID: "docs-nofile", Kind: "repository", Path: "/home/me/docs-nofile", Branch: "trunk"}, added.Roots[1])
	board := decode[struct {
		Projects []rootedProject `json:"projects"`
	}](t, h.do(t, http.MethodGet, "/api/v1/snapshot/board", "", nil))
	require.Equal(t, []string{"repo", "docs-nofile"}, rootIDs(board.Projects[0]))

	moved := decode[commandResult[rootedProject]](t, h.send(t, "project.root_set", fmt.Sprintf(`{"project_id":%q,"root":"docs-nofile","branch":"release"}`, project))).Result
	require.Equal(t, "release", moved.Roots[1].Branch)
	require.Equal(t, "conflict", h.code(t, h.send(t, "project.root_remove", fmt.Sprintf(`{"project_id":%q,"root":"repo"}`, project)), http.StatusConflict))
	require.Equal(t, "invalid", h.code(t, h.send(t, "project.root_add", fmt.Sprintf(`{"project_id":%q,"root":"Bad Id","repository":"/home/me/api","branch":"main"}`, project)), http.StatusBadRequest))
	removed := decode[commandResult[rootedProject]](t, h.send(t, "project.root_remove", fmt.Sprintf(`{"project_id":%q,"root":"docs-nofile"}`, project))).Result
	require.Equal(t, []string{"repo"}, rootIDs(removed))
}

func TestProjectRoots_AProjectAddedWithANameForItsHomeRootKeepsThatNameAndABadOneIsRefused(t *testing.T) {
	h := start(t)
	h.login(t)

	named := decode[commandResult[rootedProject]](t, h.send(t, "project.add", `{"name":"Site","root":"site","repository":"/home/me/repo","base_branch":"main"}`)).Result

	require.Equal(t, []string{"site"}, rootIDs(named))
	require.Equal(t, "invalid", h.code(t, h.send(t, "project.add", `{"name":"Docs","root":"Bad Id","repository":"/home/me/docs-nofile","base_branch":"main"}`), http.StatusBadRequest))
}

func TestProjectRoots_AFolderIsAddedAsAProjectOrARootWithNoBranchAndAGitTopIsRefused(t *testing.T) {
	h := start(t)
	h.login(t)

	notes := decode[commandResult[rootedProject]](t, h.send(t, "project.add", `{"name":"Notes","kind":"folder","repository":"/home/me/notes"}`)).Result
	added := decode[commandResult[rootedProject]](t, h.send(t, "project.root_add", fmt.Sprintf(`{"project_id":%q,"kind":"folder","repository":"/home/me/scripts"}`, notes.ID))).Result

	require.Equal(t, rootShape{ID: "notes", Kind: "folder", Path: "/home/me/notes"}, notes.Roots[0])
	require.Equal(t, "folder", added.Roots[1].Kind)
	require.Empty(t, added.Roots[1].Branch)
	refused := h.send(t, "project.add", `{"name":"Top","kind":"folder","repository":"/home/me/repo-top"}`)
	require.Equal(t, "invalid", h.code(t, refused, http.StatusBadRequest))
	require.Equal(t, "conflict", h.code(t, h.send(t, "project.root_set", fmt.Sprintf(`{"project_id":%q,"root":"notes","branch":"main"}`, notes.ID)), http.StatusConflict))
}

func TestProjectRoots_ARefusedRootAnswersWithItsOwnSentence(t *testing.T) {
	h := start(t)
	h.login(t)
	project := decode[commandResult[rootedProject]](t, h.send(t, "project.add", `{"name":"Site","repository":"/home/me/repo","base_branch":"main"}`)).Result.ID

	refused := h.send(t, "project.root_add", fmt.Sprintf(`{"project_id":%q,"root":"again","repository":"/home/me/repo","branch":"main"}`, project))

	require.Equal(t, http.StatusConflict, refused.StatusCode)
	require.Equal(t, "this repository and branch are already a root of a project", decode[struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}](t, refused).Error.Message)
}
