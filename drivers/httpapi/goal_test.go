package httpapi_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
	"github.com/bionis-labs/silly-cone-valley/usecases/integrate"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/schedule"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
	"github.com/bionis-labs/silly-cone-valley/usecases/work"
)

type stubGoalClones struct {
	mu         sync.Mutex
	unreadable bool
	remote     string
}

func (c *stubGoalClones) Remote(context.Context, domain.Repository) (string, error) {
	return c.remote, nil
}

func (c *stubGoalClones) BaseCommit(context.Context, domain.Repository, domain.Branch) (domain.GitHash, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.unreadable {
		return domain.GitHash{}, errors.New("fatal: bad revision")
	}
	return domain.ParseGitHash(baseCommit)
}

func (*stubGoalClones) Summary(context.Context, domain.Project, domain.GitHash) (goal.RepoSummary, error) {
	return goal.RepoSummary{}, nil
}

type stubHostRuns struct{}

func (stubHostRuns) CanStart(context.Context, domain.PersonaID) error { return nil }
func (stubHostRuns) Start(context.Context, goal.StartRun) error       { return nil }
func (stubHostRuns) Reopen(context.Context, domain.RunID, goal.Agent, bool) (run.TaskRun, error) {
	return run.TaskRun{}, nil
}
func (stubHostRuns) Stop(context.Context, domain.RunID) error { return nil }
func (stubHostRuns) Close(domain.RunID)                       {}
func (stubHostRuns) IsHost(context.Context, domain.RunID) (bool, error) {
	return false, nil
}

type goalTasks struct {
	tasks *task.Service
	work  *work.Service
}

func (g goalTasks) Stop(ctx context.Context, id string) (task.TaskView, error) {
	return g.work.Stop(ctx, id)
}

func (g goalTasks) Cancel(ctx context.Context, id string) (task.TaskView, error) {
	return g.tasks.Cancel(ctx, id)
}

type stubIntegrationGit struct{}

func (stubIntegrationGit) OpenGoalBranch(_ context.Context, _ domain.Branch, repository domain.Repository, _ domain.GitHash) (string, error) {
	return repository.String(), nil
}

func (stubIntegrationGit) Remote(context.Context, domain.Repository) (string, error) {
	return "", nil
}

func (stubIntegrationGit) Tip(context.Context, string, domain.Branch) (domain.Subject, error) {
	return domain.ParseSubject(headCommit, headTree)
}

func (stubIntegrationGit) Merge(context.Context, integrate.MergeRequest) (integrate.MergeResult, error) {
	return integrate.MergeResult{}, errors.New("not used")
}

func (stubIntegrationGit) CanAdvance(context.Context, string, domain.Branch, domain.GitHash, domain.GitHash) error {
	return errors.New("not used")
}

func (stubIntegrationGit) Advance(context.Context, string, domain.Branch, domain.GitHash, domain.GitHash) error {
	return errors.New("not used")
}

func (stubIntegrationGit) IsAncestor(context.Context, string, domain.GitHash, domain.GitHash) (bool, error) {
	return false, errors.New("not used")
}

func (stubIntegrationGit) Contains(context.Context, string, domain.Branch, domain.GitHash) (bool, error) {
	return true, nil
}

func (stubIntegrationGit) Changes(context.Context, string, domain.GitHash, domain.Subject) ([]domain.FileChange, error) {
	return []domain.FileChange{{Path: "a.txt", Kind: domain.ChangeAdded, LinesAdded: 3}, {Path: "b.txt", Kind: domain.ChangeModified, LinesAdded: 1, LinesGone: 2}}, nil
}

func (stubIntegrationGit) MergedTasks(context.Context, string, domain.GitHash, domain.GitHash, []string) ([]integrate.MergedTask, error) {
	return nil, nil
}

func (stubIntegrationGit) FirstParents(context.Context, string, domain.GitHash, domain.GitHash) ([]integrate.ChainCommit, error) {
	return nil, nil
}

func (stubIntegrationGit) Detach(context.Context, domain.Repository, string, domain.GitHash) error {
	return nil
}

type stubLander struct {
	mu          sync.Mutex
	err         error
	landed      []task.LandRequest
	entered     chan struct{}
	release     chan struct{}
	explode     bool
	pullRequest string
}

func (l *stubLander) Land(ctx context.Context, req task.LandRequest) (task.LandResult, error) {
	if l.explode {
		panic("the push blew up")
	}
	if l.release != nil {
		l.entered <- struct{}{}
		select {
		case <-l.release:
		case <-ctx.Done():
			return task.LandResult{}, ctx.Err()
		}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.err != nil {
		return task.LandResult{}, l.err
	}
	l.landed = append(l.landed, req)
	landing, err := domain.ParseLanding(req.Branch, true, l.pullRequest, "https://github.com/o/r/compare/main...goal")
	return task.LandResult{Landing: landing, Note: "gh is not installed, so no pull request was opened"}, err
}

type stubOpener struct {
	mu     sync.Mutex
	opened []string
}

func (o *stubOpener) Open(_ context.Context, address string) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.opened = append(o.opened, address)
	return nil
}

type stubRecheck struct {
	tasks  *task.Service
	mu     sync.Mutex
	asked  []string
	refuse error
}

func (r *stubRecheck) Recheck(ctx context.Context, id string) (task.TaskView, error) {
	r.mu.Lock()
	r.asked = append(r.asked, id)
	refuse := r.refuse
	r.mu.Unlock()
	if refuse != nil {
		return task.TaskView{}, refuse
	}
	return r.tasks.Get(ctx, id)
}

type floorStubs struct {
	goals     *goal.Service
	integrate *integrate.Service
	schedule  *schedule.Service
	recheck   *stubRecheck
	clones    *stubGoalClones
	lander    *stubLander
	opener    *stubOpener
}

func newFloorStubs(store *memory.Store, taskSvc *task.Service, workSvc *work.Service, runSvc *run.Service) *floorStubs {
	f := &floorStubs{clones: &stubGoalClones{}, lander: &stubLander{}, opener: &stubOpener{}, recheck: &stubRecheck{tasks: taskSvc}}
	f.schedule = schedule.New(store, runSvc, workSvc, stubEnv{})
	f.goals = goal.New(store, stubHostRuns{}, f.clones, stubEnv{}).
		WithTasks(goalTasks{tasks: taskSvc, work: workSvc}).WithWaiting(f.schedule).WithOpener(f.opener)
	f.integrate = integrate.New(store, stubIntegrationGit{}, stubEnv{}).WithLander(f.lander)
	f.goals.WithChanges(f.integrate)
	return f
}

