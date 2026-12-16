package review_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/review"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

func change(path string, kind domain.ChangeKind, added, gone int) domain.FileChange {
	return domain.FileChange{Path: path, Kind: kind, LinesAdded: added, LinesGone: gone}
}

func (r *rig) whileReviewing(t *testing.T, req review.Request, inside func(agent review.Agent, run domain.RunID)) {
	t.Helper()
	r.runs.script = func(start review.StartRun) {
		inside(start.Agent, start.RunID)
		_, _ = start.Agent.Verdict(context.Background(), start.RunID, approval())
	}
	_, err := r.svc.Review(t.Context(), req)
	require.NoError(t, err)
}

func diffText(files map[string]string, order ...string) string {
	var b strings.Builder
	for _, p := range order {
		fmt.Fprintf(&b, "diff --git a/%s b/%s\n--- a/%s\n+++ b/%s\n%s", p, p, p, p, files[p])
	}
	return b.String()
}

func TestBrief_ForAStandaloneTaskHasTheContractTheBuildersEvidenceTheChangedFilesAndNoSiblings(t *testing.T) {
	r := newRig(t)
	tk := r.standalone(t, 1, "dinesh")
	r.git.changes[tk.Submitted().Commit()] = []domain.FileChange{change("api.go", domain.ChangeModified, 3, 1), change("api_test.go", domain.ChangeAdded, 9, 0)}
	var brief review.Brief

	r.whileReviewing(t, r.request(t, tk, domain.Goal{}), func(agent review.Agent, id domain.RunID) {
		var err error
		brief, err = agent.Brief(context.Background(), id)
		require.NoError(t, err)
	})

	require.Equal(t, "Task 1", brief.Title)
	require.Equal(t, []task.CriterionView{{ID: "a1", Text: "GET /version is 200"}}, brief.Criteria)
	require.Equal(t, []task.ChecklistView{{Criterion: "a1", Met: true, Evidence: "TestVersion"}}, brief.Checklist)
	require.Equal(t, []string{"api/**"}, brief.Scope)
	require.Equal(t, []string{"correctness", "tests", "scope", "conflicts"}, brief.Categories)
	require.Equal(t, tk.Submitted().Commit().String(), brief.Commit)
	require.Equal(t, []task.FileStat{{Path: "api.go", Kind: domain.ChangeModified, Added: 3, Removed: 1}, {Path: "api_test.go", Kind: domain.ChangeAdded, Added: 9}}, brief.Changed)
	require.Empty(t, brief.Goal)
	require.Empty(t, brief.Siblings)
	require.Empty(t, brief.Overlaps)
}

