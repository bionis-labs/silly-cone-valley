package work_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/work"
)

func promptTask(t *testing.T, in domain.ContractInput) (domain.Task, domain.Project) {
	t.Helper()
	r := newRig(t)
	id, _ := domain.ParseTaskID(taskUID)
	contract, err := domain.ParseContract(in)
	require.NoError(t, err)
	created, _ := domain.CreateTask(id, r.project.ID(), contract, at)
	return created, r.project
}

func TestBuildPrompt_StatesTheTaskTheBranchTheCriteriaAndHowToFinish(t *testing.T) {
	task, project := promptTask(t, domain.ContractInput{Title: "Rate limit", Objective: "429 over the limit", Criteria: []string{"one", "two"}, Constraints: []string{"keep it small"}, Scope: []string{"internal/**", "config/*.json"}})

	got := work.BuildPrompt(task, project, nil, nil)

	for _, want := range []string{
		`project "Silly-Cone Valley"`, "scv/" + taskUID, "Task: Rate limit", "Objective: 429 over the limit", "a1. one", "a2. two",
		"- keep it small", "- internal/**", "- config/*.json", "mcp__scv__work_submit", "mcp__scv__work_block", "mcp__scv__work_note", "Do not push",
	} {
		require.Contains(t, got, want)
	}
	require.NotContains(t, got, "attempt")
}

func TestBuildPrompt_NamesTheWorktreeAndHasTheDependencyParagraphAndNeverTheWordClone(t *testing.T) {
	task, project := promptTask(t, domain.ContractInput{Title: "T", Objective: "o", Criteria: []string{"c"}})
	failures := []work.Failure{{Gate: "review", Summary: "x", Review: domain.Review{}}}

	for name, got := range map[string]string{
		"first attempt": work.BuildPrompt(task, project, nil, nil),
		"goal task":     work.BuildGoalPrompt(task, project, failures, nil, nil),
	} {
		for _, want := range []string{"git worktree of the owner's repository", "Dependencies and shared files.", "$SCV_SHARED", "$SCV_BACKUP", "Do not change another task's worktree or the owner's own checkout"} {
			require.Contains(t, got, want, name)
		}
		require.NotContains(t, got, "clone", name)
	}
}

func TestBuildPrompt_WithoutAScopeItSaysSoAndWithoutConstraintsItLeavesThemOut(t *testing.T) {
	task, project := promptTask(t, domain.ContractInput{Title: "T", Objective: "o", Criteria: []string{"c"}})

	got := work.BuildPrompt(task, project, nil, nil)

	require.Contains(t, got, "No scope was set")
	require.NotContains(t, got, "Constraints:")
}

func TestBuildPrompt_ARetryNamesWhatFailedAndStaysWithinTheLimit(t *testing.T) {
	task, project := promptTask(t, domain.ContractInput{Title: "T", Objective: strings.Repeat("o", 3000), Criteria: []string{"c"}})
	huge := strings.Repeat("noise ", 5000)

	got := work.BuildPrompt(task, project, []work.Failure{{Gate: "test", Summary: " --- FAIL: TestLimit \n"}, {Gate: "guard", Summary: huge}}, nil)

	require.True(t, strings.Contains(got, "check test: --- FAIL: TestLimit"))
	require.True(t, strings.Contains(got, "Fix this, commit, and submit again."), "the closing instruction survives a huge failure")
	require.True(t, strings.Contains(got, "mcp__scv__work_submit"), "so do the finishing steps")
	require.LessOrEqual(t, len([]rune(got)), 200000)
	_, err := domain.ParsePrompt(got)
	require.NoError(t, err, "the run service must accept the prompt")
}

func mergeFailedTask(t *testing.T, report string) (domain.Task, domain.Project) {
	t.Helper()
	r := newRig(t)
	goalID, _ := domain.ParseGoalID("9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	id, _ := domain.ParseTaskID(taskUID)
	contract, err := domain.ParseContract(domain.ContractInput{Title: "Rate limit", Objective: "429 over the limit", Criteria: []string{"one"}})
	require.NoError(t, err)
	created, _, err := domain.CreateGoalTask(id, r.project.ID(), goalID, nil, "", domain.KindCode, domain.SizeS, 0, contract, at)
	require.NoError(t, err)
	profile := domain.ProfileFor(domain.KindCode, r.project.Roots(), domain.ReviewChoice{})
	base, _ := domain.ParseGitHash("a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1")
	started, _, err := created.Start("erlich", "11111111-1111-4111-8111-111111111111", domain.NewPin([]domain.RootCommit{{Root: r.project.Home().ID(), Commit: base}}), at)
	require.NoError(t, err)
	subject, _ := domain.ParseSubject("c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3", "d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4")
	submitted, _, err := started.Submit("11111111-1111-4111-8111-111111111111", subject, []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "x"}}, at)
	require.NoError(t, err)
	var receipts []domain.Receipt
	for _, g := range profile.Gates() {
		receipt, err := domain.NewReceipt(id, g.ID(), subject, domain.VerdictPass, nil, at, at)
		require.NoError(t, err)
		receipts = append(receipts, receipt)
	}
	verified, _, err := submitted.Settle(profile, receipts, at)
	require.NoError(t, err)
	tip, _ := domain.ParseGitHash("b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2")
	failed, _, err := verified.MergeFailed(report, tip, at)
	require.NoError(t, err)
	return failed, r.project
}