type goalShape struct {
	ScheduleID string `json:"schedule_id"`
	ID         string `json:"id"`
	ProjectID  string `json:"project_id"`
	Brief      string `json:"brief"`
	State      string `json:"state"`
	Branch     string `json:"branch"`
	Problem    string `json:"problem"`
	Note       string `json:"note"`
	Plan       struct {
		Rationale string `json:"rationale"`
		Items     []struct {
			Key           string   `json:"key"`
			Title         string   `json:"title"`
			Criteria      []string `json:"criteria"`
			Size          string   `json:"size"`
			DependsOn     []string `json:"depends_on"`
			DependsOnKeys []string `json:"depends_on_keys"`
			TaskID        string   `json:"task_id"`
		} `json:"items"`
	} `json:"plan"`
	Tasks []struct {
		TaskID    string `json:"task_id"`
		Key       string `json:"key"`
		State     string `json:"state"`
		Attention string `json:"attention"`
	} `json:"tasks"`
	Amendment *struct {
		Reason string `json:"reason"`
		Brief  string `json:"brief"`
		Added  []struct {
			Key string `json:"key"`
		} `json:"added"`
		Dropped []struct {
			Key    string `json:"key"`
			Title  string `json:"title"`
			TaskID string `json:"task_id"`
		} `json:"dropped"`
	} `json:"amendment"`
	Total     int `json:"total"`
	Merged    int `json:"merged"`
	Cancelled int `json:"cancelled"`
	Landings  []struct {
		Root        string `json:"root"`
		Branch      string `json:"branch"`
		PullRequest string `json:"pull_request"`
		Compare     string `json:"compare"`
	} `json:"landings"`
}

type goalsBody struct {
	AsOfSeq uint64      `json:"as_of_seq"`
	Goals   []goalShape `json:"goals"`
}

type goalDetailBody struct {
	Goal  goalShape `json:"goal"`
	Tasks []struct {
		TaskID   string   `json:"task_id"`
		Key      string   `json:"key"`
		Deps     []string `json:"deps"`
		Size     string   `json:"size"`
		Role     string   `json:"role"`
		Waiting  string   `json:"waiting"`
		NeedsYou bool     `json:"waiting_needs_you"`
		Merge    string   `json:"merge"`
		Stalled  string   `json:"stalled"`
		Review   *struct {
			Verdict  string `json:"verdict"`
			Findings int    `json:"findings"`
			Dropped  int    `json:"dropped"`
		} `json:"review"`
	} `json:"tasks"`
	Ship *struct {
		Tasks []struct {
			TaskID string     `json:"task_id"`
			Title  string     `json:"title"`
			Own    []gateOnly `json:"own"`
		} `json:"tasks"`
		Diff *struct {
			Files   []pathOnly `json:"files"`
			Added   int        `json:"added"`
			Removed int        `json:"removed"`
		} `json:"diff"`
	} `json:"ship"`
}

