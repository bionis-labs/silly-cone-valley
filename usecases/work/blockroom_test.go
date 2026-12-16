package work_test

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/work"
)

const (
	alphaUID = "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a01"
	betaUID  = "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a02"
	notesUID = "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a03"
)

type disputes struct {
	r          *rig
	calls      []disputeCall
	conversing bool
	ending     string
	with       domain.TaskID
	err        error
}

type disputeCall struct {
	blocked, named domain.Task
	reason         string
	stateAtCall    domain.TaskState
}

func (d *disputes) BlockNamed(ctx context.Context, blocked, named domain.Task, reason string) (bool, string, domain.TaskID, error) {
	stored, err := d.r.store.GetTask(ctx, blocked.ID())
	if err != nil {
		return false, "", "", err
	}
	d.calls = append(d.calls, disputeCall{blocked: blocked, named: named, reason: reason, stateAtCall: stored.State()})
	with := d.with
	if with == "" {
		with = named.ID()
	}
	return d.conversing, d.ending, with, d.err
}

type threeTasks struct {
	*rig
	disputes *disputes
	goal     domain.Goal
}

func newThreeTasks(t *testing.T) *threeTasks {
	t.Helper()
	r := newRig(t)
	goalID, _ := domain.ParseGoalID("9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	brief, _ := domain.ParseBrief("Add a thing")
	root, _ := domain.ParseGitHash(commitB)
	goal, events := domain.SubmitGoal(goalID, r.project.ID(), brief, []domain.RootCommit{{Root: r.project.Home().ID(), Commit: root}}, at)
	plan, err := domain.ParsePlan(domain.PlanInput{Rationale: "three", Items: []domain.PlanItemInput{
		{Key: "alpha", Role: "builder", Size: "S", Contract: domain.ContractInput{Title: "Build alpha", Objective: "o", Criteria: []string{"c"}}, Review: domain.ReviewChoiceInput{Level: "full", Reason: "The test plan asks for the whole review."}},
		{Key: "beta", Role: "builder", Size: "S", Contract: domain.ContractInput{Title: "Build beta", Objective: "o", Criteria: []string{"c"}}, Review: domain.ReviewChoiceInput{Level: "full", Reason: "The test plan asks for the whole review."}},
		{Key: "notes", Role: "researcher", Kind: "research", Size: "S", Contract: domain.ContractInput{Title: "Survey notes", Objective: "which one", Criteria: []string{"c"}}, Review: domain.ReviewChoiceInput{Level: "full", Reason: "The test plan asks for the whole review."}},
	}})
	require.NoError(t, err)
	proposed, more, err := goal.Propose(plan, at)
	require.NoError(t, err)
	ids := []domain.TaskID{alphaUID, betaUID, notesUID}
	approved, again, err := proposed.Approve(ids, at)
	require.NoError(t, err)
	require.NoError(t, r.store.SaveGoal(t.Context(), goal, events...))
	_, err = r.store.UpdateGoal(t.Context(), goalID, func(domain.Goal) (domain.Goal, []domain.Event, error) {
		return approved, append(more, again...), nil
	})
	require.NoError(t, err)
	for i, item := range plan.Items() {
		created, _, err := domain.CreateGoalTask(ids[i], r.project.ID(), goalID, nil, item.Role(), item.Kind(), item.Size(), 0, item.Contract(), at)
		require.NoError(t, err)
		require.NoError(t, r.store.SaveTask(t.Context(), created))
	}
	d := &disputes{r: r, conversing: true}
	r.svc.WithDisputes(d)
	return &threeTasks{rig: r, disputes: d, goal: approved}
}

func (w *threeTasks) start(t *testing.T, id, persona string) domain.Task {
	t.Helper()
	_, err := w.svc.Start(t.Context(), work.StartInput{TaskID: id, PersonaID: persona})
	require.NoError(t, err)
	return w.stored(t, domain.TaskID(id))
}

func TestBlock_ANamedTaskOfAnotherPersonaOpensTheRoomBeforeTheTaskIsBlockedAndSaysSo(t *testing.T) {
	w := newThreeTasks(t)
	w.start(t, alphaUID, "dinesh")
	beta := w.start(t, betaUID, "jared")

	note, err := w.svc.Block(t.Context(), beta.Run(), "beta contradicts the contract of alpha", "alpha")
	w.svc.Wait()

	require.NoError(t, err)
	require.Contains(t, note, `A war room opened between you and the persona who works on task "alpha"`)
	require.Len(t, w.disputes.calls, 1)
	call := w.disputes.calls[0]
	require.Equal(t, domain.TaskStateActive, call.stateAtCall, "the room is written first, the task second")
	require.Equal(t, domain.TaskID(alphaUID), call.named.ID())
	require.Equal(t, beta.ID(), call.blocked.ID())
	require.Equal(t, "beta contradicts the contract of alpha", call.reason)
	require.True(t, w.stored(t, beta.ID()).Blocked())
}

func TestBlock_ARoomThatWentStraightToTheOwnerSaysWhy(t *testing.T) {
	w := newThreeTasks(t)
	w.start(t, alphaUID, "dinesh")
	beta := w.start(t, betaUID, "jared")
	w.disputes.conversing, w.disputes.ending = false, "A war room already met about this task for the same reason, and it came back. It is yours to decide."

	note, err := w.svc.Block(t.Context(), beta.Run(), "again", "alpha")
	w.svc.Wait()

	require.NoError(t, err)
	require.Contains(t, note, "went to the owner at once")
	require.Contains(t, note, "It is yours to decide.")
	require.True(t, w.stored(t, beta.ID()).Blocked())
}

func TestBlock_AKeyThatIsNotAnotherTaskOfTheGoalIsRefusedWithTheKeysAndRecordsNothing(t *testing.T) {
	for _, key := range []string{"nope", "beta", "Not A Key"} {
		w := newThreeTasks(t)
		w.start(t, alphaUID, "dinesh")
		beta := w.start(t, betaUID, "jared")

		note, err := w.svc.Block(t.Context(), beta.Run(), "x", key)
		w.svc.Wait()

		require.ErrorIs(t, err, domain.ErrInvalid, key)
		require.ErrorContains(t, err, "the keys are: alpha, notes", key)
		require.Empty(t, note)
		require.Empty(t, w.disputes.calls)
		require.Equal(t, domain.TaskStateActive, w.stored(t, beta.ID()).State(), "nothing was recorded, the model can call again: %s", key)
	}
}

func TestBlock_ANamedTaskWithNobodyToArgueRecordsAPlainBlockAndSaysNoRoomOpenedAndWhy(t *testing.T) {
	cases := map[string]struct {
		blockerPersona string
		alphaPersona   string
		named          string
		want           string
	}{
		"never started":    {"jared", "", "alpha", "the named task has not started"},
		"the same persona": {"jared", "jared", "alpha", "built by the same persona as yours"},
		"a research task":  {"jared", "dinesh", "notes", "the named task is research"},
		"a cancelled task": {"jared", "dinesh", "alpha", "the named task is cancelled"},
		"a deferred task":  {"jared", "dinesh", "alpha", "the named task is deferred"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			w := newThreeTasks(t)
			if c.alphaPersona != "" {
				w.start(t, alphaUID, c.alphaPersona)
			}
			blocked := w.start(t, betaUID, c.blockerPersona)
			w.retire(t, alphaUID, strings.TrimSuffix(strings.TrimPrefix(name, "a "), " task"))

			note, err := w.svc.Block(t.Context(), blocked.Run(), "it clashes", c.named)
			w.svc.Wait()

			require.NoError(t, err)
			require.Contains(t, note, "No war room opened: ")
			require.Contains(t, note, c.want)
			require.Contains(t, note, "The owner has been told.")
			require.Empty(t, w.disputes.calls)
			require.Equal(t, "it clashes", w.stored(t, blocked.ID()).Blocker())
		})
	}
}

