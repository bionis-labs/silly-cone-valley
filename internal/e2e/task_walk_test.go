package e2e_test

import (
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/bridges"
	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/sqlite"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
	"github.com/bionis-labs/silly-cone-valley/usecases/work"
)

const submitMet = `fake:mcp work_submit {"checklist":[{"criterion":"a1","met":true,"evidence":"result.txt"}]}`

const submitUnmet = `fake:mcp work_submit {"checklist":[{"criterion":"a1","met":false,"evidence":"not done yet"}]}`

const testStartGap = 20 * time.Millisecond

func (w *taskWorld) worktree() string {
	repository, _ := domain.ParseRepository(w.source)
	return repository.TaskWorktree(domain.TaskID(w.task.ID))
}

type taskWorld struct {
	b       *bridges.Bridges
	cfg     config.Config
	source  string
	origin  string
	task    task.TaskView
	store   *sqlite.Store
	dbPath  string
	project string
	opts    []bridges.Option
	logger  *slog.Logger
}

func newTaskWorld(t *testing.T) *taskWorld {
	t.Helper()
	return newTaskWorldWith(t)
}

func newTaskWorldWith(t *testing.T, env ...string) *taskWorld {
	t.Helper()
	return newTaskWorldOn(t, false, env...)
}

func newTaskWorldOn(t *testing.T, ownStore bool, env ...string) *taskWorld {
	t.Helper()
	return newTaskWorldTuned(t, ownStore, nil, env...)
}

func newTaskWorldTuned(t *testing.T, ownStore bool, tune func(*config.Config), env ...string) *taskWorld {
	t.Helper()
	return newTaskWorldOpts(t, ownStore, tune, nil, env...)
}

func newTaskWorldOpts(t *testing.T, ownStore bool, tune func(*config.Config), opts []bridges.Option, env ...string) *taskWorld {
	t.Helper()
	return newTaskWorldLogged(t, ownStore, tune, opts, nil, env...)
}

func newTaskWorldLogged(t *testing.T, ownStore bool, tune func(*config.Config), opts []bridges.Option, logger *slog.Logger, env ...string) *taskWorld {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	home := filepath.Join(base, "home")
	bin := filepath.Join(base, "bin")
	require.NoError(t, os.MkdirAll(home, 0o700))
	require.NoError(t, os.MkdirAll(bin, 0o700))
	writeFile(t, bin, "gh", "#!/bin/sh\nexit 1\n")
	require.NoError(t, os.Chmod(filepath.Join(bin, "gh"), 0o755))

	source := filepath.Join(base, "source")
	origin := filepath.Join(base, "origin.git")
	require.NoError(t, os.MkdirAll(source, 0o755))
	shell(t, base, "git", "init", "--quiet", "--bare", origin)
	shell(t, source, "git", "init", "--quiet", "--initial-branch=main")
	shell(t, source, "git", "config", "user.name", "Owner")
	shell(t, source, "git", "config", "user.email", "owner@example.com")
	shell(t, source, "git", "remote", "add", "origin", origin)
	writeFile(t, source, "README.md", "demo\n")
	shell(t, source, "git", "add", ".")
	shell(t, source, "git", "commit", "--quiet", "-m", "base")

	cfg := config.Defaults(filepath.Join(base, "root"), home)
	cfg.Codex.Binary = "/nonexistent/codex"
	cfg.Antigravity.Binary = "/nonexistent/agy"

	cfg.Team = config.TeamFull
	cfg.Standup.Off = true
	cfg.Claude = config.Claude{Binary: fakeBinary, Env: append([]string{"PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH"), "HOME=" + home}, env...)}
	if tune != nil {
		tune(&cfg)
	}
	w := &taskWorld{cfg: cfg, source: source, origin: origin, opts: opts, logger: logger}
	if ownStore {
		w.dbPath = filepath.Join(base, "scv.db")
		store, err := sqlite.Open(t.Context(), w.dbPath)
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, store.Close()) })
		w.store = store
	}
	w.open(t)
	t.Cleanup(func() { require.NoError(t, w.b.Close()) })
	b := w.b

	project, err := b.Task.AddProject(t.Context(), task.AddProjectInput{Name: "Demo", Repository: source, BaseBranch: "main"})
	require.NoError(t, err)
	w.project = project.ID
	created, err := b.Task.CreateTask(t.Context(), task.CreateTaskInput{ProjectID: project.ID, Contract: domain.ContractInput{
		Title: "Write the result", Objective: "result.txt exists", Criteria: []string{"result.txt exists"}, Scope: []string{"*.txt"},
	}})
	require.NoError(t, err)
	ready, err := b.Task.MakeReady(t.Context(), created.ID)
	require.NoError(t, err)
	w.task = ready
	return w
}

func (w *taskWorld) open(t *testing.T, extra ...bridges.Option) {
	t.Helper()
	opts := slices.Concat([]bridges.Option{bridges.WithStartGap(testStartGap)}, w.opts, extra)
	if w.store != nil {
		opts = append(opts, bridges.WithStore(w.store), bridges.WithScheduleTick(time.Hour))
	}
	logger := w.logger
	if logger == nil {
		logger = testLogger()
	}
	b, err := bridges.New(t.Context(), w.cfg, logger, opts...)
	require.NoError(t, err)
	w.b = b
	require.NoError(t, b.Recover(t.Context()))
}

func (w *taskWorld) restart(t *testing.T) {
	t.Helper()
	require.NoError(t, w.b.Drain(t.Context()))
	require.NoError(t, w.b.Close())
	w.open(t)
}

