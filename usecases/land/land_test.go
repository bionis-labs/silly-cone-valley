package land_test

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/usecases/land"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

const (
	commitA = "a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1"
	commitB = "c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3"
	treeB   = "d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4"
	taskUID = "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"
	runUID  = "11111111-1111-4111-8111-111111111111"
)

var at = time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)

type env struct{}

func (env) Now() time.Time { return at }

func (env) NewID() string { return "x" }

func profileFor(kind domain.TaskKind) domain.GateProfile {
	repository, _ := domain.ParseRepository("/home/me/repo")
	branch, _ := domain.ParseBranch("main")
	return domain.ProfileFor(kind, []domain.Root{domain.NewRepositoryRoot("repo", repository, branch)}, domain.ReviewChoice{})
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

func receiptsFor(t *testing.T, submitted domain.Task, profile domain.GateProfile, summary func(int) string) []domain.Receipt {
	t.Helper()
	var receipts []domain.Receipt
	for i, g := range profile.Gates() {
		subject := submitted.Delivery().Of(g.Root())
		if subject == (domain.Subject{}) {
			continue
		}
		var receipt domain.Receipt
		var err error
		if g.Kind() == domain.GateReview {
			receipt, err = domain.NewReviewReceipt(submitted.ID(), g.ID(), subject, approvedReview(t, g.Categories()), at, at)
		} else {
			receipt, err = domain.NewReceipt(submitted.ID(), g.ID(), subject, domain.VerdictPass, []domain.Evidence{{Kind: domain.EvidenceDiff, Summary: summary(i)}}, at, at)
		}
		require.NoError(t, err)
		receipts = append(receipts, receipt.In(g.Root()))
	}
	return receipts
}

type lander struct {
	mu      sync.Mutex
	reqs    []task.LandRequest
	err     error
	failIn  map[string]error
	note    string
	gate    chan struct{}
	entered chan struct{}
	landing func(domain.TaskID) domain.Landing
}

func (l *lander) Land(_ context.Context, req task.LandRequest) (task.LandResult, error) {
	l.mu.Lock()
	l.reqs = append(l.reqs, req)
	gate, entered, err := l.gate, l.entered, cmp.Or(l.err, l.failIn[req.Repository.String()])
	l.mu.Unlock()
	if entered != nil {
		entered <- struct{}{}
	}
	if gate != nil {
		<-gate
	}
	if err != nil {
		return task.LandResult{}, err
	}
	landing, perr := domain.ParseLanding(req.Task.Branch(), true, "https://github.com/o/r/pull/9", "https://github.com/o/r/compare/main...x")
	if perr != nil {
		return task.LandResult{}, perr
	}
	return task.LandResult{Landing: landing, Note: l.note}, nil
}

type rig struct {
	svc    *land.Service
	store  *memory.Store
	lander *lander
	task   domain.Task
}

func newRig(t *testing.T) *rig {
	t.Helper()
	return newRigSaying(t, "TestLimit\nmore detail", "exit 0 after %ds\nlong output")
}

func newRigSaying(t *testing.T, claimed, gateSummary string) *rig {
	t.Helper()
	profile := profileFor(domain.KindCode)
	store := memory.NewStore()
	name, _ := domain.ParseName("Silly-Cone Valley")
	repository, _ := domain.ParseRepository("/home/me/repo")
	branch, _ := domain.ParseBranch("main")
	projectID, _ := domain.ParseProjectID("5b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	project, _ := domain.AddProject(projectID, name, domain.NewRepositoryRoot(domain.RootIDOf(repository), repository, branch), at)
	require.NoError(t, store.SaveProject(t.Context(), project))
	id, _ := domain.ParseTaskID(taskUID)
	contract, err := domain.ParseContract(domain.ContractInput{Title: "Add rate limiting", Objective: "429 over the limit.\nSecond line.", Criteria: []string{"returns 429", "configurable"}})
	require.NoError(t, err)
	created, _ := domain.CreateTask(id, projectID, contract, at)
	ready, _, _ := created.MakeReady(at)
	base, _ := domain.ParseGitHash(commitA)
	started, _, err := ready.Start("erlich", runUID, domain.NewPin([]domain.RootCommit{{Root: "repo", Commit: base}}), at)
	require.NoError(t, err)
	subject, _ := domain.ParseSubject(commitB, treeB)
	submitted, _, err := started.Submit(runUID, subject, []domain.ChecklistEntry{
		{Criterion: "a1", Met: true, Evidence: claimed}, {Criterion: "a2", Met: false, Evidence: "not yet"},
	}, at)
	require.NoError(t, err)
	require.NoError(t, store.SaveTask(t.Context(), submitted))
	receipts := receiptsFor(t, submitted, profile, func(i int) string { return fmt.Sprintf(gateSummary, i+1) })
	for _, receipt := range receipts {
		require.NoError(t, store.SaveReceipt(t.Context(), receipt))
	}
	verified, _, err := submitted.Settle(profile, receipts, at)
	require.NoError(t, err)
	require.NoError(t, store.SaveTask(t.Context(), verified))
	l := &lander{note: "gh is not installed"}
	return &rig{svc: land.New(store, l, env{}), store: store, lander: l, task: verified}
}

func TestApprove_PushesTheVerifiedCommitWithTheContractAsTheBodyAndRecordsTheLanding(t *testing.T) {
	r := newRig(t)

	got, err := r.svc.Approve(t.Context(), taskUID, domain.StageDraftPR)

	require.NoError(t, err)
	require.Equal(t, "done", got.Task.State)
	require.Equal(t, "https://github.com/o/r/pull/9", got.Task.Landings[0].PullRequest)
	require.Equal(t, "gh is not installed", got.Note)
	require.Len(t, r.lander.reqs, 1)
	req := r.lander.reqs[0]
	require.Equal(t, "/home/me/repo", req.Repository.String())
	require.Equal(t, commitB, req.Commit.String())
	require.Equal(t, "main", req.Base.String())
	require.Equal(t, "Add rate limiting", req.Title)
	stored, err := r.store.GetTask(t.Context(), r.task.ID())
	require.NoError(t, err)
	require.Equal(t, domain.TaskStateDone, stored.State())
	entries, _ := r.store.After(t.Context(), 0, 100)
	require.IsType(t, domain.TaskLanded{}, entries[len(entries)-1].Event)
}

func TestApprove_TellsTheAfterLandHookWithTheDoneTask(t *testing.T) {
	r := newRig(t)
	var seen []domain.TaskState
	r.svc.AfterLand(func(_ context.Context, landed domain.Task) { seen = append(seen, landed.State()) })

	_, err := r.svc.Approve(t.Context(), taskUID, domain.StageDraftPR)

	require.NoError(t, err)
	require.Equal(t, []domain.TaskState{domain.TaskStateDone}, seen)
}

func TestApprove_ThePullRequestBodyTellsTheReviewerWhatWasAskedWhatWasClaimedAndWhatPassed(t *testing.T) {
	r := newRig(t)

	_, err := r.svc.Approve(t.Context(), taskUID, domain.StageDraftPR)

	require.NoError(t, err)
	body := r.lander.reqs[0].Body
	for _, want := range []string{
		"429 over the limit.", "- [x] a1. returns 429: `TestLimit`", "- [ ] a2. configurable: `not yet`", "Checks on c3c3c3c3c3c3",
		"- guard: pass (`exit 0 after 1s`)", "- checklist: pass (`exit 0 after 2s`)", "- review: pass", "task " + taskUID,
	} {
		require.True(t, strings.Contains(body, want), "the body is missing %q:\n%s", want, body)
	}
	require.NotContains(t, body, "long output", "only the first line of each evidence is shown")
}

func TestApprove_OnlyAVerifiedTaskCanBePushed(t *testing.T) {
	r := newRig(t)
	_, err := r.store.UpdateTask(t.Context(), r.task.ID(), func(current domain.Task) (domain.Task, []domain.Event, error) { return current.Cancel(at) })
	require.NoError(t, err)

	_, err = r.svc.Approve(t.Context(), taskUID, domain.StageDraftPR)

	require.ErrorIs(t, err, domain.ErrConflict)
	require.Empty(t, r.lander.reqs)
}

func TestApprove_AFailedPushLeavesTheTaskVerifiedSoTheOwnerCanTryAgain(t *testing.T) {
	r := newRig(t)
	r.lander.err = errors.New("remote rejected the push")

	_, err := r.svc.Approve(t.Context(), taskUID, domain.StageDraftPR)

	require.ErrorContains(t, err, "remote rejected the push")
	stored, _ := r.store.GetTask(t.Context(), r.task.ID())
	require.Equal(t, domain.TaskStateVerified, stored.State())
	r.lander.err = nil
	_, err = r.svc.Approve(t.Context(), taskUID, domain.StageDraftPR)
	require.NoError(t, err)
}

func TestApprove_ADoubleClickPushesOnce(t *testing.T) {
	r := newRig(t)
	r.lander.gate = make(chan struct{})
	r.lander.entered = make(chan struct{}, 2)
	done := make(chan error, 1)
	go func() { _, err := r.svc.Approve(t.Context(), taskUID, domain.StageDraftPR); done <- err }()
	<-r.lander.entered
	second := make(chan error, 1)
	go func() { _, err := r.svc.Approve(t.Context(), taskUID, domain.StageDraftPR); second <- err }()

	select {
	case err := <-second:
		require.ErrorIs(t, err, domain.ErrConflict)
	case <-time.After(2 * time.Second):
		close(r.lander.gate)
		t.Fatal("the second click was not refused while the first push was running")
	}
	close(r.lander.gate)
	require.NoError(t, <-done)
	require.Len(t, r.lander.reqs, 1)
	_, again := r.svc.Approve(t.Context(), taskUID, domain.StageDraftPR)
	require.NoError(t, again)
	require.Len(t, r.lander.reqs, 1, "a done task already at that stage has nothing left to push")
}

func TestApprove_RefusesBadAndUnknownIds(t *testing.T) {
	r := newRig(t)

	_, err := r.svc.Approve(t.Context(), "nope", domain.StageDraftPR)
	require.ErrorIs(t, err, domain.ErrInvalid)
	_, err = r.svc.Approve(t.Context(), "00000000-0000-4000-8000-0000000000ff", domain.StageDraftPR)
	require.ErrorIs(t, err, domain.ErrNotFound)
}

func TestApprove_ReceiptsOfAnEarlierCommitAreNotInTheBody(t *testing.T) {
	r := newRig(t)
	older, _ := domain.ParseSubject(strings.Repeat("e5", 20), treeB)
	build, _ := domain.ParseGateID("guard")
	stale, err := domain.NewReceipt(r.task.ID(), build, older, domain.VerdictFail,
		[]domain.Evidence{{Kind: domain.EvidenceDiff, Summary: "exit 1 after 9s"}}, at, at)
	require.NoError(t, err)
	require.NoError(t, r.store.SaveReceipt(t.Context(), stale))

	_, err = r.svc.Approve(t.Context(), taskUID, domain.StageDraftPR)

	require.NoError(t, err)
	require.NotContains(t, r.lander.reqs[0].Body, "exit 1 after 9s")
	require.NotContains(t, r.lander.reqs[0].Body, "guard: fail")
}

func TestApprove_AgentTextIsOnlyEverShownAsCodeSoItCannotLinkEmbedMentionOrHide(t *testing.T) {
	hostile := "[click](http://evil.example) ![beacon](http://evil.example/p.png) <!-- hidden --> @octocat other/repo#12 ``x`` end"
	r := newRigSaying(t, hostile, hostile+" %d")

	_, err := r.svc.Approve(t.Context(), taskUID, domain.StageDraftPR)

	require.NoError(t, err)
	body := r.lander.reqs[0].Body
	require.Contains(t, body, "```"+hostile+"```", "the claim is one code span whose fence is longer than any backticks inside it")
	require.Contains(t, body, "(```"+hostile+" 1```)", "so is the first line of a check")
}

func TestCodeSpan_FencesLongerThanTheTextAndPadsEdgeBackticks(t *testing.T) {
	require.Equal(t, "`a`", land.CodeSpan("a"))
	require.Equal(t, "``a`b``", land.CodeSpan("a`b"))
	require.Equal(t, "`` `a ``", land.CodeSpan("`a"))
	require.Empty(t, land.CodeSpan("  "))
}

const (
	goalUID  = "9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"
	mergedB  = "f6f6f6f6f6f6f6f6f6f6f6f6f6f6f6f6f6f6f6f6"
	mergedTr = "a7a7a7a7a7a7a7a7a7a7a7a7a7a7a7a7a7a7a7a7"

	firstAttemptCommit = "d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4"
	firstAttemptTree   = "b8b8b8b8b8b8b8b8b8b8b8b8b8b8b8b8b8b8b8b8"
)

func goalOf(t *testing.T, r *rig) domain.Goal {
	t.Helper()
	id, err := domain.ParseGoalID(goalUID)
	require.NoError(t, err)
	root, _ := domain.ParseGitHash(commitA)
	brief, err := domain.ParseBrief("Add a /version endpoint")
	require.NoError(t, err)
	goal, events := domain.SubmitGoal(id, r.task.ProjectID(), brief, []domain.RootCommit{{Root: "repo", Commit: root}}, at)
	require.NoError(t, r.store.SaveGoal(t.Context(), goal, events...))
	return goal
}

func goalTask(t *testing.T, r *rig, goal domain.Goal, uid, title string, merged bool) domain.Task {
	t.Helper()
	id, err := domain.ParseTaskID(uid)
	require.NoError(t, err)
	contract, err := domain.ParseContract(domain.ContractInput{Title: title, Objective: "o", Criteria: []string{"c"}})
	require.NoError(t, err)
	created, _, err := domain.CreateGoalTask(id, r.task.ProjectID(), goal.ID(), nil, "", domain.KindCode, domain.SizeS, 0, contract, at)
	require.NoError(t, err)
	profile := profileFor(domain.KindCode)
	base, _ := domain.ParseGitHash(commitA)
	started, _, err := created.Start("erlich", runUID, domain.NewPin([]domain.RootCommit{{Root: "repo", Commit: base}}), at)
	require.NoError(t, err)
	subject, _ := domain.ParseSubject(commitB, treeB)
	submitted, _, err := started.Submit(runUID, subject, []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "ok"}}, at)
	require.NoError(t, err)
	receipts := receiptsFor(t, submitted, profile, func(int) string { return "own check" })
	verified, _, err := submitted.Settle(profile, receipts, at)
	require.NoError(t, err)
	require.NoError(t, r.store.SaveTask(t.Context(), verified))
	if merged {
		verified, _, err = verified.Merged(at)
		require.NoError(t, err)
	}
	return verified
}