func (h *harness) goals(t *testing.T) goalsBody {
	t.Helper()
	resp := h.do(t, http.MethodGet, "/api/v1/snapshot/goals", "", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	return decode[goalsBody](t, resp)
}

func (h *harness) goalDetail(t *testing.T, id string) goalDetailBody {
	t.Helper()
	resp := h.do(t, http.MethodGet, "/api/v1/snapshot/goal/"+id, "", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	return decode[goalDetailBody](t, resp)
}

func (h *harness) goalCommand(t *testing.T, kind, id string) *http.Response {
	t.Helper()
	return h.send(t, kind, fmt.Sprintf(`{"goal_id":%q}`, id))
}

func (h *harness) goalResult(t *testing.T, kind, id string) goalShape {
	t.Helper()
	resp := h.goalCommand(t, kind, id)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	return decode[commandResult[goalShape]](t, resp).Result
}

const unknownGoal = "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"

func twoStepPlan() domain.PlanInput {
	return domain.PlanInput{Rationale: "a first, then b", Items: []domain.PlanItemInput{
		{Key: "a", Role: "builder", Size: "S", Contract: domain.ContractInput{Title: "Task a", Objective: "do a", Criteria: []string{"a exists"}}, Review: domain.ReviewChoiceInput{Level: "full", Reason: "The test plan asks for the whole review."}},
		{Key: "b", Role: "builder", Size: "M", DependsOn: []string{"a"}, Contract: domain.ContractInput{Title: "Task b", Objective: "do b", Criteria: []string{"b exists"}, Scope: []string{"b/**"}}, Review: domain.ReviewChoiceInput{Level: "full", Reason: "The test plan asks for the whole review."}},
	}}
}

func (h *harness) savedGoal(t *testing.T, project string, steps ...func(domain.Goal) (domain.Goal, []domain.Event, error)) domain.Goal {
	t.Helper()
	projectID, err := domain.ParseProjectID(project)
	require.NoError(t, err)
	root, err := domain.ParseGitHash(baseCommit)
	require.NoError(t, err)
	brief, err := domain.ParseBrief("Add a /version endpoint\nwith a test")
	require.NoError(t, err)
	id, err := domain.ParseGoalID(stubEnv{}.NewID())
	require.NoError(t, err)
	submitted, events := domain.SubmitGoal(id, projectID, brief, []domain.RootCommit{{Root: "repo", Commit: root}}, time.Now())
	require.NoError(t, h.store.SaveGoal(t.Context(), submitted, events...))
	for _, step := range steps {
		_, err := h.store.UpdateGoal(t.Context(), id, step)
		require.NoError(t, err)
	}
	got, err := h.store.GetGoal(t.Context(), id)
	require.NoError(t, err)
	return got
}

func proposeTwoSteps(g domain.Goal) (domain.Goal, []domain.Event, error) {
	plan, err := domain.ParsePlan(twoStepPlan())
	if err != nil {
		return g, nil, err
	}
	return g.Propose(plan, time.Now())
}

func failPlan(g domain.Goal) (domain.Goal, []domain.Event, error) {
	return g.PlanFailed("the host could not produce a valid plan: a cycle", time.Now())
}

func (h *harness) markTask(t *testing.T, id string, change func(*domain.TaskSnapshot), events ...domain.Event) {
	t.Helper()
	taskID, err := domain.ParseTaskID(id)
	require.NoError(t, err)
	current, err := h.store.GetTask(t.Context(), taskID)
	require.NoError(t, err)
	snap := current.Snapshot()
	change(&snap)
	restored, err := domain.RestoreTask(snap)
	require.NoError(t, err)
	require.NoError(t, h.store.SaveTask(t.Context(), restored, events...))
}

func (h *harness) markDone(t *testing.T, id string, commit string) {
	t.Helper()
	taskID, _ := domain.ParseTaskID(id)
	subject, err := domain.ParseSubject(commit, headTree)
	require.NoError(t, err)
	base, _ := domain.ParseGitHash(baseCommit)
	h.markTask(t, id, func(s *domain.TaskSnapshot) {
		s.State, s.Attempts, s.Persona, s.Pin = domain.TaskStateDone, 1, "jared", domain.NewPin([]domain.RootCommit{{Root: "repo", Commit: base}})
		s.Delivery, _ = domain.NewDelivery([]domain.RootSubject{{Root: "repo", Subject: subject}})
		for i, c := range s.Contract.Criteria {
			s.Checklist = append(s.Checklist, domain.ChecklistEntry{Criterion: fmt.Sprintf("a%d", i+1), Met: true, Evidence: c})
		}
	}, domain.TaskSubmitted{TaskID: taskID, Commit: commit, Tree: headTree, Delivery: []domain.RootSubject{{Root: "repo", Subject: subject}}, At: time.Now()})
	gate, _ := domain.ParseGateID("guard")
	receipt, err := domain.NewReceipt(taskID, gate, subject, domain.VerdictPass, []domain.Evidence{{Kind: domain.EvidenceDiff, Summary: "ok"}}, time.Now(), time.Now().Add(time.Second))
	require.NoError(t, err)
	require.NoError(t, h.store.SaveReceipt(t.Context(), receipt))
}

func (h *harness) runningGoal(t *testing.T, project string) goalShape {
	t.Helper()
	saved := h.savedGoal(t, project, proposeTwoSteps)
	return h.goalResult(t, "goal.approve", saved.ID().String())
}

func (h *harness) readyGoal(t *testing.T, project string) goalShape {
	t.Helper()
	running := h.runningGoal(t, project)
	h.markDone(t, running.Tasks[0].TaskID, "c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3")
	h.markDone(t, running.Tasks[1].TaskID, "c4c4c4c4c4c4c4c4c4c4c4c4c4c4c4c4c4c4c4c4")
	id, _ := domain.ParseGoalID(running.ID)
	_, err := h.store.UpdateGoal(t.Context(), id, func(g domain.Goal) (domain.Goal, []domain.Event, error) {
		return g.Finish([]domain.GoalTaskOutcome{{State: domain.TaskStateDone}, {State: domain.TaskStateDone}}, time.Now())
	})
	require.NoError(t, err)
	return running
}

func TestGoalSubmit_PlansANewGoalOnceAndTheListShowsIt(t *testing.T) {
	h := start(t)
	h.login(t)
	project := h.addProject(t)
	body := fmt.Sprintf(`{"type":"goal.submit","payload":{"project_id":%q,"brief":"Add a /version endpoint"}}`, project.ID)

	first := h.command(t, "goal-key", body)
	replay := h.command(t, "goal-key", body)

	require.Equal(t, http.StatusOK, first.StatusCode)
	require.Equal(t, "false", first.Header.Get("Idempotent-Replayed"))
	require.Equal(t, "true", replay.Header.Get("Idempotent-Replayed"))
	submitted := decode[commandResult[goalShape]](t, first).Result
	require.Equal(t, "planning", submitted.State)
	require.Equal(t, project.ID, submitted.ProjectID)
	require.Equal(t, "scv/add-a-version-endpoint", submitted.Branch)
	listed := h.goals(t)
	require.Len(t, listed.Goals, 1, "a replayed key does not submit a second goal")
	require.Equal(t, submitted.ID, listed.Goals[0].ID)
	require.NotZero(t, listed.AsOfSeq)
}

func TestGoalSubmit_RefusalsComeBackWithTheCodeAndTheField(t *testing.T) {
	h := start(t)
	h.login(t)
	project := h.addProject(t)
	field := func(resp *http.Response) string {
		return decode[struct {
			Error struct {
				Field string `json:"field"`
			} `json:"error"`
		}](t, resp).Error.Field
	}

	empty := h.send(t, "goal.submit", fmt.Sprintf(`{"project_id":%q,"brief":"   "}`, project.ID))
	require.Equal(t, http.StatusBadRequest, empty.StatusCode)
	require.Equal(t, "brief", field(empty))
	badProject := h.send(t, "goal.submit", `{"project_id":"nope","brief":"x"}`)
	require.Equal(t, "invalid", h.code(t, badProject, http.StatusBadRequest))
	unknownProject := h.send(t, "goal.submit", `{"project_id":"7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b","brief":"x"}`)
	require.Equal(t, "not_found", h.code(t, unknownProject, http.StatusNotFound))
	extra := h.send(t, "goal.submit", fmt.Sprintf(`{"project_id":%q,"brief":"x","extra":1}`, project.ID))
	require.Equal(t, "invalid", h.code(t, extra, http.StatusBadRequest))
	h.floor.clones.mu.Lock()
	h.floor.clones.unreadable = true
	h.floor.clones.mu.Unlock()
	unreadable := h.send(t, "goal.submit", fmt.Sprintf(`{"project_id":%q,"brief":"x"}`, project.ID))
	require.Equal(t, "base_missing", h.code(t, unreadable, http.StatusConflict))
	require.Empty(t, h.goals(t).Goals, "no refusal leaves a goal behind")
}

func TestGoalApprove_StartsTheGoalWithOneTaskPerPlanItemAndTheBoardShowsTheGoalFields(t *testing.T) {
	h := start(t)
	h.login(t)
	project := h.addProject(t)
	saved := h.savedGoal(t, project.ID, proposeTwoSteps)

	approved := h.goalResult(t, "goal.approve", saved.ID().String())

	require.Equal(t, "running", approved.State)
	require.Len(t, approved.Tasks, 2)
	require.Equal(t, 2, approved.Total)
	again := h.goalResult(t, "goal.approve", saved.ID().String())
	require.Equal(t, approved.Tasks[0].TaskID, again.Tasks[0].TaskID, "approving twice is the same answer")
	board := decode[struct {
		Tasks []struct {
			ID      string   `json:"id"`
			GoalID  string   `json:"goal_id"`
			Deps    []string `json:"deps"`
			Role    string   `json:"role"`
			Size    string   `json:"size"`
			Waiting string   `json:"waiting"`
		} `json:"tasks"`
	}](t, h.do(t, http.MethodGet, "/api/v1/snapshot/board", "", nil))
	require.Len(t, board.Tasks, 2)
	byID := map[string]int{board.Tasks[0].ID: 0, board.Tasks[1].ID: 1}
	a, b := board.Tasks[byID[approved.Tasks[0].TaskID]], board.Tasks[byID[approved.Tasks[1].TaskID]]
	require.Equal(t, saved.ID().String(), a.GoalID)
	require.Equal(t, "S", a.Size)
	require.Equal(t, "builder", a.Role)
	require.Empty(t, a.Deps)
	require.Equal(t, []string{approved.Tasks[0].TaskID}, b.Deps)
	require.Equal(t, "waiting for Task a", b.Waiting)
}

func TestGoalSnapshots_EveryTaskAndPlanItemCarriesItsKindCodeIncluded(t *testing.T) {
	h := start(t)
	h.login(t)
	project := h.addProject(t)
	saved := h.savedGoal(t, project.ID, proposeTwoSteps)
	approved := h.goalResult(t, "goal.approve", saved.ID().String())
	h.markTask(t, approved.Tasks[1].TaskID, func(s *domain.TaskSnapshot) { s.Kind = domain.KindDocument })
	type kindOnly struct {
		ID     string `json:"id"`
		TaskID string `json:"task_id"`
		Kind   string `json:"kind"`
	}
	board := decode[struct {
		Tasks []kindOnly `json:"tasks"`
	}](t, h.do(t, http.MethodGet, "/api/v1/snapshot/board", "", nil))
	detail := decode[struct {
		Goal struct {
			Plan struct {
				Items []kindOnly `json:"items"`
			} `json:"plan"`
			Tasks []kindOnly `json:"tasks"`
		} `json:"goal"`
		Tasks []kindOnly `json:"tasks"`
	}](t, h.do(t, http.MethodGet, "/api/v1/snapshot/goal/"+saved.ID().String(), "", nil))
	list := decode[struct {
		Goals []struct {
			Tasks []kindOnly `json:"tasks"`
		} `json:"goals"`
	}](t, h.do(t, http.MethodGet, "/api/v1/snapshot/goals", "", nil))

	kindOfBoard := map[string]string{}
	for _, tk := range board.Tasks {
		kindOfBoard[tk.ID] = tk.Kind
	}
	require.Equal(t, map[string]string{approved.Tasks[0].TaskID: "code", approved.Tasks[1].TaskID: "document"}, kindOfBoard)
	require.Len(t, detail.Tasks, 2)
	require.Equal(t, "code", detail.Tasks[0].Kind)
	require.Equal(t, "document", detail.Tasks[1].Kind)
	require.Len(t, detail.Goal.Tasks, 2)
	require.Equal(t, []string{"code", "document"}, []string{detail.Goal.Tasks[0].Kind, detail.Goal.Tasks[1].Kind})
	require.Len(t, list.Goals, 1)
	require.Equal(t, []string{"code", "document"}, []string{list.Goals[0].Tasks[0].Kind, list.Goals[0].Tasks[1].Kind})
	require.Len(t, detail.Goal.Plan.Items, 2)
	for _, item := range detail.Goal.Plan.Items {
		require.Equal(t, "code", item.Kind)
	}
}

func TestGoalApprove_OnlyAProposedGoalCanBeApprovedAndAnUnknownOrMalformedIdIsRefused(t *testing.T) {
	h := start(t)
	h.login(t)
	project := h.addProject(t)
	planning := h.savedGoal(t, project.ID)
	failed := h.savedGoal(t, project.ID, failPlan)

	require.Equal(t, "conflict", h.code(t, h.goalCommand(t, "goal.approve", planning.ID().String()), http.StatusConflict))
	require.Equal(t, "conflict", h.code(t, h.goalCommand(t, "goal.approve", failed.ID().String()), http.StatusConflict))
	require.Equal(t, "not_found", h.code(t, h.goalCommand(t, "goal.approve", unknownGoal), http.StatusNotFound))
	require.Equal(t, "invalid", h.code(t, h.goalCommand(t, "goal.approve", "nope"), http.StatusBadRequest))
	require.Equal(t, "invalid", h.code(t, h.send(t, "goal.approve", `{"goal_id":"x","extra":true}`), http.StatusBadRequest))
	require.Empty(t, h.board(t).Tasks, "a refused approval creates no task")
}

func TestGoalSendBack_PlansAgainWithTheOwnersNoteAndOnlyAProposedGoalCanBeSentBack(t *testing.T) {
	h := start(t)
	h.login(t)
	project := h.addProject(t)
	proposed := h.savedGoal(t, project.ID, proposeTwoSteps)

	sent := h.send(t, "goal.send_back", fmt.Sprintf(`{"goal_id":%q,"note":"split task b in two"}`, proposed.ID()))

	require.Equal(t, http.StatusOK, sent.StatusCode)
	view := decode[commandResult[goalShape]](t, sent).Result
	require.Equal(t, "planning", view.State)
	require.Equal(t, "split task b in two", view.Note)
	require.Len(t, view.Plan.Items, 2, "the earlier plan stays for the next prompt")
	again := h.send(t, "goal.send_back", fmt.Sprintf(`{"goal_id":%q,"note":"once more"}`, proposed.ID()))
	require.Equal(t, "conflict", h.code(t, again, http.StatusConflict), "a goal in planning has no plan to send back")
	running := h.runningGoal(t, project.ID)
	late := h.send(t, "goal.send_back", fmt.Sprintf(`{"goal_id":%q,"note":"too late"}`, running.ID))
	require.Equal(t, "conflict", h.code(t, late, http.StatusConflict))
	missing := h.send(t, "goal.send_back", fmt.Sprintf(`{"goal_id":%q,"note":"x"}`, unknownGoal))
	require.Equal(t, "not_found", h.code(t, missing, http.StatusNotFound))
	blank := h.savedGoal(t, project.ID, proposeTwoSteps)
	noNote := h.send(t, "goal.send_back", fmt.Sprintf(`{"goal_id":%q,"note":"  "}`, blank.ID()))
	require.Equal(t, "invalid", h.code(t, noNote, http.StatusBadRequest))
	require.Equal(t, "proposed", h.goalDetail(t, blank.ID().String()).Goal.State, "an invalid note changes nothing")
}

func TestGoalReplan_RunsTheHostAgainOnlyForAGoalInPlanningThatIsNotBeingPlanned(t *testing.T) {
	h := start(t)
	h.login(t)
	project := h.addProject(t)
	failed := h.savedGoal(t, project.ID, failPlan)
	proposed := h.savedGoal(t, project.ID, proposeTwoSteps)

	replanned := h.goalResult(t, "goal.replan", failed.ID().String())

	require.Equal(t, "planning", replanned.State)
	require.Equal(t, "conflict", h.code(t, h.goalCommand(t, "goal.replan", failed.ID().String()), http.StatusConflict), "the host is already planning it")
	require.Equal(t, "conflict", h.code(t, h.goalCommand(t, "goal.replan", proposed.ID().String()), http.StatusConflict))
	require.Equal(t, "not_found", h.code(t, h.goalCommand(t, "goal.replan", unknownGoal), http.StatusNotFound))
}

func TestGoalCancel_CancelsTheGoalAndEveryOpenTaskAndAShippedGoalCannotBeCancelled(t *testing.T) {
	h := start(t)
	h.login(t)
	project := h.addProject(t)
	running := h.runningGoal(t, project.ID)
	h.markDone(t, running.Tasks[0].TaskID, "c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3")

	cancelled := h.goalResult(t, "goal.cancel", running.ID)

	require.Equal(t, "cancelled", cancelled.State)
	states := map[string]string{}
	for _, tk := range h.board(t).Tasks {
		states[tk.ID] = tk.State
	}
	require.Equal(t, "done", states[running.Tasks[0].TaskID], "merged work stays merged")
	require.Equal(t, "cancelled", states[running.Tasks[1].TaskID])
	require.Equal(t, "cancelled", h.goalResult(t, "goal.cancel", running.ID).State, "cancelling twice is the same answer")
	ready := h.readyGoal(t, project.ID)
	_, err := h.floor.integrate.Ship(t.Context(), domain.GoalID(ready.ID), domain.StageDraftPR)
	require.NoError(t, err)
	require.Equal(t, "conflict", h.code(t, h.goalCommand(t, "goal.cancel", ready.ID), http.StatusConflict))
	require.Equal(t, "not_found", h.code(t, h.goalCommand(t, "goal.cancel", unknownGoal), http.StatusNotFound))
}

func TestGoalShip_PushesOnceAndAnswersWithTheGoalAndTheNote(t *testing.T) {
	h := start(t)
	h.login(t)
	project := h.addProject(t)
	ready := h.readyGoal(t, project.ID)

	resp := h.goalCommand(t, "goal.ship", ready.ID)

	require.Equal(t, http.StatusOK, resp.StatusCode)
	shipped := decode[commandResult[struct {
		Goal goalShape `json:"goal"`
		Note string    `json:"note"`
	}]](t, resp).Result
	require.Equal(t, "shipped", shipped.Goal.State)
	require.Len(t, shipped.Goal.Landings, 1)
	require.Equal(t, "repo", shipped.Goal.Landings[0].Root)
	require.Equal(t, ready.Branch, shipped.Goal.Landings[0].Branch)
	require.Equal(t, "https://github.com/o/r/compare/main...goal", shipped.Goal.Landings[0].Compare)
	require.Empty(t, shipped.Goal.Landings[0].PullRequest)
	require.Equal(t, "gh is not installed, so no pull request was opened", shipped.Note)
	require.Len(t, h.floor.lander.landed, 1)
	require.Equal(t, ready.Branch, h.floor.lander.landed[0].Branch.String())
	require.Equal(t, http.StatusOK, h.goalCommand(t, "goal.ship", ready.ID).StatusCode)
	require.Len(t, h.floor.lander.landed, 2, "a repeat ship tries again for the pull request that was not opened")
}

func TestGoalShip_NothingIsPushedForAGoalThatIsNotReadyUnknownOrWhoseLandingFails(t *testing.T) {
	h := start(t)
	h.login(t)
	project := h.addProject(t)
	running := h.runningGoal(t, project.ID)

	require.Equal(t, "conflict", h.code(t, h.goalCommand(t, "goal.ship", running.ID), http.StatusConflict))
	require.Equal(t, "not_found", h.code(t, h.goalCommand(t, "goal.ship", unknownGoal), http.StatusNotFound))
	require.Equal(t, "invalid", h.code(t, h.goalCommand(t, "goal.ship", "nope"), http.StatusBadRequest))
	ready := h.readyGoal(t, project.ID)
	h.floor.lander.mu.Lock()
	h.floor.lander.err = fmt.Errorf("push: %w", task.ErrNoRemote)
	h.floor.lander.mu.Unlock()
	noRemote := h.goalCommand(t, "goal.ship", ready.ID)
	require.Equal(t, "no_remote", h.code(t, noRemote, http.StatusConflict))
	require.Equal(t, "ready_to_ship", h.goalDetail(t, ready.ID).Goal.State, "a failed push leaves the goal ready")
	require.Empty(t, h.floor.lander.landed)
}

func TestGoalOpenLink_OpensTheRecordedAddressOfAShippedGoalOnly(t *testing.T) {
	h := start(t)
	h.login(t)
	project := h.addProject(t)
	ready := h.readyGoal(t, project.ID)
	open := func(link string) *http.Response {
		return h.send(t, "goal.open_link", fmt.Sprintf(`{"goal_id":%q,"root":"repo","link":%q}`, ready.ID, link))
	}

	require.Equal(t, "conflict", h.code(t, open("compare"), http.StatusConflict))
	require.Equal(t, http.StatusOK, h.goalCommand(t, "goal.ship", ready.ID).StatusCode)
	require.Equal(t, http.StatusOK, open("compare").StatusCode)
	require.Equal(t, "conflict", h.code(t, open("pull_request"), http.StatusConflict))
	require.Equal(t, "invalid", h.code(t, open("javascript:alert(1)"), http.StatusBadRequest))
	require.Equal(t, "conflict", h.code(t, h.send(t, "goal.open_link", fmt.Sprintf(`{"goal_id":%q,"root":"web","link":"compare"}`, ready.ID)), http.StatusConflict), "a root the goal did not push has no address")
	require.Equal(t, []string{"https://github.com/o/r/compare/main...goal"}, h.floor.opener.opened)
}

func TestGoalSnapshots_TheListHoldsEveryGoalAndTheGoalPageHoldsThePlanTasksAndTheShipCard(t *testing.T) {
	h := start(t)
	h.login(t)
	project := h.addProject(t)
	proposed := h.savedGoal(t, project.ID, proposeTwoSteps)
	ready := h.readyGoal(t, project.ID)

	listed := h.goals(t)
	page := h.goalDetail(t, proposed.ID().String())
	shipPage := h.goalDetail(t, ready.ID)

	require.Len(t, listed.Goals, 2)
	require.Equal(t, []string{"proposed", "ready_to_ship"}, []string{listed.Goals[0].State, listed.Goals[1].State})
	require.Equal(t, "Add a /version endpoint\nwith a test", listed.Goals[0].Brief)
	require.Equal(t, []string{"a", "b"}, []string{page.Goal.Plan.Items[0].Key, page.Goal.Plan.Items[1].Key})
	require.Equal(t, []string{"Task a"}, page.Goal.Plan.Items[1].DependsOn)
	require.Equal(t, []string{"a"}, page.Goal.Plan.Items[1].DependsOnKeys)
	require.Equal(t, "a exists", page.Goal.Plan.Items[0].Criteria[0])
	require.Nil(t, page.Ship, "a proposed goal has no ship card")
	require.Empty(t, page.Tasks)
	require.NotNil(t, shipPage.Ship)
	require.Len(t, shipPage.Ship.Tasks, 2)
	require.Equal(t, "Task a", shipPage.Ship.Tasks[0].Title)
	require.Equal(t, []string{"guard"}, gatesOf(shipPage.Ship.Tasks[0].Own))
	require.NotNil(t, shipPage.Ship.Diff)
	require.Equal(t, 4, shipPage.Ship.Diff.Added)
	require.Equal(t, 2, shipPage.Ship.Diff.Removed)
	require.Equal(t, []string{"a.txt", "b.txt"}, pathsOf(shipPage.Ship.Diff.Files))
	require.Equal(t, http.StatusNotFound, h.do(t, http.MethodGet, "/api/v1/snapshot/goal/"+unknownGoal, "", nil).StatusCode)
	require.Equal(t, http.StatusBadRequest, h.do(t, http.MethodGet, "/api/v1/snapshot/goal/nope", "", nil).StatusCode)
}

type gateOnly struct {
	Gate string `json:"gate"`
}

type pathOnly struct {
	Path string `json:"path"`
}

func gatesOf(rs []gateOnly) []string {
	var out []string
	for _, r := range rs {
		out = append(out, r.Gate)
	}
	return out
}

func pathsOf(fs []pathOnly) []string {
	var out []string
	for _, f := range fs {
		out = append(out, f.Path)
	}
	return out
}

func TestGoalPage_ShowsTheWaitingReasonTheMergeReportAndAStalledTaskOnTheBoardToo(t *testing.T) {
	h := start(t)
	h.login(t)
	project := h.addProject(t)
	running := h.runningGoal(t, project.ID)
	first, second := running.Tasks[0].TaskID, running.Tasks[1].TaskID
	h.markTask(t, first, func(s *domain.TaskSnapshot) { s.Merge = "conflicts in a.txt" })

	page := h.goalDetail(t, running.ID)

	require.Equal(t, "waiting for Task a", page.Tasks[1].Waiting)
	require.Equal(t, second, page.Tasks[1].TaskID)
	taskPage := decode[struct {
		Task struct {
			Waiting string `json:"waiting"`
		} `json:"task"`
	}](t, h.do(t, http.MethodGet, "/api/v1/snapshot/task/"+second, "", nil))
	require.Equal(t, "waiting for Task a", taskPage.Task.Waiting, "the task page says what the task waits for")
	require.Equal(t, "conflicts in a.txt", page.Tasks[0].Merge)
	require.Equal(t, []string{first}, page.Tasks[1].Deps)
	require.Equal(t, "M", page.Tasks[1].Size)
	profile := h.stalledReview(t, first)
	require.NotZero(t, profile)
	board := decode[struct {
		Tasks []struct {
			ID        string `json:"id"`
			Attention string `json:"attention"`
			Stalled   string `json:"stalled"`
		} `json:"tasks"`
	}](t, h.do(t, http.MethodGet, "/api/v1/snapshot/board", "", nil))
	var found bool
	for _, tk := range board.Tasks {
		if tk.ID == first {
			found = true
			require.Equal(t, "stalled", tk.Attention)
			require.Equal(t, "review", tk.Stalled)
		}
	}
	require.True(t, found)
	require.Equal(t, "stalled", h.goalDetail(t, running.ID).Goal.Tasks[0].Attention)
}

func TestGoalTasks_SayOnEveryPageWhetherTheWaitingReasonNeedsTheOwner(t *testing.T) {
	h := start(t)
	h.login(t)
	project := h.addProject(t)
	running := h.runningGoal(t, project.ID)
	first, second := running.Tasks[0].TaskID, running.Tasks[1].TaskID
	h.markTask(t, first, func(s *domain.TaskSnapshot) { s.Blocker = "the API key is missing" })

	page := h.goalDetail(t, running.ID)

	require.True(t, page.Tasks[0].NeedsYou, "a blocked task needs the owner")
	require.False(t, page.Tasks[1].NeedsYou, "a task that waits for another does not")
	type flagged struct {
		ID       string `json:"id"`
		Waiting  string `json:"waiting"`
		NeedsYou *bool  `json:"waiting_needs_you"`
	}
	board := decode[struct {
		Tasks []flagged `json:"tasks"`
	}](t, h.do(t, http.MethodGet, "/api/v1/snapshot/board", "", nil))
	byID := map[string]flagged{}
	for _, tk := range board.Tasks {
		byID[tk.ID] = tk
	}
	require.NotNil(t, byID[first].NeedsYou)
	require.True(t, *byID[first].NeedsYou)
	require.NotNil(t, byID[second].NeedsYou)
	require.False(t, *byID[second].NeedsYou)
	for id, want := range map[string]bool{first: true, second: false} {
		one := decode[struct {
			Task flagged `json:"task"`
		}](t, h.do(t, http.MethodGet, "/api/v1/snapshot/task/"+id, "", nil))
		require.NotNil(t, one.Task.NeedsYou, "the task page carries the flag too")
		require.Equal(t, want, *one.Task.NeedsYou)
	}
}

func (h *harness) stalledReview(t *testing.T, id string) int {
	t.Helper()
	taskID, _ := domain.ParseTaskID(id)
	base, _ := domain.ParseGitHash(baseCommit)
	subject, _ := domain.ParseSubject(headCommit, headTree)
	h.markTask(t, id, func(s *domain.TaskSnapshot) {
		s.State, s.Attempts, s.Persona, s.Pin, s.Merge, s.Stalled = domain.TaskStateVerifying, 1, "jared", domain.NewPin([]domain.RootCommit{{Root: "repo", Commit: base}}), "", "review"
		s.Delivery, _ = domain.NewDelivery([]domain.RootSubject{{Root: "repo", Subject: subject}})
		s.Checklist = []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "x"}}
	}, domain.TaskSubmitted{TaskID: taskID, Commit: headCommit, Tree: headTree, Delivery: []domain.RootSubject{{Root: "repo", Subject: subject}}, At: time.Now()})
	return 1
}

