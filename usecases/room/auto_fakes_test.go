package room_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
	"github.com/bionis-labs/silly-cone-valley/usecases/room"
)

const (
	goalUID    = "9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"
	projectUID = "5c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"
	commitOne  = "1111111111111111111111111111111111111111"
	commitTwo  = "2222222222222222222222222222222222222222"
	treeHash   = "3333333333333333333333333333333333333333"

	repositoryPath = "/home/me/repo"
)

func taskUID(n int) domain.TaskID {
	return domain.TaskID(fmt.Sprintf("aaaaaaaa-1d4e-4f50-8a9b-%012d", n))
}

type board struct {
	failing atomic.Bool
	mu      sync.Mutex
	tasks   map[domain.TaskID]domain.Task
	goals   map[domain.GoalID]domain.Goal
	changes map[domain.TaskID]domain.Task
	history map[domain.TaskID][]feed.Entry
	project domain.Project
}

func newBoard() *board {
	goalID, _ := domain.ParseGoalID(goalUID)
	projectID, _ := domain.ParseProjectID(projectUID)
	base, _ := domain.ParseGitHash(commitOne)
	brief, _ := domain.ParseBrief("Ship the limiter")
	goal, _ := domain.SubmitGoal(goalID, projectID, brief, []domain.RootCommit{{Root: "repo", Commit: base}}, start)
	name, _ := domain.ParseName("Limiter")
	repository, _ := domain.ParseRepository(repositoryPath)
	branch, _ := domain.ParseBranch("main")
	project, _ := domain.AddProject(projectID, name, domain.NewRepositoryRoot(domain.RootIDOf(repository), repository, branch), start)
	return &board{tasks: map[domain.TaskID]domain.Task{}, goals: map[domain.GoalID]domain.Goal{goalID: goal}, changes: map[domain.TaskID]domain.Task{}, project: project}
}

func (b *board) TaskHistory(_ context.Context, id domain.TaskID, after uint64, _ int) ([]feed.Entry, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(b.history[id]), func(e feed.Entry) bool { return e.Seq <= after }), nil
}

func (b *board) GetProject(_ context.Context, id domain.ProjectID) (domain.Project, error) {
	if id != b.project.ID() {
		return domain.Project{}, domain.NotFound("project", id)
	}
	return b.project, nil
}

func (b *board) GetTask(_ context.Context, id domain.TaskID) (domain.Task, error) {
	if b.failing.Load() {
		return domain.Task{}, errors.New("the store is down")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	t, ok := b.tasks[id]
	if !ok {
		return domain.Task{}, domain.NotFound("task", id)
	}
	if next, queued := b.changes[id]; queued {
		b.tasks[id] = next
		delete(b.changes, id)
	}
	return t, nil
}

func (b *board) changeAfterNextRead(t domain.Task) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.changes[t.ID()] = t
}

func (b *board) GetGoal(_ context.Context, id domain.GoalID) (domain.Goal, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	g, ok := b.goals[id]
	if !ok {
		return domain.Goal{}, domain.NotFound("goal", id)
	}
	return g, nil
}

func (b *board) put(t domain.Task) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.tasks[t.ID()] = t
}

func (b *board) putGoal(g domain.Goal) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.goals[g.ID()] = g
}

type fakeFiles struct {
	mu         sync.Mutex
	lines      map[string]int
	looks      []string
	unlooks    []string
	counted    []string
	failChecks error
	copyCalls  []copyCall
	failCopies error
	absent     map[string]bool
}

type copyCall struct {
	Root   string
	Commit domain.GitHash
	Paths  []string
	Into   string
}

func (f *fakeFiles) CopyFromGoal(_ context.Context, root string, commit domain.GitHash, paths []string, into string) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.copyCalls = append(f.copyCalls, copyCall{Root: root, Commit: commit, Paths: append([]string(nil), paths...), Into: into})
	if f.failCopies != nil {
		return nil, f.failCopies
	}
	var copied []string
	for _, p := range paths {
		if !f.absent[p] {
			copied = append(copied, p)
			f.lines[commit.String()+":"+p] = 20
		}
	}
	return copied, nil
}

