package gate_test

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	pathpkg "path"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/gate"
)

const (
	taskUID = "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"
	commitA = "a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1"
	commitB = "c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3"
	treeB   = "d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4"
)

var at = time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)

type fakeTree struct {
	mu          sync.Mutex
	changes     []domain.FileChange
	changesAt   []string
	files       map[string]fakeFile
	listed      []string
	read        []string
	batches     []int
	paths       map[domain.GitHash]string
	listErr     error
	changesErr  error
	contentsErr error
}

func (f *fakeTree) Changes(_ context.Context, root string, base domain.GitHash, head domain.Subject) ([]domain.FileChange, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.changesAt = append(f.changesAt, root+" "+base.String()+".."+head.Commit().String())
	if f.changesErr != nil {
		return nil, f.changesErr
	}
	return f.changes, nil
}

func (f *fakeTree) Listing(_ context.Context, root string, commit domain.GitHash) (gate.Listing, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.listed = append(f.listed, root+"@"+commit.String())
	if f.listErr != nil {
		return nil, f.listErr
	}
	listing := gate.Listing{}
	f.paths = map[domain.GitHash]string{}
	for i, path := range slices.Sorted(maps.Keys(f.files)) {
		file := f.files[path]
		id, _ := domain.ParseGitHash(fmt.Sprintf("%040x", i+1))
		f.paths[id] = path
		listing[path] = gate.Entry{Kind: cmp.Or(file.kind, gate.EntryFile), Size: int64(len(file.content)), ID: id}
		for dir := pathpkg.Dir(path); dir != "."; dir = pathpkg.Dir(dir) {
			listing[dir] = gate.Entry{Kind: gate.EntryFolder}
		}
	}
	return listing, nil
}

func (f *fakeTree) Contents(_ context.Context, _ string, files []gate.Entry) ([][]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.batches = append(f.batches, len(files))
	if f.contentsErr != nil {
		return nil, f.contentsErr
	}
	out := make([][]byte, len(files))
	for i, file := range files {
		path := f.paths[file.ID]
		f.read = append(f.read, path)
		out[i] = []byte(f.files[path].content)
	}
	return out, nil
}

type fakeFile struct {
	content string
	kind    gate.EntryKind
}

type tickClock struct {
	mu   sync.Mutex
	now  time.Time
	step time.Duration
}

func (c *tickClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(c.step)
	return c.now
}

type rig struct {
	svc     *gate.Service
	tree    *fakeTree
	root    string
	profile domain.GateProfile
	task    domain.Task
	subject domain.Subject
}

func codeProfile(t *testing.T) domain.GateProfile {
	t.Helper()
	return domain.ProfileFor(domain.KindCode, []domain.Root{rootAt(t, "repo")}, domain.ReviewChoice{})
}

func newRig(t *testing.T, entries ...domain.ChecklistEntry) *rig {
	t.Helper()
	return newRigOn(t, codeProfile(t), []string{"internal/**"}, entries...)
}

func newRigOn(t *testing.T, profile domain.GateProfile, scope []string, entries ...domain.ChecklistEntry) *rig {
	t.Helper()
	if len(entries) == 0 {
		entries = []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "TestLimit"}, {Criterion: "a2", Met: true, Evidence: "config"}}
	}
	project, err := domain.ParseProjectID("5b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	require.NoError(t, err)
	id, err := domain.ParseTaskID(taskUID)
	require.NoError(t, err)
	contract, err := domain.ParseContract(domain.ContractInput{
		Title: "Rate limit", Objective: "429 over the limit", Criteria: []string{"returns 429", "configurable"}, Scope: scope,
	})
	require.NoError(t, err)
	task, _ := domain.CreateTask(id, project, contract, at)
	task, _, err = task.MakeReady(at)
	require.NoError(t, err)
	base, err := domain.ParseGitHash(commitA)
	require.NoError(t, err)
	task, _, err = task.Start("erlich", "11111111-1111-4111-8111-111111111111", domain.NewPin([]domain.RootCommit{{Root: "repo", Commit: base}}), at)
	require.NoError(t, err)
	subject, err := domain.ParseSubject(commitB, treeB)
	require.NoError(t, err)
	task, _, err = task.Submit("11111111-1111-4111-8111-111111111111", subject, entries, at)
	require.NoError(t, err)
	r := &rig{tree: &fakeTree{}, root: "/data/repo", profile: profile, task: task, subject: subject}
	r.svc = gate.New(r.tree, &tickClock{now: at, step: 2 * time.Second})
	return r
}

func (r *rig) job(known ...domain.Receipt) gate.Job {
	return gate.Job{Task: r.task, Root: r.root, Profile: r.profile, Subject: r.subject, Known: known}
}

func gateIDs(receipts []domain.Receipt) []string {
	var ids []string
	for _, r := range receipts {
		ids = append(ids, r.Gate().String()+":"+string(r.Verdict()))
	}
	return ids
}

func TestRun_EveryGatePassingGivesOneReceiptPerGateInProfileOrderAndStopsBeforeTheReview(t *testing.T) {
	r := newRig(t)

	got, err := r.svc.Run(t.Context(), r.job())

	require.NoError(t, err)
	require.Equal(t, []string{"guard:pass", "checklist:pass"}, gateIDs(got))
	for _, receipt := range got {
		require.Equal(t, r.subject, receipt.Subject())
		require.Equal(t, r.task.ID(), receipt.Task())
		require.True(t, receipt.EndedAt().After(receipt.StartedAt()))
	}
	judgement := r.profile.Judge(r.task.Delivery(), got)
	require.Equal(t, domain.JudgementPending, judgement.Outcome)
	require.Equal(t, "review", judgement.Gate.String())
}

