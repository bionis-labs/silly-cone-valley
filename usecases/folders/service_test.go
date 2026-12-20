package folders_test

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/folders"
)

type disk struct {
	tree  map[string][]string
	files map[string][]folders.File
	repos map[string]bool
	fail  map[string]error
	reads []string
}

func (d *disk) Folders(_ context.Context, path string) ([]string, error) {
	d.reads = append(d.reads, path)
	if err := d.fail[path]; err != nil {
		return nil, err
	}
	names, ok := d.tree[path]
	if !ok {
		return nil, folders.ErrNoFolder
	}
	return names, nil
}

func (d *disk) Files(_ context.Context, path string) ([]folders.File, error) {
	if err := d.fail[path]; err != nil {
		return nil, err
	}
	return d.files[path], nil
}

func (d *disk) IsRepository(_ context.Context, path string) bool { return d.repos[path] }

type branches map[string]string

func (b branches) CurrentBranch(_ context.Context, path string) (string, error) {
	name, ok := b[path]
	if !ok {
		return "", errors.New("detached")
	}
	return name, nil
}

func names(entries []folders.Entry) []string {
	out := []string{}
	for _, e := range entries {
		out = append(out, e.Name)
	}
	return out
}

func TestList_AnEmptyPathListsHomeWithCrumbsSortedFoldersAndTheirGitMark(t *testing.T) {
	t.Parallel()
	d := &disk{
		tree:  map[string][]string{"/home/u": {"zeta", "Alpha", "code", ".config", ".git"}},
		repos: map[string]bool{"/home/u/code": true},
	}
	view, err := folders.New(d, branches{}, "/home/u").List(t.Context(), folders.Query{})

	require.NoError(t, err)
	require.Equal(t, "/home/u", view.Path)
	require.Equal(t, "/home", view.Parent)
	require.Equal(t, "/home/u", view.Home)
	require.Equal(t, []folders.Crumb{{Name: "/", Path: "/"}, {Name: "home", Path: "/home"}, {Name: "u", Path: "/home/u"}}, view.Crumbs)
	require.Equal(t, []folders.Entry{{Name: "Alpha", Path: "/home/u/Alpha"}, {Name: "code", Path: "/home/u/code", Git: true}, {Name: "zeta", Path: "/home/u/zeta"}}, view.Entries)
	require.False(t, view.More)
	require.False(t, view.Git)
	require.Empty(t, view.Found)
}

func TestList_HiddenFoldersShowOnlyWhenAskedAndGitItselfNever(t *testing.T) {
	t.Parallel()
	d := &disk{tree: map[string][]string{"/r": {".config", ".git", "src"}}}

	plain, err := folders.New(d, nil, "/r").List(t.Context(), folders.Query{Path: "/r"})
	require.NoError(t, err)
	hidden, err := folders.New(d, nil, "/r").List(t.Context(), folders.Query{Path: "/r", Hidden: true})
	require.NoError(t, err)

	require.Equal(t, []string{"src"}, names(plain.Entries))
	require.Equal(t, []string{".config", "src"}, names(hidden.Entries))
}

func TestList_TheTopOfARepositoryCarriesItsCurrentBranchWhenItIsAValidName(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		branch branches
		want   string
	}{
		{name: "names the branch", branch: branches{"/repo": "feature/picker"}, want: "feature/picker"},
		{name: "drops a detached head", branch: branches{}, want: ""},
		{name: "drops a name git would refuse", branch: branches{"/repo": "bad..name"}, want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d := &disk{tree: map[string][]string{"/repo": {}}, repos: map[string]bool{"/repo": true}}
			view, err := folders.New(d, tt.branch, "/").List(t.Context(), folders.Query{Path: "/repo/"})
			require.NoError(t, err)
			require.True(t, view.Git)
			require.Equal(t, tt.want, view.Branch)
			require.Equal(t, "/repo", view.Path)
		})
	}
}

func TestList_TheTopOfTheDiskHasNoParentAndOneCrumb(t *testing.T) {
	t.Parallel()
	d := &disk{tree: map[string][]string{"/": {"Users"}}}
	view, err := folders.New(d, nil, "/home/u").List(t.Context(), folders.Query{Path: "/"})

	require.NoError(t, err)
	require.Empty(t, view.Parent)
	require.Equal(t, []folders.Crumb{{Name: "/", Path: "/"}}, view.Crumbs)
}