func (f *fakeFiles) copies() []copyCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]copyCall(nil), f.copyCalls...)
}

func newFakeFiles() *fakeFiles { return &fakeFiles{lines: map[string]int{"api.go": 10}} }

func (f *fakeFiles) Look(_ context.Context, repository domain.Repository, name string, commit domain.GitHash) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failChecks != nil {
		return "", f.failChecks
	}
	f.looks = append(f.looks, repository.String()+"@"+commit.String()+"="+name)
	return repository.Look(name), nil
}

func (f *fakeFiles) Unlook(_ context.Context, _ domain.Repository, dir string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.unlooks = append(f.unlooks, dir)
	return nil
}

func (f *fakeFiles) LineCount(_ context.Context, root string, commit domain.GitHash, path string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.counted = append(f.counted, root+"@"+commit.String()+":"+path)
	n, ok := f.lines[commit.String()+":"+path]
	if !ok {
		n, ok = f.lines[path]
	}
	if !ok {
		return 0, errors.New("it does not exist in the commit")
	}
	return n, nil
}

func (f *fakeFiles) looked() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.looks...)
}

func (f *fakeFiles) removed() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.unlooks...)
}

func (f *fakeFiles) countedAt() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.counted...)
}

type eventLog struct {
	streams atomic.Int32
	mu      sync.Mutex
	entries []feed.Entry
	wake    chan struct{}
}

func (l *eventLog) add(e domain.Event) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries = append(l.entries, feed.Entry{Seq: uint64(len(l.entries) + 1000), Event: e})
	if l.wake != nil {
		close(l.wake)
		l.wake = nil
	}
}

func (l *eventLog) Stream(ctx context.Context, after uint64, send func(feed.Entry) error) error {
	l.streams.Add(1)
	for {
		l.mu.Lock()
		var next []feed.Entry
		for _, e := range l.entries {
			if e.Seq > after {
				next = append(next, e)
			}
		}
		if len(next) == 0 {
			if l.wake == nil {
				l.wake = make(chan struct{})
			}
			wake := l.wake
			l.mu.Unlock()
			select {
			case <-wake:
				continue
			case <-ctx.Done():
				return nil
			}
		}
		l.mu.Unlock()
		for _, e := range next {
			if err := send(e); err != nil {
				return err
			}
			after = e.Seq
		}
	}
}

var _ room.Stream = (*eventLog)(nil)

type taskFixture struct {
	t       *testing.T
	profile domain.GateProfile
}

func newTaskFixture(t *testing.T) taskFixture {
	t.Helper()
	repository, err := domain.ParseRepository("/home/me/repo")
	require.NoError(t, err)
	branch, err := domain.ParseBranch("main")
	require.NoError(t, err)
	profile := domain.ProfileFor(domain.KindCode, []domain.Root{domain.NewRepositoryRoot(domain.RootIDOf(repository), repository, branch)}, domain.ReviewChoice{})
	return taskFixture{t: t, profile: profile}
}

func (f taskFixture) subject(commit string) domain.Subject {
	s, err := domain.ParseSubject(commit, treeHash)
	require.NoError(f.t, err)
	return s
}

func (f taskFixture) active(n int, persona domain.PersonaID, attempts int) domain.Task {
	return f.activeAs(n, persona, attempts, domain.ContractInput{Title: "Rate limit", Objective: "429 over the limit", Criteria: []string{"one"}, Scope: []string{"internal/**"}}, domain.KindCode, domain.RoleBuilder)
}

