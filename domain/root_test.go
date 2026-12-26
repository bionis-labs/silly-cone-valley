package domain_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func repositoryRoot(t *testing.T, id, path, branch string) domain.Root {
	t.Helper()
	repository, err := domain.ParseRepository(path)
	require.NoError(t, err)
	b, err := domain.ParseBranch(branch)
	require.NoError(t, err)
	return domain.NewRepositoryRoot(domain.RootID(id), repository, b)
}

func twoRootProject(t *testing.T) domain.Project {
	t.Helper()
	id, err := domain.ParseProjectID(projectUID)
	require.NoError(t, err)
	name, err := domain.ParseName("Portfolio")
	require.NoError(t, err)
	project, _ := domain.AddProject(id, name, repositoryRoot(t, "shop", "/work/shop", "main"), at)
	project, events, err := project.AddRoot(repositoryRoot(t, "docs", "/work/docs", "trunk"), at)
	require.NoError(t, err)
	require.Equal(t, []domain.Event{domain.ProjectRootAdded{ProjectID: project.ID(), Root: "docs", Kind: domain.RootRepository, Repository: "/work/docs", Branch: "trunk", At: at}}, events)
	return project
}

func TestRootID_IsLowerCaseLettersDigitsAndInnerHyphensUpTo40(t *testing.T) {
	for _, good := range []string{"shop", "a", "web-2", strings.Repeat("a", 40)} {
		_, err := domain.ParseRootID(good)
		require.NoError(t, err, good)
	}
	for _, bad := range []string{"", "Shop", "-shop", "shop-", "my shop", "shop/web", "café", strings.Repeat("a", 41)} {
		_, err := domain.ParseRootID(bad)
		require.ErrorIs(t, err, domain.ErrInvalid, bad)
	}
}

func TestRootIDOf_ComesFromTheFoldersBaseNameAndIsAlwaysAValidID(t *testing.T) {
	cases := map[string]domain.RootID{
		"/Users/u/dev/shop":                      "shop",
		"/Users/u/dev/Silly-Cone_Valley":         "silly-cone-valley",
		"/srv/.dotfiles":                         "dotfiles",
		"/srv/" + strings.Repeat("ab", 30):       domain.RootID(strings.Repeat("ab", 20)),
		"/srv/___":                               "root",
		"/srv/a" + strings.Repeat("-", 38) + "b": "a-b",
	}
	for path, want := range cases {
		repository, err := domain.ParseRepository(path)
		require.NoError(t, err)
		got := domain.RootIDOf(repository)
		require.Equal(t, want, got, path)
		_, err = domain.ParseRootID(got.String())
		require.NoError(t, err, path)
	}
}

func TestProject_AddRootKeepsTheOrderAndTheFirstRootStaysHome(t *testing.T) {
	project := twoRootProject(t)

	require.Equal(t, domain.RootID("shop"), project.Home().ID())
	require.Equal(t, []domain.RootID{"shop", "docs"}, rootIDs(project))
	docs, ok := project.Root("docs")
	require.True(t, ok)
	require.Equal(t, "trunk", docs.Branch().String())
	_, ok = project.Root("nowhere")
	require.False(t, ok)
}

func rootIDs(p domain.Project) []domain.RootID {
	var out []domain.RootID
	for _, r := range p.Roots() {
		out = append(out, r.ID())
	}
	return out
}

func TestProject_AddRootTakesARootInsideOrAboveARepository(t *testing.T) {
	for name, root := range map[string]domain.Root{
		"a repository inside a root":    repositoryRoot(t, "web", "/work/shop/web", "main"),
		"a repository above every root": repositoryRoot(t, "web", "/work", "main"),
		"a folder inside a root":        folderRoot(t, "web", "/work/shop/notes"),
		"a folder above every root":     folderRoot(t, "web", "/work"),
	} {
		project, events, err := twoRootProject(t).AddRoot(root, at)

		require.NoError(t, err, name)
		require.Len(t, events, 1, name)
		require.Equal(t, []domain.RootID{"shop", "docs", "web"}, rootIDs(project), name)
	}
}

