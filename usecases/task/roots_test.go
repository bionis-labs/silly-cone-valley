package task_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

func rootIDsOf(view task.ProjectView) []string {
	var out []string
	for _, r := range view.Roots {
		out = append(out, r.ID)
	}
	return out
}

func TestAddProject_TheRepositoryBecomesTheHomeRootNamedAfterItsFolder(t *testing.T) {
	r := newSiteRig(t)

	view, err := r.add(t)

	require.NoError(t, err)
	require.Equal(t, []string{"site"}, rootIDsOf(view))
	require.Equal(t, task.RootView{ID: "site", Kind: "repository", Path: "/home/me/site", Branch: "main"}, view.Roots[0])
}

func TestAddRoot_AddsARepositoryAfterTheHomeRoot(t *testing.T) {
	r := newSiteRig(t)
	project, err := r.add(t)
	require.NoError(t, err)

	view, err := r.svc.AddRoot(t.Context(), task.AddRootInput{ProjectID: project.ID, Repository: "/home/me/Docs Site", Branch: "trunk"})

	require.NoError(t, err)
	require.Equal(t, []string{"site", "docs-site"}, rootIDsOf(view))
	require.Equal(t, "/home/me/site", view.Roots[0].Path, "the home root stays first")
	require.Equal(t, "trunk", view.Roots[1].Branch)
	require.Equal(t, []string{"project.added", "project.root_added"}, r.events(t))
	board, err := r.svc.Board(t.Context())
	require.NoError(t, err)
	require.Equal(t, view.Roots, board.Projects[0].Roots)
}

func TestAddRoot_RefusesTheSameRepositoryAndBranchTwiceAPlainFolderInItAndTheAppsOwnFolder(t *testing.T) {
	r := newSiteRig(t)
	r.svc = r.svc.WithEngineRoot("/home/me/.scv").WithIdentity(identities{"/home/me/site": "/home/me/site/.git", "/home/me/site/src": "/home/me/site/.git", "/home/me/site/web": "/home/me/site/web/.git"})
	project, err := r.add(t)
	require.NoError(t, err)
	add := func(path, branch, id string) error {
		_, err := r.svc.AddRoot(t.Context(), task.AddRootInput{ProjectID: project.ID, Root: id, Repository: path, Branch: branch})
		return err
	}

	require.ErrorContains(t, add("/home/me/site", "main", "again"), "already a root of a project")
	require.ErrorContains(t, add("/home/me/site/src", "main", ""), "already a root of a project", "a folder the home repository tracks is not a repository of its own")
	require.ErrorContains(t, add("/home/me/site/src", "release", ""), "the same git repository as the root site")
	require.ErrorContains(t, add("/home/me/.scv", "main", ""), "the app's own folder")
	require.ErrorContains(t, add("/home/me", "main", "me"), "the app's own folder")
	require.ErrorIs(t, add("/home/me/api", "main", "Not An ID"), domain.ErrInvalid)
	require.ErrorIs(t, add("/home/me/site", "release", "release"), domain.ErrConflict, "another branch of the home root's folder is the same folder")
	require.NoError(t, add("/home/me/api", "main", ""))
	require.NoError(t, add("/home/me/site/web", "main", ""), "a repository of its own inside the home repository")
}

func TestRemoveRoot_TakesAnAddedRootAwayAndKeepsTheHomeRoot(t *testing.T) {
	r := newSiteRig(t)
	project, err := r.add(t)
	require.NoError(t, err)
	_, err = r.svc.AddRoot(t.Context(), task.AddRootInput{ProjectID: project.ID, Repository: "/home/me/docs", Branch: "main"})
	require.NoError(t, err)

	_, err = r.svc.RemoveRoot(t.Context(), task.RootInput{ProjectID: project.ID, Root: "site"})
	require.ErrorIs(t, err, domain.ErrConflict)
	require.ErrorContains(t, err, "home root")
	_, err = r.svc.RemoveRoot(t.Context(), task.RootInput{ProjectID: project.ID, Root: "nowhere"})
	require.ErrorIs(t, err, domain.ErrInvalid)
	view, err := r.svc.RemoveRoot(t.Context(), task.RootInput{ProjectID: project.ID, Root: "docs"})

	require.NoError(t, err)
	require.Equal(t, []string{"site"}, rootIDsOf(view))
}

