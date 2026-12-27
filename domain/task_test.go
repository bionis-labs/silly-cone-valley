package domain_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	taskUID    = "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"
	projectUID = "5b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"
	commitA    = "a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1"
	treeA      = "b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2"
	commitB    = "c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3"
	treeB      = "d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4"
)

func goodContract(t *testing.T) domain.Contract {
	t.Helper()
	c, err := domain.ParseContract(domain.ContractInput{
		Title: "Add rate limiting", Objective: "Requests over 100 per minute get HTTP 429.",
		Criteria: []string{"Requests above the limit return 429.", "Limits are configurable."}, Constraints: []string{"Do not change endpoint signatures."},
		Scope: []string{"internal/api/**", "config/*.json"},
	})
	require.NoError(t, err)
	return c
}

func goodProfile(t *testing.T) domain.GateProfile {
	t.Helper()
	return domain.ProfileFor(domain.KindCode, []domain.Root{repositoryRoot(t, "repo", "/work/repo", "main")}, domain.ReviewChoice{})
}

func goodPin(t *testing.T) domain.Pin {
	t.Helper()
	base, err := domain.ParseGitHash(commitA)
	require.NoError(t, err)
	return domain.NewPin([]domain.RootCommit{{Root: "repo", Commit: base}})
}

func subjectB(t *testing.T) domain.Subject {
	t.Helper()
	s, err := domain.ParseSubject(commitB, treeB)
	require.NoError(t, err)
	return s
}

func fullChecklist() []domain.ChecklistEntry {
	return []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "test TestLimit"}, {Criterion: "a2", Met: true, Evidence: "config key limits"}}
}

func passReceipts(t *testing.T, profile domain.GateProfile, subject domain.Subject, failing string) []domain.Receipt {
	t.Helper()
	var receipts []domain.Receipt
	for _, g := range profile.Gates() {
		verdict := domain.VerdictPass
		if g.ID().String() == failing {
			verdict = domain.VerdictFail
		}
		r, err := domain.NewReceipt(taskID(t), g.ID(), subject, verdict, nil, at, at.Add(time.Second))
		require.NoError(t, err)
		receipts = append(receipts, r)
		if g.ID().String() == failing {
			break
		}
	}
	return receipts
}

func taskID(t *testing.T) domain.TaskID {
	t.Helper()
	id, err := domain.ParseTaskID(taskUID)
	require.NoError(t, err)
	return id
}

func mustTask(t *testing.T) domain.Task {
	t.Helper()
	project, err := domain.ParseProjectID(projectUID)
	require.NoError(t, err)
	task, events := domain.CreateTask(taskID(t), project, goodContract(t), at)
	require.Len(t, events, 1)
	return task
}

func advance(t *testing.T, task domain.Task, events []domain.Event, err error) domain.Task {
	t.Helper()
	require.NoError(t, err)
	require.NotEmpty(t, events)
	return task
}

func taskIn(t *testing.T, state domain.TaskState) domain.Task {
	t.Helper()
	task := mustTask(t)
	if state == domain.TaskStateDraft {
		return task
	}
	task, ev, err := task.MakeReady(at)
	return walkTask(t, advance(t, task, ev, err), state)
}

func walkTask(t *testing.T, task domain.Task, state domain.TaskState) domain.Task {
	t.Helper()
	var ev []domain.Event
	var err error
	switch state {
	case domain.TaskStateReady:
		return task
	case domain.TaskStateDeferred:
		task, ev, err = task.Defer(at)
		return advance(t, task, ev, err)
	case domain.TaskStateCancelled:
		task, ev, err = task.Cancel(at)
		return advance(t, task, ev, err)
	}
	task, ev, err = task.Start("erlich", runID("r1"), goodPin(t), at)
	task = advance(t, task, ev, err)
	switch state {
	case domain.TaskStateActive:
		return task
	case domain.TaskStateFrozen:
		task, ev, err = task.Freeze("breaker tripped", at)
		return advance(t, task, ev, err)
	}
	task, ev, err = task.Submit(runID("r1"), subjectB(t), fullChecklist(), at)
	task = advance(t, task, ev, err)
	profile := goodProfile(t)
	switch state {
	case domain.TaskStateVerifying:
		return task
	case domain.TaskStateChangesRequested:
		task, ev, err = task.Settle(profile, passReceipts(t, profile, subjectB(t), "checklist"), at)
		return advance(t, task, ev, err)
	}
	task, ev, err = task.Settle(profile, passReceipts(t, profile, subjectB(t), ""), at)
	task = advance(t, task, ev, err)
	if state == domain.TaskStateVerified {
		return task
	}
	if task.InGoal() {
		task, ev, err = task.Merged(at)
		return advance(t, task, ev, err)
	}
	landing, err := domain.ParseLanding(task.Branch(), true, "https://github.com/o/r/pull/1", "")
	require.NoError(t, err)
	task, ev, err = task.Land(inRepo(landing), at)
	return advance(t, task, ev, err)
}

