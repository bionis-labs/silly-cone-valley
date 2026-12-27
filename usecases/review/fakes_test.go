package review_test

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/internal/fakeclock"
	"github.com/bionis-labs/silly-cone-valley/usecases/review"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

var at = time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)

const (
	projectUID = "5b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"
	goalUID    = "9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"
	otherGoal  = "8d1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"
	runUID     = "11111111-1111-4111-8111-111111111111"
	repoPath   = "/home/me/repo"
)

type counterEnv struct {
	mu    sync.Mutex
	n     int
	clock *fakeclock.Clock
}

func (*counterEnv) Now() time.Time { return at }

func (e *counterEnv) After(d time.Duration) <-chan time.Time { return e.clock.After(d) }

func (e *counterEnv) NewID() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.n++
	return fmt.Sprintf("00000000-0000-4000-8000-%012d", e.n)
}

func hash(n int) domain.GitHash {
	h, err := domain.ParseGitHash(fmt.Sprintf("%040x", n))
	if err != nil {
		panic(err)
	}
	return h
}

func subject(n int) domain.Subject {
	s, err := domain.ParseSubject(hash(n).String(), hash(n+5000).String())
	if err != nil {
		panic(err)
	}
	return s
}

func taskID(i int) domain.TaskID {
	id, err := domain.ParseTaskID(fmt.Sprintf("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a%02x", i))
	if err != nil {
		panic(err)
	}
	return id
}

type fakeRoster struct {
	mu       sync.Mutex
	personas []domain.Persona
}

func (f *fakeRoster) Snapshot(context.Context) (roster.Snapshot, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return roster.Snapshot{Personas: slices.Clone(f.personas)}, nil
}

func (f *fakeRoster) hire(p domain.Persona) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.personas = append(f.personas, p)
}

func persona(id string, role domain.Role) domain.Persona {
	name, _ := domain.ParseName(id)
	return domain.NewPersona(domain.PersonaID(id), name, role)
}

type fakeGit struct {
	mu          sync.Mutex
	lookErr     error
	looked      []string
	unlooked    []string
	changes     map[domain.GitHash][]domain.FileChange
	diffs       map[domain.GitHash]task.Diff
	heads       map[domain.TaskID]domain.Subject
	diffCalls   map[domain.GitHash]int
	files       map[string]int
	atCommit    map[domain.GitHash]map[string]int
	counted     []string
	report      string
	folderDiffs []string
}

func newFakeGit() *fakeGit {
	return &fakeGit{changes: map[domain.GitHash][]domain.FileChange{}, diffs: map[domain.GitHash]task.Diff{}, heads: map[domain.TaskID]domain.Subject{}, diffCalls: map[domain.GitHash]int{}}
}

func (g *fakeGit) Head(_ context.Context, _ string, branch domain.Branch) (domain.Subject, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	id, err := domain.ParseTaskID(strings.TrimPrefix(branch.String(), "scv/"))
	if err != nil {
		return domain.Subject{}, err
	}
	head, ok := g.heads[id]
	if !ok {
		return domain.Subject{}, errors.New("no such branch")
	}
	return head, nil
}

func (g *fakeGit) Changes(_ context.Context, _ string, _ domain.GitHash, head domain.Subject) ([]domain.FileChange, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.changes[head.Commit()], nil
}

func (g *fakeGit) Diff(_ context.Context, _ string, _ domain.GitHash, head domain.Subject) (task.Diff, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.diffCalls[head.Commit()]++
	return g.diffs[head.Commit()], nil
}

func (g *fakeGit) Look(_ context.Context, repository domain.Repository, name string, commit domain.GitHash) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.lookErr != nil {
		return "", g.lookErr
	}
	dir := repository.Look(name)
	g.looked = append(g.looked, repository.String()+"@"+commit.String()+" as "+dir)
	return dir, nil
}

func (g *fakeGit) Unlook(_ context.Context, _ domain.Repository, dir string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.unlooked = append(g.unlooked, dir)
	return nil
}

func (g *fakeGit) Show(_ context.Context, _ string, _ domain.GitHash, path string) (string, bool, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if path != domain.ResearchReportFile {
		return "", false, errors.New("only the report is shown")
	}
	return cmp.Or(g.report, memoryReport()), false, nil
}