func TestProject_AddRootRefusesATakenNameAndTheSameFolder(t *testing.T) {
	project := twoRootProject(t)
	for name, root := range map[string]domain.Root{
		"the same name":        repositoryRoot(t, "docs", "/work/other", "main"),
		"the same folder":      repositoryRoot(t, "again", "/work/shop", "main"),
		"another branch of it": repositoryRoot(t, "again", "/work/shop", "release"),
	} {
		_, events, err := project.AddRoot(root, at)
		require.ErrorIs(t, err, domain.ErrConflict, name)
		require.Empty(t, events, name)
	}
	_, _, err := project.AddRoot(repositoryRoot(t, "", "/work/api", "main"), at)
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestProject_ARemovedRootStaysKnownToTheWorkThatUsesItAndIsGoneForNewWork(t *testing.T) {
	project := twoRootProject(t)
	base, err := domain.ParseGitHash(strings.Repeat("a", 40))
	require.NoError(t, err)
	unstarted := goalTaskIn(t, domain.TaskStateReady)
	started, _, err := unstarted.Start("erlich", "11111111-1111-4111-8111-111111111111", domain.NewPin([]domain.RootCommit{{Root: "shop", Commit: base}, {Root: "docs", Commit: base}}), at)
	require.NoError(t, err)
	idsOf := func(roots []domain.Root) []domain.RootID {
		var out []domain.RootID
		for _, r := range roots {
			out = append(out, r.ID())
		}
		return out
	}

	project, _, err = project.RemoveRoot("docs", at)
	require.NoError(t, err)
	project, _, err = project.AddRoot(repositoryRoot(t, "api", "/work/api", "main"), at)
	require.NoError(t, err)

	require.Equal(t, []domain.RootID{"shop", "api"}, rootIDs(project))
	require.Equal(t, []domain.RootID{"shop", "docs", "api"}, idsOf(project.KnownRoots()))
	require.Equal(t, []domain.RootID{"shop", "docs"}, idsOf(project.RootsOf(started)), "a started task keeps the roots it started with")
	require.Equal(t, []domain.RootID{"shop", "api"}, idsOf(project.RootsOf(unstarted)))
	require.Equal(t, project, domain.RestoreProject(project.Snapshot()))
	docs, ok := project.Root("docs")
	require.True(t, ok)
	require.True(t, docs.Removed())
	_, _, err = project.RemoveRoot("docs", at)
	require.ErrorIs(t, err, domain.ErrInvalid, "it is already gone")
	_, _, err = project.ChangeRoot("docs", docs.Branch(), at)
	require.ErrorIs(t, err, domain.ErrInvalid)

	back, events, err := project.AddRoot(repositoryRoot(t, "handbook", "/work/docs", "main"), at)
	require.NoError(t, err)
	require.Equal(t, []domain.RootID{"shop", "api", "docs"}, idsOf(back.KnownRoots()), "the same repository comes back under the name its work knows")
	require.Equal(t, domain.RootID("docs"), events[0].(domain.ProjectRootAdded).Root)
	require.Equal(t, []domain.RootID{"shop", "api"}, rootIDs(project), "the change made a new value")
}

func TestProject_FreeRootIDCountsPastTheNamesInUse(t *testing.T) {
	project := twoRootProject(t)
	long := strings.Repeat("a", 40)
	project, _, err := project.AddRoot(repositoryRoot(t, long, "/work/"+long, "main"), at)
	require.NoError(t, err)

	for path, want := range map[string]domain.RootID{
		"/other/api":     "api",
		"/other/docs":    "docs-2",
		"/other/" + long: domain.RootID(strings.Repeat("a", 38) + "-2"),
	} {
		repository, err := domain.ParseRepository(path)
		require.NoError(t, err)
		require.Equal(t, want, project.FreeRootID(repository), path)
	}
	second, _, err := project.AddRoot(repositoryRoot(t, "docs-2", "/other/docs", "main"), at)
	require.NoError(t, err)
	third, err := domain.ParseRepository("/third/docs")
	require.NoError(t, err)
	require.Equal(t, domain.RootID("docs-3"), second.FreeRootID(third))
}

func TestTask_ScopeOfATaskThatStartedOnSeveralRootsPutsAPathWithoutARootInTheHomeRoot(t *testing.T) {
	base, err := domain.ParseGitHash(strings.Repeat("a", 40))
	require.NoError(t, err)
	snap := goalTaskIn(t, domain.TaskStateReady).Snapshot()
	snap.Contract.Scope = []string{"src/**", "docs/**", "**/*.md", "*/go.mod", "README.md"}
	scopeOn := func(roots ...domain.RootID) []string {
		var bases []domain.RootCommit
		for _, root := range roots {
			bases = append(bases, domain.RootCommit{Root: root, Commit: base})
		}
		ready, err := domain.RestoreTask(snap)
		require.NoError(t, err)
		started, _, err := ready.Start("erlich", "11111111-1111-4111-8111-111111111111", domain.NewPin(bases), at)
		require.NoError(t, err)
		var out []string
		for _, p := range started.Scope() {
			out = append(out, p.String())
		}
		return out
	}

	require.Equal(t, []string{"src/**", "docs/**", "**/*.md", "*/go.mod", "README.md"}, scopeOn("shop"))
	require.Equal(t, []string{"shop/src/**", "docs/**", "**/*.md", "*/go.mod", "shop/README.md"}, scopeOn("shop", "docs"))
}

func TestProject_RemoveRootKeepsTheHomeRootAndRefusesAnUnknownOne(t *testing.T) {
	project := twoRootProject(t)

	_, _, err := project.RemoveRoot("shop", at)
	require.ErrorIs(t, err, domain.ErrConflict, "the home root is where every run starts")
	_, _, err = project.RemoveRoot("nowhere", at)
	require.ErrorIs(t, err, domain.ErrInvalid)

	removed, events, err := project.RemoveRoot("docs", at)
	require.NoError(t, err)
	require.Equal(t, []domain.Event{domain.ProjectRootRemoved{ProjectID: project.ID(), Root: "docs", At: at}}, events)
	require.Equal(t, []domain.RootID{"shop"}, rootIDs(removed))
	require.Equal(t, []domain.RootID{"shop", "docs"}, rootIDs(project), "the change made a new value")
}

func TestProject_ChangeRootMovesTheBranchOnceAndOnlyOfThatRoot(t *testing.T) {
	project := twoRootProject(t)
	release, err := domain.ParseBranch("release")
	require.NoError(t, err)

	changed, events, err := project.ChangeRoot("docs", release, at)

	require.NoError(t, err)
	require.Equal(t, []domain.Event{domain.ProjectRootChanged{ProjectID: project.ID(), Root: "docs", Branch: "release", At: at}}, events)
	docs, _ := changed.Root("docs")
	require.Equal(t, release, docs.Branch())
	require.Equal(t, "main", changed.Home().Branch().String())
	_, again, err := changed.ChangeRoot("docs", release, at)
	require.NoError(t, err)
	require.Empty(t, again, "the same branch writes nothing")
	_, _, err = project.ChangeRoot("nowhere", release, at)
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestOutsideTheEngine_RefusesTheAppsFolderWhatHoldsItAndWhatIsInsideIt(t *testing.T) {
	for _, path := range []string{"/Users/u/.scv", "/Users/u", "/", "/Users/u/.scv/vault"} {
		repository, err := domain.ParseRepository(path)
		require.NoError(t, err)
		require.ErrorIs(t, domain.OutsideTheEngine(repository, "/Users/u/.scv"), domain.ErrInvalid, path)
	}
	for _, path := range []string{"/Users/u/dev/shop", "/Users/u/.scvx", "/Users/zed"} {
		repository, err := domain.ParseRepository(path)
		require.NoError(t, err)
		require.NoError(t, domain.OutsideTheEngine(repository, "/Users/u/.scv"), path)
	}
}

func TestRemoteKey_TheSpellingsOfOneRemoteAreOneKeyAndOtherRemotesAreNot(t *testing.T) {
	same := []string{
		"git@github.com:pied-piper/web.git",
		"ssh://git@github.com/pied-piper/web",
		"https://github.com/pied-piper/web.git",
		"https://owner@GitHub.com/pied-piper/web/",
		"github.com:pied-piper/web",
	}
	for _, remote := range same {
		require.Equal(t, "github.com/pied-piper/web", domain.RemoteKey(remote), remote)
	}
	for _, other := range []string{"git@github.com:pied-piper/api.git", "https://gitlab.com/pied-piper/web.git", "/srv/git/web.git", `C:\git\web`, ""} {
		require.NotEqual(t, "github.com/pied-piper/web", domain.RemoteKey(other), other)
	}
	require.Equal(t, "/srv/git/web", domain.RemoteKey("/srv/git/web.git/"), "a local remote is its path")
}