func TestSetRoot_MovesARootToAnotherBranch(t *testing.T) {
	r := newSiteRig(t)
	project, err := r.add(t)
	require.NoError(t, err)

	view, err := r.svc.SetRoot(t.Context(), task.SetRootInput{ProjectID: project.ID, Root: "site", Branch: "release"})

	require.NoError(t, err)
	require.Equal(t, "release", view.Roots[0].Branch)
	_, err = r.svc.SetRoot(t.Context(), task.SetRootInput{ProjectID: project.ID, Root: "site", Branch: "bad branch name"})
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestRootChanges_ApplyWhileATaskOfTheProjectIsWorking(t *testing.T) {
	r := newSiteRig(t)
	project, err := r.add(t)
	require.NoError(t, err)
	draft, err := r.svc.CreateTask(t.Context(), task.CreateTaskInput{ProjectID: project.ID, Contract: goodContract()})
	require.NoError(t, err)
	id, _ := domain.ParseTaskID(draft.ID)
	base, _ := domain.ParseGitHash(commitA)
	started, err := r.store.UpdateTask(t.Context(), id, func(current domain.Task) (domain.Task, []domain.Event, error) {
		ready, _, err := current.MakeReady(r.env.now)
		if err != nil {
			return current, nil, err
		}
		return ready.Start("erlich", "11111111-1111-4111-8111-111111111111", domain.NewPin([]domain.RootCommit{{Root: "site", Commit: base}}), r.env.now)
	})
	require.NoError(t, err)

	_, err = r.svc.AddRoot(t.Context(), task.AddRootInput{ProjectID: project.ID, Repository: "/home/me/docs", Branch: "main"})
	require.NoError(t, err)
	_, err = r.svc.SetRoot(t.Context(), task.SetRootInput{ProjectID: project.ID, Root: "site", Branch: "release"})
	require.NoError(t, err)
	stored, err := r.store.GetProject(t.Context(), started.ProjectID())
	require.NoError(t, err)
	require.Len(t, stored.Roots(), 2)
	require.Len(t, stored.RootsOf(started), 1, "the task at work keeps the roots it started with")
	view, err := r.svc.RemoveRoot(t.Context(), task.RootInput{ProjectID: project.ID, Root: "docs"})
	require.NoError(t, err)
	require.Equal(t, []string{"site"}, rootIDsOf(view))
}

func TestAddRoot_ARepositoryWhoseFolderNameIsTakenGetsAFreeNameAndATypedNameIsKeptAsTyped(t *testing.T) {
	r := newSiteRig(t)
	project, err := r.add(t)
	require.NoError(t, err)

	view, err := r.svc.AddRoot(t.Context(), task.AddRootInput{ProjectID: project.ID, Repository: "/home/me/other/site", Branch: "main"})
	require.NoError(t, err)
	require.Equal(t, []string{"site", "site-2"}, rootIDsOf(view))
	_, err = r.svc.AddRoot(t.Context(), task.AddRootInput{ProjectID: project.ID, Root: "site", Repository: "/home/me/third/site", Branch: "main"})
	require.ErrorContains(t, err, "already has a root named site")
}

type clones struct {
	identities
	remotes map[string]string
}

func (c clones) Remote(_ context.Context, repository domain.Repository) (string, error) {
	return c.remotes[repository.String()], nil
}

func TestAddRoot_RefusesALinkedWorktreeOfAnotherRootAndAFolderThatPushesToTheSameRemote(t *testing.T) {
	r := newSiteRig(t)
	r.svc = r.svc.WithIdentity(clones{
		identities: identities{"/home/me/site": "/home/me/site/.git", "/home/me/site-release": "/home/me/site/.git", "/home/me/site-copy": "/home/me/site-copy/.git", "/home/me/api": "/home/me/api/.git"},
		remotes:    map[string]string{"/home/me/site": "git@github.com:pied-piper/site.git", "/home/me/site-copy": "https://github.com/pied-piper/site", "/home/me/api": "git@github.com:pied-piper/api.git"},
	})
	project, err := r.add(t)
	require.NoError(t, err)
	add := func(path string) error {
		_, err := r.svc.AddRoot(t.Context(), task.AddRootInput{ProjectID: project.ID, Repository: path, Branch: "release"})
		return err
	}

	require.EqualError(t, add("/home/me/site-release"), "conflict: /home/me/site-release is the same git repository as the root site of this project. A project holds each repository once; to work on another branch, move that root.")
	require.EqualError(t, add("/home/me/site-copy"), "conflict: /home/me/site-copy pushes to the same remote as the root site of this project, so their goal branches would meet there. Add only one of them.")
	require.NoError(t, add("/home/me/api"))
}

type staleBoard struct {
	*memory.Store
	board task.Snapshot
}

func (s staleBoard) Board(context.Context) (task.Snapshot, error) { return s.board, nil }

func TestAddProject_AFolderBecomesAFolderHomeRootWithNoBranch(t *testing.T) {
	r := newSiteRig(t)
	r.svc = r.svc.WithEngineRoot("/home/me/.scv")

	plain, err := r.svc.AddProject(t.Context(), task.AddProjectInput{Name: "Notes", Kind: "folder", Repository: "/home/me/notes"})
	require.NoError(t, err)

	require.Equal(t, task.RootView{ID: "notes", Kind: "folder", Path: "/home/me/notes"}, plain.Roots[0])
	_, err = r.svc.AddRoot(t.Context(), task.AddRootInput{ProjectID: plain.ID, Repository: "/home/me/api", Branch: "main"})
	require.NoError(t, err, "a repository root may join a folder project")
}

func TestAddRoot_AFolderIsRefusedWithABranchInsideTheAppAtTheTopOfARepositoryOrAlreadyAnotherProjectsFolder(t *testing.T) {
	r := newSiteRig(t)
	r.svc = r.svc.WithEngineRoot("/home/me/.scv")
	project, err := r.add(t)
	require.NoError(t, err)
	_, err = r.svc.AddProject(t.Context(), task.AddProjectInput{Name: "Notes", Kind: "folder", Repository: "/home/me/notes"})
	require.NoError(t, err)
	add := func(path, branch string) error {
		_, err := r.svc.AddRoot(t.Context(), task.AddRootInput{ProjectID: project.ID, Kind: "folder", Repository: path, Branch: branch})
		return err
	}

	require.ErrorContains(t, add("/home/me/docs", "main"), "a folder has no branch")
	require.ErrorContains(t, add("/home/me/.scv/x", ""), "the app's own folder")
	require.ErrorContains(t, add("/home/me/notes", ""), "this folder is already the root notes of the project Notes")
	_, err = r.svc.AddRoot(t.Context(), task.AddRootInput{ProjectID: project.ID, Kind: "plain", Repository: "/home/me/docs"})
	require.ErrorIs(t, err, domain.ErrInvalid)
	r.git.folderErr = fmt.Errorf("%w: /home/me/api", task.ErrRepositoryTop)
	require.ErrorContains(t, add("/home/me/api", ""), "/home/me/api is a git repository. Add it as a repository with its branch")
	r.git.folderErr = nil
	require.NoError(t, add("/home/me/docs", ""))
	require.NoError(t, add("/home/me/site/web", ""), "a folder inside the home repository")
}

func TestAddProject_FoldersAndRepositoriesOfOtherProjectsMaySitInsideOrAroundAProjectsFolder(t *testing.T) {
	r := newSiteRig(t)
	site, err := r.add(t)
	require.NoError(t, err)
	for _, in := range []task.AddProjectInput{
		{Name: "Development", Kind: "folder", Repository: "/home/me/dev"},
		{Name: "Shop", Repository: "/home/me/dev/shop", BaseBranch: "main"},
		{Name: "Notes", Kind: "folder", Repository: "/home/me/dev/notes"},
		{Name: "Recipes", Kind: "folder", Repository: "/home/me/dev/notes/recipes"},
		{Name: "Everything", Kind: "folder", Repository: "/home/me"},
	} {
		_, err := r.svc.AddProject(t.Context(), in)
		require.NoError(t, err, in.Name)
	}
	_, err = r.svc.AddRoot(t.Context(), task.AddRootInput{ProjectID: site.ID, Kind: "folder", Repository: "/home/me/dev/drafts"})
	require.NoError(t, err)

	_, err = r.svc.AddProject(t.Context(), task.AddProjectInput{Name: "Again", Kind: "folder", Repository: "/home/me/dev/notes"})
	require.EqualError(t, err, "conflict: this folder is already the root notes of the project Notes")
}

func TestReview_AFolderRootShowsItsChangesAgainstTheCopiesKeptInTheHomeRootsBackupFolder(t *testing.T) {
	r := newRig(t)
	view := r.draft(t)
	_, err := r.svc.AddRoot(t.Context(), task.AddRootInput{ProjectID: view.ProjectID, Kind: "folder", Repository: "/home/me/notes"})
	require.NoError(t, err)
	id, err := domain.ParseTaskID(view.ID)
	require.NoError(t, err)
	base, _ := domain.ParseGitHash(commitA)
	subject, err := domain.ParseSubject(commitB, treeB)
	require.NoError(t, err)
	before, err := domain.NewManifest([]domain.ManifestEntry{{Path: "plan.md", Size: 1, ModTime: 1, Mode: 0o644}})
	require.NoError(t, err)
	after, err := domain.NewManifest([]domain.ManifestEntry{{Path: "plan.md", Size: 2, ModTime: 2, Mode: 0o644}})
	require.NoError(t, err)
	changes := before.Diff(after)
	delivery, err := domain.NewDelivery([]domain.RootSubject{{Root: "repo", Subject: subject}, {Root: "notes", Subject: domain.FolderSubject(after, changes), Changes: changes}})
	require.NoError(t, err)
	_, err = r.store.UpdateTask(t.Context(), id, func(current domain.Task) (domain.Task, []domain.Event, error) {
		ready, _, err := current.MakeReady(r.env.now)
		if err != nil {
			return current, nil, err
		}
		started, _, err := ready.Start("erlich", "11111111-1111-4111-8111-111111111111", domain.NewPin([]domain.RootCommit{{Root: "repo", Commit: base}, {Root: "notes", Commit: before.Digest()}}), r.env.now)
		if err != nil {
			return current, nil, err
		}
		return started.SubmitDelivery("11111111-1111-4111-8111-111111111111", delivery, []domain.ChecklistEntry{
			{Criterion: "a1", Met: true, Evidence: "plan.md"}, {Criterion: "a2", Met: true, Evidence: "plan.md"},
		}, r.env.now)
	})
	require.NoError(t, err)

	review, err := r.svc.Review(t.Context(), view.ID)

	require.NoError(t, err)
	require.Equal(t, []string{"/home/me/repo " + commitA + ".." + commitB, "folder /home/me/notes backup /home/me/repo/.scv/backup/" + view.ID + "/notes"}, r.git.diffs)
	require.Contains(t, review.Text, "diff --git a/notes/plan.md b/notes/plan.md")
	require.Equal(t, task.FileStat{Path: "notes/plan.md", Kind: domain.ChangeModified}, review.Files[len(review.Files)-1])
}

type siteRig struct{ *rig }

func newSiteRig(t *testing.T) *siteRig { return &siteRig{newRig(t)} }

func (r *siteRig) add(t *testing.T) (task.ProjectView, error) {
	t.Helper()
	return r.svc.AddProject(t.Context(), task.AddProjectInput{Name: "Portfolio", Repository: "/home/me/site", BaseBranch: "main"})
}

type identities map[string]string

func (i identities) Identity(_ context.Context, repository domain.Repository) (string, error) {
	return i[repository.String()], nil
}

func (identities) Remote(context.Context, domain.Repository) (string, error) { return "", nil }

func TestAddProject_TheSameRepositoryUnderAnotherSpellingOfItsPathIsStillTheSameProject(t *testing.T) {
	r := newRig(t)
	svc := r.svc.WithIdentity(identities{"/home/me/site": "/real/site/.git", "/home/me/link-to-site": "/real/site/.git", "/home/me/other": "/real/other/.git"})
	add := func(repository, branch string) error {
		_, err := svc.AddProject(t.Context(), task.AddProjectInput{Name: "Site", Repository: repository, BaseBranch: branch})
		return err
	}

	require.NoError(t, add("/home/me/site", "main"))
	require.ErrorIs(t, add("/home/me/link-to-site", "main"), domain.ErrConflict, "a link to the same repository is the same project")
	require.NoError(t, add("/home/me/link-to-site", "release"), "another branch is another project")
	require.NoError(t, add("/home/me/other", "main"))
}