func TestRun_GatesThatAlreadyPassedForThisCommitAreNotRunAgain(t *testing.T) {
	r := newRig(t)
	first, err := r.svc.Run(t.Context(), r.job())
	require.NoError(t, err)
	r.tree.changesAt = nil

	again, err := r.svc.Run(t.Context(), r.job(first[:1]...))

	require.NoError(t, err)
	require.Equal(t, []string{"checklist:pass"}, gateIDs(again))
	require.Empty(t, r.tree.changesAt, "a guard that passed is not read again")
}

func TestRun_AGateThatAlreadyFailedForThisCommitIsNotRerun(t *testing.T) {
	r := newRig(t, domain.ChecklistEntry{Criterion: "a1", Met: true, Evidence: "x"}, domain.ChecklistEntry{Criterion: "a2", Met: false, Evidence: "later"})
	first, err := r.svc.Run(t.Context(), r.job())
	require.NoError(t, err)
	require.Equal(t, []string{"guard:pass", "checklist:fail"}, gateIDs(first))
	r.tree.changesAt = nil

	again, err := r.svc.Run(t.Context(), r.job(first...))

	require.NoError(t, err)
	require.Empty(t, again)
	require.Empty(t, r.tree.changesAt)
}

func TestRun_ReceiptsForAnotherCommitDoNotCount(t *testing.T) {
	r := newRig(t)
	other, err := domain.ParseSubject(strings.Repeat("e5", 20), treeB)
	require.NoError(t, err)
	stale, err := domain.NewReceipt(r.task.ID(), mustGate(t, "guard"), other, domain.VerdictPass, nil, at, at)
	require.NoError(t, err)

	got, err := r.svc.Run(t.Context(), r.job(stale))

	require.NoError(t, err)
	require.Equal(t, []string{"guard:pass", "checklist:pass"}, gateIDs(got))
}

func mustGate(t *testing.T, id string) domain.GateID {
	t.Helper()
	g, err := domain.ParseGateID(id)
	require.NoError(t, err)
	return g
}

func TestRun_TheGuardReadsTheChangesFromTheTasksBaseToTheSubmittedCommitWithTheTasksScope(t *testing.T) {
	r := newRig(t)
	r.tree.changes = []domain.FileChange{
		{Path: "internal/api/limit.go", Kind: domain.ChangeModified, LinesBefore: 10, LinesAdded: 3, LinesGone: 1},
		{Path: "cmd/main.go", Kind: domain.ChangeModified, LinesBefore: 10, LinesGone: 1},
	}

	got, err := r.svc.Run(t.Context(), r.job())

	require.NoError(t, err)
	require.Equal(t, []string{"guard:pass", "checklist:pass"}, gateIDs(got))
	require.Equal(t, []string{r.root + " " + commitA + ".." + commitB}, r.tree.changesAt)
	require.Equal(t, domain.EvidenceDiff, got[0].Evidence()[0].Kind)
	require.Equal(t, []string{"This task touched 1 file outside its scope: \"cmd/main.go\"."}, got[0].Evidence()[0].Notes)
}

func TestRun_AGuardWithManyViolationsSaysHowManyMore(t *testing.T) {
	r := researchRig(t)
	for i := range 9 {
		r.tree.changes = append(r.tree.changes, domain.FileChange{Path: "other/f" + string(rune('a'+i)) + ".go", Kind: domain.ChangeAdded, LinesAdded: 1})
	}

	got, err := r.svc.Run(t.Context(), r.job())

	require.NoError(t, err)
	require.Equal(t, domain.VerdictFail, got[0].Verdict())
	require.Contains(t, got[0].Evidence()[0].Summary, "and 4 more")
}

func TestRun_AnUnmetCriterionFailsTheChecklistGateAndNamesIt(t *testing.T) {
	r := newRig(t, domain.ChecklistEntry{Criterion: "a1", Met: true, Evidence: "x"}, domain.ChecklistEntry{Criterion: "a2", Met: false, Evidence: "later"})

	got, err := r.svc.Run(t.Context(), r.job())

	require.NoError(t, err)
	require.Equal(t, []string{"guard:pass", "checklist:fail"}, gateIDs(got))
	require.Equal(t, "not met: a2", got[1].Evidence()[0].Summary)
	require.Equal(t, domain.JudgementFailed, r.profile.Judge(r.task.Delivery(), got).Outcome)
}

func TestRun_AnEnvironmentProblemIsAnErrorNotAVerdict(t *testing.T) {
	r := newRig(t)
	r.tree.changesErr = errors.New("git is gone")

	got, err := r.svc.Run(t.Context(), r.job())

	require.ErrorContains(t, err, "git is gone")
	require.Empty(t, got)
}

func TestRun_RefusesAJobThatDoesNotMatchTheTask(t *testing.T) {
	r := newRig(t)
	other, err := domain.ParseSubject(strings.Repeat("e5", 20), treeB)
	require.NoError(t, err)
	fresh, _ := domain.CreateTask(r.task.ID(), r.task.ProjectID(), r.task.Contract(), at)

	for name, job := range map[string]gate.Job{
		"another commit": {Task: r.task, Root: "/c", Profile: r.profile, Subject: other},
		"not submitted":  {Task: fresh, Root: "/c", Profile: r.profile, Subject: r.subject},
	} {
		_, err := r.svc.Run(t.Context(), job)
		require.ErrorIs(t, err, domain.ErrConflict, name)
	}
	require.Empty(t, r.tree.changesAt)
}
