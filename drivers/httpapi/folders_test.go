package httpapi_test

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

type folderShape struct {
	Name   string `json:"name"`
	Path   string `json:"path"`
	Git    bool   `json:"git"`
	Within string `json:"within"`
}

type foldersShape struct {
	Path   string `json:"path"`
	Parent string `json:"parent"`
	Home   string `json:"home"`
	Crumbs []struct {
		Name string `json:"name"`
		Path string `json:"path"`
	} `json:"crumbs"`
	Git       bool          `json:"git"`
	Branch    string        `json:"branch"`
	Entries   []folderShape `json:"entries"`
	More      bool          `json:"more"`
	Found     []folderShape `json:"found"`
	FoundMore bool          `json:"found_more"`
	Files     []fileShape   `json:"files"`
	FilesMore bool          `json:"files_more"`
}

type fileShape struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Size int64  `json:"size"`
}

func (h *harness) folders(t *testing.T, query url.Values) *http.Response {
	t.Helper()
	return h.do(t, http.MethodGet, "/api/v1/snapshot/folders?"+query.Encode(), "", nil)
}

func folderTree(t *testing.T, top string, paths ...string) {
	t.Helper()
	for _, path := range paths {
		require.NoError(t, os.MkdirAll(filepath.Join(top, path), 0o755))
	}
}

func TestFoldersSnapshot_ListsTheHomeFoldersWithTheirGitMarkWhenNoPathIsGiven(t *testing.T) {
	h := start(t)
	h.login(t)
	folderTree(t, h.home, "code/.git", "notes", ".secrets")

	resp := h.folders(t, url.Values{})

	require.Equal(t, http.StatusOK, resp.StatusCode)
	got := decode[foldersShape](t, resp)
	require.Equal(t, h.home, got.Path)
	require.Equal(t, h.home, got.Home)
	require.Equal(t, filepath.Dir(h.home), got.Parent)
	require.Equal(t, h.home, got.Crumbs[len(got.Crumbs)-1].Path)
	require.Equal(t, "/", got.Crumbs[0].Path)
	require.Equal(t, []folderShape{{Name: "code", Path: filepath.Join(h.home, "code"), Git: true}, {Name: "notes", Path: filepath.Join(h.home, "notes")}}, got.Entries)
	require.Equal(t, []folderShape{}, got.Found)
	require.False(t, got.More)
}

func TestFoldersSnapshot_SearchFindsDeeperFoldersShowsHiddenOnAskAndNeverFollowsALink(t *testing.T) {
	h := start(t)
	h.login(t)
	top := t.TempDir()
	outside := t.TempDir()
	folderTree(t, top, "apps/web/picker", ".hidden/picker")
	folderTree(t, outside, "picker-outside")
	require.NoError(t, os.Symlink(outside, filepath.Join(top, "apps", "elsewhere")))

	plain := decode[foldersShape](t, h.folders(t, url.Values{"path": {top}, "query": {"Picker"}}))
	hidden := decode[foldersShape](t, h.folders(t, url.Values{"path": {top}, "query": {"picker"}, "hidden": {"1"}}))

	require.Equal(t, []folderShape{{Name: "picker", Path: filepath.Join(top, "apps", "web", "picker"), Within: filepath.Join("apps", "web")}}, plain.Found)
	require.Equal(t, []string{"apps"}, entryNames(plain.Entries))
	require.Equal(t, []string{".hidden", "apps"}, entryNames(hidden.Entries))
	require.Equal(t, []string{"picker", "picker"}, entryNames(hidden.Found))
	require.False(t, plain.FoundMore)
}

func entryNames(entries []folderShape) []string {
	out := []string{}
	for _, e := range entries {
		out = append(out, e.Name)
	}
	return out
}

func TestFoldersSnapshot_APathThatIsNotAFolderGetsTheEnginesSentence(t *testing.T) {
	h := start(t)
	h.login(t)
	top := t.TempDir()
	file := filepath.Join(top, "notes.txt")
	require.NoError(t, os.WriteFile(file, []byte("x"), 0o600))

	for path, sentence := range map[string]string{
		filepath.Join(top, "gone"): "invalid: There is no folder at " + filepath.Join(top, "gone") + ". Check the path and try again.",
		file:                       "invalid: " + file + " is a file, not a folder. Choose the folder it is in.",
		"code":                     "invalid: Enter a full path that starts at the top of the disk, such as " + h.home + ".",
	} {
		resp := h.folders(t, url.Values{"path": {path}})
		require.Equal(t, http.StatusBadRequest, resp.StatusCode)
		got := decode[struct {
			Error struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}](t, resp)
		require.Equal(t, "invalid", got.Error.Code)
		require.Equal(t, sentence, got.Error.Message)
	}
}

func TestFoldersSnapshot_NeedsTheOwnersSession(t *testing.T) {
	h := start(t)

	resp := h.folders(t, url.Values{})

	require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
}

func TestFoldersSnapshot_ListsTheFilesOfAFolderOnlyWhenAskedAndFollowsALinkedFileButNotAFolder(t *testing.T) {
	h := start(t)
	h.login(t)
	top := t.TempDir()
	folderTree(t, top, "docs")
	require.NoError(t, os.WriteFile(filepath.Join(top, "b.txt"), []byte("12345"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(top, "a.md"), []byte("12"), 0o600))
	require.NoError(t, os.Symlink(filepath.Join(top, "b.txt"), filepath.Join(top, "link.txt")))
	require.NoError(t, os.Symlink(filepath.Join(top, "docs"), filepath.Join(top, "docs-link")))

	plain := decode[foldersShape](t, h.folders(t, url.Values{"path": {top}}))
	asked := decode[foldersShape](t, h.folders(t, url.Values{"path": {top}, "files": {"1"}}))

	require.Equal(t, []fileShape{}, plain.Files)
	require.Equal(t, []fileShape{
		{Name: "a.md", Path: filepath.Join(top, "a.md"), Size: 2},
		{Name: "b.txt", Path: filepath.Join(top, "b.txt"), Size: 5},
		{Name: "link.txt", Path: filepath.Join(top, "link.txt"), Size: 5},
	}, asked.Files)
	require.False(t, asked.FilesMore)
}
