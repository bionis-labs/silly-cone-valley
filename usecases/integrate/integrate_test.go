package integrate_test

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/integrate"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

const (
	goalUID    = "9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"
	otherGoal  = "8d1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"
	projectUID = "5b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"
	runUID     = "11111111-1111-4111-8111-111111111111"
	goalsDir   = "/data/goals/"

	homeRepository = "/home/me/repo"
)

var at = time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)

type env struct{}

func (env) Now() time.Time { return at }

func (env) NewID() string { return "00000000-0000-4000-8000-000000000001" }

func hash(n int) domain.GitHash {
	h, err := domain.ParseGitHash(fmt.Sprintf("%040x", n))
	if err != nil {
		panic(err)
	}
	return h
}

func subject(commit, tree int) domain.Subject {
	s, err := domain.ParseSubject(hash(commit).String(), hash(tree).String())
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

func goalID(uid string) domain.GoalID {
	id, err := domain.ParseGoalID(uid)
	if err != nil {
		panic(err)
	}
	return id
}

const (
	rootCommit = 1000
	startTip   = 1500
	mergeBase  = 2000
)

type fakeGit struct {
	remotes    map[string]string
	mu         sync.Mutex
	tips       map[string]domain.Subject
	known      map[domain.GitHash]domain.Subject
	calls      []string
	merge      func(goal domain.GoalID, task domain.TaskID, tip domain.Subject) (integrate.MergeResult, error)
	mergeCalls map[domain.TaskID]int
	requests   []integrate.MergeRequest
	moved      map[domain.TaskID]bool
	forkMoved  map[domain.TaskID]bool
	mergeOf    map[domain.GitHash]domain.GitHash
	openErr    error
	advanceErr error
	loseWork   bool
	held       map[domain.GitHash]bool
	next       int
	active     atomic.Int32
	peak       atomic.Int32
	entered    chan domain.TaskID
	block      map[domain.TaskID]chan struct{}
	changed    []domain.FileChange
	changesErr error
	mergedBy   func(root string, from, to domain.GitHash, paths []string) ([]integrate.MergedTask, error)
	mergedAsk  []mergedAsk
	made       map[domain.GitHash]integrate.ChainCommit
	chains     map[string][]integrate.ChainCommit
	refuse     map[string]error
	failMove   map[string]error
	conflictAt map[string][]string
	goals      []domain.GoalID
	owners     map[domain.Branch]domain.GoalID
	ancestors  map[domain.GitHash][]domain.GitHash
}

func newFakeGit(goals ...domain.GoalID) *fakeGit {
	g := &fakeGit{made: map[domain.GitHash]integrate.ChainCommit{}, chains: map[string][]integrate.ChainCommit{}, tips: map[string]domain.Subject{}, refuse: map[string]error{}, failMove: map[string]error{}, conflictAt: map[string][]string{}, ancestors: map[domain.GitHash][]domain.GitHash{}, known: map[domain.GitHash]domain.Subject{}, mergeCalls: map[domain.TaskID]int{}, held: map[domain.GitHash]bool{}, moved: map[domain.TaskID]bool{}, forkMoved: map[domain.TaskID]bool{}, mergeOf: map[domain.GitHash]domain.GitHash{}, next: mergeBase}
	root := subject(rootCommit, rootCommit)
	g.known[root.Commit()] = root
	g.goals = goals
	for _, id := range goals {
		g.tips[goalsDir+id.String()] = root
	}
	g.merge = func(_ domain.GoalID, _ domain.TaskID, _ domain.Subject) (integrate.MergeResult, error) {
		g.mu.Lock()
		g.next++
		n := g.next
		g.mu.Unlock()
		return integrate.MergeResult{Merged: subject(n, n)}, nil
	}
	return g
}

func (g *fakeGit) goalOfRoot(root string) domain.GoalID {
	return goalID(strings.TrimPrefix(root, goalsDir)[:36])
}

func (g *fakeGit) goalOfBranch(branch domain.Branch) domain.GoalID {
	if id, ok := g.owners[branch]; ok {
		return id
	}
	for _, id := range g.goals {
		if strings.HasSuffix(branch.String(), "-"+id.String()[:8]) {
			return id
		}
	}
	panic("no seeded goal owns the branch " + branch.String())
}

func goalDir(goal domain.GoalID, repository domain.Repository) string {
	if repository.String() == homeRepository {
		return goalsDir + goal.String()
	}
	return goalsDir + goal.String() + repository.String()
}

func (g *fakeGit) record(call string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.calls = append(g.calls, call)
}

func (g *fakeGit) named(prefix string) []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	var out []string
	for _, c := range g.calls {
		if strings.HasPrefix(c, prefix) {
			out = append(out, c)
		}
	}
	return out
}

func (g *fakeGit) tip(goal domain.GoalID) domain.Subject {
	return g.tipAt(goalsDir + goal.String())
}

func (g *fakeGit) tipAt(dir string) domain.Subject {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.tips[dir]
}

func (g *fakeGit) OpenGoalBranch(_ context.Context, branch domain.Branch, repository domain.Repository, rootBase domain.GitHash) (string, error) {
	g.record("open")
	dir := goalDir(g.goalOfBranch(branch), repository)
	g.mu.Lock()
	defer g.mu.Unlock()
	if _, ok := g.tips[dir]; !ok {
		g.tips[dir], _ = domain.ParseSubject(rootBase.String(), rootBase.String())
	}
	return dir, g.openErr
}

func (g *fakeGit) Tip(_ context.Context, root string, _ domain.Branch) (domain.Subject, error) {
	return g.tipAt(root), nil
}

