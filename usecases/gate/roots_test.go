package gate_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/gate"
)

const commitWeb = "e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5"

func projectWith(t *testing.T, extra ...domain.Root) domain.Project {
	t.Helper()
	id, err := domain.ParseProjectID("5b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	require.NoError(t, err)
	name, err := domain.ParseName("shop")
	require.NoError(t, err)
	project, _ := domain.AddProject(id, name, rootAt(t, "repo"), at)
	for _, root := range extra {
		project, _, err = project.AddRoot(root, at)
		require.NoError(t, err)
	}
	return project
}

func twoRootRig(t *testing.T, repo, web domain.Subject) (*rig, gate.Job) {
	t.Helper()
	project := projectWith(t, rootAt(t, "docs"), rootAt(t, "web"))
	r := newRigOn(t, domain.ProfileFor(domain.KindCode, project.Roots(), domain.ReviewChoice{}), nil)
	base, err := domain.ParseGitHash(commitA)
	require.NoError(t, err)
	snap := r.task.Snapshot()
	snap.Pin = domain.NewPin([]domain.RootCommit{{Root: "repo", Commit: base}, {Root: "docs", Commit: base}, {Root: "web", Commit: base}})
	snap.Delivery, err = domain.NewDelivery([]domain.RootSubject{{Root: "repo", Subject: repo}, {Root: "docs"}, {Root: "web", Subject: web}})
	require.NoError(t, err)
	r.task, err = domain.RestoreTask(snap)
	require.NoError(t, err)
	r.subject = r.task.Submitted()
	job := r.job()
	job.Roots = gate.TaskPlaces(r.task, project)
	return r, job
}

func rootAt(t *testing.T, name string) domain.Root {
	t.Helper()
	repository, err := domain.ParseRepository("/data/" + name)
	require.NoError(t, err)
	branch, _ := domain.ParseBranch("main")
	return domain.NewRepositoryRoot(domain.RootID(name), repository, branch)
}

func TestRun_EachChangedRootGetsItsOwnGuardAndAnUnchangedRootGetsNone(t *testing.T) {
	web, err := domain.ParseSubject(commitWeb, treeB)
	require.NoError(t, err)
	r, job := twoRootRig(t, domain.Subject{}, web)

	got, err := r.svc.Run(t.Context(), job)

	require.NoError(t, err)
	var lines []string
	for _, receipt := range got {
		lines = append(lines, receipt.Root().String()+"/"+receipt.Gate().String()+"@"+receipt.Subject().Commit().String())
	}
	require.Equal(t, []string{"web/guard@" + commitWeb, "/checklist@" + r.task.Submitted().Commit().String()}, lines)
	require.Equal(t, []string{"/data/web " + commitA + ".." + commitWeb}, r.tree.changesAt, "the guard reads the root's own changes from its own base")
	judgement := r.profile.Judge(r.task.Delivery(), got)
	require.Equal(t, domain.JudgementPending, judgement.Outcome, "the unchanged roots need no receipts")
	require.Equal(t, "review", judgement.Gate.String())
}

func TestRun_AFolderRootRunsItsChecksInTheFolderItselfAndItsGuardReadsWhatTheListsSawChange(t *testing.T) {
	notes, err := domain.ParseRepository("/data/notes")
	require.NoError(t, err)
	project := projectWith(t, domain.NewFolderRoot("notes", notes))
	r := newRigOn(t, domain.ProfileFor(domain.KindCode, project.Roots(), domain.ReviewChoice{}), []string{"notes/plans/**"})
	before, err := domain.NewManifest([]domain.ManifestEntry{{Path: "plans/a.md", Size: 1, ModTime: 1, Mode: 0o644}})
	require.NoError(t, err)
	after, err := domain.NewManifest([]domain.ManifestEntry{{Path: "plans/a.md", Size: 2, ModTime: 2, Mode: 0o644}, {Path: "todo.md", Size: 1, ModTime: 2, Mode: 0o644}})
	require.NoError(t, err)
	changes := before.Diff(after)
	base, err := domain.ParseGitHash(commitA)
	require.NoError(t, err)
	snap := r.task.Snapshot()
	snap.Pin = domain.NewPin([]domain.RootCommit{{Root: "repo", Commit: base}, {Root: "notes", Commit: before.Digest()}})
	snap.Delivery, err = domain.NewDelivery([]domain.RootSubject{{Root: "repo"}, {Root: "notes", Subject: domain.FolderSubject(after, changes), Changes: changes}})
	require.NoError(t, err)
	r.task, err = domain.RestoreTask(snap)
	require.NoError(t, err)
	r.subject = r.task.Submitted()
	job := r.job()
	job.Roots = gate.TaskPlaces(r.task, project)

	got, err := r.svc.Run(t.Context(), job)

	require.NoError(t, err)
	require.Equal(t, []string{"notes/guard:pass", "/checklist:pass"}, receiptLines(got))
	require.Empty(t, r.tree.changesAt, "a folder's changes come from its lists, not from git")
	require.Contains(t, got[0].Evidence()[0].Notes, "This task touched 1 file outside its scope: \"todo.md\".")
	require.Equal(t, gate.Place{Repository: "/data/notes", Subject: domain.FolderSubject(after, changes), Base: before.Digest(), InPlace: true, Changes: changes}, job.Roots["notes"])
}

func receiptLines(receipts []domain.Receipt) []string {
	var lines []string
	for _, receipt := range receipts {
		lines = append(lines, receipt.Root().String()+"/"+receipt.Gate().String()+":"+string(receipt.Verdict()))
	}
	return lines
}

func TestRun_AJobWhoseRootCommitIsNotTheSubmittedOneIsRefused(t *testing.T) {
	web, err := domain.ParseSubject(commitWeb, treeB)
	require.NoError(t, err)
	r, job := twoRootRig(t, domain.Subject{}, web)
	place := job.Roots["web"]
	place.Subject = r.subject
	job.Roots["web"] = place

	_, err = r.svc.Run(t.Context(), job)

	require.ErrorIs(t, err, domain.ErrConflict)
}