func runID(s string) domain.RunID { return domain.RunID(s) }

var allTaskStates = []domain.TaskState{
	domain.TaskStateDraft, domain.TaskStateReady, domain.TaskStateActive, domain.TaskStateVerifying, domain.TaskStateChangesRequested,
	domain.TaskStateVerified, domain.TaskStateDone, domain.TaskStateFrozen, domain.TaskStateDeferred, domain.TaskStateCancelled,
}

type taskTrigger struct {
	name  string
	apply func(*testing.T, domain.Task) (domain.Task, []domain.Event, error)
	moves map[domain.TaskState]domain.TaskState
}

var reviewChangeable = []domain.TaskState{
	domain.TaskStateDraft, domain.TaskStateReady, domain.TaskStateActive, domain.TaskStateVerifying, domain.TaskStateChangesRequested, domain.TaskStateFrozen, domain.TaskStateDeferred,
}

func stays(states ...domain.TaskState) map[domain.TaskState]domain.TaskState {
	m := map[domain.TaskState]domain.TaskState{}
	for _, s := range states {
		m[s] = s
	}
	return m
}

func reviewBy(t *testing.T, level string, by domain.ReviewChooser) domain.ReviewChoice {
	t.Helper()
	choice, err := domain.ParseReviewChoice(domain.ReviewChoiceInput{Level: level, Reason: "The tests choose it."}, by)
	require.NoError(t, err)
	return choice
}