func (g *fakeGit) Merge(ctx context.Context, req integrate.MergeRequest) (integrate.MergeResult, error) {
	id, err := domain.ParseTaskID(strings.TrimPrefix(req.Branch.String(), "scv/"))
	if err != nil {
		return integrate.MergeResult{}, err
	}
	goal := g.goalOfRoot(req.Root)
	g.record("merge " + id.String())
	g.mu.Lock()
	g.mergeCalls[id]++
	g.requests = append(g.requests, req)
	entered, gate, moved, contained, forked, conflicts := g.entered, g.block[id], g.moved[id], g.held[req.Verified], g.forkMoved[id], g.conflictAt[req.Root]
	g.mu.Unlock()
	if now := g.active.Add(1); now > g.peak.Load() {
		g.peak.Store(now)
	}
	defer g.active.Add(-1)
	if entered != nil {
		entered <- id
	}
	if gate != nil {
		select {
		case <-gate:
		case <-ctx.Done():
			return integrate.MergeResult{}, ctx.Err()
		}
	}
	if moved {
		return integrate.MergeResult{}, fmt.Errorf("%w: moved", integrate.ErrBranchMoved)
	}
	if contained {
		return integrate.MergeResult{Merged: req.Onto, Contained: true}, nil
	}
	if forked {
		return integrate.MergeResult{}, fmt.Errorf("%w: forked elsewhere", integrate.ErrForkMoved)
	}
	if len(conflicts) > 0 {
		return integrate.MergeResult{Conflicts: conflicts, Report: "CONFLICT (content)"}, nil
	}
	res, err := g.merge(goal, id, req.Onto)
	if err != nil || res.Conflicted() {
		return res, err
	}
	g.mu.Lock()
	if !g.loseWork {
		g.mergeOf[res.Merged.Commit()] = req.Verified
	}
	g.known[res.Merged.Commit()] = res.Merged
	g.made[res.Merged.Commit()] = integrate.ChainCommit{Commit: res.Merged.Commit(), Parents: []domain.GitHash{req.Onto.Commit(), req.Verified}, Subject: req.Message}
	g.mu.Unlock()
	return res, nil
}

func (g *fakeGit) FirstParents(_ context.Context, root string, _, _ domain.GitHash) ([]integrate.ChainCommit, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.chains[root]), nil
}

func (g *fakeGit) plant(goal domain.GoalID, c integrate.ChainCommit) {
	g.mu.Lock()
	defer g.mu.Unlock()
	dir := goalsDir + goal.String()
	g.chains[dir] = append([]integrate.ChainCommit{c}, g.chains[dir]...)
}

func (g *fakeGit) CanAdvance(_ context.Context, root string, _ domain.Branch, from, _ domain.GitHash) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if err := g.refuse[root]; err != nil {
		return err
	}
	if g.tips[root].Commit() != from {
		return errors.New("the goal branch is not at the commit it was expected at")
	}
	return nil
}

func (g *fakeGit) IsAncestor(_ context.Context, _ string, ancestor, descendant domain.GitHash) (bool, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return ancestor == descendant || slices.Contains(g.ancestors[descendant], ancestor), nil
}

func (g *fakeGit) Advance(_ context.Context, root string, _ domain.Branch, from, to domain.GitHash) error {
	g.record("advance " + from.String() + " " + to.String())
	g.mu.Lock()
	defer g.mu.Unlock()
	if err := cmp.Or(g.advanceErr, g.refuse[root], g.failMove[root]); err != nil {
		return err
	}
	if g.tips[root].Commit() != from {
		return errors.New("the goal branch is not at the commit it was expected at")
	}
	g.tips[root] = g.known[to]
	if c, ok := g.made[to]; ok {
		g.chains[root] = append([]integrate.ChainCommit{c}, g.chains[root]...)
	}
	if verified, ok := g.mergeOf[to]; ok {
		g.held[verified] = true
	}
	return nil
}

func (g *fakeGit) Contains(_ context.Context, _ string, _ domain.Branch, commit domain.GitHash) (bool, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.held[commit], nil
}

func (g *fakeGit) Changes(_ context.Context, root string, base domain.GitHash, head domain.Subject) ([]domain.FileChange, error) {
	g.record("changes " + root + " " + base.String() + " " + head.Commit().String())
	return g.changed, g.changesErr
}

type fakeObserver struct {
	mu     sync.Mutex
	events []string
}

func (o *fakeObserver) Integrated(_ context.Context, t domain.Task, g domain.Goal) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.events = append(o.events, t.ID().String()+" "+string(t.State())+" goal "+string(g.State()))
}

func (o *fakeObserver) seen() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]string(nil), o.events...)
}

func (g *fakeGit) Remote(_ context.Context, repository domain.Repository) (string, error) {
	return g.remotes[repository.String()], nil
}

type fakeLander struct {
	mu     sync.Mutex
	reqs   []task.LandRequest
	err    error
	failIn map[string]error
	hold   chan struct{}
	in     chan struct{}
}

func (l *fakeLander) Land(_ context.Context, req task.LandRequest) (task.LandResult, error) {
	l.mu.Lock()
	l.reqs = append(l.reqs, req)
	err, hold, in := cmp.Or(l.err, l.failIn[req.Repository.String()]), l.hold, l.in
	l.mu.Unlock()
	if in != nil {
		in <- struct{}{}
	}
	if hold != nil {
		<-hold
	}
	if err != nil {
		return task.LandResult{}, err
	}
	address := "https://github.com/o/r/pull/9"
	if req.Stage == domain.StagePushed {
		address = ""
	}
	landing, perr := domain.ParseLanding(req.Branch, true, address, "")
	return task.LandResult{Landing: landing, Note: "gh said hi"}, perr
}

type rig struct {
	brief    string
	svc      *integrate.Service
	store    *memory.Store
	git      *fakeGit
	observer *fakeObserver
	lander   *fakeLander
	project  domain.Project
	taken    []domain.Branch
	pull     domain.PullTarget
	issue    domain.IssueRef
}

func newRig(t *testing.T) *rig {
	t.Helper()
	store := memory.NewStore()
	name, _ := domain.ParseName("P")
	repository, _ := domain.ParseRepository("/home/me/repo")
	branch, _ := domain.ParseBranch("main")
	projectID, _ := domain.ParseProjectID(projectUID)
	project, events := domain.AddProject(projectID, name, domain.NewRepositoryRoot(domain.RootIDOf(repository), repository, branch), at)
	require.NoError(t, store.SaveProject(t.Context(), project, events...))
	r := &rig{store: store, git: newFakeGit(goalID(goalUID), goalID(otherGoal)), observer: &fakeObserver{}, lander: &fakeLander{}, project: project}
	r.svc = integrate.New(store, r.git, env{}).WithObserver(r.observer).WithLander(r.lander)
	t.Cleanup(r.svc.Drain)
	return r
}