func (g *fakeGit) LineCount(_ context.Context, root string, commit domain.GitHash, path string) (int, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.counted = append(g.counted, root+"@"+commit.String()+":"+path)
	files := g.files
	if own, ok := g.atCommit[commit]; ok {
		files = own
	}
	if files == nil {
		return 100, nil
	}
	count, ok := files[path]
	if !ok {
		return 0, errors.New("it does not exist in the commit")
	}
	return count, nil
}

func (g *fakeGit) FolderLines(_ context.Context, folder, path string) (int, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.counted = append(g.counted, folder+":"+path)
	count, ok := g.files[path]
	if !ok {
		return 0, errors.New("it does not exist in the folder")
	}
	return count, nil
}

func (g *fakeGit) FolderDiff(_ context.Context, folder, backup string, changes domain.FolderChanges) (task.Diff, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.folderDiffs = append(g.folderDiffs, folder+" against "+backup)
	var diff task.Diff
	for _, c := range changes.FileChanges() {
		diff.Files = append(diff.Files, task.FileStat{Path: c.Path, Kind: c.Kind})
		diff.Text += "diff --git a/" + c.Path + " b/" + c.Path + "\n+" + string(c.Kind) + "\n"
	}
	return diff, nil
}

func (g *fakeGit) discards() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]string(nil), g.unlooked...)
}

type fakeRuns struct {
	mu          sync.Mutex
	busy        map[domain.PersonaID]bool
	taken       map[domain.PersonaID]bool
	blocked     error
	startErr    error
	started     []review.StartRun
	stopped     []domain.RunID
	closed      []domain.RunID
	script      func(req review.StartRun)
	opened      []domain.RunID
	reopened    run.TaskRun
	reopenedWeb domain.WebAccess
	freshAsked  []bool
	canCalls    int
	onStop      func(id domain.RunID)
	onAsk       func()
	reviewer    map[domain.RunID]bool
}

func newFakeRuns() *fakeRuns { return &fakeRuns{busy: map[domain.PersonaID]bool{}} }

func (f *fakeRuns) callsToCanStart() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.canCalls
}

func (f *fakeRuns) LeftReviewer(_ context.Context, id domain.RunID) (run.TaskRun, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.reviewer[id] {
		return run.TaskRun{}, false, nil
	}
	return run.TaskRun{Regular: true}, true, nil
}

func (f *fakeRuns) CanStart(_ context.Context, p domain.PersonaID) error {
	f.mu.Lock()
	hook := f.onAsk
	f.mu.Unlock()
	if hook != nil {
		hook()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.canCalls++
	switch {
	case f.blocked != nil:
		return f.blocked
	case f.busy[p]:
		return fmt.Errorf("%w: %s already has a live run", run.ErrRunBusy, p)
	}
	return nil
}

func (f *fakeRuns) Start(_ context.Context, req review.StartRun) error {
	f.mu.Lock()
	if f.startErr != nil {
		defer f.mu.Unlock()
		return f.startErr
	}
	if f.busy[req.Persona] || f.taken[req.Persona] {
		defer f.mu.Unlock()
		return fmt.Errorf("%w: %s already has a live run", run.ErrRunBusy, req.Persona)
	}
	f.busy[req.Persona] = true
	f.started = append(f.started, req)
	script := f.script
	f.mu.Unlock()
	if script != nil {
		go script(req)
	}
	return nil
}

func (f *fakeRuns) Reopen(_ context.Context, id domain.RunID, _ review.ResearchAgent, web domain.WebAccess, freshReviewer bool) (run.TaskRun, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.opened = append(f.opened, id)
	f.reopenedWeb = web
	f.freshAsked = append(f.freshAsked, freshReviewer)
	return f.reopened, nil
}

func (f *fakeRuns) reopenedWithFreshReviewer() []bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.freshAsked)
}

func (f *fakeRuns) Stop(_ context.Context, id domain.RunID) error {
	f.mu.Lock()
	hook := f.onStop
	f.mu.Unlock()
	if hook != nil {
		hook(id)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stopped = append(f.stopped, id)
	for _, req := range f.started {
		if req.RunID == id {
			delete(f.busy, req.Persona)
		}
	}
	return nil
}

func (f *fakeRuns) Close(id domain.RunID) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = append(f.closed, id)
}