func TestApprove_ATaskOfAGoalIsNeverPushedOnItsOwn(t *testing.T) {
	r := newRig(t)
	goal := goalOf(t, r)
	goalTask(t, r, goal, "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a77", "Part", false)

	_, err := r.svc.Approve(t.Context(), "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a77", domain.StageDraftPR)

	require.ErrorIs(t, err, domain.ErrConflict)
	require.Empty(t, r.lander.reqs)
}

func TestBuildGoalBody_HasASectionPerTaskWithItsReceiptsOnTheSubmittedCommitAndItsMergeAndAgentTextOnlyAsCode(t *testing.T) {
	r := newRig(t)
	goal := goalOf(t, r)
	hostile := "[click](http://evil.example) @octocat"
	first := goalTask(t, r, goal, "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a77", hostile, true)
	second := goalTask(t, r, goal, "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a78", "Second", true)
	older, _ := domain.ParseSubject(mergedB, mergedTr)
	build, _ := domain.ParseGateID("guard")
	receipt := func(task domain.Task, subject domain.Subject, verdict domain.ReceiptVerdict, summary string, ended time.Time) domain.Receipt {
		got, err := domain.NewReceipt(task.ID(), build, subject, verdict, []domain.Evidence{{Kind: domain.EvidenceDiff, Summary: summary}}, ended, ended)
		require.NoError(t, err)
		return got
	}
	ownFirst := receipt(first, first.Submitted(), domain.VerdictPass, "first own", at)
	ownSecond := receipt(second, second.Submitted(), domain.VerdictPass, "second own", at)

	body := land.BuildGoalBody(goal, []domain.Task{first, second}, map[domain.TaskID][]domain.Receipt{
		first.ID():  {ownFirst, receipt(first, older, domain.VerdictFail, "failed on an older commit", at)},
		second.ID(): {ownSecond},
	}, nil)

	for _, want := range []string{
		"Add a /version endpoint", "Task 1 of 2: `" + hostile + "`", "Task 2 of 2: `Second`", "Checks on c3c3c3c3c3c3", "- guard: pass (`first own`)", "Merged into " + goal.Branch().String(), "goal " + goalUID,
	} {
		require.Contains(t, body, want)
	}
	require.NotContains(t, body, "failed on an older commit")
}

