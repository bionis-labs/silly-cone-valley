package contract

import (
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

func Work(t *testing.T, newStore StoreFactory) {
	t.Helper()
	cases := map[string]func(*testing.T, StoreFactory){
		"a project is read back and listed on the board in the order it was added":                                               projectsRoundTrip,
		"a project keeps its auto-approval settings, on by default, and saves the change with its event":                         projectAutoApprovalRoundTrip,
		"a project keeps its roots in order with their own checks, and a stale save does not drop one":                           projectRootsRoundTrip,
		"an update of a project with its work sees that project's tasks and goals and no other's, and a refusal changes nothing": projectWorkInTheUpdate,
		"a task survives storage in every shape it can have":                                                                     tasksRoundTrip,
		"a task that was cancelled or deferred over a leftover is read back one by one and on the board":                         tasksWithLeftoversRoundTrip,
		"saving a task again keeps its place and shows its latest state":                                                         taskKeepsItsPlace,
		"a task of an unknown project or a receipt of an unknown task is not found":                                              unknownParents,
		"a refused save appends no events":                                                                                       refusedSaveIsAtomic,
		"updating a task is one atomic step and a refusal changes nothing":                                                       updateIsAtomic,
		"updates racing on one task lose none of their changes":                                                                  updatesDoNotRace,
		"task history holds only that task's events, after a cursor, up to a limit":                                              taskHistoryScopes,
		"the time of a task's last change of state is the same from either store":                                                taskStateSince,
		"the board carries each task's time of last change of state, the same as its whole history says":                         boardStateTimes,
		"the board carries each goal's time of last change of state, the same as its whole history says":                         boardGoalStateTimes,
		"the board is as of the last event":                                                                                      boardAsOf,
		"a receipt keeps its evidence, saving it twice records it once":                                                          receiptsAreIdempotent,
		"receipts are kept per task in the order they were saved":                                                                receiptsPerTask,
		"every work event is stored and comes back from the log exactly as it was sent":                                          workEventsRoundTrip,
	}
	for name, run := range cases {
		t.Run(name, func(t *testing.T) { run(t, newStore) })
	}
}

type workFixture struct {
	project domain.Project
	profile domain.GateProfile
	subject domain.Subject
}

func newWork(t *testing.T) workFixture {
	t.Helper()
	id, err := domain.ParseProjectID(sampleProjectID)
	require.NoError(t, err)
	name, _ := domain.ParseName("Silly-Cone Valley")
	repository, err := domain.ParseRepository("/data/repo")
	require.NoError(t, err)
	base, err := domain.ParseBranch("main")
	require.NoError(t, err)
	project, _ := domain.AddProject(id, name, domain.NewRepositoryRoot(domain.RootIDOf(repository), repository, base), sampleAt)
	subject, err := domain.ParseSubject(sampleCommit, sampleTree)
	require.NoError(t, err)
	return workFixture{project: project, profile: project.Profile(domain.KindCode, domain.ReviewChoice{}), subject: subject}
}

func (w workFixture) task(t *testing.T, id string) domain.Task {
	t.Helper()
	taskID, err := domain.ParseTaskID(id)
	require.NoError(t, err)
	contract, err := domain.ParseContract(domain.ContractInput{
		Title: "Rate limit", Objective: "Résumé: \"quoted\" <tag>\nsecond line", Criteria: []string{"one", "two"}, Constraints: []string{"keep it small"}, Scope: []string{"internal/**"},
	})
	require.NoError(t, err)
	task, _ := domain.CreateTask(taskID, w.project.ID(), contract, sampleAt)
	return task
}

func (w workFixture) labelled(t *testing.T, id string) domain.Task {
	t.Helper()
	labels, err := domain.ParseTaskLabels(domain.TaskLabelsInput{WorkType: "chore", Owner: "erlich", Size: "XL"})
	require.NoError(t, err)
	task, _ := domain.CreateLabelledTask(w.task(t, id).ID(), w.project.ID(), w.task(t, id).Contract(), labels, sampleAt)
	return task
}

func (w workFixture) active(t *testing.T, id string) domain.Task {
	t.Helper()
	task, _, err := w.task(t, id).MakeReady(sampleAt)
	require.NoError(t, err)
	base, err := domain.ParseGitHash(sampleCommit)
	require.NoError(t, err)
	task, _, err = task.Start("erlich", sampleRunID, domain.NewPin([]domain.RootCommit{{Root: w.project.Home().ID(), Commit: base}}), sampleAt)
	require.NoError(t, err)
	return task
}

func (w workFixture) verifying(t *testing.T, id string) domain.Task {
	t.Helper()
	task, _, err := w.active(t, id).Submit(sampleRunID, w.subject, []domain.ChecklistEntry{
		{Criterion: "a1", Met: true, Evidence: "TestOne \"quoted\""}, {Criterion: "a2", Met: false, Evidence: "later"},
	}, sampleAt)
	require.NoError(t, err)
	return task
}

func (w workFixture) done(t *testing.T, id string) domain.Task {
	t.Helper()
	task := w.verifying(t, id)
	task, _, err := task.Settle(w.profile, w.passingReceipts(t, task), sampleAt)
	require.NoError(t, err)
	landing, err := domain.ParseLanding(task.Branch(), true, "https://github.com/o/r/pull/1", "https://github.com/o/r/compare/x")
	require.NoError(t, err)
	task, _, err = task.Land([]domain.RootLanding{{Root: task.Pin().Bases()[0].Root, Landing: landing}}, sampleAt)
	require.NoError(t, err)
	return task
}

func (w workFixture) sentBack(t *testing.T, id string) domain.Task {
	t.Helper()
	task := w.verifying(t, id)
	task, _, err := task.Settle(w.profile, w.passingReceipts(t, task), sampleAt)
	require.NoError(t, err)
	task, _, err = task.SendBack(task.Submitted().Commit().String(), []domain.LineComment{{Path: "a \"b\".go", Side: "new", Line: 2, Quote: "x", Text: "first\nsecond"}}, sampleAt)
	require.NoError(t, err)
	return task
}

func (w workFixture) passingReceipts(t *testing.T, task domain.Task) []domain.Receipt {
	t.Helper()
	var receipts []domain.Receipt
	for _, gate := range []string{"guard", "checklist"} {
		r, err := domain.NewReceipt(task.ID(), mustGateID(t, gate), w.subject, domain.VerdictPass, nil, sampleAt, sampleAt)
		require.NoError(t, err)
		receipts = append(receipts, r)
	}
	return append(receipts, reviewReceiptsOf(t, w, task)[0])
}

func mustGateID(t *testing.T, id string) domain.GateID {
	t.Helper()
	g, err := domain.ParseGateID(id)
	require.NoError(t, err)
	return g
}

const (
	taskOne   = "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a01"
	taskTwo   = "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a02"
	taskThree = "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a03"
)

func seedProject(t *testing.T, s Store, w workFixture) {
	t.Helper()
	require.NoError(t, s.SaveProject(t.Context(), w.project))
}

func projectsRoundTrip(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	w := newWork(t)
	_, added := domain.AddProject(w.project.ID(), w.project.Name(), w.project.Home(), sampleAt)
	require.NoError(t, s.SaveProject(t.Context(), w.project, added...))

	got, err := s.GetProject(t.Context(), w.project.ID())
	board, boardErr := s.Board(t.Context())

	require.NoError(t, err)
	require.Equal(t, w.project, got)
	require.NoError(t, boardErr)
	require.Equal(t, []domain.Project{w.project}, board.Projects)
}

func projectAutoApprovalRoundTrip(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	w := newWork(t)
	seedProject(t, s, w)
	got, err := s.GetProject(t.Context(), w.project.ID())
	require.NoError(t, err)
	require.Equal(t, domain.DefaultAutoApproval(), got.AutoApproval(), "a new project has auto-approval on at the defaults")
	settings, err := domain.ParseAutoApprovalSettings(domain.AutoApprovalSettingsInput{On: false, MaxItems: 30, MaxSize: "L", Kinds: []string{"research", "code"}, HoldSeconds: 90})
	require.NoError(t, err)
	changed, events := w.project.SetAutoApproval(settings, sampleAt)

	require.NoError(t, s.SaveProject(t.Context(), changed, events...))

	got, err = s.GetProject(t.Context(), w.project.ID())
	require.NoError(t, err)
	require.Equal(t, changed, got)
	board, err := s.Board(t.Context())
	require.NoError(t, err)
	require.Equal(t, []domain.Project{changed}, board.Projects, "saving a project again keeps one row")
	entries, err := s.After(t.Context(), 0, 10)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.Equal(t, events[0], entries[0].Event)
}

func projectRootsRoundTrip(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	w := newWork(t)
	seedProject(t, s, w)
	stale, err := s.GetProject(t.Context(), w.project.ID())
	require.NoError(t, err)
	docs := sampleRoot(t, "docs", "/data/docs", "trunk")
	api := sampleRoot(t, "api", "/data/api", "main")

	updated, err := s.UpdateProject(t.Context(), w.project.ID(), func(p domain.Project) (domain.Project, []domain.Event, error) {
		withDocs, added, err := p.AddRoot(docs, sampleAt)
		if err != nil {
			return p, nil, err
		}
		withAPI, more, err := withDocs.AddRoot(api, sampleAt)
		return withAPI, append(added, more...), err
	})

	require.NoError(t, err)
	got, err := s.GetProject(t.Context(), w.project.ID())
	require.NoError(t, err)
	require.Equal(t, updated, got)
	require.Equal(t, []domain.RootID{w.project.Home().ID(), "docs", "api"}, rootsOf(got), "the roots come back in the order they were added, home first")
	gotAPI, ok := got.Root("api")
	require.True(t, ok)
	require.Equal(t, api, gotAPI)
	settings, err := domain.ParseAutoApprovalSettings(domain.AutoApprovalSettingsInput{On: false, MaxItems: 4, MaxSize: "M", Kinds: []string{"code"}})
	require.NoError(t, err)
	changed, events := stale.SetAutoApproval(settings, sampleAt)
	require.NoError(t, s.SaveProject(t.Context(), changed, events...))
	got, err = s.GetProject(t.Context(), w.project.ID())
	require.NoError(t, err)
	require.Equal(t, []domain.RootID{w.project.Home().ID(), "docs", "api"}, rootsOf(got), "a stale save of the project keeps the roots added since")

	release, err := domain.ParseBranch("release")
	require.NoError(t, err)
	_, err = s.UpdateProject(t.Context(), w.project.ID(), func(p domain.Project) (domain.Project, []domain.Event, error) {
		moved, changed, err := p.ChangeRoot("docs", release, sampleAt)
		if err != nil {
			return p, nil, err
		}
		removed, gone, err := moved.RemoveRoot("api", sampleAt)
		return removed, append(changed, gone...), err
	})

	require.NoError(t, err)
	got, err = s.GetProject(t.Context(), w.project.ID())
	require.NoError(t, err)
	require.Equal(t, []domain.RootID{w.project.Home().ID(), "docs"}, rootsOf(got))
	gotDocs, _ := got.Root("docs")
	require.Equal(t, release, gotDocs.Branch())
	board, err := s.Board(t.Context())
	require.NoError(t, err)
	require.Equal(t, []domain.Project{got}, board.Projects)
	entries, err := s.After(t.Context(), 0, 20)
	require.NoError(t, err)
	var kinds []string
	for _, e := range entries {
		kinds = append(kinds, e.Event.EventName())
	}
	require.Equal(t, []string{"project.root_added", "project.root_added", "project.auto_approval_set", "project.root_changed", "project.root_removed"}, kinds)
}

func projectWorkInTheUpdate(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	w := newWork(t)
	goal := seedGoal(t, s, w, "9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	first := w.task(t, "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a01")
	require.NoError(t, s.SaveTask(t.Context(), first))
	otherID, err := domain.ParseProjectID("5b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a77")
	require.NoError(t, err)
	repository, err := domain.ParseRepository("/data/other")
	require.NoError(t, err)
	other, _ := domain.AddProject(otherID, w.project.Name(), domain.NewRepositoryRoot("other", repository, w.project.Home().Branch()), sampleAt)
	require.NoError(t, s.SaveProject(t.Context(), other))
	elsewhere := workFixture{project: other, profile: w.profile, subject: w.subject}.task(t, "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a02")
	require.NoError(t, s.SaveTask(t.Context(), elsewhere))
	docs := sampleRoot(t, "docs", "/data/docs", "trunk")
	var seen task.ProjectWork

	_, err = s.UpdateProjectWithWork(t.Context(), w.project.ID(), func(p domain.Project, work task.ProjectWork) (domain.Project, []domain.Event, error) {
		seen = work
		if err := domain.RootsAtRest(work.Tasks, work.Goals); err != nil {
			return p, nil, err
		}
		return p.AddRoot(docs, sampleAt)
	})

	require.ErrorIs(t, err, domain.ErrConflict, "the goal of the project is open")
	require.Equal(t, []domain.TaskID{first.ID()}, taskIDsOf(seen.Tasks))
	require.Len(t, seen.Goals, 1)
	require.Equal(t, goal.ID(), seen.Goals[0].ID())
	got, err := s.GetProject(t.Context(), w.project.ID())
	require.NoError(t, err)
	require.Equal(t, []domain.RootID{w.project.Home().ID()}, rootsOf(got), "the refused change was not applied")

	added, err := s.UpdateProjectWithWork(t.Context(), other.ID(), func(p domain.Project, work task.ProjectWork) (domain.Project, []domain.Event, error) {
		seen = work
		return p.AddRoot(docs, sampleAt)
	})

	require.NoError(t, err)
	require.Equal(t, []domain.TaskID{elsewhere.ID()}, taskIDsOf(seen.Tasks))
	require.Empty(t, seen.Goals)
	got, err = s.GetProject(t.Context(), other.ID())
	require.NoError(t, err)
	require.Equal(t, added, got)
	require.Equal(t, []domain.RootID{"other", "docs"}, rootsOf(got))
}

func taskIDsOf(tasks []domain.Task) []domain.TaskID {
	var out []domain.TaskID
	for _, t := range tasks {
		out = append(out, t.ID())
	}
	return out
}

func sampleRoot(t *testing.T, id, path, branch string) domain.Root {
	t.Helper()
	repository, err := domain.ParseRepository(path)
	require.NoError(t, err)
	b, err := domain.ParseBranch(branch)
	require.NoError(t, err)
	return domain.NewRepositoryRoot(domain.RootID(id), repository, b)
}

func rootsOf(p domain.Project) []domain.RootID {
	var out []domain.RootID
	for _, r := range p.Roots() {
		out = append(out, r.ID())
	}
	return out
}

func tasksRoundTrip(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	w := newWork(t)
	seedProject(t, s, w)
	blocked, _, err := w.active(t, taskTwo).Block(sampleRunID, "need the API key", sampleAt)
	require.NoError(t, err)
	frozen, _, err := w.active(t, taskThree).Freeze("breaker tripped", sampleAt)
	require.NoError(t, err)
	labelled := w.labelled(t, "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a07")
	labelledActive, _, err := labelled.MakeReady(sampleAt)
	require.NoError(t, err)
	base, err := domain.ParseGitHash(sampleCommit)
	require.NoError(t, err)
	labelledActive, _, err = labelledActive.Start("erlich", sampleRunID, domain.NewPin([]domain.RootCommit{{Root: w.project.Home().ID(), Commit: base}}), sampleAt)
	require.NoError(t, err)
	for _, task := range []domain.Task{w.task(t, taskOne), labelled, labelledActive, w.active(t, "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a04"), w.verifying(t, "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a05"), w.done(t, "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a06"), w.sentBack(t, "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a08"), blocked, frozen} {
		require.NoError(t, s.SaveTask(t.Context(), task))

		got, err := s.GetTask(t.Context(), task.ID())

		require.NoError(t, err, task.State())
		require.Equal(t, task, got, task.State())
		require.Equal(t, task.WorkType(), got.WorkType())
		require.Equal(t, task.Owner(), got.Owner())
		require.Equal(t, task.Size(), got.Size())
	}
	got, err := s.GetTask(t.Context(), labelledActive.ID())
	require.NoError(t, err)
	require.Equal(t, domain.WorkChore, got.WorkType())
	require.Equal(t, domain.PersonaID("erlich"), got.Owner())
	require.Equal(t, domain.SizeXL, got.Size())
}

func tasksWithLeftoversRoundTrip(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	w := newWork(t)
	seedProject(t, s, w)
	titleOnly, err := domain.ParseContract(domain.ContractInput{Title: "Just an idea"})
	require.NoError(t, err)
	ideaID, err := domain.ParseTaskID(taskOne)
	require.NoError(t, err)
	idea, _ := domain.CreateTask(ideaID, w.project.ID(), titleOnly, sampleAt)
	cancelledIdea, _, err := idea.Cancel(sampleAt)
	require.NoError(t, err)
	blocked, _, err := w.active(t, taskTwo).Block(sampleRunID, "need the API key", sampleAt)
	require.NoError(t, err)
	blockedThenCancelled, _, err := blocked.Cancel(sampleAt)
	require.NoError(t, err)
	blockedThenDeferred, _, err := w.active(t, taskThree).Block(sampleRunID, "need the API key", sampleAt)
	require.NoError(t, err)
	blockedThenDeferred, _, err = blockedThenDeferred.Defer(sampleAt)
	require.NoError(t, err)
	frozenThenCancelled, _, err := w.active(t, "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a04").Freeze("breaker tripped", sampleAt)
	require.NoError(t, err)
	frozenThenCancelled, _, err = frozenThenCancelled.Cancel(sampleAt)
	require.NoError(t, err)
	tasks := []domain.Task{cancelledIdea, blockedThenCancelled, blockedThenDeferred, frozenThenCancelled}
	for _, task := range tasks {
		require.NoError(t, s.SaveTask(t.Context(), task))

		got, err := s.GetTask(t.Context(), task.ID())

		require.NoError(t, err, task.State())
		require.Equal(t, task, got, task.State())
	}

	board, err := s.Board(t.Context())

	require.NoError(t, err)
	require.Equal(t, tasks, board.Tasks)
}

func taskKeepsItsPlace(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	w := newWork(t)
	seedProject(t, s, w)
	first, second := w.task(t, taskOne), w.task(t, taskTwo)
	require.NoError(t, s.SaveTask(t.Context(), first))
	require.NoError(t, s.SaveTask(t.Context(), second))
	ready, _, err := first.MakeReady(sampleAt)
	require.NoError(t, err)
	require.NoError(t, s.SaveTask(t.Context(), ready))

	board, err := s.Board(t.Context())

	require.NoError(t, err)
	require.Equal(t, []domain.Task{ready, second}, board.Tasks)
}

func unknownParents(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	w := newWork(t)
	task := w.task(t, taskOne)

	require.ErrorIs(t, s.SaveTask(t.Context(), task), domain.ErrNotFound)
	_, err := s.GetTask(t.Context(), task.ID())
	require.ErrorIs(t, err, domain.ErrNotFound)
	_, err = s.GetProject(t.Context(), w.project.ID())
	require.ErrorIs(t, err, domain.ErrNotFound)
	receipt, _ := domain.NewReceipt(task.ID(), mustGateID(t, "guard"), w.subject, domain.VerdictPass, nil, sampleAt, sampleAt)
	require.ErrorIs(t, s.SaveReceipt(t.Context(), receipt), domain.ErrNotFound)
}

func refusedSaveIsAtomic(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	w := newWork(t)
	task, events := domain.CreateTask(w.task(t, taskOne).ID(), w.project.ID(), w.task(t, taskOne).Contract(), sampleAt)

	require.Error(t, s.SaveTask(t.Context(), task, events...))

	logged, err := s.After(t.Context(), 0, 10)
	require.NoError(t, err)
	require.Empty(t, logged)
}

func taskHistoryScopes(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	w := newWork(t)
	seedProject(t, s, w)
	one, created := domain.CreateTask(w.task(t, taskOne).ID(), w.project.ID(), w.task(t, taskOne).Contract(), sampleAt)
	two, createdTwo := domain.CreateTask(w.task(t, taskTwo).ID(), w.project.ID(), w.task(t, taskTwo).Contract(), sampleAt)
	require.NoError(t, s.SaveTask(t.Context(), one, created...))
	require.NoError(t, s.SaveTask(t.Context(), two, createdTwo...))
	ready, readyEvents, err := one.MakeReady(sampleAt)
	require.NoError(t, err)
	require.NoError(t, s.SaveTask(t.Context(), ready, readyEvents...))

	all, err := s.TaskHistory(t.Context(), one.ID(), 0, 10)
	require.NoError(t, err)
	require.Len(t, all, 2)
	require.EqualValues(t, 1, all[0].Seq)
	require.EqualValues(t, 3, all[1].Seq)
	require.Equal(t, readyEvents[0], all[1].Event)
	later, err := s.TaskHistory(t.Context(), one.ID(), 1, 10)
	require.NoError(t, err)
	require.Len(t, later, 1)
	limited, err := s.TaskHistory(t.Context(), one.ID(), 0, 1)
	require.NoError(t, err)
	require.Len(t, limited, 1)
	none, err := s.TaskHistory(t.Context(), one.ID(), 0, 0)
	require.NoError(t, err)
	require.Empty(t, none)
}

func boardAsOf(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	w := newWork(t)
	_, added := domain.AddProject(w.project.ID(), w.project.Name(), w.project.Home(), sampleAt)
	require.NoError(t, s.SaveProject(t.Context(), w.project, added...))
	task, created := domain.CreateTask(w.task(t, taskOne).ID(), w.project.ID(), w.task(t, taskOne).Contract(), sampleAt)
	require.NoError(t, s.SaveTask(t.Context(), task, created...))

	board, err := s.Board(t.Context())

	require.NoError(t, err)
	require.EqualValues(t, 2, board.AsOf)
}

func receiptsAreIdempotent(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	w := newWork(t)
	seedProject(t, s, w)
	task := w.verifying(t, taskOne)
	require.NoError(t, s.SaveTask(t.Context(), task))
	evidence := []domain.Evidence{{Kind: domain.EvidenceChecklist, Ref: "blob-1", Summary: "212 passed, \"quoted\""}, {Kind: domain.EvidenceDiff, Ref: "", Summary: "", Rules: []domain.RuleCount{{Rule: domain.GuardDeleted, Count: 2}, {Rule: domain.GuardReplaced, Count: 1}}, Notes: []string{"This task deleted 2 protected files: a_test.go, b_test.go."}}}
	receipt, err := domain.NewReceipt(task.ID(), mustGateID(t, "guard"), w.subject, domain.VerdictFail, evidence, sampleAt, sampleAt.Add(1500*time.Millisecond))
	require.NoError(t, err)

	require.NoError(t, s.SaveReceipt(t.Context(), receipt, receipt.Recorded()))
	require.NoError(t, s.SaveReceipt(t.Context(), receipt, receipt.Recorded()))

	got, err := s.Receipts(t.Context(), task.ID())
	require.NoError(t, err)
	require.Equal(t, []domain.Receipt{receipt}, got)
	logged, err := s.After(t.Context(), 0, 10)
	require.NoError(t, err)
	require.Len(t, logged, 1)
}

func receiptsPerTask(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	w := newWork(t)
	seedProject(t, s, w)
	one, two := w.verifying(t, taskOne), w.verifying(t, taskTwo)
	require.NoError(t, s.SaveTask(t.Context(), one))
	require.NoError(t, s.SaveTask(t.Context(), two))
	var want []domain.Receipt
	for i, gate := range []string{"guard", "checklist", "review"} {
		r, err := domain.NewReceipt(one.ID(), mustGateID(t, gate), w.subject, domain.VerdictPass, nil, sampleAt, sampleAt.Add(time.Duration(2-i)*time.Hour))
		require.NoError(t, err)
		require.NoError(t, s.SaveReceipt(t.Context(), r))
		want = append(want, r)
	}
	other, _ := domain.NewReceipt(two.ID(), mustGateID(t, "guard"), w.subject, domain.VerdictPass, nil, sampleAt, sampleAt)
	require.NoError(t, s.SaveReceipt(t.Context(), other))

	got, err := s.Receipts(t.Context(), one.ID())
	require.NoError(t, err)
	require.Equal(t, want, got)
	none, err := s.Receipts(t.Context(), "unknown")
	require.NoError(t, err)
	require.Empty(t, none)
}

func workEventsRoundTrip(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	w := newWork(t)
	seedProject(t, s, w)
	task := w.task(t, taskOne)
	events := SampleWorkEvents(t)
	require.NoError(t, s.SaveTask(t.Context(), task, events...))

	got, err := s.After(t.Context(), 0, len(events)+1)

	require.NoError(t, err)
	require.Len(t, got, len(events))
	for i, e := range events {
		require.Equal(t, e, got[i].Event, e.EventName())
	}
}

type WorkSet struct {
	Project domain.Project
	Task    domain.Task
	Receipt domain.Receipt
}

func SampleWorkSet(t *testing.T) WorkSet {
	t.Helper()
	w := newWork(t)
	task := w.verifying(t, taskOne)
	receipt, err := domain.NewReceipt(task.ID(), mustGateID(t, "build"), w.subject, domain.VerdictPass,
		[]domain.Evidence{{Kind: domain.EvidenceChecklist, Ref: "blob-1", Summary: "212 passed"}}, sampleAt, sampleAt.Add(time.Second))
	require.NoError(t, err)
	return WorkSet{Project: w.project, Task: task, Receipt: receipt}
}

func updateIsAtomic(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	w := newWork(t)
	seedProject(t, s, w)
	task := w.task(t, taskOne)
	require.NoError(t, s.SaveTask(t.Context(), task))

	ready, err := s.UpdateTask(t.Context(), task.ID(), func(current domain.Task) (domain.Task, []domain.Event, error) {
		return current.MakeReady(sampleAt)
	})
	require.NoError(t, err)
	require.Equal(t, domain.TaskStateReady, ready.State())
	stored, err := s.GetTask(t.Context(), task.ID())
	require.NoError(t, err)
	require.Equal(t, ready, stored)
	logged, err := s.After(t.Context(), 0, 10)
	require.NoError(t, err)
	require.Len(t, logged, 1)

	refused, err := s.UpdateTask(t.Context(), task.ID(), func(current domain.Task) (domain.Task, []domain.Event, error) {
		return current.MakeReady(sampleAt)
	})
	require.ErrorIs(t, err, domain.ErrConflict)
	require.Equal(t, ready, refused)
	stored, err = s.GetTask(t.Context(), task.ID())
	require.NoError(t, err)
	require.Equal(t, ready, stored)
	logged, err = s.After(t.Context(), 0, 10)
	require.NoError(t, err)
	require.Len(t, logged, 1, "a refused update appends nothing")

	_, err = s.UpdateTask(t.Context(), "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4aff", func(current domain.Task) (domain.Task, []domain.Event, error) {
		t.Fatal("the change must not run for an unknown task")
		return current, nil, nil
	})
	require.ErrorIs(t, err, domain.ErrNotFound)
}

func updatesDoNotRace(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	w := newWork(t)
	seedProject(t, s, w)
	task := w.task(t, taskOne)
	require.NoError(t, s.SaveTask(t.Context(), task))
	const writers = 20
	var wg sync.WaitGroup
	failures := make(chan error, writers)
	for range writers {
		wg.Go(func() {
			_, err := s.UpdateTask(t.Context(), task.ID(), func(current domain.Task) (domain.Task, []domain.Event, error) {
				time.Sleep(time.Millisecond)
				contract, err := domain.ParseContract(domain.ContractInput{Title: current.Contract().Title().String() + "x", Objective: "o", Criteria: []string{"c"}})
				if err != nil {
					return current, nil, err
				}
				return current.Edit(contract, "", sampleAt)
			})
			failures <- err
		})
	}
	wg.Wait()
	close(failures)
	for err := range failures {
		require.NoError(t, err)
	}

	stored, err := s.GetTask(t.Context(), task.ID())
	require.NoError(t, err)
	require.Equal(t, "Rate limit"+strings.Repeat("x", writers), stored.Contract().Title().String())
	logged, err := s.After(t.Context(), 0, writers+5)
	require.NoError(t, err)
	require.Len(t, logged, writers)
}

func taskStateSince(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	w := newWork(t)
	seedProject(t, s, w)
	first := sampleAt
	later := sampleAt.Add(7*time.Minute + 123*time.Nanosecond)
	latest := sampleAt.Add(26 * time.Hour)
	one, created := domain.CreateTask(w.task(t, taskOne).ID(), w.project.ID(), w.task(t, taskOne).Contract(), first)
	require.NoError(t, s.SaveTask(t.Context(), one, created...))
	ready, readyEvents, err := one.MakeReady(later)
	require.NoError(t, err)
	require.NoError(t, s.SaveTask(t.Context(), ready, readyEvents...))
	deferred, deferredEvents, err := ready.Defer(latest)
	require.NoError(t, err)
	require.NoError(t, s.SaveTask(t.Context(), deferred, deferredEvents...))
	cancelled, cancelledEvents, err := deferred.Cancel(latest.Add(time.Hour))
	require.NoError(t, err)
	require.NoError(t, s.SaveTask(t.Context(), cancelled, cancelledEvents...))

	history, err := s.TaskHistory(t.Context(), one.ID(), 0, 10)
	require.NoError(t, err)
	events := make([]domain.Event, 0, len(history))
	for _, entry := range history {
		events = append(events, entry.Event)
	}
	since, known := domain.StateSince(events)

	require.True(t, known)
	require.True(t, latest.Add(time.Hour).Equal(since), "got %s", since)
	sinceReady, _ := domain.StateSince(events[:2])
	require.True(t, later.Equal(sinceReady), "nanoseconds survive storage, got %s", sinceReady)
}