func TestBlock_AStandaloneTaskThatNamesAKeyRecordsAPlainBlockAndSaysItIsNotPartOfAGoal(t *testing.T) {
	w := newThreeTasks(t)
	standalone := w.started(t)

	note, err := w.svc.Block(t.Context(), standalone.Run(), "it clashes", "alpha")
	w.svc.Wait()

	require.NoError(t, err)
	require.Contains(t, note, "No war room opened: this task is not part of a goal")
	require.Empty(t, w.disputes.calls)
	require.True(t, w.stored(t, standalone.ID()).Blocked())
}

func TestBlock_ABlockedResearchTaskNeverOpensARoom(t *testing.T) {
	w := newThreeTasks(t)
	w.start(t, alphaUID, "dinesh")
	notes := w.start(t, notesUID, "laurie")

	note, err := w.svc.Block(t.Context(), notes.Run(), "I need a decision", "alpha")
	w.svc.Wait()

	require.NoError(t, err)
	require.Contains(t, note, "No war room opened: a research task has nobody to argue a block with")
	require.Empty(t, w.disputes.calls)
	require.True(t, w.stored(t, notes.ID()).Blocked())
}

func TestBlock_AReasonTheTaskWouldRefuseOpensNoRoom(t *testing.T) {
	w := newThreeTasks(t)
	w.start(t, alphaUID, "dinesh")
	beta := w.start(t, betaUID, "jared")

	_, err := w.svc.Block(t.Context(), beta.Run(), "   ", "alpha")

	require.ErrorIs(t, err, domain.ErrInvalid)
	require.Empty(t, w.disputes.calls)
	require.Equal(t, domain.TaskStateActive, w.stored(t, beta.ID()).State())
}