func TestBuildGoalBody_ADocumentTaskNamesItsKindInItsHeadingAndACodeTaskDoesNot(t *testing.T) {
	r := newRig(t)
	goal := goalOf(t, r)
	code := goalTask(t, r, goal, "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a77", "Code part", true)
	contract, err := domain.ParseContract(domain.ContractInput{Title: "Contract", Objective: "o", Criteria: []string{"c"}})
	require.NoError(t, err)
	id, _ := domain.ParseTaskID("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a79")
	doc, _, err := domain.CreateGoalTask(id, r.task.ProjectID(), goal.ID(), nil, domain.RoleArchitect, domain.KindDocument, domain.SizeS, 0, contract, at)
	require.NoError(t, err)

	body := land.BuildGoalBody(goal, []domain.Task{code, doc}, nil, nil)

	require.Contains(t, body, "Task 1 of 2: `Code part`\n")
	require.Contains(t, body, "Task 2 of 2: `Contract` (document)\n")
}

func TestBuildGoalBody_ATaskThatIsNotMergedSaysSo(t *testing.T) {
	r := newRig(t)
	goal := goalOf(t, r)
	pending := goalTask(t, r, goal, "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a77", "Part", false)

	body := land.BuildGoalBody(goal, []domain.Task{pending}, nil, nil)

	require.Contains(t, body, "Not merged: the task is verified.")
}