func TestTaskSnapshot_CarriesTheReviewReceiptWithItsFindings(t *testing.T) {
	h := start(t)
	h.login(t)
	project := h.addProject(t)
	running := h.runningGoal(t, project.ID)
	id := running.Tasks[0].TaskID
	h.markDone(t, id, "c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3")
	h.saveReviewReceipt(t, id)

	page := decode[struct {
		Task struct {
			GoalID string   `json:"goal_id"`
			Deps   []string `json:"deps"`
			Size   string   `json:"size"`
		} `json:"task"`
		Receipts []struct {
			Gate    string `json:"gate"`
			Verdict string `json:"verdict"`
			Review  *struct {
				Verdict  string `json:"verdict"`
				Dropped  int    `json:"dropped"`
				Findings []struct {
					Severity string `json:"severity"`
					Path     string `json:"path"`
					Line     int    `json:"line"`
					Text     string `json:"text"`
					Fix      string `json:"fix"`
				} `json:"findings"`
			} `json:"review"`
		} `json:"receipts"`
	}](t, h.do(t, http.MethodGet, "/api/v1/snapshot/task/"+id, "", nil))

	require.Equal(t, running.ID, page.Task.GoalID)
	require.Equal(t, "S", page.Task.Size)
	var own, reviews int
	for _, r := range page.Receipts {
		switch {
		case r.Review != nil:
			reviews++
			require.Equal(t, "changes_requested", r.Review.Verdict)
			require.Equal(t, 1, r.Review.Dropped)
			require.Len(t, r.Review.Findings, 1)
			require.Equal(t, "a.txt", r.Review.Findings[0].Path)
			require.Equal(t, 7, r.Review.Findings[0].Line)
			require.Equal(t, "use <=", r.Review.Findings[0].Fix)
		default:
			own++
		}
	}
	require.Equal(t, []int{1, 1}, []int{own, reviews})
}