func TestBuildPrompt_AfterAFailedMergeTheMergeReportIsShownAndTheTaskIsToldToSubmitAgain(t *testing.T) {
	task, project := mergeFailedTask(t, "Conflicting files:\n- src/a.go\nRun `git merge refs/goal/tip`.")

	got := work.BuildPrompt(task, project, nil, nil)

	for _, want := range []string{"attempt 1", "could not take it into the goal's branch", "- src/a.go", "git merge refs/goal/tip", "Fix this, commit, and submit again."} {
		require.Contains(t, got, want)
	}
	require.Less(t, strings.Index(got, "src/a.go"), strings.Index(got, "How to finish:"), "the report comes before the finishing steps")
}

func TestBuildPrompt_ATaskWithNoMergeReportHasNoMergeSection(t *testing.T) {
	task, project := promptTask(t, domain.ContractInput{Title: "T", Objective: "o", Criteria: []string{"c"}})

	require.NotContains(t, work.BuildPrompt(task, project, nil, nil), "merge report")
}

func TestBuildPrompt_AMergeReportAtTheLimitStillLeavesTheFinishingSteps(t *testing.T) {
	task, project := mergeFailedTask(t, strings.Repeat("x", 4000))

	got := work.BuildPrompt(task, project, nil, nil)

	require.Contains(t, got, "mcp__scv__work_submit")
	require.LessOrEqual(t, len([]rune(got)), 200000)
}

func reviewFailure(t *testing.T, findings int, text string) work.Failure {
	t.Helper()
	in := domain.VerdictInput{Verdict: "changes_requested", Categories: []domain.CategoryInput{
		{Category: "correctness", Result: "fail", Evidence: []domain.CitationInput{{Path: "a.go", Line: 1, Quote: "x"}}},
		{Category: "tests", Result: "pass", Evidence: []domain.CitationInput{{Path: "a_test.go", Line: 2, Quote: "y"}}},
	}}
	for i := range findings {
		in.Findings = append(in.Findings, domain.FindingInput{Severity: "blocker", Category: "correctness", Path: "a.go", Line: i + 1, Text: text, Fix: text})
	}
	review, err := domain.ParseVerdict(in, []string{"correctness", "tests"})
	require.NoError(t, err)
	return work.Failure{Gate: "review", Review: review}
}

func TestBuildPrompt_AFailedReviewShowsEveryFindingWithSeverityCategoryPlaceTextAndFix(t *testing.T) {
	task, project := promptTask(t, domain.ContractInput{Title: "T", Objective: "o", Criteria: []string{"c"}})

	got := work.BuildPrompt(task, project, []work.Failure{reviewFailure(t, 2, "the limit is off by one")}, nil)

	for _, want := range []string{
		"check review: the reviewer asked for changes", "Category results: correctness fail, tests pass.",
		"[blocker] correctness, a.go:1: the limit is off by one", "[blocker] correctness, a.go:2: the limit is off by one", "Suggested fix: the limit is off by one",
	} {
		require.Contains(t, got, want)
	}
	require.Less(t, strings.Index(got, "a.go:1"), strings.Index(got, "How to finish:"))
}

func TestBuildPrompt_AConsultThatAskedForChangesIsNamedByItsRole(t *testing.T) {
	task, project := promptTask(t, domain.ContractInput{Title: "T", Objective: "o", Criteria: []string{"c"}})
	failure := reviewFailure(t, 1, "the empty state names no next step")
	failure.Gate, failure.Consult = "consult-ux", domain.RoleUX

	got := work.BuildPrompt(task, project, []work.Failure{failure}, nil)

	require.Contains(t, got, "check consult-ux: the ux consult asked for changes")
	require.NotContains(t, got, "the reviewer asked for changes")
}

func TestBuildPrompt_ManyLongFindingsAreCappedAndTheFinishingStepsSurvive(t *testing.T) {
	task, project := promptTask(t, domain.ContractInput{Title: "T", Objective: strings.Repeat("o", 3000), Criteria: []string{"c"}})

	got := work.BuildPrompt(task, project, []work.Failure{reviewFailure(t, 30, strings.Repeat("long ", 190))}, nil)

	require.Regexp(t, `and \d+ more findings\n`, got)
	require.NotContains(t, got, "a.go:13:")
	require.Contains(t, got, "Fix this, commit, and submit again.")
	require.Contains(t, got, "mcp__scv__work_submit")
	require.LessOrEqual(t, len([]rune(got)), 200000)
	_, err := domain.ParsePrompt(got)
	require.NoError(t, err)
}