func (f *fakeRuns) snapshot() (started []review.StartRun, stopped, closed []domain.RunID) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]review.StartRun(nil), f.started...), append([]domain.RunID(nil), f.stopped...), append([]domain.RunID(nil), f.closed...)
}

type rig struct {
	svc     *review.Service
	store   *memory.Store
	git     *fakeGit
	runs    *fakeRuns
	project domain.Project
	profile domain.GateProfile
	gate    domain.Gate
	env     *counterEnv
	clock   *fakeclock.Clock
	roster  *fakeRoster
}

func newRig(t *testing.T, personas ...domain.Persona) *rig {
	t.Helper()
	if len(personas) == 0 {
		personas = []domain.Persona{persona("dinesh", domain.RoleBuilder), persona("gilfoyle", domain.RoleReviewer)}
	}
	store := memory.NewStore()
	name, _ := domain.ParseName("P")
	repository, _ := domain.ParseRepository("/home/me/repo")
	branch, _ := domain.ParseBranch("main")
	projectID, _ := domain.ParseProjectID(projectUID)
	project, events := domain.AddProject(projectID, name, domain.NewRepositoryRoot(domain.RootIDOf(repository), repository, branch), at)
	require.NoError(t, store.SaveProject(t.Context(), project, events...))
	profile := domain.ProfileFor(domain.KindCode, project.Roots(), domain.ReviewChoice{})
	clock := fakeclock.New(at)
	r := &rig{roster: &fakeRoster{personas: personas}, store: store, git: newFakeGit(), runs: newFakeRuns(), project: project, profile: profile, clock: clock, env: &counterEnv{clock: clock}}
	for _, g := range profile.Gates() {
		if g.Kind() == domain.GateReview {
			r.gate = g
		}
	}
	r.svc = review.New(r.roster, r.runs, r.git, r.env).WithTasks(store).WithSettings(review.Settings{PollEvery: 5 * time.Millisecond})
	return r
}

func (r *rig) contract(t *testing.T, title string) domain.Contract {
	t.Helper()
	contract, err := domain.ParseContract(domain.ContractInput{Title: title, Objective: "serve the version", Criteria: []string{"GET /version is 200"}, Scope: []string{"api/**"}})
	require.NoError(t, err)
	return contract
}

func (r *rig) submit(t *testing.T, started domain.Task, n int) domain.Task {
	t.Helper()
	submitted, _, err := started.Submit(runUID, subject(n), []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "TestVersion"}}, at)
	require.NoError(t, err)
	require.NoError(t, r.store.SaveTask(t.Context(), submitted))
	return submitted
}

func (r *rig) standalone(t *testing.T, n int, author domain.PersonaID) domain.Task {
	t.Helper()
	created, _ := domain.CreateTask(taskID(n), r.project.ID(), r.contract(t, fmt.Sprintf("Task %d", n)), at)
	ready, _, err := created.MakeReady(at)
	require.NoError(t, err)
	started, _, err := ready.Start(author, runUID, domain.NewPin([]domain.RootCommit{{Root: r.project.Home().ID(), Commit: hash(1000)}}), at)
	require.NoError(t, err)
	return r.submit(t, started, 100+n)
}