func taskTriggers() []taskTrigger {
	S := func(from ...domain.TaskState) func(to domain.TaskState) map[domain.TaskState]domain.TaskState {
		return func(to domain.TaskState) map[domain.TaskState]domain.TaskState {
			m := map[domain.TaskState]domain.TaskState{}
			for _, f := range from {
				m[f] = to
			}
			return m
		}
	}
	return []taskTrigger{
		{"edit", func(t *testing.T, k domain.Task) (domain.Task, []domain.Event, error) {
			return k.Edit(goodContract(t), "", at)
		},
			map[domain.TaskState]domain.TaskState{domain.TaskStateDraft: domain.TaskStateDraft, domain.TaskStateReady: domain.TaskStateReady}},
		{"make ready", func(_ *testing.T, k domain.Task) (domain.Task, []domain.Event, error) { return k.MakeReady(at) }, S(domain.TaskStateDraft)(domain.TaskStateReady)},
		{"start", func(t *testing.T, k domain.Task) (domain.Task, []domain.Event, error) {
			return k.Start("erlich", runID("r2"), goodPin(t), at)
		}, S(domain.TaskStateReady, domain.TaskStateChangesRequested)(domain.TaskStateActive)},
		{"submit", func(t *testing.T, k domain.Task) (domain.Task, []domain.Event, error) {
			return k.Submit(runID("r1"), subjectB(t), fullChecklist(), at)
		}, S(domain.TaskStateActive)(domain.TaskStateVerifying)},
		{"submit delivery", func(t *testing.T, k domain.Task) (domain.Task, []domain.Event, error) {
			return k.SubmitDelivery(runID("r1"), oneRoot(t, subjectB(t)), fullChecklist(), at)
		}, S(domain.TaskStateActive)(domain.TaskStateVerifying)},
		{"block", func(_ *testing.T, k domain.Task) (domain.Task, []domain.Event, error) {
			return k.Block(runID("r1"), "need the API key", at)
		}, S(domain.TaskStateActive)(domain.TaskStateReady)},
		{"note", func(_ *testing.T, k domain.Task) (domain.Task, []domain.Event, error) {
			return k.Note(runID("r1"), "halfway", at)
		}, S(domain.TaskStateActive)(domain.TaskStateActive)},
		{"release", func(_ *testing.T, k domain.Task) (domain.Task, []domain.Event, error) {
			return k.Release(runID("r1"), domain.ReleaseRunStopped, at)
		}, S(domain.TaskStateActive)(domain.TaskStateReady)},
		{"settle passing", func(t *testing.T, k domain.Task) (domain.Task, []domain.Event, error) {
			p := goodProfile(t)
			return k.Settle(p, passReceipts(t, p, subjectB(t), ""), at)
		}, S(domain.TaskStateVerifying)(domain.TaskStateVerified)},
		{"land", func(t *testing.T, k domain.Task) (domain.Task, []domain.Event, error) {
			landing, err := domain.ParseLanding(k.Branch(), true, "", "https://github.com/o/r/compare/x")
			require.NoError(t, err)
			return k.Land(inRepo(landing), at)
		}, S(domain.TaskStateVerified)(domain.TaskStateDone)},
		{"deliver", func(t *testing.T, k domain.Task) (domain.Task, []domain.Event, error) {
			landing, err := domain.ParseLanding(k.Branch(), true, "https://github.com/o/r/pull/1", "")
			require.NoError(t, err)
			return k.Deliver(inRepo(landing), at)
		}, S(domain.TaskStateDone)(domain.TaskStateDone)},
		{"send back", func(_ *testing.T, k domain.Task) (domain.Task, []domain.Event, error) {
			return k.SendBack(commitB, []domain.LineComment{{Path: "a.go", Side: "new", Line: 1, Text: "Rename it"}}, at)
		}, S(domain.TaskStateVerified, domain.TaskStateVerifying, domain.TaskStateChangesRequested)(domain.TaskStateChangesRequested)},
		{"check stalled", func(_ *testing.T, k domain.Task) (domain.Task, []domain.Event, error) {
			gate, _ := domain.ParseGateID("review")
			return k.CheckStalled(gate, "no reviewer is free", at)
		}, S(domain.TaskStateVerifying)(domain.TaskStateVerifying)},
		{"review waiting", func(_ *testing.T, k domain.Task) (domain.Task, []domain.Event, error) {
			return k.ReviewWaiting(domain.RoleReviewer, at)
		}, S(domain.TaskStateVerifying)(domain.TaskStateVerifying)},
		{"freeze", func(_ *testing.T, k domain.Task) (domain.Task, []domain.Event, error) { return k.Freeze("breaker", at) },
			S(domain.TaskStateActive, domain.TaskStateVerifying)(domain.TaskStateFrozen)},
		{"unfreeze", func(_ *testing.T, k domain.Task) (domain.Task, []domain.Event, error) { return k.Unfreeze(at) }, S(domain.TaskStateFrozen)(domain.TaskStateReady)},
		{"defer", func(_ *testing.T, k domain.Task) (domain.Task, []domain.Event, error) { return k.Defer(at) }, S(domain.TaskStateReady)(domain.TaskStateDeferred)},
		{"undefer", func(_ *testing.T, k domain.Task) (domain.Task, []domain.Event, error) { return k.Undefer(at) }, S(domain.TaskStateDeferred)(domain.TaskStateReady)},
		{"set review", func(t *testing.T, k domain.Task) (domain.Task, []domain.Event, error) {
			return k.SetReview(reviewBy(t, "none", domain.ChosenByOwner), at)
		}, stays(reviewChangeable...)},
		{"ask for review", func(t *testing.T, k domain.Task) (domain.Task, []domain.Event, error) {
			lowered, _, _ := k.SetReview(reviewBy(t, "none", domain.ChosenByOwner), at)
			return lowered.AskForReview(reviewBy(t, "light", domain.ChosenByBuilder), at)
		}, stays(reviewChangeable...)},
		{"ask for consult", func(_ *testing.T, k domain.Task) (domain.Task, []domain.Event, error) {
			return k.AskForConsult(domain.ConsultInput{Role: "ux", Ask: "Does the empty state say what to do next?"}, at)
		}, stays(reviewChangeable...)},
		{"cancel", func(_ *testing.T, k domain.Task) (domain.Task, []domain.Event, error) { return k.Cancel(at) },
			S(domain.TaskStateDraft, domain.TaskStateReady, domain.TaskStateVerifying, domain.TaskStateChangesRequested, domain.TaskStateVerified, domain.TaskStateFrozen, domain.TaskStateDeferred)(domain.TaskStateCancelled)},
	}
}