func (r *rig) runningGoal(t *testing.T, uid string, tasks ...int) domain.Goal {
	t.Helper()
	brief, err := domain.ParseBrief(cmp.Or(r.brief, "Add a /version endpoint\nwith a test"))
	require.NoError(t, err)
	id := goalID(uid)
	goal, events := domain.SubmitGoalAvoiding(id, r.project.ID(), brief, r.rootBases(), at, r.taken)
	if !r.issue.IsZero() {
		goal, events = domain.SubmitGoalFromIssue(id, r.project.ID(), brief, r.rootBases(), r.issue, at, r.taken)
	}
	if !r.pull.IsZero() {
		goal, events, err = domain.SubmitGoalOnPullRequest(id, r.project.ID(), brief, r.rootBases(), r.pull, at, r.taken)
		require.NoError(t, err)
	}
	r.taken = append(r.taken, goal.Branch())
	if r.git.owners == nil {
		r.git.owners = map[domain.Branch]domain.GoalID{}
	}
	r.git.owners[goal.Branch()] = id
	var items []domain.PlanItemInput
	var ids []domain.TaskID
	for _, n := range tasks {
		ids = append(ids, taskID(n))
		items = append(items, domain.PlanItemInput{
			Key: fmt.Sprintf("t%d", n), Role: "builder", Size: "S",
			Contract: domain.ContractInput{Title: fmt.Sprintf("Part %d", n), Objective: "do it", Criteria: []string{"it works"}},
			Review:   domain.ReviewChoiceInput{Level: "full", Reason: "The test plan asks for the whole review."},
		})
	}
	plan, err := domain.ParsePlan(domain.PlanInput{Rationale: "because", Items: items})
	require.NoError(t, err)
	proposed, more, err := goal.Propose(plan, at)
	require.NoError(t, err)
	approved, more2, err := proposed.Approve(ids, at)
	require.NoError(t, err)
	require.NoError(t, r.store.SaveGoal(t.Context(), goal, events...))
	_, err = r.store.UpdateGoal(t.Context(), id, func(domain.Goal) (domain.Goal, []domain.Event, error) {
		return approved, append(more, more2...), nil
	})
	require.NoError(t, err)
	return approved
}

func (r *rig) rootBases() []domain.RootCommit {
	var bases []domain.RootCommit
	for i, root := range r.project.Roots() {
		bases = append(bases, domain.RootCommit{Root: root.ID(), Commit: hash(rootCommit + i)})
	}
	return bases
}

func (r *rig) verifiedTask(t *testing.T, goal domain.Goal, n int) domain.Task {
	t.Helper()
	contract, err := domain.ParseContract(domain.ContractInput{Title: fmt.Sprintf("Part %d", n), Objective: "do it", Criteria: []string{"it works"}})
	require.NoError(t, err)
	created, _, err := domain.CreateGoalTask(taskID(n), r.project.ID(), goal.ID(), nil, "", domain.KindCode, domain.SizeS, 0, contract, at)
	require.NoError(t, err)
	started, _, err := created.Start("erlich", runUID, domain.NewPin([]domain.RootCommit{{Root: r.project.Home().ID(), Commit: hash(startTip)}}), at)
	require.NoError(t, err)
	submitted, _, err := started.Submit(runUID, subject(100+n, 600+n), []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "x"}}, at)
	require.NoError(t, err)
	verified, receipts := r.settle(t, submitted)
	require.NoError(t, r.store.SaveTask(t.Context(), verified))
	for _, receipt := range receipts {
		require.NoError(t, r.store.SaveReceipt(t.Context(), receipt, receipt.Recorded()))
	}
	return verified
}

func (r *rig) task(t *testing.T, n int) domain.Task {
	t.Helper()
	got, err := r.store.GetTask(t.Context(), taskID(n))
	require.NoError(t, err)
	return got
}

func (r *rig) goal(t *testing.T, uid string) domain.Goal {
	t.Helper()
	got, err := r.store.GetGoal(t.Context(), goalID(uid))
	require.NoError(t, err)
	return got
}

func approvedReview(t *testing.T, categories []string) domain.Review {
	t.Helper()
	evidence := []domain.CitationInput{{Path: "api.go", Line: 4, Quote: "return 200"}}
	results := make([]domain.CategoryInput, len(categories))
	for i, category := range categories {
		results[i] = domain.CategoryInput{Category: category, Result: "pass", Evidence: evidence}
	}
	got, err := domain.ParseVerdict(domain.VerdictInput{Verdict: "approved", Categories: results}, categories)
	require.NoError(t, err)
	return got
}

func (r *rig) settle(t *testing.T, submitted domain.Task) (domain.Task, []domain.Receipt) {
	t.Helper()
	profile := domain.ProfileFor(submitted.Kind(), r.project.Roots(), domain.ReviewChoice{})
	var receipts []domain.Receipt
	for _, g := range profile.Gates() {
		subject := submitted.Delivery().Of(g.Root())
		if subject == (domain.Subject{}) {
			continue
		}
		var receipt domain.Receipt
		var err error
		if g.Kind() == domain.GateReview {
			receipt, err = domain.NewReviewReceipt(submitted.ID(), g.ID(), subject, approvedReview(t, g.Categories()), at, at.Add(time.Second))
		} else {
			receipt, err = domain.NewReceipt(submitted.ID(), g.ID(), subject, domain.VerdictPass, nil, at, at.Add(time.Second))
		}
		require.NoError(t, err)
		receipts = append(receipts, receipt.In(g.Root()))
	}
	verified, _, err := submitted.Settle(profile, receipts, at)
	require.NoError(t, err)
	return verified, receipts
}

func (r *rig) receipts(t *testing.T, n int) []domain.Receipt {
	t.Helper()
	got, err := r.store.Receipts(t.Context(), taskID(n))
	require.NoError(t, err)
	return got
}