func (r *rig) goal(t *testing.T, uid string, tasks ...int) domain.Goal {
	t.Helper()
	brief, err := domain.ParseBrief("Add a /version endpoint")
	require.NoError(t, err)
	id, _ := domain.ParseGoalID(uid)
	goal, events := domain.SubmitGoal(id, r.project.ID(), brief, []domain.RootCommit{{Root: r.project.Home().ID(), Commit: hash(1000)}}, at)
	var items []domain.PlanItemInput
	var ids []domain.TaskID
	for _, n := range tasks {
		ids = append(ids, taskID(n))
		items = append(items, domain.PlanItemInput{Key: fmt.Sprintf("t%d", n), Role: "builder", Size: "S", Contract: domain.ContractInput{Title: fmt.Sprintf("Part %d", n), Objective: "do it", Criteria: []string{"it works"}}, Review: domain.ReviewChoiceInput{Level: "full", Reason: "The test plan asks for the whole review."}})
	}
	plan, err := domain.ParsePlan(domain.PlanInput{Rationale: "because", Items: items})
	require.NoError(t, err)
	proposed, more, err := goal.Propose(plan, at)
	require.NoError(t, err)
	approved, more2, err := proposed.Approve(ids, at)
	require.NoError(t, err)
	require.NoError(t, r.store.SaveGoal(t.Context(), goal, events...))
	_, err = r.store.UpdateGoal(t.Context(), id, func(domain.Goal) (domain.Goal, []domain.Event, error) { return approved, append(more, more2...), nil })
	require.NoError(t, err)
	return approved
}

func (r *rig) goalTask(t *testing.T, goal domain.Goal, n int, author domain.PersonaID, finish string) domain.Task {
	t.Helper()
	created, _, err := domain.CreateGoalTask(taskID(n), r.project.ID(), goal.ID(), nil, "", domain.KindCode, domain.SizeS, 0, r.contract(t, fmt.Sprintf("Part %d", n)), at)
	require.NoError(t, err)
	if finish == "ready" {
		require.NoError(t, r.store.SaveTask(t.Context(), created))
		return created
	}
	started, _, err := created.Start(author, runUID, domain.NewPin([]domain.RootCommit{{Root: r.project.Home().ID(), Commit: hash(1500)}}), at)
	require.NoError(t, err)
	if finish == "active" {
		require.NoError(t, r.store.SaveTask(t.Context(), started))
		return started
	}
	return r.submit(t, started, 100+n)
}

func (r *rig) request(t *testing.T, tk domain.Task, goal domain.Goal) review.Request {
	t.Helper()
	return review.Request{Task: tk, Gate: r.gate, Subject: tk.Submitted(), Repository: r.project.Home().Repository(), Goal: goal}
}

func evidence(path string) []domain.CitationInput {
	return []domain.CitationInput{{Path: path, Line: 4, Quote: "return 200"}}
}

func approval() domain.VerdictInput {
	return domain.VerdictInput{Reasoning: "checked it", Verdict: "approved", Categories: []domain.CategoryInput{
		{Category: "correctness", Result: "pass", Evidence: evidence("api.go")}, {Category: "tests", Result: "pass", Evidence: evidence("api_test.go")},
		{Category: "scope", Result: "pass", Evidence: evidence("api.go")}, {Category: "conflicts", Result: "pass", Evidence: evidence("api.go")},
	}}
}

func bug() domain.VerdictInput {
	return domain.VerdictInput{Reasoning: "checked it", Verdict: "changes_requested", Findings: []domain.FindingInput{
		{Severity: "major", Category: "correctness", Path: "api.go", Line: 7, Text: "off by one", Fix: "use <="},
		{Severity: "minor", Category: "tests", Text: "no place given"},
	}}
}

func (r *rig) answers(in domain.VerdictInput) {
	r.runs.script = func(req review.StartRun) {
		if _, err := req.Agent.Verdict(context.Background(), req.RunID, in); err != nil {
			panic(err)
		}
	}
}

func (r *rig) ends() {
	r.runs.script = func(req review.StartRun) { r.svc.RunEnded(req.RunID, domain.OutcomeStopped) }
}

type reviewed struct {
	review domain.Review
	err    error
}

type pending struct{ out chan reviewed }

func (r *rig) reviewAsync(ctx context.Context, req review.Request) *pending {
	p := &pending{out: make(chan reviewed, 1)}
	go func() {
		got, err := r.svc.Review(ctx, req)
		p.out <- reviewed{got, err}
	}()
	return p
}

func (p *pending) await(t *testing.T, r *rig, step time.Duration, each func(i int)) reviewed {
	t.Helper()
	var result reviewed
	finished := false
	r.clock.Pump(t, func() bool {
		select {
		case result = <-p.out:
			finished = true
		default:
		}
		return finished
	}, step, each)
	return result
}

func (f *fakeRuns) FreshSubagents(context.Context, domain.PersonaID) bool { return true }