func (h *harness) saveReviewReceipt(t *testing.T, id string) {
	t.Helper()
	taskID, _ := domain.ParseTaskID(id)
	gate, _ := domain.ParseGateID("review")
	subject, _ := domain.ParseSubject("c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3", headTree)
	review, err := domain.ParseVerdict(domain.VerdictInput{Verdict: "changes_requested", Categories: []domain.CategoryInput{
		{Category: "correctness", Result: "fail", Evidence: []domain.CitationInput{{Path: "a.txt", Line: 7, Quote: "n < max"}}},
	}, Findings: []domain.FindingInput{
		{Severity: "major", Category: "correctness", Path: "a.txt", Line: 7, Text: "off by one", Fix: "use <="},
		{Severity: "minor", Category: "tests", Text: "no place"},
	}}, []string{"correctness", "tests", "scope", "conflicts"})
	require.NoError(t, err)
	receipt, err := domain.NewReviewReceipt(taskID, gate, subject, review, time.Now(), time.Now().Add(time.Second))
	require.NoError(t, err)
	require.NoError(t, h.store.SaveReceipt(t.Context(), receipt))
}

func TestTaskRecheck_AsksTheRetrierAndPassesItsRefusalsOn(t *testing.T) {
	h := start(t)
	h.login(t)
	project := h.addProject(t)
	created := h.createTask(t, project.ID)

	ok := h.send(t, "task.recheck", fmt.Sprintf(`{"task_id":%q}`, created.ID))

	require.Equal(t, http.StatusOK, ok.StatusCode)
	require.Equal(t, created.ID, decode[commandResult[taskShape]](t, ok).Result.ID)
	h.floor.recheck.mu.Lock()
	h.floor.recheck.refuse = fmt.Errorf("%w: this task has no stalled check to run again", domain.ErrConflict)
	h.floor.recheck.mu.Unlock()
	require.Equal(t, "conflict", h.code(t, h.send(t, "task.recheck", fmt.Sprintf(`{"task_id":%q}`, created.ID)), http.StatusConflict))
	h.floor.recheck.mu.Lock()
	h.floor.recheck.refuse = domain.ErrNotFound
	h.floor.recheck.mu.Unlock()
	require.Equal(t, "not_found", h.code(t, h.send(t, "task.recheck", `{"task_id":"7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"}`), http.StatusNotFound))
	require.Equal(t, "invalid", h.code(t, h.send(t, "task.recheck", `{"task_id":"x","extra":1}`), http.StatusBadRequest))
}

