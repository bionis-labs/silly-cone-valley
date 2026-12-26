package httpapi_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
	"github.com/bionis-labs/silly-cone-valley/usecases/work"
)

const (
	baseCommit    = "a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1"
	headCommit    = "c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3"
	headTree      = "d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4"
	otherRepoPath = "/home/me/other"
)

type stubRepositories struct{}

func (stubRepositories) ResolveFolder(_ context.Context, folder domain.Repository) (domain.Repository, error) {
	switch folder.String() {
	case "/no/folder":
		return folder, fmt.Errorf("%w: %s", task.ErrNoFolder, folder)
	case "/home/me/repo-top":
		return folder, fmt.Errorf("%w: %s", task.ErrRepositoryTop, folder)
	}
	return folder, nil
}

func (stubRepositories) BaseCommit(_ context.Context, repository domain.Repository, branch domain.Branch) (domain.GitHash, error) {
	switch {
	case branch.String() == "missing":
		return domain.GitHash{}, fmt.Errorf("%w: git said fatal: bad revision", task.ErrNoBranch)
	case repository.String() == "/no/folder":
		return domain.GitHash{}, fmt.Errorf("%w: chdir failed", task.ErrNoFolder)
	case repository.String() == "/home/me/plain":
		return domain.GitHash{}, fmt.Errorf("%w: fatal: not a git repository", task.ErrNotRepository)
	}
	return domain.ParseGitHash(baseCommit)
}

func (stubRepositories) Head(context.Context, string, domain.Branch) (domain.Subject, error) {
	return domain.ParseSubject(headCommit, headTree)
}

func (stubRepositories) Changes(context.Context, string, domain.GitHash, domain.Subject) ([]domain.FileChange, error) {
	return nil, nil
}

const (
	commentedCommit = "c6c6c6c6c6c6c6c6c6c6c6c6c6c6c6c6c6c6c6c6"
	commentedDiff   = "diff --git a/internal/limit.go b/internal/limit.go\n--- a/internal/limit.go\n+++ b/internal/limit.go\n@@ -0,0 +1 @@\n+return nil\n"
)

func (stubRepositories) Diff(_ context.Context, _ string, _ domain.GitHash, subject domain.Subject) (task.Diff, error) {
	if subject.Commit().String() == commentedCommit {
		return task.Diff{Text: commentedDiff}, nil
	}
	return task.Diff{}, nil
}

func (stubRepositories) Blob(context.Context, string, domain.GitHash, string, int) ([]byte, bool, error) {
	return []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"), false, nil
}

func (stubRepositories) FolderDiff(context.Context, string, string, domain.FolderChanges) (task.Diff, error) {
	return task.Diff{}, nil
}

type stubSource struct {
	mu         sync.Mutex
	prepareErr error
}

func (s *stubSource) BaseCommit(context.Context, domain.Root) (domain.GitHash, error) {
	return domain.ParseGitHash(baseCommit)
}

func (s *stubSource) Prepare(_ context.Context, t domain.Task, p domain.Project, _ domain.Persona, _ domain.Goal) (work.Prepared, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.prepareErr != nil {
		return work.Prepared{}, s.prepareErr
	}
	base, err := domain.ParseGitHash(baseCommit)
	if err != nil {
		return work.Prepared{}, err
	}
	return work.Prepared{Root: "/home/me/repo/.scv/worktrees/" + t.ID().String(), Pin: domain.NewPin([]domain.RootCommit{{Root: p.Home().ID(), Commit: base}})}, nil
}

func (s *stubSource) Head(context.Context, domain.Repository, domain.Branch) (domain.Subject, error) {
	return domain.ParseSubject(headCommit, headTree)
}

func (s *stubSource) Folder(_ context.Context, _ domain.Task, root domain.Root) (domain.RootSubject, error) {
	return domain.RootSubject{Root: root.ID()}, nil
}

func (s *stubSource) CommitReport(context.Context, domain.Task, domain.Project, domain.Persona, string) (domain.Subject, error) {
	return domain.ParseSubject(headCommit, headTree)
}

func (s *stubSource) failWith(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.prepareErr = err
}

type stubTaskRuns struct {
	mu      sync.Mutex
	stopped []domain.RunID
}

func (r *stubTaskRuns) Start(context.Context, work.StartRun) error { return nil }

func (r *stubTaskRuns) Open(context.Context, domain.RunID, work.Agent) (run.GatewayAccess, error) {
	return run.GatewayAccess{}, nil
}

func (r *stubTaskRuns) OpenResearch(context.Context, domain.RunID, work.ResearchAgent) (run.GatewayAccess, error) {
	return run.GatewayAccess{}, nil
}