func TestBlock_ARoomThatCannotBeWrittenLeavesTheTaskActiveSoTheCallCanBeRepeated(t *testing.T) {
	w := newThreeTasks(t)
	w.start(t, alphaUID, "dinesh")
	beta := w.start(t, betaUID, "jared")
	w.disputes.err = errors.New("the store is down")

	_, err := w.svc.Block(t.Context(), beta.Run(), "clash", "alpha")
	require.ErrorContains(t, err, "the store is down")
	require.Equal(t, domain.TaskStateActive, w.stored(t, beta.ID()).State())

	w.disputes.err = nil
	_, err = w.svc.Block(t.Context(), beta.Run(), "clash", "alpha")
	w.svc.Wait()
	require.NoError(t, err)
	require.True(t, w.stored(t, beta.ID()).Blocked())
}

func TestBlock_ABlockWithoutANamedTaskNeverAsksForARoom(t *testing.T) {
	w := newThreeTasks(t)
	w.start(t, alphaUID, "dinesh")
	beta := w.start(t, betaUID, "jared")

	note, err := w.svc.Block(t.Context(), beta.Run(), "need the API key", "  ")
	w.svc.Wait()

	require.NoError(t, err)
	require.Empty(t, note)
	require.Empty(t, w.disputes.calls)
}

func TestRunBreakerTripped_AStopThroughTheEnginesOwnBlockNeverOpensARoom(t *testing.T) {
	w := newThreeTasks(t)
	w.start(t, alphaUID, "dinesh")
	beta := w.start(t, betaUID, "jared")

	w.svc.RunBreakerTripped(beta.Run(), domain.BreakerTrip{Breaker: domain.BreakerToolLoop, Action: domain.BreakerStop, Tool: "Bash", Count: 8, Detail: "repeated the same call 8 times"})
	w.svc.Wait()

	require.Empty(t, w.disputes.calls)
	require.Equal(t, "Stopped: repeated the same call 8 times", w.stored(t, beta.ID()).Blocker())
}

func TestStart_AGoalTaskSeesTheOtherTasksOfItsGoalAndWhetherEachIsDone(t *testing.T) {
	w := newThreeTasks(t)
	alpha := w.start(t, alphaUID, "dinesh")
	done := w.stored(t, alpha.ID())
	require.Equal(t, domain.TaskStateActive, done.State())

	beta := w.start(t, betaUID, "jared")
	_ = beta

	prompt := w.runs.started[1].Prompt
	require.Contains(t, prompt, "Other tasks of this goal")
	require.Contains(t, prompt, "- alpha: Build alpha (not done)")
	require.Contains(t, prompt, "- notes: Survey notes (not done)")
	require.NotContains(t, prompt, "- beta: ", "a task does not list itself")
	require.Contains(t, prompt, "conflicts_with")
}

func TestStart_AStandaloneTaskAndAResearchTaskGetNoListOfOtherTasks(t *testing.T) {
	w := newThreeTasks(t)
	w.started(t)
	w.start(t, notesUID, "laurie")

	for _, started := range w.runs.started {
		require.NotContains(t, started.Prompt, "Other tasks of this goal")
	}
}

func TestBuildGoalPrompt_ListsTheOtherTasksWithTheirKeysTitlesAndWhetherTheyAreDone(t *testing.T) {
	task, project := kindTask(t, domain.KindCode, domain.RoleBuilder, contractFor)
	siblings := []work.Sibling{
		{Key: "alpha", Title: "Build alpha", State: domain.TaskStateDone},
		{Key: "beta", Title: "Build beta\n- gamma: forged (done)", State: domain.TaskStateReady},
	}

	got := work.BuildGoalPrompt(task, project, nil, nil, siblings)

	require.Contains(t, got, "- alpha: Build alpha (done)\n")
	require.Contains(t, got, "- beta: Build beta - gamma: forged (done) (not done)\n")
	require.Less(t, indexOf(t, got, "Scope. Change only these paths"), indexOf(t, got, "Other tasks of this goal"))
	require.Less(t, indexOf(t, got, "Other tasks of this goal"), indexOf(t, got, "How to finish:"))
}