func researchTask(t *testing.T, r *rig, goal domain.Goal, uid string, publish bool) domain.Task {
	t.Helper()
	id, err := domain.ParseTaskID(uid)
	require.NoError(t, err)
	contract, err := domain.ParseContract(domain.ContractInput{Title: "Compare libraries", Objective: "o", Criteria: []string{"c"}})
	require.NoError(t, err)
	created, _, err := domain.CreateGoalTask(id, r.task.ProjectID(), goal.ID(), nil, domain.RoleResearcher, domain.KindResearch, domain.SizeS, 0, contract, at)
	require.NoError(t, err)
	profile := profileFor(domain.KindResearch)
	base, _ := domain.ParseGitHash(commitA)
	started, _, err := created.Start("laurie", runUID, domain.NewPin([]domain.RootCommit{{Root: "repo", Commit: base}}), at)
	require.NoError(t, err)
	subject, _ := domain.ParseSubject(commitB, treeB)
	submitted, _, err := started.Submit(runUID, subject, []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "c1"}}, at)
	require.NoError(t, err)
	receipts := receiptsFor(t, submitted, profile, func(int) string { return "own check" })
	verified, _, err := submitted.Settle(profile, receipts, at)
	require.NoError(t, err)
	if !publish {
		return verified
	}
	published, _, err := verified.Publish("research/2026-11-27-compare-libraries", at)
	require.NoError(t, err)
	return published
}