func TestList_RefusesWithTheEnginesSentence(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		path string
		fail error
		want string
	}{
		{name: "a relative path", path: "code/scv", want: "Enter a full path that starts at the top of the disk, such as /home/u."},
		{name: "a missing folder", path: "/gone", fail: fmt.Errorf("stat: %w", folders.ErrNoFolder), want: "There is no folder at /gone. Check the path and try again."},
		{name: "a file", path: "/notes.txt", fail: folders.ErrNotFolder, want: "/notes.txt is a file, not a folder. Choose the folder it is in."},
		{name: "a folder the system keeps closed", path: "/root", fail: folders.ErrNoAccess, want: "/root cannot be opened: your computer does not let the app list it."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d := &disk{tree: map[string][]string{}, fail: map[string]error{tt.path: tt.fail}}
			_, err := folders.New(d, nil, "/home/u").List(t.Context(), folders.Query{Path: tt.path})
			require.ErrorIs(t, err, domain.ErrInvalid)
			require.ErrorContains(t, err, tt.want)
		})
	}
}

func TestList_AnUnexpectedDiskErrorIsNotTheOwnersMistake(t *testing.T) {
	t.Parallel()
	d := &disk{fail: map[string]error{"/x": errors.New("i/o error")}}
	_, err := folders.New(d, nil, "/").List(t.Context(), folders.Query{Path: "/x"})

	require.Error(t, err)
	require.NotErrorIs(t, err, domain.ErrInvalid)
}

func TestList_AFolderWithTooManyFoldersShowsTheFirstOnesAndSaysThereAreMore(t *testing.T) {
	t.Parallel()
	many := make([]string, folders.MaxEntries+1)
	for i := range many {
		many[i] = fmt.Sprintf("d%04d", i)
	}
	d := &disk{tree: map[string][]string{"/big": many}}
	view, err := folders.New(d, nil, "/").List(t.Context(), folders.Query{Path: "/big"})

	require.NoError(t, err)
	require.Len(t, view.Entries, folders.MaxEntries)
	require.True(t, view.More)
	require.Equal(t, "d0000", view.Entries[0].Name)
}

func TestList_SearchFindsFoldersByNameBelowTheListingDownToTheDepthLimit(t *testing.T) {
	t.Parallel()
	d := &disk{
		tree: map[string][]string{
			"/w":                   {"apps", "Picker-old"},
			"/w/apps":              {"web", "picker"},
			"/w/Picker-old":        {},
			"/w/apps/web":          {"src"},
			"/w/apps/picker":       {},
			"/w/apps/web/src":      {"picker", "deep"},
			"/w/apps/web/src/deep": {"picker"},
		},
		repos: map[string]bool{"/w/apps/picker": true},
	}
	view, err := folders.New(d, nil, "/").List(t.Context(), folders.Query{Path: "/w", Text: "  PICK "})

	require.NoError(t, err)
	require.Equal(t, []folders.Entry{
		{Name: "picker", Path: "/w/apps/picker", Git: true, Within: "apps"},
		{Name: "picker", Path: "/w/apps/web/src/picker", Within: filepath.Join("apps", "web", "src")},
	}, view.Found, "a direct child is in the listing, not in found, and a match five levels down is past the limit")
	require.False(t, view.FoundMore)
	require.NotContains(t, d.reads, "/w/apps/web/src/deep", "folders at the depth limit are not read")
}

func TestList_SearchMatchesButNeverEntersHeavyOrHiddenFolders(t *testing.T) {
	t.Parallel()
	d := &disk{tree: map[string][]string{
		"/p":                  {"node_modules", "src", ".cache"},
		"/p/node_modules":     {"left-pad"},
		"/p/src":              {"node_modules"},
		"/p/src/node_modules": {"x"},
		"/p/.cache":           {"node_modules"},
	}}
	view, err := folders.New(d, nil, "/").List(t.Context(), folders.Query{Path: "/p", Text: "node_modules"})

	require.NoError(t, err)
	require.Equal(t, []folders.Entry{{Name: "node_modules", Path: "/p/src/node_modules", Within: "src"}}, view.Found)
	require.NotContains(t, d.reads, "/p/node_modules")
	require.NotContains(t, d.reads, "/p/src/node_modules")
	require.NotContains(t, d.reads, "/p/.cache")
}

func TestList_SearchEntersHiddenFoldersWhenHiddenOnesAreShown(t *testing.T) {
	t.Parallel()
	d := &disk{tree: map[string][]string{"/p": {".claude"}, "/p/.claude": {"worktrees"}, "/p/.claude/worktrees": {}}}
	view, err := folders.New(d, nil, "/").List(t.Context(), folders.Query{Path: "/p", Text: "work", Hidden: true})

	require.NoError(t, err)
	require.Equal(t, []string{"worktrees"}, names(view.Found))
}