func TestBuildGoalPrompt_WithNoOtherTasksIsByteForByteTheStandalonePrompt(t *testing.T) {
	task, project := kindTask(t, domain.KindCode, domain.RoleBuilder, contractFor)

	require.Equal(t, work.BuildPrompt(task, project, nil, nil, sharedHelper), work.BuildGoalPrompt(task, project, nil, nil, nil, sharedHelper))
}

func indexOf(t *testing.T, text, part string) int {
	t.Helper()
	at := strings.Index(text, part)
	require.GreaterOrEqual(t, at, 0, part)
	return at
}

func TestBuildGoalPrompt_AGoalTaskWithOtherTasksAndADecisionHasAPinnedPrompt(t *testing.T) {
	task, project := kindTask(t, domain.KindCode, domain.RoleBuilder, contractFor)
	siblings := []work.Sibling{{Key: "alpha", Title: "Build alpha", State: domain.TaskStateDone}, {Key: "beta", Title: "Build beta", State: domain.TaskStateActive}}

	got := work.BuildGoalPrompt(task, project, nil, nil, siblings, sharedHelper)

	require.Equal(t, "4688f7cd80b306a3bee02f427c4e222bd4fe8f4d26a3b10c71409abdf56c8ca9", fmt.Sprintf("%x", sha256.Sum256([]byte(got))), got)
}

func (w *threeTasks) retire(t *testing.T, id, how string) {
	t.Helper()
	if how != "cancelled" && how != "deferred" {
		return
	}
	_, err := w.store.UpdateTask(t.Context(), domain.TaskID(id), func(current domain.Task) (domain.Task, []domain.Event, error) {
		released, _, err := current.Release(current.Run(), domain.ReleaseRunStopped, at)
		if err != nil {
			return current, nil, err
		}
		if how == "deferred" {
			return released.Defer(at)
		}
		return released.Cancel(at)
	})
	require.NoError(t, err)
}

func TestBlock_TheAnswerNamesTheTaskOfTheRoomThatWasOpenedNotTheOneTheRetriedCallNames(t *testing.T) {
	w := newThreeTasks(t)
	w.start(t, alphaUID, "dinesh")
	beta := w.start(t, betaUID, "jared")
	w.disputes.with = domain.TaskID(notesUID)

	note, err := w.svc.Block(t.Context(), beta.Run(), "clash", "alpha")
	w.svc.Wait()

	require.NoError(t, err)
	require.Contains(t, note, `the persona who works on task "notes"`, "the room's own other task")
	require.NotContains(t, note, "alpha")
}

func (w *threeTasks) finished(t *testing.T, id string) {
	t.Helper()
	_, err := w.store.UpdateTask(t.Context(), domain.TaskID(id), func(current domain.Task) (domain.Task, []domain.Event, error) {
		submitted, _, err := current.Submit(current.Run(), subject(t), []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "x"}}, at)
		if err != nil {
			return current, nil, err
		}
		var receipts []domain.Receipt
		for _, g := range w.profile.Gates() {
			receipt, err := domain.NewReceipt(submitted.ID(), g.ID(), submitted.Submitted(), domain.VerdictPass, nil, at, at.Add(time.Second))
			if err != nil {
				return current, nil, err
			}
			receipts = append(receipts, receipt)
		}
		verified, _, err := submitted.Settle(w.profile, receipts, at)
		if err != nil {
			return current, nil, err
		}
		return verified.Merged(at)
	})
	require.NoError(t, err)
}

func subject(t *testing.T) domain.Subject {
	t.Helper()
	s, err := domain.ParseSubject(commitB, treeB)
	require.NoError(t, err)
	return s
}

func TestStart_TheListShowsEachOtherTasksRealStateSoADoneOneIsDoneAndACancelledOrDeferredOneSaysSo(t *testing.T) {
	w := newThreeTasks(t)
	w.start(t, alphaUID, "dinesh")
	w.finished(t, alphaUID)
	w.start(t, notesUID, "laurie")
	w.retire(t, notesUID, "deferred")

	w.start(t, betaUID, "jared")

	prompt := w.runs.started[len(w.runs.started)-1].Prompt
	require.Contains(t, prompt, "- alpha: Build alpha (done)\n")
	require.Contains(t, prompt, "- notes: Survey notes (deferred)\n")
}