func TestBuildGoalBody_AResearchTaskSaysItWasPublishedToRecordsAndIsNotPartOfTheBranchAndACodeTaskStillSaysMerged(t *testing.T) {
	r := newRig(t)
	goal := goalOf(t, r)
	code := goalTask(t, r, goal, "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a77", "Code part", true)
	research := researchTask(t, r, goal, "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a79", true)

	body := land.BuildGoalBody(goal, []domain.Task{code, research}, nil, nil)

	require.Contains(t, body, "Task 1 of 2: `Code part`\n")
	require.Contains(t, body, "Task 2 of 2: `Compare libraries` (research)\n")
	require.Contains(t, body, "Published to Records as `research/2026-11-27-compare-libraries`. It is not part of this branch.\n")
	require.Equal(t, 1, strings.Count(body, "Merged into "+goal.Branch().String()), "only the code task is merged into the branch")
	require.NotContains(t, body, "Not merged")
}

func TestBuildGoalBody_AResearchTaskThatIsNotPublishedYetSaysItIsNotMergedAndNamesNoRecord(t *testing.T) {
	r := newRig(t)
	goal := goalOf(t, r)
	pending := researchTask(t, r, goal, "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a79", false)

	body := land.BuildGoalBody(goal, []domain.Task{pending}, nil, nil)

	require.Contains(t, body, "Not merged: the task is verified.")
	require.NotContains(t, body, "Published to Records")
}