func TestBrief_ForAGoalTaskListsTheOtherTasksWithTheirPathsAndTheFilesTheyShare(t *testing.T) {
	r := newRig(t)
	goal := r.goal(t, goalUID, 1, 2, 3, 4, 5)
	own := r.goalTask(t, goal, 1, "dinesh", "submitted")
	sibling := r.goalTask(t, goal, 2, "bighead", "submitted")
	working := r.goalTask(t, goal, 3, "carla", "active")
	r.goalTask(t, goal, 4, "gabe", "ready")
	cancelled := r.goalTask(t, goal, 5, "gwart", "active")
	_, _, err := cancelled.Release(runUID, domain.ReleaseRunStopped, at)
	require.NoError(t, err)
	r.git.changes[own.Submitted().Commit()] = []domain.FileChange{change("api.go", domain.ChangeModified, 3, 1), change("README.md", domain.ChangeModified, 1, 0), change("only_mine.go", domain.ChangeAdded, 5, 0)}
	r.git.changes[sibling.Submitted().Commit()] = []domain.FileChange{change("api.go", domain.ChangeModified, 2, 2), change("zeta.go", domain.ChangeAdded, 1, 0)}
	r.git.heads[working.ID()] = subject(777)
	r.git.changes[subject(777).Commit()] = []domain.FileChange{change("README.md", domain.ChangeModified, 4, 0)}
	cancelledStored, err := r.store.UpdateTask(t.Context(), cancelled.ID(), func(tk domain.Task) (domain.Task, []domain.Event, error) {
		released, _, err := tk.Release(runUID, domain.ReleaseRunStopped, at)
		if err != nil {
			return tk, nil, err
		}
		return released.Cancel(at)
	})
	require.NoError(t, err)
	r.git.changes[cancelledStored.Submitted().Commit()] = []domain.FileChange{change("only_mine.go", domain.ChangeModified, 1, 0)}
	var brief review.Brief

	r.whileReviewing(t, r.request(t, own, goal), func(agent review.Agent, id domain.RunID) {
		var err error
		brief, err = agent.Brief(context.Background(), id)
		require.NoError(t, err)
	})

	require.Equal(t, "Add a /version endpoint", brief.Goal)
	byTask := map[string]review.Sibling{}
	for _, s := range brief.Siblings {
		byTask[s.Task] = s
	}
	require.Len(t, byTask, 3, "the cancelled task and this one are not listed")
	require.Equal(t, review.Sibling{Task: sibling.ID().String(), Title: "Part 2", State: "verifying", Changed: []string{"api.go", "zeta.go"}}, byTask[sibling.ID().String()])
	require.Equal(t, []string{"README.md"}, byTask[working.ID().String()].Changed, "a task still working is read from its branch")
	require.Equal(t, "ready", byTask[taskID(4).String()].State)
	require.Empty(t, byTask[taskID(4).String()].Changed, "a task that never started has no work yet")
	require.Equal(t, []review.Overlap{
		{Path: "api.go", Tasks: []string{sibling.ID().String()}},
		{Path: "README.md", Tasks: []string{working.ID().String()}},
	}, brief.Overlaps)
}

func TestDiff_PagesTheDiffByLinesAndSaysWhereTheNextPageStartsAndReadsGitOnce(t *testing.T) {
	r := newRig(t)
	tk := r.standalone(t, 1, "dinesh")
	body := strings.Repeat("+line\n", 20)
	r.git.diffs[tk.Submitted().Commit()] = task.Diff{Text: diffText(map[string]string{"api.go": body}, "api.go"), Truncated: true}
	var first, second, last review.DiffPage

	r.whileReviewing(t, r.request(t, tk, domain.Goal{}), func(agent review.Agent, id domain.RunID) {
		var err error
		first, err = agent.Diff(context.Background(), id, review.DiffQuery{Limit: 10})
		require.NoError(t, err)
		second, err = agent.Diff(context.Background(), id, review.DiffQuery{Offset: first.Offset + first.Lines, Limit: 10})
		require.NoError(t, err)
		last, err = agent.Diff(context.Background(), id, review.DiffQuery{Offset: 20, Limit: 10})
		require.NoError(t, err)
	})

	require.Equal(t, 10, first.Lines)
	require.Equal(t, 23, first.Total)
	require.True(t, first.More)
	require.True(t, first.Truncated, "the diff git handed over was cut")
	require.Equal(t, tk.ID().String(), first.Task)
	require.True(t, strings.HasPrefix(first.Text, "diff --git a/api.go b/api.go\n"))
	require.Equal(t, 10, second.Offset)
	require.Equal(t, 10, second.Lines)
	require.True(t, second.More)
	require.Equal(t, 3, last.Lines)
	require.False(t, last.More)
	require.Equal(t, 1, r.git.diffCalls[tk.Submitted().Commit()])
}

func TestDiff_ThePageIsCappedInLinesAndBytes(t *testing.T) {
	r := newRig(t)
	tk := r.standalone(t, 1, "dinesh")
	r.git.diffs[tk.Submitted().Commit()] = task.Diff{Text: strings.Repeat("+"+strings.Repeat("x", 99)+"\n", 2000)}
	var page review.DiffPage

	r.whileReviewing(t, r.request(t, tk, domain.Goal{}), func(agent review.Agent, id domain.RunID) {
		var err error
		page, err = agent.Diff(context.Background(), id, review.DiffQuery{Limit: 100000})
		require.NoError(t, err)
	})

	require.LessOrEqual(t, page.Lines, 240)
	require.LessOrEqual(t, len(page.Text), 24000)
	require.True(t, page.More)
	require.Equal(t, 2000, page.Total)
}

