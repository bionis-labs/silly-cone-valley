package review_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/review"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

func (r *rig) withRoots(t *testing.T, names ...string) domain.Project {
	t.Helper()
	project := r.project
	for _, name := range names {
		repository, err := domain.ParseRepository("/home/me/" + name)
		require.NoError(t, err)
		branch, _ := domain.ParseBranch("main")
		project, _, err = project.AddRoot(domain.NewRepositoryRoot(domain.RootID(name), repository, branch), at)
		require.NoError(t, err)
	}
	return project
}

func (r *rig) deliveredOver(t *testing.T, tk domain.Task, delivered []domain.RootSubject) domain.Task {
	t.Helper()
	snap := tk.Snapshot()
	var bases []domain.RootCommit
	for _, d := range delivered {
		bases = append(bases, domain.RootCommit{Root: d.Root, Commit: hash(1000)})
	}
	snap.Pin = domain.NewPin(bases)
	var err error
	snap.Delivery, err = domain.NewDelivery(delivered)
	require.NoError(t, err)
	moved, err := domain.RestoreTask(snap)
	require.NoError(t, err)
	require.NoError(t, r.store.SaveTask(t.Context(), moved))
	return moved
}

func TestReview_ATaskOfSeveralRootsIsReviewedInEachChangedRootsCheckoutWithPathsThatStartWithTheRoot(t *testing.T) {
	r := newRig(t)
	project := r.withRoots(t, "docs", "web")
	tk := r.deliveredOver(t, r.standalone(t, 1, "dinesh"), []domain.RootSubject{{Root: "repo", Subject: subject(101)}, {Root: "docs"}, {Root: "web", Subject: subject(201)}})
	r.git.changes[subject(101).Commit()] = []domain.FileChange{change("api.go", domain.ChangeModified, 3, 1)}
	r.git.changes[subject(201).Commit()] = []domain.FileChange{change("app.ts", domain.ChangeAdded, 9, 0)}
	r.git.diffs[subject(101).Commit()] = task.Diff{Text: diffText(map[string]string{"api.go": "+ok\n"}, "api.go")}
	r.git.diffs[subject(201).Commit()] = task.Diff{Text: diffText(map[string]string{"app.ts": "+hi\n"}, "app.ts")}
	req := r.request(t, tk, domain.Goal{})
	req.Places = review.PlacesOf(tk, project)
	var brief review.Brief
	var page review.DiffPage
	var refused, ack error

	r.whileReviewing(t, req, func(agent review.Agent, id domain.RunID) {
		var err error
		brief, err = agent.Brief(context.Background(), id)
		require.NoError(t, err)
		page, err = agent.Diff(context.Background(), id, review.DiffQuery{Path: "web/app.ts"})
		require.NoError(t, err)
		unchanged := approval()
		unchanged.Categories[0].Evidence = evidence("docs/readme.md")
		_, refused = agent.Verdict(context.Background(), id, unchanged)
		cited := approval()
		for i := range cited.Categories {
			cited.Categories[i].Evidence = evidence("web/app.ts")
		}
		_, ack = agent.Verdict(context.Background(), id, cited)
	})

	started, _, _ := r.runs.snapshot()
	repoLook, webLook := mustRepository(t, "/home/me/repo").Look(review.LookPrefix+tk.ID().String()+"-"+subject(101).Commit().String()), mustRepository(t, "/home/me/web").Look(review.LookPrefix+tk.ID().String()+"-"+subject(201).Commit().String())
	require.Equal(t, repoLook, started[0].Workspace, "the first changed root is the folder the reviewer works in")
	require.Equal(t, []domain.RootPlace{{Root: "repo", Folder: repoLook}, {Root: "web", Folder: webLook}}, started[0].Roots, "every changed root goes to the run, the first as its folder")
	reviewer := run.TaskRun{}.InRoots(started[0].Roots)
	require.Equal(t, []string{webLook}, reviewer.AddDirs, "every other changed root is an added folder")
	require.Contains(t, reviewer.Env, "CLAUDE_CODE_ADDITIONAL_DIRECTORIES_CLAUDE_MD=1", "the reviewer reads every root's CLAUDE.md, as the builder did")
	require.Contains(t, started[0].Prompt, "- docs: unchanged, nothing to review there")
	require.Contains(t, started[0].Prompt, "- web: "+webLook+", commit "+subject(201).Commit().String())
	require.Equal(t, []task.FileStat{{Path: "repo/api.go", Kind: domain.ChangeModified, Added: 3, Removed: 1}, {Path: "web/app.ts", Kind: domain.ChangeAdded, Added: 9}}, brief.Changed)
	require.Equal(t, []review.BriefRoot{{Root: "repo", Folder: repoLook, Commit: subject(101).Commit().String()}, {Root: "docs"}, {Root: "web", Folder: webLook, Commit: subject(201).Commit().String()}}, brief.Roots)
	require.Contains(t, page.Text, "diff --git a/web/app.ts b/web/app.ts\n--- a/web/app.ts\n+++ b/web/app.ts\n+hi")
	require.ErrorIs(t, refused, domain.ErrInvalid)
	require.ErrorContains(t, refused, "the root docs did not change")
	require.NoError(t, ack)
	require.Contains(t, r.git.counted, "/home/me/web@"+subject(201).Commit().String()+":app.ts", "a cited path is counted in its own root's commit")
}