func (w *taskWorld) start(t *testing.T) task.TaskView {
	t.Helper()
	started, err := w.b.Work.Start(t.Context(), work.StartInput{TaskID: w.task.ID, PersonaID: "erlich"})
	require.NoError(t, err)
	require.Equal(t, "active", started.State)
	require.NotEmpty(t, started.Run)
	eventually.Until(t, func() bool {
		detail, err := w.b.Run.Detail(t.Context(), started.Run, 0, 1)
		return err == nil && detail.Run.State == "live"
	}, 30*time.Second, 50*time.Millisecond, "the run goes live")
	return started
}

func (w *taskWorld) commit(t *testing.T, name string) {
	t.Helper()
	root := w.worktree()
	writeFile(t, root, name, "done\n")
	shell(t, root, "git", "add", "-A")
	shell(t, root, "git", "commit", "--quiet", "-m", "work")
}

func (w *taskWorld) state(t *testing.T) task.TaskView {
	t.Helper()
	view, err := w.b.Task.Get(t.Context(), w.task.ID)
	require.NoError(t, err)
	return view
}

func (w *taskWorld) await(t *testing.T, want string) task.TaskView {
	t.Helper()
	eventually.Until(t, func() bool { return w.state(t).State == want }, time.Minute, 50*time.Millisecond, "the task reaches %s, it is %s", want, w.state(t).State)
	return w.state(t)
}

func TestTaskWalk_FromAReadyTaskThroughARunTheGatesAndApprovalToABranchOnOrigin(t *testing.T) {
	t.Parallel()
	w := newTaskWorld(t)
	started := w.start(t)
	w.commit(t, "result.txt")

	require.NoError(t, w.b.Run.Send(t.Context(), started.Run, submitMet))
	verified := w.await(t, "verified")

	require.Equal(t, "a1", verified.Checklist[0].Criterion)
	receipts, err := w.b.Task.Receipts(t.Context(), w.task.ID)
	require.NoError(t, err)
	require.NotEmpty(t, receipts)
	for _, r := range receipts {
		require.Equal(t, "pass", r.Verdict, r.Gate)
	}
	landed, err := w.b.Land.Approve(t.Context(), w.task.ID, domain.StageDraftPR)
	require.NoError(t, err)
	require.Equal(t, "done", landed.Task.State)
	pushed := shell(t, w.origin, "git", "rev-parse", "refs/heads/scv/"+w.task.ID)
	require.Equal(t, verified.Commit, pushed)
	require.Equal(t, "result.txt", shell(t, w.origin, "git", "ls-tree", "--name-only", pushed, "result.txt"))
	require.Equal(t, "ended", w.endedRun(t, started.Run))
}

func (w *taskWorld) endedRun(t *testing.T, id string) string {
	t.Helper()
	eventually.Until(t, func() bool {
		detail, err := w.b.Run.Detail(t.Context(), id, 0, 1)
		return err == nil && detail.Run.State == "ended"
	}, 30*time.Second, 50*time.Millisecond, "the run ends once it handed its work in")
	return "ended"
}

func TestTaskWalk_AnUnmetCriterionFailsTheChecklistAndSendsTheTaskBackToTheSamePersonaInANewRun(t *testing.T) {
	t.Parallel()
	w := newTaskWorld(t)
	first := w.start(t)
	w.commit(t, "other.txt")

	require.NoError(t, w.b.Run.Send(t.Context(), first.Run, submitUnmet))

	eventually.Until(t, func() bool {
		view := w.state(t)
		return view.State == "active" && view.Run != "" && view.Run != first.Run
	}, time.Minute, 50*time.Millisecond, "the task goes back to its persona in a new run")
	again := w.state(t)
	require.Equal(t, 2, again.Attempts, "an attempt is a run, so the second run is the second attempt")
	require.Equal(t, "erlich", again.Persona)
	receipts, err := w.b.Task.Receipts(t.Context(), w.task.ID)
	require.NoError(t, err)
	failed := 0
	for _, r := range receipts {
		if r.Verdict == "fail" {
			failed++
			require.Equal(t, "checklist", r.Gate)
		}
	}
	require.Equal(t, 1, failed)
}

func testLogger() *slog.Logger { return slog.New(slog.DiscardHandler) }

func TestTaskWalk_AnEngineRestartMidTaskKeepsTheTaskAndTheResumedRunStillReachesTheNewGateway(t *testing.T) {
	t.Parallel()
	w := newTaskWorld(t)
	started := w.start(t)
	w.commit(t, "result.txt")

	w.restart(t)

	require.Equal(t, "active", w.state(t).State, "a task whose run can be resumed is kept")
	detail, err := w.b.Run.Detail(t.Context(), started.Run, 0, 1)
	require.NoError(t, err)
	require.Equal(t, "hibernated", detail.Run.State)
	_, err = w.b.Work.Resume(t.Context(), w.task.ID)
	require.NoError(t, err)
	eventually.Until(t, func() bool {
		detail, err := w.b.Run.Detail(t.Context(), started.Run, 0, 1)
		return err == nil && detail.Run.State == "live"
	}, 30*time.Second, 50*time.Millisecond)
	require.NoError(t, w.b.Run.Send(t.Context(), started.Run, submitMet))
	w.await(t, "verified")
}

func TestTaskWalk_ARunStoppedByTheRunServiceAloneStillReleasesItsTask(t *testing.T) {
	t.Parallel()
	w := newTaskWorld(t)
	started := w.start(t)

	require.NoError(t, w.b.Run.Stop(t.Context(), started.Run))

	released := w.await(t, "ready")
	require.Empty(t, released.Run)
}