func TestDiff_AskingForMoreLinesThanTheCapGivesTheCapEvenWhenTheLinesAreShort(t *testing.T) {
	r := newRig(t)
	tk := r.standalone(t, 1, "dinesh")
	r.git.diffs[tk.Submitted().Commit()] = task.Diff{Text: strings.Repeat("+x\n", 2000)}
	var page review.DiffPage

	r.whileReviewing(t, r.request(t, tk, domain.Goal{}), func(agent review.Agent, id domain.RunID) {
		var err error
		page, err = agent.Diff(context.Background(), id, review.DiffQuery{Limit: 100000})
		require.NoError(t, err)
	})

	require.Equal(t, 600, page.Lines)
	require.True(t, page.More)
}

func TestDiff_OneVeryLongLineIsCutInsteadOfFillingThePage(t *testing.T) {
	r := newRig(t)
	tk := r.standalone(t, 1, "dinesh")
	r.git.diffs[tk.Submitted().Commit()] = task.Diff{Text: "+" + strings.Repeat("y", 100000) + "\n+short\n"}
	var page review.DiffPage

	r.whileReviewing(t, r.request(t, tk, domain.Goal{}), func(agent review.Agent, id domain.RunID) {
		var err error
		page, err = agent.Diff(context.Background(), id, review.DiffQuery{})
		require.NoError(t, err)
	})

	require.LessOrEqual(t, len(page.Text), 24000)
	require.Contains(t, page.Text, "line cut")
	require.Contains(t, page.Text, "+short", "the lines after it still fit")
}

func TestDiff_APathGivesThatFilesSectionAndAnUnknownPathIsRefused(t *testing.T) {
	r := newRig(t)
	tk := r.standalone(t, 1, "dinesh")
	r.git.diffs[tk.Submitted().Commit()] = task.Diff{Text: diffText(map[string]string{"a.go": "+one\n", "b.go": "+two\n+three\n", "ab.go": "+no\n"}, "a.go", "b.go", "ab.go")}
	var section review.DiffPage
	var unknown error

	r.whileReviewing(t, r.request(t, tk, domain.Goal{}), func(agent review.Agent, id domain.RunID) {
		var err error
		section, err = agent.Diff(context.Background(), id, review.DiffQuery{Path: "b.go"})
		require.NoError(t, err)
		_, unknown = agent.Diff(context.Background(), id, review.DiffQuery{Path: "../etc/passwd"})
	})

	require.Equal(t, "diff --git a/b.go b/b.go\n--- a/b.go\n+++ b/b.go\n+two\n+three\n", section.Text)
	require.Equal(t, "b.go", section.Path)
	require.ErrorIs(t, unknown, domain.ErrInvalid)
}

func TestDiff_ANegativeOffsetOrLimitIsRefused(t *testing.T) {
	r := newRig(t)
	tk := r.standalone(t, 1, "dinesh")
	r.git.diffs[tk.Submitted().Commit()] = task.Diff{Text: "+x\n"}
	var offset, limit error

	r.whileReviewing(t, r.request(t, tk, domain.Goal{}), func(agent review.Agent, id domain.RunID) {
		_, offset = agent.Diff(context.Background(), id, review.DiffQuery{Offset: -1})
		_, limit = agent.Diff(context.Background(), id, review.DiffQuery{Limit: -5})
	})

	require.ErrorIs(t, offset, domain.ErrInvalid)
	require.ErrorIs(t, limit, domain.ErrInvalid)
}

