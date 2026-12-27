package bridges

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/folderfs"
	"github.com/bionis-labs/silly-cone-valley/drivers/folderlist"
	"github.com/bionis-labs/silly-cone-valley/drivers/gitrepo"
	"github.com/bionis-labs/silly-cone-valley/internal/gittest"
	"github.com/bionis-labs/silly-cone-valley/usecases/city"
	"github.com/bionis-labs/silly-cone-valley/usecases/integrate"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := gittest.Command(t.Context(), args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_AUTHOR_NAME=o", "GIT_AUTHOR_EMAIL=o@example.com", "GIT_COMMITTER_NAME=o", "GIT_COMMITTER_EMAIL=o@example.com")
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	return strings.TrimSpace(string(out))
}

type sourceWorld struct {
	source  workSource
	repo    string
	task    domain.Task
	project domain.Project
	persona domain.Persona
	git     *gitrepo.Git
}

func newSourceWorld(t *testing.T) *sourceWorld {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	repo := filepath.Join(base, "repo")
	require.NoError(t, os.MkdirAll(repo, 0o755))
	git(t, repo, "init", "--quiet", "--initial-branch=main")
	require.NoError(t, os.WriteFile(filepath.Join(repo, "README.md"), []byte("base\n"), 0o644))
	git(t, repo, "add", ".")
	git(t, repo, "commit", "--quiet", "-m", "base")
	g, err := gitrepo.New(filepath.Join(base, "scratch"), []string{"PATH=" + os.Getenv("PATH"), "HOME=" + base})
	require.NoError(t, err)
	w := &sourceWorld{repo: repo, git: g}
	w.source = workSource{git: g, lists: folderlist.New(t.TempDir())}
	repository, err := domain.ParseRepository(repo)
	require.NoError(t, err)
	branch, _ := domain.ParseBranch("main")
	name, _ := domain.ParseName("Demo")
	projectID, _ := domain.ParseProjectID("5b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	w.project, _ = domain.AddProject(projectID, name, domain.NewRepositoryRoot(domain.RootIDOf(repository), repository, branch), domainTime())
	taskID, _ := domain.ParseTaskID("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	contract, err := domain.ParseContract(domain.ContractInput{Title: "T", Objective: "o", Criteria: []string{"c"}})
	require.NoError(t, err)
	created, _ := domain.CreateTask(taskID, projectID, contract, domainTime())
	w.task, _, err = created.MakeReady(domainTime())
	require.NoError(t, err)
	w.persona = domain.Cast()[0]
	return w
}

func TestWorkSource_ATaskIsPreparedInAWorktreeOfTheOwnersRepositoryOnItsBranchAndAgainInTheSamePlace(t *testing.T) {
	w := newSourceWorld(t)
	tip := git(t, w.repo, "rev-parse", "main")

	first, err := w.source.Prepare(t.Context(), w.task, w.project, w.persona, domain.Goal{})
	require.NoError(t, err)
	started, _, err := w.task.Start(w.persona.ID(), "11111111-1111-4111-8111-111111111111", first.Pin, domainTime())
	require.NoError(t, err)
	git(t, first.Root, "commit", "--quiet", "--allow-empty", "-m", "work")
	again, err := w.source.Prepare(t.Context(), started, w.project, w.persona, domain.Goal{})

	require.NoError(t, err)
	require.Equal(t, w.project.Home().Repository().TaskWorktree(w.task.ID()), first.Root)
	require.Equal(t, tip, first.Pin.Base("").String())
	require.Equal(t, "scv/"+w.task.ID().String(), git(t, first.Root, "rev-parse", "--abbrev-ref", "HEAD"))
	require.DirExists(t, w.project.Home().Repository().Shared())
	require.DirExists(t, w.project.Home().Repository().Backup(w.task.ID()))
	require.Equal(t, first, again)
	require.Equal(t, "work", git(t, again.Root, "log", "-1", "--format=%s"))
	require.Equal(t, "main", git(t, w.repo, "rev-parse", "--abbrev-ref", "HEAD"))
	require.Empty(t, git(t, w.repo, "status", "--porcelain"))
}

func domainTime() time.Time { return time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC) }

const (
	goalUID     = "9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"
	goalTaskUID = "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a77"
	otherUID    = "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a78"
)

func (w *sourceWorld) goal(t *testing.T) domain.Goal {
	t.Helper()
	id, err := domain.ParseGoalID(goalUID)
	require.NoError(t, err)
	brief, err := domain.ParseBrief("Add a thing")
	require.NoError(t, err)
	root, err := domain.ParseGitHash(git(t, w.repo, "rev-parse", "main"))
	require.NoError(t, err)
	goal, _ := domain.SubmitGoal(id, w.project.ID(), brief, []domain.RootCommit{{Root: w.project.Home().ID(), Commit: root}}, domainTime())
	return goal
}

func (w *sourceWorld) goalTask(t *testing.T, uid string, goal domain.Goal) domain.Task {
	t.Helper()
	id, err := domain.ParseTaskID(uid)
	require.NoError(t, err)
	contract, err := domain.ParseContract(domain.ContractInput{Title: "T", Objective: "o", Criteria: []string{"c"}})
	require.NoError(t, err)
	created, _, err := domain.CreateGoalTask(id, w.project.ID(), goal.ID(), nil, "", domain.KindCode, domain.SizeS, 0, contract, domainTime())
	require.NoError(t, err)
	return created
}

func (w *sourceWorld) commitWork(t *testing.T, goal domain.Goal, uid string, files map[string]string) integrate.MergeRequest {
	t.Helper()
	task := w.goalTask(t, uid, goal)
	prepared, err := w.source.Prepare(t.Context(), task, w.project, w.persona, goal)
	require.NoError(t, err)
	for name, content := range files {
		require.NoError(t, os.WriteFile(filepath.Join(prepared.Root, name), []byte(content), 0o644))
	}
	git(t, prepared.Root, "add", "-A")
	git(t, prepared.Root, "commit", "--quiet", "-m", "work")
	integration, err := w.git.OpenGoalBranch(t.Context(), goal.Branch(), w.project.Home().Repository(), goal.RootBase())
	require.NoError(t, err)
	verified, err := domain.ParseGitHash(git(t, prepared.Root, "rev-parse", "HEAD"))
	require.NoError(t, err)
	tip, err := w.git.Tip(t.Context(), integration, goal.Branch())
	require.NoError(t, err)
	return integrate.MergeRequest{Root: integration, Branch: task.Branch(), Onto: tip, Verified: verified, Base: prepared.Pin.Base(""), Message: "Merge " + uid}
}

func (w *sourceWorld) mergeIntoGoal(t *testing.T, goal domain.Goal, uid string, files map[string]string) {
	t.Helper()
	req := w.commitWork(t, goal, uid, files)
	res, err := w.git.Merge(t.Context(), req)
	require.NoError(t, err)
	require.False(t, res.Conflicted())
	require.NoError(t, w.git.Advance(t.Context(), req.Root, goal.Branch(), req.Onto.Commit(), res.Merged.Commit()))
}

func TestWorkSource_ATaskStartedWhileAnIntegrationIsBeingCheckedIsCutFromTheTipBeforeTheMergeNotFromTheMergeUnderCheck(t *testing.T) {
	w := newSourceWorld(t)
	goal := w.goal(t)
	w.mergeIntoGoal(t, goal, otherUID, map[string]string{"merged.txt": "verified and merged\n"})
	verifiedTip := git(t, w.repo, "rev-parse", goal.Branch().String())
	req := w.commitWork(t, goal, "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a7a", map[string]string{"under-check.txt": "not verified yet\n"})
	underCheck, err := w.git.Merge(t.Context(), req)
	require.NoError(t, err)
	require.NotEqual(t, verifiedTip, underCheck.Merged.Commit().String())

	prepared, err := w.source.Prepare(t.Context(), w.goalTask(t, goalTaskUID, goal), w.project, w.persona, goal)

	require.NoError(t, err)
	require.Equal(t, verifiedTip, prepared.Pin.Base("").String(), "a start only ever sees tips that were merged and verified")
	require.FileExists(t, filepath.Join(prepared.Root, "merged.txt"))
	require.NoFileExists(t, filepath.Join(prepared.Root, "under-check.txt"))
}

func TestWorkSource_AGoalTaskWorksInAWorktreeAtTheGoalTipAndTheOwnersCheckoutIsLeftAlone(t *testing.T) {
	w := newSourceWorld(t)
	goal := w.goal(t)
	w.mergeIntoGoal(t, goal, otherUID, map[string]string{"merged.txt": "from another task\n"})
	tip := git(t, w.repo, "rev-parse", goal.Branch().String())
	ownerHead := git(t, w.repo, "rev-parse", "HEAD")
	task := w.goalTask(t, goalTaskUID, goal)

	prepared, err := w.source.Prepare(t.Context(), task, w.project, w.persona, goal)

	require.NoError(t, err)
	require.Equal(t, tip, prepared.Pin.Base("").String())
	require.Equal(t, tip, git(t, prepared.Root, "rev-parse", "HEAD"))
	require.FileExists(t, filepath.Join(prepared.Root, "merged.txt"))
	require.Equal(t, ownerHead, git(t, w.repo, "rev-parse", "HEAD"))
	require.Equal(t, "main", git(t, w.repo, "rev-parse", "--abbrev-ref", "HEAD"))
	require.Empty(t, git(t, w.repo, "status", "--porcelain"))
}

func mustRepository(t *testing.T, path string) domain.Repository {
	t.Helper()
	repository, err := domain.ParseRepository(path)
	require.NoError(t, err)
	return repository
}

func TestWorkSource_ALaterAttemptOfAGoalTaskKeepsItsWorkAndTakesTheNewestGoalAsItsBase(t *testing.T) {
	w := newSourceWorld(t)
	goal := w.goal(t)
	task := w.goalTask(t, goalTaskUID, goal)
	first, err := w.source.Prepare(t.Context(), task, w.project, w.persona, goal)
	require.NoError(t, err)
	write := filepath.Join(first.Root, "mine.txt")
	require.NoError(t, os.WriteFile(write, []byte("work\n"), 0o644))
	git(t, first.Root, "add", "-A")
	git(t, first.Root, "commit", "--quiet", "-m", "work")
	head := git(t, first.Root, "rev-parse", "HEAD")
	started, _, err := task.Start(w.persona.ID(), "11111111-1111-4111-8111-111111111111", first.Pin, domainTime())
	require.NoError(t, err)
	w.mergeIntoGoal(t, goal, otherUID, map[string]string{"merged.txt": "x\n"})

	again, err := w.source.Prepare(t.Context(), started, w.project, w.persona, goal)

	require.NoError(t, err)
	require.Equal(t, first.Root, again.Root)
	require.Equal(t, git(t, w.repo, "rev-parse", goal.Branch().String()), again.Pin.Base("").String())
	require.NotEqual(t, first.Pin, again.Pin)
	require.Equal(t, head, git(t, again.Root, "rev-parse", "HEAD"))
	require.NoFileExists(t, filepath.Join(again.Root, "merged.txt"))

	require.Empty(t, first.Missing)
	require.Equal(t, again.Pin.Bases(), again.Missing)
	third, err := w.source.Prepare(t.Context(), started, w.project, w.persona, goal)
	require.NoError(t, err)
	require.Equal(t, again.Missing, third.Missing, "asked again until the branch holds the goal")
	git(t, again.Root, "merge", "--quiet", "--no-edit", again.Pin.Base("").String())
	merged, err := w.source.Prepare(t.Context(), started, w.project, w.persona, goal)
	require.NoError(t, err)
	require.Empty(t, merged.Missing)
}

func TestWorkSource_AFirstStartThatFailedAfterItsWorktreeWasMadeIsCutAgainFromTheTipAsItIsNow(t *testing.T) {
	w := newSourceWorld(t)
	goal := w.goal(t)
	task := w.goalTask(t, goalTaskUID, goal)
	first, err := w.source.Prepare(t.Context(), task, w.project, w.persona, goal)
	require.NoError(t, err)
	w.mergeIntoGoal(t, goal, otherUID, map[string]string{"merged.txt": "x\n"})
	tip := git(t, w.repo, "rev-parse", goal.Branch().String())

	again, err := w.source.Prepare(t.Context(), task, w.project, w.persona, goal)

	require.NoError(t, err)
	require.Equal(t, first.Root, again.Root)
	require.Equal(t, tip, again.Pin.Base("").String())
	require.Equal(t, tip, git(t, again.Root, "rev-parse", "HEAD"), "the worktree is where the pin says it is")
	require.FileExists(t, filepath.Join(again.Root, "merged.txt"))
}

func projectAt(t *testing.T, path string, like domain.Project) domain.Project {
	t.Helper()
	moved, _ := domain.AddProject(like.ID(), like.Name(), domain.NewRepositoryRoot(domain.RootIDOf(mustRepository(t, path)), mustRepository(t, path), like.Home().Branch()), time.Time{})
	return moved
}

type cityOf struct {
	project domain.Project
	task    domain.Task
}

func (c cityOf) GetProject(context.Context, domain.ProjectID) (domain.Project, error) {
	return c.project, nil
}

func (c cityOf) Board(context.Context) (task.Snapshot, error) {
	return task.Snapshot{Tasks: []domain.Task{c.task}}, nil
}

func TestWorkSource_ABigInstallInAFolderHidesNoNewFileFromTheCityAndChangesNoDelivery(t *testing.T) {
	w := newSourceWorld(t)
	dir, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	folder, err := domain.ParseRepository(dir)
	require.NoError(t, err)
	root := domain.NewFolderRoot(domain.RootIDOf(folder), folder)
	project, _ := domain.AddProject(w.project.ID(), w.project.Name(), root, domainTime())
	before, err := w.source.prepareFolder(t.Context(), w.task, root, false)
	require.NoError(t, err)
	started, _, err := w.task.Start(w.persona.ID(), "11111111-1111-4111-8111-111111111111", domain.NewPin([]domain.RootCommit{{Root: root.ID(), Commit: before}}), domainTime())
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "node_modules"), 0o755))
	for i := range domain.MaxListedChanges + 1 {
		require.NoError(t, os.WriteFile(filepath.Join(dir, "node_modules", fmt.Sprintf("%04d.js", i)), []byte("x"), 0o644))
	}
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "src"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "src", "new.ts"), []byte("new\n"), 0o644))
	held := cityOf{project: project, task: started}

	got, err := city.New(held, w.git, folderfs.New(), domainTime).WithWork(held, w.source).WorkOf(t.Context(), project.ID())

	require.NoError(t, err)
	require.Equal(t, []city.Site{{Path: "src/new.ts", Kind: domain.ChangeAdded, Phase: city.PhaseBuilding, Size: 4, Task: started.ID(), Persona: started.Persona()}}, got[0].Sites)
	require.False(t, got[0].Truncated)
	delivered, err := w.source.Folder(t.Context(), started, root)
	require.NoError(t, err)
	require.Len(t, delivered.Changes.Added, domain.MaxListedChanges)
	require.Equal(t, 2, delivered.Changes.Left)
}
