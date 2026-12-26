package domain_test

import (
	"fmt"
	"io/fs"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func manifestOf(t *testing.T, entries ...domain.ManifestEntry) domain.Manifest {
	t.Helper()
	m, err := domain.NewManifest(entries)
	require.NoError(t, err)
	return m
}

func folderRoot(t *testing.T, id, path string) domain.Root {
	t.Helper()
	folder, err := domain.ParseRepository(path)
	require.NoError(t, err)
	return domain.NewFolderRoot(domain.RootID(id), folder)
}

func TestManifest_TheDifferenceNamesExactlyTheFilesAddedChangedAndRemoved(t *testing.T) {
	before := manifestOf(t,
		domain.ManifestEntry{Path: "notes/a.md", Size: 10, ModTime: 1, Mode: 0o644},
		domain.ManifestEntry{Path: "notes/b.md", Size: 10, ModTime: 1, Mode: 0o644},
		domain.ManifestEntry{Path: "run.sh", Size: 5, ModTime: 1, Mode: 0o644},
		domain.ManifestEntry{Path: "same.txt", Size: 3, ModTime: 1, Mode: 0o644},
	)
	after := manifestOf(t,
		domain.ManifestEntry{Path: "same.txt", Size: 3, ModTime: 1, Mode: 0o644},
		domain.ManifestEntry{Path: "run.sh", Size: 5, ModTime: 1, Mode: 0o755},
		domain.ManifestEntry{Path: "notes/c.md", Size: 1, ModTime: 2, Mode: 0o644},
		domain.ManifestEntry{Path: "notes/a.md", Size: 10, ModTime: 2, Mode: 0o644},
	)

	changes := before.Diff(after)

	require.Equal(t, domain.FolderChanges{Added: []string{"notes/c.md"}, Changed: []string{"notes/a.md", "run.sh"}, Removed: []string{"notes/b.md"}}, changes)
	require.Equal(t, []domain.FileChange{{Path: "notes/c.md", Kind: domain.ChangeAdded}, {Path: "notes/a.md", Kind: domain.ChangeModified}, {Path: "run.sh", Kind: domain.ChangeModified}, {Path: "notes/b.md", Kind: domain.ChangeDeleted}}, changes.FileChanges())
	require.True(t, before.Diff(before).IsZero())
	require.Equal(t, domain.Subject{}, domain.FolderSubject(before, before.Diff(before)), "no change is no subject")
	require.NotEqual(t, before.Digest(), after.Digest())
	require.NotEqual(t, domain.Subject{}, domain.FolderSubject(after, changes))
}

func TestManifest_RefusesAPathOutsideTheFolderAPathTwiceAndTooManyFiles(t *testing.T) {
	for _, p := range []string{"", ".", "..", "../x", "/etc/passwd", "a//b", "a/../b", "./a"} {
		_, err := domain.NewManifest([]domain.ManifestEntry{{Path: p}})
		require.ErrorIs(t, err, domain.ErrInvalid, p)
	}
	_, err := domain.NewManifest([]domain.ManifestEntry{{Path: "a"}, {Path: "a", Size: 1}})
	require.ErrorIs(t, err, domain.ErrInvalid)
	_, err = domain.NewManifest(make([]domain.ManifestEntry, domain.MaxManifestEntries+1))
	require.ErrorContains(t, err, "more than 200000 files")
}

func TestFolderChanges_ListAtMost500PathsAndCountTheRest(t *testing.T) {
	var entries []domain.ManifestEntry
	for i := range 700 {
		entries = append(entries, domain.ManifestEntry{Path: fmt.Sprintf("f%04d", i), Mode: fs.FileMode(0o644)})
	}

	changes := manifestOf(t).Diff(manifestOf(t, entries...))

	require.Len(t, changes.Added, domain.MaxListedChanges)
	require.Equal(t, 200, changes.Left)
	require.Equal(t, 700, changes.Count())
}

func TestFolderChanges_AnEditAndARemovalAreNamedBeforeTheFilesAdded(t *testing.T) {
	before := []domain.ManifestEntry{{Path: "zz/plan.md", Size: 1, Mode: 0o644}, {Path: "zz/old.md", Size: 1, Mode: 0o644}}
	after := []domain.ManifestEntry{{Path: "zz/plan.md", Size: 2, Mode: 0o644}}
	for i := range 2000 {
		after = append(after, domain.ManifestEntry{Path: fmt.Sprintf("a/f%04d", i), Mode: 0o644})
	}

	changes := manifestOf(t, before...).Diff(manifestOf(t, after...))

	require.Equal(t, []string{"zz/plan.md"}, changes.Changed)
	require.Equal(t, []string{"zz/old.md"}, changes.Removed)
	require.Len(t, changes.Added, domain.MaxListedChanges-2)
	require.Equal(t, 2000-(domain.MaxListedChanges-2), changes.Left)
	require.Equal(t, 2002, changes.Count())
}

func TestDelivery_AFolderRootListsItsChangesAndOnlyRepositoryChangesAreOnABranch(t *testing.T) {
	after := manifestOf(t, domain.ManifestEntry{Path: "a.md", Size: 1, ModTime: 2, Mode: 0o644})
	changes := manifestOf(t).Diff(after)
	folder := domain.RootSubject{Root: "notes", Subject: domain.FolderSubject(after, changes), Changes: changes}

	only, err := domain.NewDelivery([]domain.RootSubject{folder})
	require.NoError(t, err)
	mixed, err := domain.NewDelivery([]domain.RootSubject{{Root: "repo", Subject: subjectB(t)}, folder})
	require.NoError(t, err)

	require.True(t, only.InFolders())
	require.False(t, only.OnBranch())
	require.True(t, mixed.OnBranch())
	require.False(t, mixed.InFolders())
	_, err = domain.NewDelivery([]domain.RootSubject{{Root: "notes", Changes: changes}})
	require.ErrorIs(t, err, domain.ErrInvalid, "a folder's changes need its subject")
	_, err = domain.NewDelivery([]domain.RootSubject{{Root: "notes", Subject: folder.Subject, Changes: domain.FolderChanges{Added: []string{"../out"}}}})
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestTask_AStandaloneTaskThatChangedOnlyFoldersIsDoneWhenVerifiedAndAGoalOfOnlyFoldersIsPublished(t *testing.T) {
	active := taskIn(t, domain.TaskStateActive)
	after := manifestOf(t, domain.ManifestEntry{Path: "a.md", Size: 1, ModTime: 2, Mode: 0o644})
	changes := manifestOf(t).Diff(after)
	delivery, err := domain.NewDelivery([]domain.RootSubject{{Root: "repo", Subject: domain.FolderSubject(after, changes), Changes: changes}})
	require.NoError(t, err)
	submitted, _, err := active.SubmitDelivery(runID("r1"), delivery, fullChecklist(), at)
	require.NoError(t, err)
	profile := goodProfile(t)

	settled, events, err := submitted.Settle(profile, passReceipts(t, profile, delivery.Subject(), ""), at)

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateDone, settled.State())
	require.Equal(t, []string{"task.verified", "task.landed"}, eventNames(events))
	require.Empty(t, events[1].(domain.TaskLanded).Landings, "nothing was pushed")

	running := goalIn(t, domain.GoalStateRunning)
	inFolders := domain.GoalTaskOutcome{State: domain.TaskStateDone, Kind: domain.KindCode, InFolders: true}
	published, events, err := running.Finish([]domain.GoalTaskOutcome{inFolders, inFolders}, at)
	require.NoError(t, err)
	require.True(t, published.Published())
	require.Equal(t, []string{"goal.published"}, eventNames(events))
	ready, _, err := running.Finish([]domain.GoalTaskOutcome{inFolders, {State: domain.TaskStateDone, Kind: domain.KindCode}}, at)
	require.NoError(t, err)
	require.Equal(t, domain.GoalStateReadyToShip, ready.State(), "a repository task of the goal still ships")
}

func TestFolderRoot_HasNoBranchToMoveAndHoldsARepositoryButNotAnotherFolder(t *testing.T) {
	notes := folderRoot(t, "notes", "/home/me/notes")
	require.True(t, notes.IsFolder())
	require.Equal(t, domain.RootFolder, notes.Kind())
	name, err := domain.ParseName("Notes")
	require.NoError(t, err)
	project, _ := domain.AddProject("p1", name, notes, at)

	_, _, err = project.ChangeRoot("notes", repositoryRoot(t, "notes", "/home/me/notes", "main").Branch(), at)
	require.ErrorContains(t, err, "is a folder, so it has no branch")
	_, _, err = project.AddRoot(repositoryRoot(t, "inner", "/home/me/notes/site", "main"), at)
	require.NoError(t, err)
	_, _, err = project.AddRoot(folderRoot(t, "inner", "/home/me/notes/site"), at)
	require.ErrorIs(t, err, domain.ErrConflict, "a change in it would be listed twice")
	kind, err := domain.ParseRootKind("folder")
	require.NoError(t, err)
	require.Equal(t, domain.RootFolder, kind)
	_, err = domain.ParseRootKind("plain")
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestProfileFor_AFolderRootHasNoArtifactCheckEvenInADocumentTask(t *testing.T) {
	folders := []domain.Root{folderRoot(t, "notes", "/home/me/notes")}
	mixed := []domain.Root{repositoryRoot(t, "site", "/work/site", "main"), folderRoot(t, "notes", "/home/me/notes")}

	require.Equal(t, []domain.GateKind{domain.GateDiffGuard, domain.GateChecklist, domain.GateReview}, kindsOf(domain.ProfileFor(domain.KindCode, folders, domain.ReviewChoice{})))
	require.Equal(t, []domain.GateKind{domain.GateDiffGuard, domain.GateChecklist, domain.GateReview}, kindsOf(domain.ProfileFor(domain.KindDocument, folders, domain.ReviewChoice{})))
	require.Equal(t, []domain.GateKind{domain.GateDiffGuard, domain.GateDiffGuard, domain.GateChecklist, domain.GateArtifact, domain.GateReview}, kindsOf(domain.ProfileFor(domain.KindDocument, mixed, domain.ReviewChoice{})))
}

func kindsOf(p domain.GateProfile) []domain.GateKind {
	var out []domain.GateKind
	for _, g := range p.Gates() {
		out = append(out, g.Kind())
	}
	return out
}

func eventNames(events []domain.Event) []string {
	var out []string
	for _, e := range events {
		out = append(out, e.EventName())
	}
	return out
}