func TestIntegrate_ACleanMergeMergesTheTaskAndMovesTheGoalBranchAtOnce(t *testing.T) {
	r := newRig(t)
	goal := r.runningGoal(t, goalUID, 1, 2)
	verified := r.verifiedTask(t, goal, 1)
	receiptsBefore := len(r.receipts(t, 1))

	got, err := r.svc.Integrate(t.Context(), taskID(1))

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateDone, got.State())
	require.Equal(t, domain.TaskStateDone, r.task(t, 1).State())
	tip := r.git.tip(goal.ID())
	require.NotEqual(t, hash(rootCommit), tip.Commit())
	require.Equal(t, []string{
		"open", "merge " + taskID(1).String(), "advance " + hash(rootCommit).String() + " " + tip.Commit().String(),
	}, r.git.named(""))
	require.Len(t, r.git.requests, 1)
	merge := r.git.requests[0]
	require.Equal(t, verified.Submitted().Commit(), merge.Verified, "only the verified commit is merged")
	require.Equal(t, subject(rootCommit, rootCommit), merge.Onto)
	require.Equal(t, verified.Branch(), merge.Branch)
	require.Equal(t, goal.RootBase(), merge.Attrs, "the owner's attributes at the goal's root base decide the merge")
	require.Len(t, r.receipts(t, 1), receiptsBefore, "the merge makes no receipt of its own")
	require.Equal(t, domain.GoalStateRunning, r.goal(t, goalUID).State())
	require.Equal(t, []string{taskID(1).String() + " done goal running"}, r.observer.seen())
}

func TestIntegrate_ABranchThatMovedAfterTheReviewIsSentBackAndNothingIsMerged(t *testing.T) {
	r := newRig(t)
	goal := r.runningGoal(t, goalUID, 1)
	verified := r.verifiedTask(t, goal, 1)
	r.git.moved[taskID(1)] = true

	got, err := r.svc.Integrate(t.Context(), taskID(1))

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateChangesRequested, got.State())
	for _, want := range []string{verified.Submitted().Commit().String(), "merges only what was verified", "submit again"} {
		require.Contains(t, got.MergeReport(), want)
	}
	require.Equal(t, hash(rootCommit), r.git.tip(goal.ID()).Commit())
	require.Empty(t, r.git.named("advance"))
}

func TestIntegrate_AFailedSwapOfTheGoalBranchLeavesTheTipAndTheTaskAsTheyWereAndRecordsTheStall(t *testing.T) {
	r := newRig(t)
	goal := r.runningGoal(t, goalUID, 1)
	r.verifiedTask(t, goal, 1)
	r.git.advanceErr = errors.New("cannot lock ref")

	_, err := r.svc.Integrate(t.Context(), taskID(1))

	require.ErrorContains(t, err, "cannot lock ref")
	require.Equal(t, hash(rootCommit), r.git.tip(goal.ID()).Commit())
	require.Equal(t, domain.TaskStateVerified, r.task(t, 1).State())
	require.Equal(t, "integrate", r.task(t, 1).Stalled())
	require.Empty(t, r.observer.seen())
}

func TestIntegrate_AMergeThatDoesNotHoldTheVerifiedCommitIsNeverMarkedMerged(t *testing.T) {
	r := newRig(t)
	goal := r.runningGoal(t, goalUID, 1)
	r.verifiedTask(t, goal, 1)
	r.git.loseWork = true

	_, err := r.svc.Integrate(t.Context(), taskID(1))

	require.ErrorContains(t, err, "does not hold")
	require.Equal(t, domain.TaskStateVerified, r.task(t, 1).State())
}

func TestIntegrate_ATextConflictSendsTheTaskBackNamingTheFilesAndLeavesTheTipAlone(t *testing.T) {
	r := newRig(t)
	goal := r.runningGoal(t, goalUID, 1, 2)
	r.verifiedTask(t, goal, 1)
	r.git.merge = func(domain.GoalID, domain.TaskID, domain.Subject) (integrate.MergeResult, error) {
		return integrate.MergeResult{Conflicts: []string{"src/a.go", "src/b.go"}, Report: "CONFLICT (content): Merge conflict in src/a.go"}, nil
	}

	got, err := r.svc.Integrate(t.Context(), taskID(1))

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateChangesRequested, got.State())
	require.Equal(t, hash(rootCommit), r.git.tip(goal.ID()).Commit())
	for _, want := range []string{"src/a.go", "src/b.go", "CONFLICT (content)", "git merge " + hash(rootCommit).String(), "submit again"} {
		require.Contains(t, got.MergeReport(), want)
	}
	require.Equal(t, hash(rootCommit), got.Pin().Base(""))
	require.Empty(t, r.git.named("advance"), "nothing was merged")
	require.Equal(t, []string{"open", "merge " + taskID(1).String()}, r.git.named(""))
}

func TestIntegrate_AConflictReportStaysWithinWhatATaskCanStore(t *testing.T) {
	r := newRig(t)
	goal := r.runningGoal(t, goalUID, 1)
	r.verifiedTask(t, goal, 1)
	var files []string
	for i := range 200 {
		files = append(files, fmt.Sprintf("src/%s%d.go", strings.Repeat("d", 30), i))
	}
	r.git.merge = func(domain.GoalID, domain.TaskID, domain.Subject) (integrate.MergeResult, error) {
		return integrate.MergeResult{Conflicts: files, Report: strings.Repeat("CONFLICT line\n", 1000)}, nil
	}

	got, err := r.svc.Integrate(t.Context(), taskID(1))

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateChangesRequested, got.State())
	require.LessOrEqual(t, len([]rune(got.MergeReport())), 4000)
	require.Contains(t, got.MergeReport(), "and 180 more")
	require.Contains(t, got.MergeReport(), "git merge "+hash(rootCommit).String(), "the instructions survive the clipping")
}

func TestIntegrate_ALongListOfLongConflictingPathsStillMakesAReportTheTaskCanStoreWithTheHashAndTheInstructions(t *testing.T) {
	r := newRig(t)
	goal := r.runningGoal(t, goalUID, 1)
	r.verifiedTask(t, goal, 1)
	var paths []string
	for i := range 20 {
		paths = append(paths, fmt.Sprintf("src/%02d/%s.go", i, strings.Repeat("deep/", 44)))
	}
	r.git.merge = func(domain.GoalID, domain.TaskID, domain.Subject) (integrate.MergeResult, error) {
		return integrate.MergeResult{Conflicts: paths, Report: "CONFLICT"}, nil
	}

	got, err := r.svc.Integrate(t.Context(), taskID(1))

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateChangesRequested, got.State())
	require.LessOrEqual(t, len([]rune(got.MergeReport())), 4000)
	require.Contains(t, got.MergeReport(), "- src/00/")
	require.Regexp(t, `- and \d+ more\n`, got.MergeReport(), "the list ends on a whole line that says how many files are left out")
	for _, want := range []string{"git merge " + hash(rootCommit).String(), "submit again"} {
		require.Contains(t, got.MergeReport(), want)
	}
}