func (r *stubTaskRuns) Close(domain.RunID) {}

func (r *stubTaskRuns) Stop(_ context.Context, id domain.RunID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.stopped = append(r.stopped, id)
	return nil
}

func (r *stubTaskRuns) Resume(context.Context, domain.RunID) error { return nil }

func (r *stubTaskRuns) CanStart(context.Context, domain.PersonaID) error { return nil }

func (r *stubTaskRuns) State(context.Context, domain.RunID) (string, bool, error) {
	return "", false, nil
}

type taskShape struct {
	ID       string `json:"id"`
	State    string `json:"state"`
	Persona  string `json:"persona_id"`
	Run      string `json:"run_id"`
	Title    string `json:"title"`
	Attempts int    `json:"attempts"`
	Criteria []struct {
		ID   string `json:"id"`
		Text string `json:"text"`
	} `json:"criteria"`
}

type projectShape struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Roots []struct {
		ID     string `json:"id"`
		Branch string `json:"branch"`
	} `json:"roots"`
}

type board struct {
	AsOfSeq  uint64         `json:"as_of_seq"`
	Projects []projectShape `json:"projects"`
	Tasks    []taskShape    `json:"tasks"`
}

func (h *harness) addProject(t *testing.T) projectShape {
	t.Helper()
	resp := h.send(t, "project.add", `{"name":"Demo","repository":"/home/me/repo","base_branch":"main"}`)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	return decode[commandResult[projectShape]](t, resp).Result
}

func (h *harness) createTask(t *testing.T, project string) taskShape {
	t.Helper()
	resp := h.send(t, "task.create", fmt.Sprintf(`{"project_id":%q,"title":"Add rate limiting","objective":"429 over the limit","criteria":["returns 429","configurable"],"constraints":[],"scope":["internal/**"]}`, project))
	require.Equal(t, http.StatusOK, resp.StatusCode)
	return decode[commandResult[taskShape]](t, resp).Result
}