func (f taskFixture) activeAs(n int, persona domain.PersonaID, attempts int, in domain.ContractInput, kind domain.TaskKind, role domain.Role) domain.Task {
	t := f.t
	t.Helper()
	project, err := domain.ParseProjectID(projectUID)
	require.NoError(t, err)
	goal, err := domain.ParseGoalID(goalUID)
	require.NoError(t, err)
	contract, err := domain.ParseContract(in)
	require.NoError(t, err)
	task, _, err := domain.CreateGoalTask(taskUID(n), project, goal, nil, role, kind, domain.SizeS, 0, contract, start)
	require.NoError(t, err)
	base, err := domain.ParseGitHash(commitOne)
	require.NoError(t, err)
	pin := domain.NewPin([]domain.RootCommit{{Root: "repo", Commit: base}})
	for attempt := 1; attempt <= attempts; attempt++ {
		run := domain.RunID(fmt.Sprintf("run-%d", attempt))
		task, _, err = task.Start(persona, run, pin, start)
		require.NoError(t, err)
		if attempt < attempts {
			task, _, err = task.Release(run, domain.ReleaseRunStopped, start)
			require.NoError(t, err)
		}
	}
	return task
}

func (f taskFixture) submitted(task domain.Task, commit string) domain.Task {
	f.t.Helper()
	var checklist []domain.ChecklistEntry
	for _, c := range task.Contract().Criteria() {
		checklist = append(checklist, domain.ChecklistEntry{Criterion: c.ID, Met: true, Evidence: "x"})
	}
	next, _, err := task.Submit(task.Run(), f.subject(commit), checklist, start)
	require.NoError(f.t, err)
	return next
}

func (f taskFixture) verifying(n int, persona domain.PersonaID, attempts int, commit string) domain.Task {
	f.t.Helper()
	task, _, err := f.active(n, persona, attempts).Submit(domain.RunID(fmt.Sprintf("run-%d", attempts)), f.subject(commit), []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "x"}}, start)
	require.NoError(f.t, err)
	return task
}

func (f taskFixture) readyAfter(n int, persona domain.PersonaID, attempts int) domain.Task {
	f.t.Helper()
	task, _, err := f.active(n, persona, attempts).Release(domain.RunID(fmt.Sprintf("run-%d", attempts)), domain.ReleaseRunStopped, start)
	require.NoError(f.t, err)
	return task
}

func (f taskFixture) changes(task domain.Task, commit string, categories ...string) domain.Receipt {
	f.t.Helper()
	return f.changesBy("", task, commit, categories...)
}

func (f taskFixture) changesBy(wrote domain.PersonaID, task domain.Task, commit string, categories ...string) domain.Receipt {
	t := f.t
	t.Helper()
	var findings []domain.FindingInput
	for _, category := range categories {
		findings = append(findings, domain.FindingInput{Severity: "major", Category: category, Path: "api.go", Line: 7, Text: "the " + category + " is missing", Fix: "add it"})
	}
	review, err := domain.ParseVerdict(domain.VerdictInput{Verdict: "changes_requested", Reasoning: "I read the diff.", Findings: findings}, []string{"correctness", "tests"})
	require.NoError(t, err)
	return f.receipt(task, commit, review.By(wrote))
}

func (f taskFixture) approval(task domain.Task, commit string) domain.Receipt {
	t := f.t
	t.Helper()
	evidence := []domain.CitationInput{{Path: "api.go", Line: 4, Quote: "return 200"}}
	review, err := domain.ParseVerdict(domain.VerdictInput{Verdict: "approved", Categories: []domain.CategoryInput{
		{Category: "correctness", Result: "pass", Evidence: evidence}, {Category: "tests", Result: "pass", Evidence: evidence},
	}}, []string{"correctness", "tests"})
	require.NoError(t, err)
	return f.receipt(task, commit, review)
}

func (f taskFixture) receipt(task domain.Task, commit string, review domain.Review) domain.Receipt {
	f.t.Helper()
	gate, err := domain.ParseGateID("review")
	require.NoError(f.t, err)
	receipt, err := domain.NewReviewReceipt(task.ID(), gate, f.subject(commit), review, start, start)
	require.NoError(f.t, err)
	return receipt
}