func TestIntegrate_EveryReportStaysWithinTheLimitWhateverThePathLengthsAreAndKeepsItsInstructions(t *testing.T) {
	for _, count := range []int{1, 2, 20} {
		for _, length := range []int{1, 50, 230, 1000, 5000, 20000} {
			r := newRig(t)
			goal := r.runningGoal(t, goalUID, 1)
			r.verifiedTask(t, goal, 1)
			var paths []string
			for i := range count {
				paths = append(paths, fmt.Sprintf("%02d/%s", i, strings.Repeat("p", length)))
			}
			r.git.merge = func(domain.GoalID, domain.TaskID, domain.Subject) (integrate.MergeResult, error) {
				return integrate.MergeResult{Conflicts: paths, Report: strings.Repeat("CONFLICT line\n", 500)}, nil
			}

			got, err := r.svc.Integrate(t.Context(), taskID(1))

			require.NoError(t, err, "%d paths of %d", count, length)
			require.LessOrEqual(t, len([]rune(got.MergeReport())), 4000, "%d paths of %d", count, length)
			require.Contains(t, got.MergeReport(), "git merge "+hash(rootCommit).String(), "%d paths of %d", count, length)
			require.Contains(t, got.MergeReport(), "submit again", "%d paths of %d", count, length)
		}
	}
}

func TestIntegrate_ABranchWithNoHistoryInCommonIsSentBackWithAWayOut(t *testing.T) {
	r := newRig(t)
	goal := r.runningGoal(t, goalUID, 1)
	r.verifiedTask(t, goal, 1)
	r.git.merge = func(domain.GoalID, domain.TaskID, domain.Subject) (integrate.MergeResult, error) {
		return integrate.MergeResult{}, fmt.Errorf("%w: x", integrate.ErrUnrelatedHistory)
	}

	got, err := r.svc.Integrate(t.Context(), taskID(1))

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateChangesRequested, got.State())
	require.Contains(t, got.MergeReport(), "--allow-unrelated-histories")
}

func TestIntegrate_ATaskThatIsAlreadyMergedIsANoOp(t *testing.T) {
	r := newRig(t)
	goal := r.runningGoal(t, goalUID, 1)
	r.verifiedTask(t, goal, 1)
	_, err := r.svc.Integrate(t.Context(), taskID(1))
	require.NoError(t, err)
	callsBefore := len(r.git.named(""))
	tip := r.git.tip(goal.ID())

	again, err := r.svc.Integrate(t.Context(), taskID(1))

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateDone, again.State())
	require.Len(t, r.git.named(""), callsBefore, "no git command ran")
	require.Equal(t, tip, r.git.tip(goal.ID()))
	require.Equal(t, 1, r.git.mergeCalls[taskID(1)])
}

func TestIntegrate_ARetryAfterACrashBetweenTheSwapAndTheTaskUpdateMarksTheTaskMergedWithoutMergingTwice(t *testing.T) {
	r := newRig(t)
	goal := r.runningGoal(t, goalUID, 1)
	verified := r.verifiedTask(t, goal, 1)
	mergeCommit := subject(777, 777)
	r.git.tips[goalsDir+goal.ID().String()] = mergeCommit
	r.git.known[mergeCommit.Commit()] = mergeCommit
	r.git.held[verified.Submitted().Commit()] = true

	got, err := r.svc.Integrate(t.Context(), taskID(1))

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateDone, got.State())
	require.Equal(t, mergeCommit, r.git.tip(goal.ID()), "the tip does not move, the task was already in it")
	require.Empty(t, r.git.named("advance"))
}

func TestIntegrate_OnlyAVerifiedTaskOfARunningGoalIsMerged(t *testing.T) {
	r := newRig(t)
	running := r.runningGoal(t, goalUID, 1, 2, 3)
	r.verifiedTask(t, running, 1)
	contract, _ := domain.ParseContract(domain.ContractInput{Title: "T", Objective: "o", Criteria: []string{"c"}})
	notVerified, _, err := domain.CreateGoalTask(taskID(2), r.project.ID(), running.ID(), nil, "", domain.KindCode, domain.SizeS, 0, contract, at)
	require.NoError(t, err)
	require.NoError(t, r.store.SaveTask(t.Context(), notVerified))
	standalone, _ := domain.CreateTask(taskID(9), r.project.ID(), contract, at)
	require.NoError(t, r.store.SaveTask(t.Context(), standalone))
	cancelledGoal := r.runningGoal(t, otherGoal, 4)
	r.verifiedTask(t, cancelledGoal, 4)
	_, err = r.store.UpdateGoal(t.Context(), cancelledGoal.ID(), func(g domain.Goal) (domain.Goal, []domain.Event, error) { return g.Cancel(at) })
	require.NoError(t, err)

	for name, id := range map[string]domain.TaskID{"a task that is not verified": taskID(2), "a standalone task": taskID(9), "a goal that is not running": taskID(4)} {
		_, err := r.svc.Integrate(t.Context(), id)
		require.ErrorIs(t, err, domain.ErrConflict, name)
	}
	_, err = r.svc.Integrate(t.Context(), taskID(99))
	require.ErrorIs(t, err, domain.ErrNotFound)
	require.Empty(t, r.git.named(""), "nothing touched git")
	require.Equal(t, domain.TaskStateVerified, r.task(t, 4).State())
}