func TestTask_TransitionTable(t *testing.T) {
	for _, tr := range taskTriggers() {
		for _, from := range allTaskStates {
			t.Run(tr.name+" from "+string(from), func(t *testing.T) {
				task, _, err := tr.apply(t, taskIn(t, from))

				want, allowed := tr.moves[from]
				if !allowed {
					require.ErrorIs(t, err, domain.ErrConflict)
					require.Equal(t, from, task.State())
					return
				}
				require.NoError(t, err)
				require.Equal(t, want, task.State())
			})
		}
	}
}

func TestTask_TheTableCoversEveryStateOnce(t *testing.T) {
	for _, state := range allTaskStates {
		require.Equal(t, state, taskIn(t, state).State())
	}
}

func TestTask_MakingReadyNeedsAnObjectiveAndACriterion(t *testing.T) {
	bare, err := domain.ParseContract(domain.ContractInput{Title: "Idea"})
	require.NoError(t, err)
	project, _ := domain.ParseProjectID(projectUID)
	task, _ := domain.CreateTask(taskID(t), project, bare, at)

	_, _, err = task.MakeReady(at)

	require.ErrorIs(t, err, domain.ErrInvalid)
	withObjective, err := domain.ParseContract(domain.ContractInput{Title: "Idea", Objective: "Do it"})
	require.NoError(t, err)
	task, _, err = task.Edit(withObjective, "", at)
	require.NoError(t, err)
	_, _, err = task.MakeReady(at)
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestTask_CriteriaGetStableIdsInOrder(t *testing.T) {
	ids := []string{}
	for _, c := range goodContract(t).Criteria() {
		ids = append(ids, c.ID)
	}

	require.Equal(t, []string{"a1", "a2"}, ids)
}

func TestTask_StartingPinsTheBaseAndCountsAttempts(t *testing.T) {
	task := taskIn(t, domain.TaskStateChangesRequested)
	require.Equal(t, 1, task.Attempts())

	again, _, err := task.Start("erlich", runID("r2"), goodPin(t), at)

	require.NoError(t, err)
	require.Equal(t, 2, again.Attempts())
	require.Equal(t, runID("r2"), again.Run())
	other, _ := domain.ParseGitHash(commitB)
	_, _, err = task.Start("erlich", runID("r3"), domain.NewPin([]domain.RootCommit{{Root: "repo", Commit: other}}), at)
	require.ErrorIs(t, err, domain.ErrConflict)
}

func TestTask_OnlyTheActiveRunMaySubmitBlockOrRelease(t *testing.T) {
	task := taskIn(t, domain.TaskStateActive)

	_, _, err := task.Submit(runID("other"), subjectB(t), fullChecklist(), at)
	require.ErrorIs(t, err, domain.ErrConflict)
	_, _, err = task.Block(runID("other"), "why", at)
	require.ErrorIs(t, err, domain.ErrConflict)
	_, _, err = task.Release(runID("other"), domain.ReleaseRunFailed, at)
	require.ErrorIs(t, err, domain.ErrConflict)
}

func TestTask_ASubmitNeedsEvidenceForEveryCriterionAndNothingElse(t *testing.T) {
	task := taskIn(t, domain.TaskStateActive)
	cases := map[string][]domain.ChecklistEntry{
		"missing":   fullChecklist()[:1],
		"unknown":   {{Criterion: "a1", Met: true, Evidence: "x"}, {Criterion: "a9", Met: true, Evidence: "x"}},
		"extra":     append(fullChecklist(), domain.ChecklistEntry{Criterion: "a1", Met: true, Evidence: "again"}),
		"duplicate": {{Criterion: "a1", Met: true, Evidence: "x"}, {Criterion: "a1", Met: true, Evidence: "y"}},
		"no proof":  {{Criterion: "a1", Met: true, Evidence: "x"}, {Criterion: "a2", Met: true, Evidence: "  "}},
		"long":      {{Criterion: "a1", Met: true, Evidence: "x"}, {Criterion: "a2", Met: true, Evidence: strings.Repeat("x", 4001)}},
	}
	for name, entries := range cases {
		t.Run(name, func(t *testing.T) {
			_, _, err := task.Submit(runID("r1"), subjectB(t), entries, at)
			require.ErrorIs(t, err, domain.ErrInvalid)
		})
	}
}

func TestTask_AnUnmetCriterionIsKeptNotRefused(t *testing.T) {
	task := taskIn(t, domain.TaskStateActive)
	entries := fullChecklist()
	entries[1].Met = false

	submitted, _, err := task.Submit(runID("r1"), subjectB(t), entries, at)

	require.NoError(t, err)
	require.Equal(t, []string{"a2"}, submitted.Checklist().Unmet())
}

func TestTask_SubmittingClearsTheRunAndRemembersTheSubject(t *testing.T) {
	task := taskIn(t, domain.TaskStateVerifying)

	require.Empty(t, task.Run())
	require.Equal(t, subjectB(t), task.Submitted())
}

func TestTask_ABlockedTaskIsReadyWithAReasonUntilItStartsAgain(t *testing.T) {
	task, _, err := taskIn(t, domain.TaskStateActive).Block(runID("r1"), "  need the API key  ", at)
	require.NoError(t, err)

	require.True(t, task.Blocked())
	require.Equal(t, "need the API key", task.Blocker())
	restarted, _, err := task.Start("erlich", runID("r2"), goodPin(t), at)
	require.NoError(t, err)
	require.False(t, restarted.Blocked())
	require.Empty(t, restarted.Blocker())
	_, _, err = taskIn(t, domain.TaskStateActive).Block(runID("r1"), " ", at)
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestTask_SettlingNeedsEveryGateToHaveFinishedOrOneToHaveFailed(t *testing.T) {
	task := taskIn(t, domain.TaskStateVerifying)
	profile := goodProfile(t)
	partial := passReceipts(t, profile, subjectB(t), "")[:1]

	_, _, err := task.Settle(profile, partial, at)
	require.ErrorIs(t, err, domain.ErrConflict)

	failed, events, err := task.Settle(profile, passReceipts(t, profile, subjectB(t), "guard"), at)
	require.NoError(t, err)
	require.Equal(t, domain.TaskStateChangesRequested, failed.State())
	require.Equal(t, "guard", events[0].(domain.TaskChangesRequested).Gate)
}

func TestTask_ReceiptsForAnotherCommitDoNotCount(t *testing.T) {
	task := taskIn(t, domain.TaskStateVerifying)
	profile := goodProfile(t)
	oldSubject, err := domain.ParseSubject(commitA, treeA)
	require.NoError(t, err)

	_, _, err = task.Settle(profile, passReceipts(t, profile, oldSubject, ""), at)
	require.ErrorIs(t, err, domain.ErrConflict)

}

func TestTask_AFailureIsTheFirstGateInOrderEvenIfLaterOnesPassed(t *testing.T) {
	task := taskIn(t, domain.TaskStateVerifying)
	profile := goodProfile(t)
	receipts := passReceipts(t, profile, subjectB(t), "")
	failedTest, err := domain.NewReceipt(taskID(t), mustGate(t, "checklist"), subjectB(t), domain.VerdictFail, nil, at, at.Add(time.Minute))
	require.NoError(t, err)

	settled, events, err := task.Settle(profile, append(receipts, failedTest), at)

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateChangesRequested, settled.State())
	require.Equal(t, "checklist", events[0].(domain.TaskChangesRequested).Gate)
}

func mustGate(t *testing.T, id string) domain.GateID {
	t.Helper()
	g, err := domain.ParseGateID(id)
	require.NoError(t, err)
	return g
}

func TestTask_LandingMustBeOnTheTasksOwnBranch(t *testing.T) {
	task := taskIn(t, domain.TaskStateVerified)
	other, _ := domain.ParseBranch("main")
	landing, err := domain.ParseLanding(other, true, "", "")
	require.NoError(t, err)

	_, _, err = task.Land(inRepo(landing), at)

	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestTask_ALandingAddressMustBeHTTPS(t *testing.T) {
	branch := taskID(t).Branch()
	for _, bad := range []string{"http://github.com/o/r/pull/1", "javascript:alert(1)", "https://", "/pull/1"} {
		_, err := domain.ParseLanding(branch, true, bad, "")
		require.ErrorIs(t, err, domain.ErrInvalid, bad)
	}
	landing, err := domain.ParseLanding(branch, true, "", "")
	require.NoError(t, err)
	require.Empty(t, landing.PullRequest())
}

func TestTask_FreezingRemembersWhyAndUnfreezingForgetsIt(t *testing.T) {
	frozen := taskIn(t, domain.TaskStateFrozen)
	require.Equal(t, "breaker tripped", frozen.FrozenBecause())
	require.Empty(t, frozen.Run())

	thawed, _, err := frozen.Unfreeze(at)

	require.NoError(t, err)
	require.Empty(t, thawed.FrozenBecause())
}

func TestTask_MethodsNeverMutateTheReceiver(t *testing.T) {
	task := taskIn(t, domain.TaskStateReady)

	_, _, err := task.Start("erlich", runID("r1"), goodPin(t), at)

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateReady, task.State())
	require.Zero(t, task.Attempts())
}

func TestTask_EveryEventNamesItsTask(t *testing.T) {
	_, events, err := taskIn(t, domain.TaskStateReady).Start("erlich", runID("r1"), goodPin(t), at)
	require.NoError(t, err)

	id, ok := domain.TaskOf(events[0])

	require.True(t, ok)
	require.Equal(t, taskID(t), id)
	_, ok = domain.TaskOf(domain.ProjectAdded{})
	require.False(t, ok)
}

func TestTask_TheBranchIsDerivedFromTheId(t *testing.T) {
	require.Equal(t, "scv/"+taskUID, taskID(t).Branch().String())
}

func TestParseContract_RejectsWhatCannotBeStored(t *testing.T) {
	cases := map[string]domain.ContractInput{
		"no title":         {},
		"long title":       {Title: strings.Repeat("t", 121)},
		"title control":    {Title: "a\x00b"},
		"empty criterion":  {Title: "t", Criteria: []string{"ok", " "}},
		"too many":         {Title: "t", Criteria: make([]string, 51)},
		"bad scope":        {Title: "t", Scope: []string{"../x"}},
		"absolute scope":   {Title: "t", Scope: []string{"/etc"}},
		"long objective":   {Title: "t", Objective: strings.Repeat("o", 50001)},
		"long constraint":  {Title: "t", Constraints: []string{strings.Repeat("c", 2001)}},
		"empty constraint": {Title: "t", Constraints: []string{""}},
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := domain.ParseContract(in)
			require.ErrorIs(t, err, domain.ErrInvalid)
		})
	}
}