func TestReview_AFolderRootIsReviewedInPlaceFromWhatChangedWithNoCheckout(t *testing.T) {
	r := newRig(t)
	notes := mustRepository(t, "/home/me/notes")
	project, _, err := r.project.AddRoot(domain.NewFolderRoot("notes", notes), at)
	require.NoError(t, err)
	changes := domain.FolderChanges{Added: []string{"plan.md"}, Removed: []string{"old.md"}}
	after, err := domain.NewManifest([]domain.ManifestEntry{{Path: "plan.md", Size: 4, ModTime: 2, Mode: 0o644}})
	require.NoError(t, err)
	tk := r.deliveredOver(t, r.standalone(t, 1, "dinesh"), []domain.RootSubject{{Root: "repo"}, {Root: "notes", Subject: domain.FolderSubject(after, changes), Changes: changes}})
	r.git.files = map[string]int{"plan.md": 4}
	req := r.request(t, tk, domain.Goal{})
	req.Places = review.PlacesOf(tk, project)
	var brief review.Brief
	var page review.DiffPage
	var ack error

	r.whileReviewing(t, req, func(agent review.Agent, id domain.RunID) {
		var err error
		brief, err = agent.Brief(context.Background(), id)
		require.NoError(t, err)
		page, err = agent.Diff(context.Background(), id, review.DiffQuery{})
		require.NoError(t, err)
		cited := approval()
		for i := range cited.Categories {
			cited.Categories[i].Evidence = evidence("notes/plan.md")
		}
		_, ack = agent.Verdict(context.Background(), id, cited)
	})

	started, _, _ := r.runs.snapshot()
	require.Empty(t, r.git.looked, "a folder root is not checked out")
	require.Equal(t, "/home/me/notes", started[0].Workspace)
	require.Equal(t, []domain.RootPlace{{Root: "notes", Folder: "/home/me/notes", InPlace: true}}, started[0].Roots)
	require.True(t, run.TaskRun{}.InRoots(started[0].Roots).InPlace, "the reviewer shares the folder with the builders")
	require.Contains(t, started[0].Prompt, "- notes: /home/me/notes, the owner's own folder, changed in place (no commit)")
	require.Contains(t, started[0].Prompt, "up to 256 KiB in all")
	require.Equal(t, []task.FileStat{{Path: "notes/plan.md", Kind: domain.ChangeAdded}, {Path: "notes/old.md", Kind: domain.ChangeDeleted}}, brief.Changed)
	require.Equal(t, []review.BriefRoot{{Root: "repo"}, {Root: "notes", Folder: "/home/me/notes"}}, brief.Roots)
	require.Contains(t, page.Text, "diff --git a/notes/plan.md b/notes/plan.md\n+added")
	require.Equal(t, []string{"/home/me/notes against /home/me/repo/.scv/backup/" + tk.ID().String() + "/notes"}, r.git.folderDiffs)
	require.NoError(t, ack)
	require.Contains(t, r.git.counted, "/home/me/notes:plan.md", "a cited path is counted in the folder itself")
}

func mustRepository(t *testing.T, path string) domain.Repository {
	t.Helper()
	repository, err := domain.ParseRepository(path)
	require.NoError(t, err)
	return repository
}