func TestIntegrate_AnIntegratorErrorLeavesTheTaskVerifiedTheTipUntouchedAndRecordsAStallSoACallerCanRetry(t *testing.T) {
	for name, arrange := range map[string]func(*rig){
		"the goal branch cannot be opened": func(r *rig) { r.git.openErr = errors.New("disk full") },
		"the merge itself fails": func(r *rig) {
			r.git.merge = func(domain.GoalID, domain.TaskID, domain.Subject) (integrate.MergeResult, error) {
				return integrate.MergeResult{}, errors.New("git died")
			}
		},
		"the goal branch cannot be moved": func(r *rig) { r.git.advanceErr = errors.New("cannot lock ref") },
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			goal := r.runningGoal(t, goalUID, 1)
			r.verifiedTask(t, goal, 1)
			arrange(r)

			_, err := r.svc.Integrate(t.Context(), taskID(1))

			require.Error(t, err)
			require.Equal(t, domain.TaskStateVerified, r.task(t, 1).State())
			require.Equal(t, "integrate", r.task(t, 1).Stalled(), "the owner can see that the merge did not finish")
			require.Equal(t, hash(rootCommit), r.git.tip(goal.ID()).Commit(), "the tip never keeps a merge that was not accepted")
			require.Empty(t, r.observer.seen())
			history, err := r.store.TaskHistory(t.Context(), taskID(1), 0, 100)
			require.NoError(t, err)
			var stalled []string
			for _, entry := range history {
				if event, ok := entry.Event.(domain.TaskCheckStalled); ok {
					stalled = append(stalled, event.Gate)
				}
			}
			require.Equal(t, []string{"integrate"}, stalled)
		})
	}
}

func TestIntegrate_ASuccessfulRetryClearsTheStall(t *testing.T) {
	r := newRig(t)
	goal := r.runningGoal(t, goalUID, 1)
	r.verifiedTask(t, goal, 1)
	r.git.advanceErr = errors.New("cannot lock ref")
	_, err := r.svc.Integrate(t.Context(), taskID(1))
	require.Error(t, err)
	require.Equal(t, "integrate", r.task(t, 1).Stalled())
	r.git.advanceErr = nil

	got, err := r.svc.Integrate(t.Context(), taskID(1))

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateDone, got.State())
	require.Empty(t, got.Stalled())
}

func TestIntegrate_ATaskCancelledWhileItsMergeWasMadeNeverGetsItsMergeIntoTheGoalBranch(t *testing.T) {
	r := newRig(t)
	goal := r.runningGoal(t, goalUID, 1, 2)
	r.verifiedTask(t, goal, 1)
	r.git.merge = func(_ domain.GoalID, id domain.TaskID, _ domain.Subject) (integrate.MergeResult, error) {
		_, err := r.store.UpdateTask(t.Context(), id, func(current domain.Task) (domain.Task, []domain.Event, error) { return current.Cancel(at) })
		require.NoError(t, err)
		return integrate.MergeResult{Merged: subject(5000, 5000)}, nil
	}

	_, err := r.svc.Integrate(t.Context(), taskID(1))

	require.ErrorIs(t, err, domain.ErrConflict)
	require.Equal(t, hash(rootCommit), r.git.tip(goal.ID()).Commit())
	require.Empty(t, r.git.named("advance"))
	require.Equal(t, domain.TaskStateCancelled, r.task(t, 1).State())
}

func TestIntegrate_TheGoalIsReadyOnlyWhenTheLastTaskIsMerged(t *testing.T) {
	r := newRig(t)
	goal := r.runningGoal(t, goalUID, 1, 2, 3)
	for n := 1; n <= 3; n++ {
		r.verifiedTask(t, goal, n)
	}

	for n := 1; n <= 2; n++ {
		_, err := r.svc.Integrate(t.Context(), taskID(n))
		require.NoError(t, err)
		require.Equal(t, domain.GoalStateRunning, r.goal(t, goalUID).State(), "after task %d", n)
	}
	_, err := r.svc.Integrate(t.Context(), taskID(3))

	require.NoError(t, err)
	require.Equal(t, domain.GoalStateReadyToShip, r.goal(t, goalUID).State())
	require.Equal(t, taskID(3).String()+" done goal ready_to_ship", r.observer.seen()[2])
}

func TestIntegrate_TellsTheAfterReadyHookOnceWhenTheGoalFinishesAndNeverForAGoalThatWasAlreadyFinished(t *testing.T) {
	r := newRig(t)
	goal := r.runningGoal(t, goalUID, 1, 2)
	for n := 1; n <= 2; n++ {
		r.verifiedTask(t, goal, n)
	}
	var seen []domain.GoalState
	r.svc.AfterReady(func(_ context.Context, finished domain.Goal) { seen = append(seen, finished.State()) })

	_, err := r.svc.Integrate(t.Context(), taskID(1))
	require.NoError(t, err)
	require.Empty(t, seen, "one task is still to merge")
	_, err = r.svc.Integrate(t.Context(), taskID(2))
	require.NoError(t, err)
	_, err = r.svc.Ready(t.Context(), goal.ID())
	require.NoError(t, err)

	require.Equal(t, []domain.GoalState{domain.GoalStateReadyToShip}, seen)
}

func TestIntegrate_ACancelledSiblingDoesNotBlockReadinessButAnUnfinishedOneDoes(t *testing.T) {
	r := newRig(t)
	goal := r.runningGoal(t, goalUID, 1, 2, 3)
	r.verifiedTask(t, goal, 1)
	contract, _ := domain.ParseContract(domain.ContractInput{Title: "T", Objective: "o", Criteria: []string{"c"}})
	for _, n := range []int{2, 3} {
		sibling, _, err := domain.CreateGoalTask(taskID(n), r.project.ID(), goal.ID(), nil, "", domain.KindCode, domain.SizeS, 0, contract, at)
		require.NoError(t, err)
		require.NoError(t, r.store.SaveTask(t.Context(), sibling))
	}
	_, err := r.store.UpdateTask(t.Context(), taskID(2), func(current domain.Task) (domain.Task, []domain.Event, error) { return current.Cancel(at) })
	require.NoError(t, err)

	_, err = r.svc.Integrate(t.Context(), taskID(1))
	require.NoError(t, err)
	require.Equal(t, domain.GoalStateRunning, r.goal(t, goalUID).State(), "task 3 is still ready")

	_, err = r.store.UpdateTask(t.Context(), taskID(3), func(current domain.Task) (domain.Task, []domain.Event, error) { return current.Cancel(at) })
	require.NoError(t, err)
	got, err := r.svc.Ready(t.Context(), goal.ID())

	require.NoError(t, err)
	require.Equal(t, domain.GoalStateReadyToShip, got.State())
}