func TestTask_TheEventsCarryTheContractAsPlainText(t *testing.T) {
	project, _ := domain.ParseProjectID(projectUID)

	_, events := domain.CreateTask(taskID(t), project, goodContract(t), at)

	created := events[0].(domain.TaskCreated)
	require.Equal(t, domain.ContractRecord{
		Title: "Add rate limiting", Objective: "Requests over 100 per minute get HTTP 429.",
		Criteria: []string{"Requests above the limit return 429.", "Limits are configurable."}, Constraints: []string{"Do not change endpoint signatures."},
		Scope: []string{"internal/api/**", "config/*.json"},
	}, created.Contract)
}

func TestTask_ANoteChangesNothingButIsRecordedAndTrimmed(t *testing.T) {
	task := taskIn(t, domain.TaskStateActive)

	after, events, err := task.Note(runID("r1"), "  halfway  ", at)

	require.NoError(t, err)
	require.Equal(t, task, after)
	require.Equal(t, []domain.Event{domain.TaskNoted{TaskID: task.ID(), RunID: runID("r1"), Text: "halfway", At: at}}, events)
	for _, bad := range []string{"", "  ", strings.Repeat("n", 4001)} {
		_, _, err := task.Note(runID("r1"), bad, at)
		require.ErrorIs(t, err, domain.ErrInvalid)
	}
	_, _, err = task.Note(runID("other"), "x", at)
	require.ErrorIs(t, err, domain.ErrConflict)
}