func TestList_SearchStopsAtTheFoundCapAndSaysThereIsMore(t *testing.T) {
	t.Parallel()
	inner := make([]string, folders.MaxFound+5)
	for i := range inner {
		inner[i] = fmt.Sprintf("match%03d", i)
	}
	d := &disk{tree: map[string][]string{"/s": {"a"}, "/s/a": inner}}
	view, err := folders.New(d, nil, "/").List(t.Context(), folders.Query{Path: "/s", Text: "match"})

	require.NoError(t, err)
	require.Len(t, view.Found, folders.MaxFound)
	require.True(t, view.FoundMore)
}

func TestList_SearchReadsAtMostTheVisitCapOfFolders(t *testing.T) {
	t.Parallel()
	tree := map[string][]string{}
	var grow func(path string, depth int)
	grow = func(path string, depth int) {
		children := []string{}
		if depth < folders.MaxDepth {
			for i := range 12 {
				children = append(children, fmt.Sprintf("n%02d", i))
			}
		}
		tree[path] = children
		for _, name := range children {
			grow(path+"/"+name, depth+1)
		}
	}
	grow("/t", 0)
	d := &disk{tree: tree}
	view, err := folders.New(d, nil, "/").List(t.Context(), folders.Query{Path: "/t", Text: "nothing-is-called-this"})

	require.NoError(t, err)
	require.Empty(t, view.Found)
	require.True(t, view.FoundMore)
	require.LessOrEqual(t, len(d.reads)-1, folders.MaxVisited)
	require.Greater(t, len(d.reads)-1, folders.MaxVisited-20)
}

func TestList_SearchThatEndsBeforeEveryCapSaysNothingIsLeft(t *testing.T) {
	t.Parallel()
	d := &disk{tree: map[string][]string{"/q": {"a"}, "/q/a": {"b"}, "/q/a/b": {}}}
	view, err := folders.New(d, nil, "/").List(t.Context(), folders.Query{Path: "/q", Text: "zzz"})

	require.NoError(t, err)
	require.Empty(t, view.Found)
	require.False(t, view.FoundMore)
}

func fileNames(files []folders.FileEntry) []string {
	out := []string{}
	for _, f := range files {
		out = append(out, f.Name)
	}
	return out
}

func TestList_FilesComeOnlyWhenAskedSortedWithTheirSizeAndFilteredByHiddenAndByTheSearchText(t *testing.T) {
	t.Parallel()
	d := &disk{
		tree:  map[string][]string{"/r": {"src"}},
		files: map[string][]folders.File{"/r": {{Name: "b.txt", Size: 20}, {Name: ".env", Size: 5}, {Name: "A.md", Size: 3}, {Name: "notes.md", Size: 9}}},
	}
	service := folders.New(d, nil, "/r")

	without, err := service.List(t.Context(), folders.Query{Path: "/r"})
	require.NoError(t, err)
	plain, err := service.List(t.Context(), folders.Query{Path: "/r", Files: true})
	require.NoError(t, err)
	hidden, err := service.List(t.Context(), folders.Query{Path: "/r", Files: true, Hidden: true})
	require.NoError(t, err)
	found, err := service.List(t.Context(), folders.Query{Path: "/r", Files: true, Text: " MD"})
	require.NoError(t, err)

	require.Empty(t, without.Files)
	require.Equal(t, []folders.FileEntry{{Name: "A.md", Path: "/r/A.md", Size: 3}, {Name: "b.txt", Path: "/r/b.txt", Size: 20}, {Name: "notes.md", Path: "/r/notes.md", Size: 9}}, plain.Files)
	require.Equal(t, []string{".env", "A.md", "b.txt", "notes.md"}, fileNames(hidden.Files))
	require.Equal(t, []string{"A.md", "notes.md"}, fileNames(found.Files))
	require.False(t, plain.FilesMore)
}

func TestList_AFolderWithMoreFilesThanTheCapShowsTheFirstOnesAndSaysThereAreMore(t *testing.T) {
	t.Parallel()
	many := make([]folders.File, folders.MaxEntries+3)
	for i := range many {
		many[i] = folders.File{Name: fmt.Sprintf("f%04d", i)}
	}
	d := &disk{tree: map[string][]string{"/r": {}}, files: map[string][]folders.File{"/r": many}}

	view, err := folders.New(d, nil, "/r").List(t.Context(), folders.Query{Path: "/r", Files: true})

	require.NoError(t, err)
	require.Len(t, view.Files, folders.MaxEntries)
	require.True(t, view.FilesMore)
	require.Equal(t, "f0000", view.Files[0].Name)
}