func TestTaskStop_AGoalTaskIsLeftOutOfPlayAndAStandaloneTaskGoesBackToReady(t *testing.T) {
	h := start(t)
	h.login(t)
	project := h.addProject(t)
	running := h.runningGoal(t, project.ID)
	goalTask := running.Tasks[0].TaskID
	standalone := h.createTask(t, project.ID)
	h.send(t, "task.ready", fmt.Sprintf(`{"task_id":%q}`, standalone.ID))
	for _, id := range []string{goalTask, standalone.ID} {
		started := h.send(t, "task.start", fmt.Sprintf(`{"task_id":%q,"persona_id":"erlich"}`, id))
		require.Equal(t, http.StatusOK, started.StatusCode)
		if id == goalTask {
			require.Equal(t, "active", decode[commandResult[taskShape]](t, started).Result.State)
		}
		require.Equal(t, http.StatusOK, h.send(t, "task.stop", fmt.Sprintf(`{"task_id":%q}`, id)).StatusCode)
		time.Sleep(10 * time.Millisecond)
	}

	states := map[string]string{}
	for _, tk := range h.board(t).Tasks {
		states[tk.ID] = tk.State
	}
	require.Equal(t, "deferred", states[goalTask])
	require.Equal(t, "ready", states[standalone.ID])
	undeferred := decode[commandResult[taskShape]](t, h.send(t, "task.undefer", fmt.Sprintf(`{"task_id":%q}`, goalTask))).Result
	require.Equal(t, "ready", undeferred.State, "the owner can bring a stopped goal task back")
}