func TestReady_AGoalWithNothingMergedIsNeverReady(t *testing.T) {
	r := newRig(t)
	goal := r.runningGoal(t, goalUID, 1)
	contract, _ := domain.ParseContract(domain.ContractInput{Title: "T", Objective: "o", Criteria: []string{"c"}})
	only, _, err := domain.CreateGoalTask(taskID(1), r.project.ID(), goal.ID(), nil, "", domain.KindCode, domain.SizeS, 0, contract, at)
	require.NoError(t, err)
	require.NoError(t, r.store.SaveTask(t.Context(), only))
	_, err = r.store.UpdateTask(t.Context(), taskID(1), func(current domain.Task) (domain.Task, []domain.Event, error) { return current.Cancel(at) })
	require.NoError(t, err)

	got, err := r.svc.Ready(t.Context(), goal.ID())

	require.NoError(t, err)
	require.Equal(t, domain.GoalStateRunning, got.State())
}

func TestIntegrate_IntegrationsOfOneGoalRunOneAtATimeAndOfTwoGoalsSideBySide(t *testing.T) {
	r := newRig(t)
	first := r.runningGoal(t, goalUID, 1, 2)
	second := r.runningGoal(t, otherGoal, 3)
	r.verifiedTask(t, first, 1)
	r.verifiedTask(t, first, 2)
	r.verifiedTask(t, second, 3)
	r.git.entered = make(chan domain.TaskID, 8)
	r.git.block = map[domain.TaskID]chan struct{}{taskID(1): make(chan struct{})}
	var wg sync.WaitGroup
	for _, n := range []int{1, 2, 3} {
		wg.Go(func() { _, _ = r.svc.Integrate(t.Context(), taskID(n)) })
		if n == 1 {
			require.Equal(t, taskID(1), <-r.git.entered)
		}
	}

	require.Equal(t, taskID(3), <-r.git.entered, "the other goal does not wait for the blocked merge")
	eventually.Until(t, func() bool { return r.task(t, 3).State() == domain.TaskStateDone }, 5*time.Second, time.Millisecond)
	select {
	case id := <-r.git.entered:
		t.Fatalf("task %s entered the merge while another task of its goal was merging", id)
	case <-time.After(150 * time.Millisecond):
	}
	close(r.git.block[taskID(1)])
	wg.Wait()

	require.Equal(t, domain.TaskStateDone, r.task(t, 1).State())
	require.Equal(t, domain.TaskStateDone, r.task(t, 2).State())
	require.Equal(t, int32(2), r.git.peak.Load(), "two goals at most overlap, one goal never does")
	require.Equal(t, domain.GoalStateReadyToShip, r.goal(t, goalUID).State())
}

func TestIntegrate_AWaitingIntegrationGivesUpWhenItsContextIsCancelled(t *testing.T) {
	r := newRig(t)
	goal := r.runningGoal(t, goalUID, 1, 2)
	r.verifiedTask(t, goal, 1)
	r.verifiedTask(t, goal, 2)
	r.git.entered = make(chan domain.TaskID, 4)
	r.git.block = map[domain.TaskID]chan struct{}{taskID(1): make(chan struct{})}
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = r.svc.Integrate(t.Context(), taskID(1))
	}()
	<-r.git.entered
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := r.svc.Integrate(ctx, taskID(2))

	require.ErrorIs(t, err, context.Canceled)
	require.Equal(t, domain.TaskStateVerified, r.task(t, 2).State())
	close(r.git.block[taskID(1)])
	<-done
}

func TestQueue_MergesInTheBackgroundOnceEvenWhenAskedTwice(t *testing.T) {
	r := newRig(t)
	goal := r.runningGoal(t, goalUID, 1)
	r.verifiedTask(t, goal, 1)
	r.git.entered = make(chan domain.TaskID, 4)
	r.git.block = map[domain.TaskID]chan struct{}{taskID(1): make(chan struct{})}

	r.svc.Queue(taskID(1))
	<-r.git.entered
	r.svc.Queue(taskID(1))
	close(r.git.block[taskID(1)])
	r.svc.Wait()

	require.Equal(t, 1, r.git.mergeCalls[taskID(1)])
	require.Equal(t, domain.TaskStateDone, r.task(t, 1).State())
}

func TestSettled_QueuesOnlyAVerifiedTaskOfAGoal(t *testing.T) {
	r := newRig(t)
	goal := r.runningGoal(t, goalUID, 1, 2)
	verified := r.verifiedTask(t, goal, 1)
	contract, _ := domain.ParseContract(domain.ContractInput{Title: "T", Objective: "o", Criteria: []string{"c"}})
	standalone, _ := domain.CreateTask(taskID(9), r.project.ID(), contract, at)
	ready, _, err := standalone.MakeReady(at)
	require.NoError(t, err)
	failing, _, err := verified.MergeFailed("x", hash(1), at)
	require.NoError(t, err)

	r.svc.Settled(t.Context(), ready)
	r.svc.Settled(t.Context(), failing)
	r.svc.Wait()
	require.Empty(t, r.git.named("merge"))
	r.svc.Settled(t.Context(), verified)
	r.svc.Wait()

	require.Equal(t, domain.TaskStateDone, r.task(t, 1).State())
}

func TestRecover_QueuesVerifiedGoalTasksAndMarksAFullyMergedGoalReady(t *testing.T) {
	r := newRig(t)
	goal := r.runningGoal(t, goalUID, 1, 2)
	r.verifiedTask(t, goal, 1)
	r.verifiedTask(t, goal, 2)
	_, err := r.svc.Integrate(t.Context(), taskID(1))
	require.NoError(t, err)
	_, err = r.store.UpdateTask(t.Context(), taskID(2), func(current domain.Task) (domain.Task, []domain.Event, error) { return current.Merged(at) })
	require.NoError(t, err)
	require.Equal(t, domain.GoalStateRunning, r.goal(t, goalUID).State(), "a crash between the merge of the last task and the goal update")
	other := r.runningGoal(t, otherGoal, 3)
	r.verifiedTask(t, other, 3)

	require.NoError(t, r.svc.Recover(t.Context()))
	r.svc.Wait()

	require.Equal(t, domain.GoalStateReadyToShip, r.goal(t, goalUID).State())
	require.Equal(t, domain.TaskStateDone, r.task(t, 3).State())
	require.Equal(t, domain.GoalStateReadyToShip, r.goal(t, otherGoal).State())
}