func TestDiff_ASiblingTaskOfTheSameGoalCanBeReadAndNoOtherTaskCan(t *testing.T) {
	r := newRig(t)
	goal := r.goal(t, goalUID, 1, 2)
	own := r.goalTask(t, goal, 1, "dinesh", "submitted")
	sibling := r.goalTask(t, goal, 2, "bighead", "submitted")
	foreign := r.standalone(t, 9, "carla")
	r.git.diffs[own.Submitted().Commit()] = task.Diff{Text: "+mine\n"}
	r.git.diffs[sibling.Submitted().Commit()] = task.Diff{Text: "+theirs\n"}
	r.git.diffs[foreign.Submitted().Commit()] = task.Diff{Text: "+secret\n"}
	var sibPage review.DiffPage
	refused := map[string]error{}

	r.whileReviewing(t, r.request(t, own, goal), func(agent review.Agent, id domain.RunID) {
		var err error
		sibPage, err = agent.Diff(context.Background(), id, review.DiffQuery{Task: sibling.ID().String()})
		require.NoError(t, err)
		for name, target := range map[string]string{"a task outside the goal": foreign.ID().String(), "not an id": "../x", "a missing task": taskID(60).String()} {
			_, refused[name] = agent.Diff(context.Background(), id, review.DiffQuery{Task: target})
		}
	})

	require.Equal(t, "+theirs\n", sibPage.Text)
	require.Equal(t, sibling.ID().String(), sibPage.Task)
	require.ErrorIs(t, refused["a task outside the goal"], domain.ErrInvalid)
	require.ErrorIs(t, refused["not an id"], domain.ErrInvalid)
	require.Error(t, refused["a missing task"])
	require.Equal(t, 0, r.git.diffCalls[foreign.Submitted().Commit()], "the other task's diff was never read")
}

func TestDiff_AStandaloneTaskCannotReadAnyOtherTask(t *testing.T) {
	r := newRig(t)
	tk := r.standalone(t, 1, "dinesh")
	other := r.standalone(t, 2, "carla")
	var refused error

	r.whileReviewing(t, r.request(t, tk, domain.Goal{}), func(agent review.Agent, id domain.RunID) {
		_, refused = agent.Diff(context.Background(), id, review.DiffQuery{Task: other.ID().String()})
	})

	require.ErrorIs(t, refused, domain.ErrInvalid)
	require.Zero(t, r.git.diffCalls[other.Submitted().Commit()])
}

func TestDiff_ASiblingThatNeverStartedHasNoDiffToRead(t *testing.T) {
	r := newRig(t)
	goal := r.goal(t, goalUID, 1, 2)
	own := r.goalTask(t, goal, 1, "dinesh", "submitted")
	idle := r.goalTask(t, goal, 2, "bighead", "ready")
	var err error

	r.whileReviewing(t, r.request(t, own, goal), func(agent review.Agent, id domain.RunID) {
		_, err = agent.Diff(context.Background(), id, review.DiffQuery{Task: idle.ID().String()})
	})

	require.ErrorIs(t, err, domain.ErrConflict)
}

func TestTheReviewToolsOfARunThatIsNotReviewingAreRefused(t *testing.T) {
	r := newRig(t)
	stranger := domain.RunID("00000000-0000-4000-8000-0000000000ff")

	_, briefErr := r.svc.Brief(t.Context(), stranger)
	_, diffErr := r.svc.Diff(t.Context(), stranger, review.DiffQuery{})
	_, verdictErr := r.svc.Verdict(t.Context(), stranger, approval())

	for _, err := range []error{briefErr, diffErr, verdictErr} {
		require.ErrorIs(t, err, domain.ErrNotFound)
	}
}

func TestVerdict_EveryRuleOfTheDomainVerdictAppliesAndTheReasonNamesTheProblem(t *testing.T) {
	r := newRig(t)
	tk := r.standalone(t, 1, "dinesh")
	noScope := approval()
	noScope.Categories = noScope.Categories[:3]
	failing := approval()
	failing.Categories[0].Result = "fail"
	noFindings := domain.VerdictInput{Reasoning: "checked it", Verdict: "changes_requested", Findings: []domain.FindingInput{{Severity: "major", Category: "tests", Text: "no place"}}}
	cases := map[string]struct {
		in   domain.VerdictInput
		want string
	}{
		"a category without a result":    {noScope, "needs a result for conflicts"},
		"an approval with a failing one": {failing, "cannot have a failing result for correctness"},
		"changes with no usable finding": {noFindings, "at least one finding with a path and a line"},
		"an unknown verdict":             {domain.VerdictInput{Reasoning: "checked it", Verdict: "lgtm"}, "approved or changes_requested"},
		"a verdict with no reasoning":    {domain.VerdictInput{Verdict: "approved"}, "reasoning is required"},
	}
	errs := map[string]error{}

	r.whileReviewing(t, r.request(t, tk, domain.Goal{}), func(agent review.Agent, id domain.RunID) {
		for name, c := range cases {
			_, errs[name] = agent.Verdict(context.Background(), id, c.in)
		}
	})

	for name, c := range cases {
		require.ErrorIs(t, errs[name], domain.ErrInvalid, name)
		require.ErrorContains(t, errs[name], c.want, name)
	}
}