func TestCapabilities_NameEveryGoalCommandAndSnapshot(t *testing.T) {
	h := start(t)

	got := decode[struct {
		Capabilities []string `json:"capabilities"`
	}](t, h.do(t, http.MethodGet, "/api/v1/hello", "", nil)).Capabilities

	for _, want := range []string{"goal.submit", "goal.approve", "goal.send_back", "goal.replan", "goal.cancel", "goal.ship", "goal.open_link", "task.recheck", "snapshot.goals", "snapshot.goal"} {
		require.True(t, slices.Contains(got, want), want)
	}
}

func TestSnapshotShapes_AreTheOnesTheClientTypesDescribe(t *testing.T) {
	h := startWithRecords(t, recordsSetup{knowledge: true})
	h.login(t)
	kept := h.keepEntry(t, "shape-entry", portPayload())
	h.knowledgeCommand(t, "shape-retire", "knowledge.retire", map[string]any{"id": h.keepEntry(t, "shape-other", map[string]any{"level": "global", "title": "Retired one", "text": "Old."}).Entry.ID, "reason": "Old"})
	project := h.addProject(t)
	ready := h.readyGoal(t, project.ID)
	planning := h.savedGoal(t, project.ID)
	id := h.goalDetail(t, ready.ID).Tasks[0].TaskID
	h.saveReviewReceipt(t, id)
	h.send(t, "task.create", fmt.Sprintf(`{"project_id":%q,"title":"Fix the limit","objective":"The limit is 100.","criteria":["It is 100."],"scope":["internal/**"],"work_type":"fix","owner":"dinesh","size":"XL"}`, project.ID))
	h.send(t, "task.create", fmt.Sprintf(`{"project_id":%q,"title":"Tidy the api","objective":"Tidy.","criteria":["Tidy."],"scope":["internal/api/*.go"]}`, project.ID))
	liveRoom := h.openRoom(t, "Where does the limiter live?")
	decidedRoom := h.openRoom(t, "Which helper do we share?")
	h.send(t, "room.post", fmt.Sprintf(`{"room_id":%q,"text":"Standard library only."}`, decidedRoom.ID))
	h.send(t, "room.decide", fmt.Sprintf(`{"room_id":%q,"decision":"Use the shared helper."}`, decidedRoom.ID))
	log := filepath.Join(t.TempDir(), "errors.jsonl")
	require.NoError(t, os.WriteFile(log, []byte(`{"level":"error"}`+"\n"), 0o600))
	h.send(t, "schedule.save", fmt.Sprintf(`{"name":"Errors","action":"goal","project":%q,"instructions":"Fix them.","every":5,"path":%q,"rules":[{"measure":"count","operator":">=","number":1}]}`, project.ID, log))
	h.send(t, "schedule.run", fmt.Sprintf(`{"schedule_id":%q}`, h.schedules(t).Schedules[0].ID))
	var lines []string
	collect := func(name, path string) {
		for _, line := range shapeLines(decode[any](t, h.do(t, http.MethodGet, path, "", nil)), "") {
			lines = append(lines, name+" "+line)
		}
	}
	for name, path := range map[string]string{
		"goals": "/api/v1/snapshot/goals", "goal ready": "/api/v1/snapshot/goal/" + ready.ID, "goal planning": "/api/v1/snapshot/goal/" + planning.ID().String(),
		"board": "/api/v1/snapshot/board", "runs": "/api/v1/snapshot/runs", "needs": "/api/v1/snapshot/needs", "task": "/api/v1/snapshot/task/" + id,
		"thread room": "/api/v1/snapshot/thread/richard", "usage": "/api/v1/snapshot/usage", "settings": "/api/v1/snapshot/settings",
		"rooms": "/api/v1/snapshot/rooms", "room live": "/api/v1/snapshot/room/" + liveRoom.ID, "room decided": "/api/v1/snapshot/room/" + decidedRoom.ID,
		"records": "/api/v1/snapshot/records", "records found": "/api/v1/snapshot/records?q=requests", "records none": "/api/v1/snapshot/records?q=zzzz",
		"record": "/api/v1/snapshot/record/decisions/2026-11-27-add-a-rate-limit", "record linking": "/api/v1/snapshot/record/standups/2026-11-27",
		"record unreadable": "/api/v1/snapshot/record/decisions/2026-11-27-broken", "record research": "/api/v1/snapshot/record/research/2026-11-26-compare-libraries",
		"revision diff": "/api/v1/snapshot/record-diff/decisions/2026-11-27-add-a-rate-limit?commit=" + recordsCommit,
		"knowledge":     "/api/v1/snapshot/knowledge?retired=1", "knowledge none": "/api/v1/snapshot/knowledge?query=zzzz",
		"knowledge entry": "/api/v1/snapshot/knowledge/" + kept.Entry.ID, "knowledge diff": "/api/v1/snapshot/knowledge-diff/" + kept.Entry.ID + "?commit=" + h.knowledgeEntry(t, kept.Entry.ID).History[0].Commit,
	} {
		collect(name, path)
	}
	require.Equal(t, http.StatusOK, h.goalCommand(t, "goal.ship", ready.ID).StatusCode)
	collect("goal shipped", "/api/v1/snapshot/goal/"+ready.ID)
	collect("confirmations", "/api/v1/snapshot/confirmations")
	collect("schedules", "/api/v1/snapshot/schedules")
	collect("city work", "/api/v1/snapshot/city-work?project="+project.ID)
	slices.Sort(lines)
	got := strings.Join(slices.Compact(lines), "\n") + "\n"
	if *update {
		require.NoError(t, os.WriteFile("testdata/snapshot_shapes.txt", []byte(got), 0o644))
	}
	want, err := os.ReadFile("testdata/snapshot_shapes.txt")
	require.NoError(t, err, "run: go test ./drivers/httpapi -run SnapshotShapes -update")
	require.Equal(t, string(want), got)
}