func TestDrain_StopsAnIntegrationThatIsWaitingForItsGoal(t *testing.T) {
	r := newRig(t)
	goal := r.runningGoal(t, goalUID, 1, 2)
	r.verifiedTask(t, goal, 1)
	r.verifiedTask(t, goal, 2)
	r.git.entered = make(chan domain.TaskID, 4)
	r.git.block = map[domain.TaskID]chan struct{}{taskID(1): make(chan struct{})}
	r.svc.Queue(taskID(1))
	<-r.git.entered
	r.svc.Queue(taskID(2))

	r.svc.Drain()

	require.Equal(t, domain.TaskStateVerified, r.task(t, 1).State())
	require.Equal(t, domain.TaskStateVerified, r.task(t, 2).State())
	require.Equal(t, 1, r.git.mergeCalls[taskID(1)]+r.git.mergeCalls[taskID(2)], "the waiting task never reached the merge")
}

func TestIntegrate_AVerifiedTaskThatIsNotInTheGoalsApprovedTaskListIsNeverMerged(t *testing.T) {
	r := newRig(t)
	running := r.runningGoal(t, goalUID, 1)
	r.verifiedTask(t, running, 1)
	r.verifiedTask(t, running, 5)

	_, err := r.svc.Integrate(t.Context(), taskID(5))

	require.ErrorIs(t, err, domain.ErrConflict)
	require.Empty(t, r.git.named(""), "nothing touched git")
	require.Equal(t, domain.TaskStateVerified, r.task(t, 5).State())
	require.Empty(t, r.task(t, 5).Stalled(), "a refusal is not a stall for the retrier to chase")
}

func TestReady_AnOrphanTaskThatIsNotDoneNeitherBlocksNorCountsForTheGoal(t *testing.T) {
	r := newRig(t)
	running := r.runningGoal(t, goalUID, 1)
	r.verifiedTask(t, running, 1)
	r.verifiedTask(t, running, 5)
	_, err := r.svc.Integrate(t.Context(), taskID(1))
	require.NoError(t, err)

	got, err := r.svc.Ready(t.Context(), running.ID())

	require.NoError(t, err)
	require.Equal(t, domain.GoalStateReadyToShip, got.State(), "the goal is ready when its own task is merged, whatever an orphan does")
}

func TestIntegrate_ABranchWhoseForkPointIsNotTheBaseTheChecksUsedIsSentBackWithTheNewBaseAndNothingIsMerged(t *testing.T) {
	r := newRig(t)
	goal := r.runningGoal(t, goalUID, 1)
	verified := r.verifiedTask(t, goal, 1)
	r.git.forkMoved[taskID(1)] = true

	got, err := r.svc.Integrate(t.Context(), taskID(1))

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateChangesRequested, got.State())
	require.Equal(t, hash(rootCommit), got.Pin().Base(""), "the base moves to the goal tip, so the next diff is read from where the engine merges")
	for _, want := range []string{hash(rootCommit).String(), "git merge " + hash(rootCommit).String(), "do not rebase", "different commit"} {
		require.Contains(t, got.MergeReport(), want)
	}
	require.Equal(t, hash(startTip), r.git.requests[0].Base, "the merge is asked to compare against the base the task was pinned to")
	require.Equal(t, verified.Pin().Base(""), r.git.requests[0].Base)
	require.Empty(t, r.git.named("advance"))
}

func TestReady_AFrozenTaskBlocksReadinessAndTheGoalIsReadyOnceTheOwnerCancelsItAndNotBefore(t *testing.T) {
	r := newRig(t)
	goal := r.runningGoal(t, goalUID, 1, 2)
	r.verifiedTask(t, goal, 1)
	contract, _ := domain.ParseContract(domain.ContractInput{Title: "T", Objective: "o", Criteria: []string{"c"}})
	sibling, _, err := domain.CreateGoalTask(taskID(2), r.project.ID(), goal.ID(), nil, "", domain.KindCode, domain.SizeS, 0, contract, at)
	require.NoError(t, err)
	started, _, err := sibling.Start("dinesh", runUID, domain.NewPin([]domain.RootCommit{{Root: r.project.Home().ID(), Commit: hash(startTip)}}), at)
	require.NoError(t, err)
	frozen, _, err := started.Freeze("the breaker tripped", at)
	require.NoError(t, err)
	require.NoError(t, r.store.SaveTask(t.Context(), frozen))
	_, err = r.svc.Integrate(t.Context(), taskID(1))
	require.NoError(t, err)

	got, err := r.svc.Ready(t.Context(), goal.ID())
	require.NoError(t, err)
	require.Equal(t, domain.GoalStateRunning, got.State(), "a frozen task is not finished, the owner decides")

	_, err = r.store.UpdateTask(t.Context(), taskID(2), func(current domain.Task) (domain.Task, []domain.Event, error) { return current.Cancel(at) })
	require.NoError(t, err)
	got, err = r.svc.Ready(t.Context(), goal.ID())
	require.NoError(t, err)
	require.Equal(t, domain.GoalStateReadyToShip, got.State())
}

func TestQueue_AfterDrainStartsNothingSoAShutdownNeverRacesItsOwnWaitGroup(t *testing.T) {
	r := newRig(t)
	goal := r.runningGoal(t, goalUID, 1)
	r.verifiedTask(t, goal, 1)

	r.svc.Drain()
	r.svc.Queue(taskID(1))
	r.svc.Wait()

	require.Zero(t, r.git.mergeCalls[taskID(1)], "nothing started after the drain began")
	require.Empty(t, r.git.named(""), "no git command ran")
	require.Equal(t, domain.TaskStateVerified, r.task(t, 1).State())
}