func TestVerdict_TheAcknowledgementCountsTheKeptAndTheDroppedFindings(t *testing.T) {
	r := newRig(t)
	tk := r.standalone(t, 1, "dinesh")
	var ack review.VerdictAck
	scripted := make(chan struct{})
	r.runs.script = func(start review.StartRun) {
		defer close(scripted)
		var err error
		ack, err = start.Agent.Verdict(context.Background(), start.RunID, bug())
		require.NoError(t, err)
	}

	_, err := r.svc.Review(t.Context(), r.request(t, tk, domain.Goal{}))

	require.NoError(t, err)
	<-scripted
	require.Equal(t, review.VerdictAck{Verdict: "changes_requested", Findings: 1, Dropped: 1}, ack)
}

func (r *rig) verdictsDuring(t *testing.T, tk domain.Task, ins ...domain.VerdictInput) ([]review.VerdictAck, []error) {
	t.Helper()
	acks := make([]review.VerdictAck, len(ins))
	errs := make([]error, len(ins))
	done := make(chan struct{})
	r.whileReviewing(t, r.request(t, tk, domain.Goal{}), func(agent review.Agent, id domain.RunID) {
		defer close(done)
		for i, in := range ins {
			acks[i], errs[i] = agent.Verdict(context.Background(), id, in)
		}
	})
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the scripted reviewer never finished its verdicts")
	}
	return acks, errs
}

func TestVerdict_EvidenceThatCitesAMissingFileAnUnreachableLineOrAPathOutsideTheCommitRejectsTheApprovalWithTheExactReason(t *testing.T) {
	r := newRig(t)
	r.git.files = map[string]int{"api.go": 10, "api_test.go": 10}
	tk := r.standalone(t, 1, "dinesh")
	cite := func(path string, line int) domain.VerdictInput {
		in := approval()
		in.Categories[1].Evidence = []domain.CitationInput{{Path: path, Line: line, Quote: "x"}}
		return in
	}
	cases := []struct {
		name string
		in   domain.VerdictInput
		want string
	}{
		{"a file that is not there", cite("nope.go", 1), "nope.go"},
		{"a line past the end", cite("api_test.go", 11), "the line 11 is not in api_test.go, which has 10 lines"},
		{"a path that climbs out", cite("../secret", 1), "is not a path inside the commit"},
		{"an absolute path", cite("/etc/passwd", 1), "is not a path inside the commit"},
	}
	ins := make([]domain.VerdictInput, len(cases))
	for i, c := range cases {
		ins[i] = c.in
	}

	_, errs := r.verdictsDuring(t, tk, ins...)

	for i, c := range cases {
		require.ErrorIs(t, errs[i], domain.ErrInvalid, c.name)
		require.ErrorContains(t, errs[i], c.want, c.name)
		require.ErrorContains(t, errs[i], "the evidence for tests", c.name)
	}
}

func TestVerdict_AnApprovalWhoseEvidenceIsReachableIsAcceptedAndTheLineAtTheEndOfTheFileCounts(t *testing.T) {
	r := newRig(t)
	r.git.files = map[string]int{"api.go": 4, "api_test.go": 4}
	tk := r.standalone(t, 1, "dinesh")

	acks, errs := r.verdictsDuring(t, tk, approval())

	require.NoError(t, errs[0])
	require.Equal(t, "approved", acks[0].Verdict)
	require.NotEmpty(t, r.git.counted)
	for _, counted := range r.git.counted {
		require.Contains(t, counted, repoPath+"@"+tk.Submitted().Commit().String()+":", "the lines are counted in the reviewed commit of the repository")
	}
}