func shapeLines(v any, path string) []string {
	switch v := v.(type) {
	case map[string]any:
		var out []string
		for key, child := range v {
			out = append(out, shapeLines(child, path+"."+key)...)
		}
		return out
	case []any:
		if len(v) == 0 {
			return []string{path + "[] empty"}
		}
		var out []string
		for _, child := range v {
			out = append(out, shapeLines(child, path+"[]")...)
		}
		return out
	case nil:
		return []string{path + " null"}
	case string:
		return []string{path + " string"}
	case bool:
		return []string{path + " bool"}
	default:
		return []string{path + " number"}
	}
}

func TestGoalSnapshots_APublishedResearchTaskCarriesItsRecordOnTheBoardTheGoalAndTheTaskAndOtherTasksCarryNone(t *testing.T) {
	h := start(t)
	h.login(t)
	project := h.addProject(t)
	running := h.runningGoal(t, project.ID)
	h.markDone(t, running.Tasks[0].TaskID, "c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3")
	h.markTask(t, running.Tasks[0].TaskID, func(s *domain.TaskSnapshot) {
		s.Kind, s.Role, s.Record = domain.KindResearch, domain.RoleResearcher, "research/2026-11-27-compare-libraries"
	})
	type recordOnly struct {
		ID     string `json:"id"`
		TaskID string `json:"task_id"`
		Record string `json:"record"`
	}
	board := decode[struct {
		Tasks []recordOnly `json:"tasks"`
	}](t, h.do(t, http.MethodGet, "/api/v1/snapshot/board", "", nil))
	detail := decode[struct {
		Goal struct {
			Tasks []recordOnly `json:"tasks"`
		} `json:"goal"`
		Tasks []recordOnly `json:"tasks"`
	}](t, h.do(t, http.MethodGet, "/api/v1/snapshot/goal/"+running.ID, "", nil))
	one := decode[struct {
		Task recordOnly `json:"task"`
	}](t, h.do(t, http.MethodGet, "/api/v1/snapshot/task/"+running.Tasks[0].TaskID, "", nil))
	raw := h.do(t, http.MethodGet, "/api/v1/snapshot/task/"+running.Tasks[1].TaskID, "", nil)
	body, err := io.ReadAll(raw.Body)
	require.NoError(t, err)

	records := map[string]string{}
	for _, row := range board.Tasks {
		records[row.ID] = row.Record
	}
	require.Equal(t, "research/2026-11-27-compare-libraries", records[running.Tasks[0].TaskID])
	require.Empty(t, records[running.Tasks[1].TaskID])
	require.Equal(t, "research/2026-11-27-compare-libraries", detail.Goal.Tasks[0].Record)
	require.Equal(t, "research/2026-11-27-compare-libraries", detail.Tasks[0].Record)
	require.Empty(t, detail.Goal.Tasks[1].Record)
	require.Equal(t, "research/2026-11-27-compare-libraries", one.Task.Record)
	require.NotContains(t, string(body), `"record"`, "a task with no record sends none")
}

func TestGoalSnapshots_APublishedGoalSaysSoAndAGoalThatWasPushedOrIsStillRunningDoesNot(t *testing.T) {
	h := start(t)
	h.login(t)
	project := h.addProject(t)
	running := h.runningGoal(t, project.ID)
	published := h.runningGoal(t, project.ID)
	id, _ := domain.ParseGoalID(published.ID)
	_, err := h.store.UpdateGoal(t.Context(), id, func(g domain.Goal) (domain.Goal, []domain.Event, error) {
		return g.Finish([]domain.GoalTaskOutcome{{State: domain.TaskStateDone, Kind: domain.KindResearch}, {State: domain.TaskStateCancelled}}, time.Now())
	})
	require.NoError(t, err)
	type flag struct {
		ID        string `json:"id"`
		State     string `json:"state"`
		Published bool   `json:"published"`
		Landings  []any  `json:"landings"`
	}
	list := decode[struct {
		Goals []flag `json:"goals"`
	}](t, h.do(t, http.MethodGet, "/api/v1/snapshot/goals", "", nil))
	one := decode[struct {
		Goal flag `json:"goal"`
	}](t, h.do(t, http.MethodGet, "/api/v1/snapshot/goal/"+published.ID, "", nil))

	byID := map[string]flag{}
	for _, g := range list.Goals {
		byID[g.ID] = g
	}
	require.True(t, byID[published.ID].Published)
	require.Equal(t, "shipped", byID[published.ID].State)
	require.Empty(t, byID[published.ID].Landings)
	require.False(t, byID[running.ID].Published)
	require.True(t, one.Goal.Published)
}