func (h *harness) board(t *testing.T) board {
	t.Helper()
	resp := h.do(t, http.MethodGet, "/api/v1/snapshot/board", "", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	return decode[board](t, resp)
}

func TestProjects_AreAddedOnceAndListedOnTheBoard(t *testing.T) {
	h := start(t)
	h.login(t)

	project := h.addProject(t)

	require.Equal(t, "Demo", project.Name)
	require.Len(t, project.Roots, 1)
	require.Equal(t, "main", project.Roots[0].Branch)
	b := h.board(t)
	require.Equal(t, []projectShape{project}, b.Projects)
	require.Empty(t, b.Tasks)
	require.NotZero(t, b.AsOfSeq)
	again := h.send(t, "project.add", `{"name":"Demo","repository":"/home/me/repo","base_branch":"main"}`)
	require.Equal(t, "conflict", h.code(t, again, http.StatusConflict))
	missing := h.send(t, "project.add", `{"name":"Other","repository":"`+otherRepoPath+`","base_branch":"missing"}`)
	require.Equal(t, "invalid", h.code(t, missing, http.StatusBadRequest))
	relative := h.send(t, "project.add", `{"name":"Other","repository":"relative/path","base_branch":"main"}`)
	require.Equal(t, "invalid", h.code(t, relative, http.StatusBadRequest))
}

func TestProjects_AFolderThatCannotBeUsedAnswersWithAPlainSentenceAndNoGitText(t *testing.T) {
	h := start(t)
	h.login(t)
	for name, c := range map[string]struct{ repository, branch, want string }{
		"no folder":      {"/no/folder", "main", "invalid: There is no folder at /no/folder. Check the path and try again."},
		"not a git repo": {"/home/me/plain", "main", "invalid: /home/me/plain is not a git repository. Choose the folder that contains .git, or add it as a folder."},
		"no branch":      {otherRepoPath, "missing", "invalid: " + otherRepoPath + " has no branch named missing. Enter a branch that exists."},
	} {
		t.Run(name, func(t *testing.T) {
			resp := h.send(t, "project.add", fmt.Sprintf(`{"name":"Other","repository":%q,"base_branch":%q}`, c.repository, c.branch))

			require.Equal(t, http.StatusBadRequest, resp.StatusCode)
			got := decode[failure](t, resp).Error
			require.Equal(t, "invalid", got.Code)
			require.Equal(t, c.want, got.Message)
			require.NotContains(t, got.Message, "fatal")
			require.NotContains(t, got.Message, "git said")
		})
	}
}

func TestTasks_AreCreatedEditedMovedAndCancelledThroughCommands(t *testing.T) {
	h := start(t)
	h.login(t)
	project := h.addProject(t)

	created := h.createTask(t, project.ID)

	require.Equal(t, "draft", created.State)
	require.Equal(t, "a1", created.Criteria[0].ID)
	edited := decode[commandResult[taskShape]](t, h.send(t, "task.edit", fmt.Sprintf(`{"task_id":%q,"title":"Rate limit it","objective":"o","criteria":["c"],"constraints":[],"scope":[]}`, created.ID))).Result
	require.Equal(t, "Rate limit it", edited.Title)
	for _, step := range []struct{ command, state string }{{"task.ready", "ready"}, {"task.defer", "deferred"}, {"task.undefer", "ready"}, {"task.cancel", "cancelled"}} {
		moved := decode[commandResult[taskShape]](t, h.send(t, step.command, fmt.Sprintf(`{"task_id":%q}`, created.ID))).Result
		require.Equal(t, step.state, moved.State, step.command)
	}
	require.Equal(t, "cancelled", h.board(t).Tasks[0].State)
	refused := h.send(t, "task.ready", fmt.Sprintf(`{"task_id":%q}`, created.ID))
	require.Equal(t, "conflict", h.code(t, refused, http.StatusConflict))
	badEdit := h.send(t, "task.create", fmt.Sprintf(`{"project_id":%q,"title":"","objective":"o","criteria":["c"],"constraints":[],"scope":[]}`, project.ID))
	require.Equal(t, "invalid", h.code(t, badEdit, http.StatusBadRequest))
	unknown := h.send(t, "task.ready", `{"task_id":"7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"}`)
	require.Equal(t, "not_found", h.code(t, unknown, http.StatusNotFound))
}

type taskDetail struct {
	Task     taskShape `json:"task"`
	Receipts []any     `json:"receipts"`
	Events   []struct {
		Seq  uint64 `json:"seq"`
		Type string `json:"type"`
	} `json:"events"`
	NextAfter uint64 `json:"next_after"`
	More      bool   `json:"more"`
}

func TestTaskSnapshot_HoldsTheTaskItsReceiptsAndOnlyItsOwnEventsInPages(t *testing.T) {
	h := start(t)
	h.login(t)
	project := h.addProject(t)
	one := h.createTask(t, project.ID)
	two := h.createTask(t, project.ID)
	h.send(t, "task.ready", fmt.Sprintf(`{"task_id":%q}`, one.ID))
	h.send(t, "task.ready", fmt.Sprintf(`{"task_id":%q}`, two.ID))

	resp := h.do(t, http.MethodGet, "/api/v1/snapshot/task/"+one.ID, "", nil)

	require.Equal(t, http.StatusOK, resp.StatusCode)
	detail := decode[taskDetail](t, resp)
	require.Equal(t, "ready", detail.Task.State)
	require.Empty(t, detail.Receipts)
	var types []string
	for _, e := range detail.Events {
		types = append(types, e.Type)
	}
	require.Equal(t, []string{"task.created", "task.ready"}, types)
	require.False(t, detail.More)
	require.Equal(t, detail.Events[len(detail.Events)-1].Seq, detail.NextAfter)
	page := decode[taskDetail](t, h.do(t, http.MethodGet, "/api/v1/snapshot/task/"+one.ID+"?limit=1", "", nil))
	require.Len(t, page.Events, 1)
	require.True(t, page.More)
	rest := decode[taskDetail](t, h.do(t, http.MethodGet, fmt.Sprintf("/api/v1/snapshot/task/%s?after=%d", one.ID, page.NextAfter), "", nil))
	require.Equal(t, "task.ready", rest.Events[0].Type)
	require.Equal(t, http.StatusNotFound, h.do(t, http.MethodGet, "/api/v1/snapshot/task/7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b", "", nil).StatusCode)
	require.Equal(t, http.StatusBadRequest, h.do(t, http.MethodGet, "/api/v1/snapshot/task/"+one.ID+"?limit=x", "", nil).StatusCode)
	review := h.do(t, http.MethodGet, "/api/v1/snapshot/task/"+one.ID+"/review", "", nil)
	require.Equal(t, "nothing_submitted", h.code(t, review, http.StatusConflict), "a task with nothing submitted has nothing to review")
	image := h.do(t, http.MethodGet, "/api/v1/snapshot/task/"+one.ID+"/image?path=logo.png", "", nil)
	require.Equal(t, "nothing_submitted", h.code(t, image, http.StatusConflict), "a task with nothing submitted has no images")
	require.Equal(t, http.StatusBadRequest, h.do(t, http.MethodGet, "/api/v1/snapshot/task/"+one.ID+"/image?path=notes.txt", "", nil).StatusCode)
}

func TestTaskStart_ActivatesTheTaskAndStopReleasesItAndTheCausesComeBackAsCodes(t *testing.T) {
	h := start(t)
	h.login(t)
	project := h.addProject(t)
	created := h.createTask(t, project.ID)
	h.send(t, "task.ready", fmt.Sprintf(`{"task_id":%q}`, created.ID))

	started := decode[commandResult[taskShape]](t, h.send(t, "task.start", fmt.Sprintf(`{"task_id":%q,"persona_id":"erlich"}`, created.ID))).Result

	require.Equal(t, "active", started.State)
	require.Equal(t, "erlich", started.Persona)
	require.NotEmpty(t, started.Run)
	require.Equal(t, 1, started.Attempts)
	stopped := decode[commandResult[taskShape]](t, h.send(t, "task.stop", fmt.Sprintf(`{"task_id":%q}`, created.ID))).Result
	require.Equal(t, started.ID, stopped.ID)
	require.Equal(t, "ready", h.board(t).Tasks[0].State)
	for _, c := range []struct {
		err  error
		code string
		http int
	}{
		{task.ErrBaseMissing, "base_missing", http.StatusConflict},
	} {
		h.source.failWith(fmt.Errorf("work: prepare the workspace: %w", c.err))
		resp := h.send(t, "task.start", fmt.Sprintf(`{"task_id":%q,"persona_id":"erlich"}`, created.ID))
		require.Equal(t, c.code, h.code(t, resp, c.http))
	}
	wrongState := h.send(t, "task.stop", fmt.Sprintf(`{"task_id":%q}`, created.ID))
	require.Equal(t, "conflict", h.code(t, wrongState, http.StatusConflict))
}

type usageBody struct {
	Lane struct {
		Paused    bool    `json:"paused"`
		Reason    string  `json:"reason"`
		ResumesAt *string `json:"resumes_at"`
	} `json:"lane"`
	Windows  []any `json:"windows"`
	Chip     bool  `json:"chip"`
	Limits   int   `json:"limits"`
	Personas []struct {
		PersonaID string `json:"persona_id"`
		Runs      int    `json:"runs"`
	} `json:"personas"`
}

func TestUsageAndLane_AreReportedAndTheOwnerCanHoldAndResumeNewRuns(t *testing.T) {
	h := start(t)
	h.login(t)
	h.startRun(t, "erlich")

	calm := decode[usageBody](t, h.do(t, http.MethodGet, "/api/v1/snapshot/usage", "", nil))

	require.False(t, calm.Lane.Paused)
	require.Nil(t, calm.Lane.ResumesAt)
	require.Empty(t, calm.Windows)
	require.False(t, calm.Chip)
	require.Equal(t, "erlich", calm.Personas[0].PersonaID)
	require.Equal(t, 1, calm.Personas[0].Runs)
	held := h.send(t, "lane.hold", `{}`)
	require.Equal(t, http.StatusOK, held.StatusCode)
	require.Equal(t, "owner", decode[commandResult[struct {
		Reason string `json:"reason"`
	}]](t, held).Result.Reason)
	require.True(t, h.desk(t).LanePaused)
	h.queuedFor(t, "richard")
	require.Equal(t, http.StatusOK, h.send(t, "lane.resume", `{}`).StatusCode)
	require.False(t, h.desk(t).LanePaused)
	require.True(t, strings.HasPrefix(h.startRun(t, "jared").ID, ""))
}

func TestBoardAndTaskSnapshots_CarryTheTimeTheTaskEnteredItsState(t *testing.T) {
	h := start(t)
	h.login(t)
	project := h.addProject(t)
	created := h.createTask(t, project.ID)

	onBoard := decode[struct {
		Tasks []struct {
			ID         string `json:"id"`
			StateSince string `json:"state_since"`
		} `json:"tasks"`
	}](t, h.do(t, http.MethodGet, "/api/v1/snapshot/board", "", nil))
	one := decode[struct {
		Task struct {
			StateSince string `json:"state_since"`
		} `json:"task"`
	}](t, h.do(t, http.MethodGet, "/api/v1/snapshot/task/"+created.ID, "", nil))

	require.Len(t, onBoard.Tasks, 1)
	since, err := time.Parse(time.RFC3339Nano, onBoard.Tasks[0].StateSince)
	require.NoError(t, err)
	require.False(t, since.IsZero())
	require.Equal(t, onBoard.Tasks[0].StateSince, one.Task.StateSince)
	require.True(t, strings.HasSuffix(onBoard.Tasks[0].StateSince, "Z"), "the time is in UTC")
}