func TestVerdict_ACitationIsCheckedAgainstTheReviewedCommitNotAgainstAnyFolder(t *testing.T) {
	r := newRig(t)
	tk := r.standalone(t, 1, "dinesh")
	r.git.files = map[string]int{"api.go": 50, "api_test.go": 50}
	r.git.atCommit = map[domain.GitHash]map[string]int{tk.Submitted().Commit(): {"api.go": 10, "api_test.go": 3}}
	past := approval()
	past.Categories[1].Evidence = []domain.CitationInput{{Path: "api_test.go", Line: 4, Quote: "x"}}
	within := approval()
	within.Categories[1].Evidence = []domain.CitationInput{{Path: "api_test.go", Line: 3, Quote: "x"}}

	_, errs := r.verdictsDuring(t, tk, past, within)

	require.ErrorIs(t, errs[0], domain.ErrInvalid)
	require.ErrorContains(t, errs[0], "the line 4 is not in api_test.go, which has 3 lines")
	require.NoError(t, errs[1])
}

func TestVerdict_AFindingThatCitesAPlaceThatIsNotThereIsDroppedAndCountedWithTheOnesWithoutAPlace(t *testing.T) {
	r := newRig(t)
	r.git.files = map[string]int{"api.go": 10}
	tk := r.standalone(t, 1, "dinesh")
	in := domain.VerdictInput{Reasoning: "checked it", Verdict: "changes_requested", Findings: []domain.FindingInput{
		{Severity: "major", Category: "correctness", Path: "api.go", Line: 7, Text: "off by one", Fix: "use <="},
		{Severity: "major", Category: "correctness", Path: "api.go", Line: 400, Text: "made up line"},
		{Severity: "minor", Category: "tests", Path: "ghost_test.go", Line: 1, Text: "made up file"},
		{Severity: "minor", Category: "tests", Path: "../../etc/passwd", Line: 1, Text: "traversal"},
		{Severity: "minor", Category: "tests", Text: "no place given"},
	}}

	acks, errs := r.verdictsDuring(t, tk, in)

	require.NoError(t, errs[0])
	require.Equal(t, review.VerdictAck{Verdict: "changes_requested", Findings: 1, Dropped: 4}, acks[0])
}

func TestVerdict_ChangesRequestedWhoseEveryFindingCitesAPlaceThatIsNotThereIsRejectedAndTheReasonSaysWhy(t *testing.T) {
	r := newRig(t)
	r.git.files = map[string]int{"api.go": 10}
	tk := r.standalone(t, 1, "dinesh")
	invented := domain.VerdictInput{Reasoning: "checked it", Verdict: "changes_requested", Findings: []domain.FindingInput{
		{Severity: "major", Category: "correctness", Path: "api.go", Line: 400, Text: "made up line"},
	}}
	real := domain.VerdictInput{Reasoning: "checked it", Verdict: "changes_requested", Findings: []domain.FindingInput{
		{Severity: "major", Category: "correctness", Path: "api.go", Line: 3, Text: "real"},
	}}

	acks, errs := r.verdictsDuring(t, tk, invented, real)

	require.ErrorIs(t, errs[0], domain.ErrInvalid)
	require.ErrorContains(t, errs[0], "at least one finding")
	require.ErrorContains(t, errs[0], "1 findings were dropped because the path or line they cite is not in the checkout")
	require.NoError(t, errs[1], "the model can retry in the same run")
	require.Equal(t, 1, acks[1].Findings)
}

func TestVerdict_ThePathsAreLookedUpOncePerFileAndTheQuoteIsNeverChecked(t *testing.T) {
	r := newRig(t)
	tk := r.standalone(t, 1, "dinesh")
	in := approval()
	for i := range in.Categories {
		in.Categories[i].Evidence = []domain.CitationInput{{Path: "api.go", Line: 2, Quote: "a paraphrase that is not in the file"}}
	}

	_, errs := r.verdictsDuring(t, tk, in)

	require.NoError(t, errs[0])
	require.Len(t, r.git.counted, 1)
}