func TestTask_AStalledCheckLeavesTheTaskVerifyingAndNamesTheGateAndCommit(t *testing.T) {
	task := taskIn(t, domain.TaskStateVerifying)
	gate, _ := domain.ParseGateID("review")

	same, events, err := task.CheckStalled(gate, "  the reviewer timed out  ", at)

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateVerifying, same.State())
	require.Equal(t, "review", same.Stalled())
	require.Equal(t, []domain.Event{domain.TaskCheckStalled{TaskID: task.ID(), Gate: "review", Commit: task.Submitted().Commit().String(), Reason: "the reviewer timed out", At: at}}, events)
	_, _, err = task.CheckStalled(gate, " ", at)
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestTask_AReleaseBecauseTheRunNeverStartedGivesTheAttemptBackAndOnlyTheFirstOneForgetsThePin(t *testing.T) {
	first := taskIn(t, domain.TaskStateReady)
	started, _, err := first.Start("erlich", runID("r1"), goodPin(t), at)
	require.NoError(t, err)

	released, events, err := started.Release(runID("r1"), domain.ReleaseRunNotStarted, at)

	require.NoError(t, err)
	require.Zero(t, released.Attempts())
	require.Equal(t, domain.Pin{}, released.Pin(), "a task that never ran has no base to hold on to")
	require.Equal(t, domain.TaskStateReady, released.State())
	require.Equal(t, domain.ReleaseRunNotStarted, events[0].(domain.TaskReleased).Reason)
	_, err = domain.RestoreTask(released.Snapshot())
	require.NoError(t, err, "what is stored can be restored")
	again, _, err := released.Start("erlich", runID("r2"), domain.NewPin([]domain.RootCommit{{Root: "repo", Commit: goodPin(t).Base("")}}), at)
	require.NoError(t, err)
	require.Equal(t, 1, again.Attempts())

	second, _, err := again.Release(runID("r2"), domain.ReleaseRunFailed, at)
	require.NoError(t, err)
	require.Equal(t, 1, second.Attempts(), "a run that really started keeps its attempt")
	retry, _, err := second.Start("erlich", runID("r3"), goodPin(t), at)
	require.NoError(t, err)
	refused, _, err := retry.Release(runID("r3"), domain.ReleaseRunNotStarted, at)
	require.NoError(t, err)
	require.Equal(t, 1, refused.Attempts(), "only the attempt of the refused start comes back")
	require.Equal(t, goodPin(t), refused.Pin(), "the base of the earlier run stays")
}

func TestTask_ReasonsAndNotesRefuseANulCharacter(t *testing.T) {
	_, _, err := taskIn(t, domain.TaskStateActive).Block(runID("r1"), "need the\x00API key", at)
	require.ErrorIs(t, err, domain.ErrInvalid)
	_, _, err = taskIn(t, domain.TaskStateActive).Note(runID("r1"), "half\x00way", at)
	require.ErrorIs(t, err, domain.ErrInvalid)
	_, _, err = taskIn(t, domain.TaskStateActive).Freeze("break\x00er", at)
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestParseLanding_NamesTheSameBadAddressEveryTime(t *testing.T) {
	branch := taskID(t).Branch()
	for range 20 {
		_, err := domain.ParseLanding(branch, true, "http://example.com/pull/1", "http://example.com/compare/1")

		var invalid *domain.ValidationError
		require.ErrorAs(t, err, &invalid)
		require.Equal(t, "pull_request", invalid.Field)
	}
}