func TestBuildGoalBody_AResearchTaskSentBackOnceShowsNoReceiptOfItsEarlierAttempt(t *testing.T) {
	r := newRig(t)
	goal := goalOf(t, r)
	research := researchTask(t, r, goal, "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a79", true)
	earlier, _ := domain.ParseSubject(firstAttemptCommit, firstAttemptTree)
	build, _ := domain.ParseGateID("guard")
	first, err := domain.NewReceipt(research.ID(), build, earlier, domain.VerdictPass, []domain.Evidence{{Kind: domain.EvidenceDiff, Summary: "first attempt"}}, at, at)
	require.NoError(t, err)

	body := land.BuildGoalBody(goal, []domain.Task{research}, map[domain.TaskID][]domain.Receipt{research.ID(): {first}}, nil)

	require.NotContains(t, body, "first attempt")
	require.Contains(t, body, "Published to Records as `research/2026-11-27-compare-libraries`.")
}

func TestBuildGoalBody_ACancelledCodeTaskWithAnEarlierPassingAttemptShowsNoReceiptOfItAndSaysItIsNotMerged(t *testing.T) {
	r := newRig(t)
	goal := goalOf(t, r)
	verified := goalTask(t, r, goal, "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a77", "Part", false)
	cancelled, _, err := verified.Cancel(at)
	require.NoError(t, err)
	earlier, _ := domain.ParseSubject(firstAttemptCommit, firstAttemptTree)
	build, _ := domain.ParseGateID("guard")
	first, err := domain.NewReceipt(cancelled.ID(), build, earlier, domain.VerdictPass, []domain.Evidence{{Kind: domain.EvidenceDiff, Summary: "first attempt"}}, at, at)
	require.NoError(t, err)

	body := land.BuildGoalBody(goal, []domain.Task{cancelled}, map[domain.TaskID][]domain.Receipt{cancelled.ID(): {first}}, nil)

	require.NotContains(t, body, "first attempt")
	require.Contains(t, body, "Not merged: the task is cancelled.")
}

func TestApprove_AtTheLocalStageKeepsTheBranchHereAndALaterApproveMovesTheDoneTaskOn(t *testing.T) {
	r := newRig(t)

	kept, err := r.svc.Approve(t.Context(), taskUID, domain.StageLocal)

	require.NoError(t, err)
	require.Equal(t, "done", kept.Task.State)
	require.Empty(t, r.lander.reqs, "nothing is pushed at the local stage")
	require.Len(t, kept.Task.Landings, 1)
	require.False(t, kept.Task.Landings[0].Pushed)
	require.Empty(t, kept.Task.Landings[0].PullRequest)
	entries, _ := r.store.After(t.Context(), 0, 100)
	require.IsType(t, domain.TaskLanded{}, entries[len(entries)-1].Event)

	moved, err := r.svc.Approve(t.Context(), taskUID, domain.StageOpenPR)

	require.NoError(t, err)
	require.Len(t, r.lander.reqs, 1)
	require.Equal(t, domain.StageOpenPR, r.lander.reqs[0].Stage)
	require.True(t, moved.Task.Landings[0].Pushed)
	require.Equal(t, "https://github.com/o/r/pull/9", moved.Task.Landings[0].PullRequest)
	entries, _ = r.store.After(t.Context(), 0, 100)
	require.IsType(t, domain.TaskDelivered{}, entries[len(entries)-1].Event)
}
