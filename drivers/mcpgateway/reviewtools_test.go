package mcpgateway_test

import (
	"context"
	"encoding/json/v2"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/mcpgateway"
	"github.com/bionis-labs/silly-cone-valley/usecases/review"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

var _ review.Toolbox = (*mcpgateway.Toolbox)(nil)

type stubReviewer struct {
	mu       sync.Mutex
	briefs   []domain.RunID
	diffs    []review.DiffQuery
	verdicts []domain.VerdictInput
	failure  error
	page     review.DiffPage
}

func (a *stubReviewer) Brief(_ context.Context, run domain.RunID) (review.Brief, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.briefs = append(a.briefs, run)
	return review.Brief{
		Task: "t1", Title: "Add /version", Objective: "Serve it", Commit: "abc", Categories: []string{"correctness", "tests"}, Attempt: 2,
		Criteria:  []task.CriterionView{{ID: "a1", Text: "GET /version is 200"}},
		Checklist: []task.ChecklistView{{Criterion: "a1", Met: true, Evidence: "TestVersion"}},
		Changed:   []task.FileStat{{Path: "api.go", Kind: domain.ChangeModified, Added: 3, Removed: 1}},
		Goal:      "ship it",
		Siblings:  []review.Sibling{{Task: "t2", Title: "Docs", State: "active", Changed: []string{"README.md", "api.go"}}},
		Overlaps:  []review.Overlap{{Path: "api.go", Tasks: []string{"t2"}}},
	}, a.failure
}

func (a *stubReviewer) Diff(_ context.Context, _ domain.RunID, q review.DiffQuery) (review.DiffPage, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.diffs = append(a.diffs, q)
	return a.page, a.failure
}

func (a *stubReviewer) Verdict(_ context.Context, _ domain.RunID, in domain.VerdictInput) (review.VerdictAck, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.verdicts = append(a.verdicts, in)
	if a.failure != nil {
		return review.VerdictAck{}, a.failure
	}
	return review.VerdictAck{Verdict: in.Verdict, Findings: len(in.Findings), Dropped: 1}, nil
}

func reviewRig(t *testing.T) (*mcpgateway.Toolbox, rpc, *stubReviewer) {
	t.Helper()
	box, client, _ := toolboxRig(t)
	return box, client, &stubReviewer{}
}

func toolNames(t *testing.T, c rpc, token string) []string {
	t.Helper()
	_, body := c.post(token, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	var names []string
	for _, tool := range body["result"].(map[string]any)["tools"].([]any) {
		names = append(names, tool.(map[string]any)["name"].(string))
	}
	return names
}

const approval = `{"verdict":"approved","reasoning":"I read the diff and checked every category.","categories":[{"category":"correctness","result":"pass","evidence":[{"path":"api.go","line":4,"quote":"return 200"}]}]}`

func TestReviewTools_AReviewRunGetsExactlyTheThreeReviewToolsAndNoBuilderTool(t *testing.T) {
	box, client, reviewer := reviewRig(t)

	access, err := box.OpenReview(t.Context(), "run-1", reviewer)

	require.NoError(t, err)
	require.Equal(t, []string{"review_context", "review_diff", "review_verdict"}, toolNames(t, client, tokenOf(t, access)))
}

func TestReviewTools_ABuilderRunCannotCallReviewToolsAndAReviewRunCannotCallBuilderTools(t *testing.T) {
	box, client, reviewer := reviewRig(t)
	builder := &stubAgent{commit: "c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0"}
	builderAccess, err := box.Open(t.Context(), "run-1", builder)
	require.NoError(t, err)
	reviewAccess, err := box.OpenReview(t.Context(), "run-2", reviewer)
	require.NoError(t, err)

	for _, tool := range []string{"review_context", "review_diff", "review_verdict"} {
		_, body := call(client, tokenOf(t, builderAccess), tool, `{}`)
		require.Contains(t, body["error"].(map[string]any)["message"], "unknown tool", tool)
	}
	for _, tool := range []string{"work_submit", "work_block", "work_note"} {
		_, body := call(client, tokenOf(t, reviewAccess), tool, `{"text":"x","reason":"x","checklist":[]}`)
		require.Contains(t, body["error"].(map[string]any)["message"], "unknown tool", tool)
	}

	require.Empty(t, reviewer.briefs)
	require.Empty(t, reviewer.verdicts)
	require.Empty(t, builder.submitted)
	require.Empty(t, builder.noted)
	require.Empty(t, builder.blocked)
}

func TestReviewTools_ContextReturnsTheContractTheBuildersEvidenceTheSiblingsAndTheSharedFiles(t *testing.T) {
	box, client, reviewer := reviewRig(t)
	access, _ := box.OpenReview(t.Context(), "run-1", reviewer)

	_, body := call(client, tokenOf(t, access), "review_context", `{}`)

	text, isError := resultText(t, body)
	require.False(t, isError)
	var got map[string]any
	require.NoError(t, json.Unmarshal([]byte(text), &got))
	require.Equal(t, "Add /version", got["title"])
	require.Equal(t, []any{"correctness", "tests"}, got["categories"])
	criterion := got["acceptance_criteria"].([]any)[0].(map[string]any)
	require.Equal(t, "TestVersion", criterion["builder_evidence"])
	require.Equal(t, true, criterion["builder_says_met"])
	require.Equal(t, "api.go", got["changed_files"].([]any)[0].(map[string]any)["path"])
	require.Equal(t, "t2", got["other_tasks_of_the_goal"].([]any)[0].(map[string]any)["task"])
	shared := got["shared_files"].([]any)[0].(map[string]any)
	require.Equal(t, "api.go", shared["path"])
	require.Equal(t, []domain.RunID{"run-1"}, reviewer.briefs)
}

func TestReviewTools_DiffPassesThePageQueryAndTellsWhereTheNextPageStarts(t *testing.T) {
	box, client, reviewer := reviewRig(t)
	reviewer.page = review.DiffPage{Task: "t1", Path: "api.go", Text: "+x\n", Offset: 10, Lines: 5, Total: 40, More: true}
	access, _ := box.OpenReview(t.Context(), "run-1", reviewer)

	_, body := call(client, tokenOf(t, access), "review_diff", `{"path":"api.go","offset":10,"limit":5,"task":"t2"}`)

	text, isError := resultText(t, body)
	require.False(t, isError)
	var got map[string]any
	require.NoError(t, json.Unmarshal([]byte(text), &got))
	require.EqualValues(t, 15, got["next_offset"])
	require.Equal(t, true, got["more"])
	require.Equal(t, "+x\n", got["diff"])
	require.Equal(t, []review.DiffQuery{{Task: "t2", Path: "api.go", Offset: 10, Limit: 5}}, reviewer.diffs)
}

func TestReviewTools_ARefusedDiffIsAToolErrorWithItsReason(t *testing.T) {
	box, client, reviewer := reviewRig(t)
	reviewer.failure = &domain.ValidationError{Field: "task", Reason: "is not a task of this goal"}
	access, _ := box.OpenReview(t.Context(), "run-1", reviewer)

	_, body := call(client, tokenOf(t, access), "review_diff", `{"task":"someone-else"}`)

	text, isError := resultText(t, body)
	require.True(t, isError)
	require.Contains(t, text, "is not a task of this goal")
}

func TestReviewTools_VerdictPassesTheWholeVerdictToTheAgentAndAnswersWithTheReceiptInfo(t *testing.T) {
	box, client, reviewer := reviewRig(t)
	access, _ := box.OpenReview(t.Context(), "run-1", reviewer)
	args := `{"verdict":"changes_requested","reasoning":"I read the diff and checked every category.","categories":[{"category":"tests","result":"fail","evidence":[{"path":"a_test.go","line":9,"quote":"t.Skip()"}]}],` +
		`"findings":[{"severity":"major","category":"tests","path":"a_test.go","line":9,"text":"skipped","fix":"remove the skip"},{"severity":"minor","category":"tests","text":"no place"}]}`

	_, body := call(client, tokenOf(t, access), "review_verdict", args)

	text, isError := resultText(t, body)
	require.False(t, isError, text)
	require.Contains(t, text, `"verdict":"changes_requested"`)
	require.Contains(t, text, `"findings_kept":2`)
	require.Equal(t, []domain.VerdictInput{{
		Verdict:    "changes_requested",
		Reasoning:  "I read the diff and checked every category.",
		Categories: []domain.CategoryInput{{Category: "tests", Result: "fail", Evidence: []domain.CitationInput{{Path: "a_test.go", Line: 9, Quote: "t.Skip()"}}}},
		Findings: []domain.FindingInput{
			{Severity: "major", Category: "tests", Path: "a_test.go", Line: 9, Text: "skipped", Fix: "remove the skip"},
			{Severity: "minor", Category: "tests", Text: "no place"},
		},
	}}, reviewer.verdicts)
}

func TestReviewTools_ARejectedVerdictComesBackAsRejectedWithTheReasonSoTheModelCanTryAgain(t *testing.T) {
	box, client, reviewer := reviewRig(t)
	reviewer.failure = &domain.ValidationError{Field: "categories", Reason: "an approval needs evidence for tests"}
	access, _ := box.OpenReview(t.Context(), "run-1", reviewer)

	_, body := call(client, tokenOf(t, access), "review_verdict", approval)

	text, isError := resultText(t, body)
	require.True(t, isError)
	var got struct {
		Rejected struct {
			Reason string `json:"reason"`
		} `json:"rejected"`
	}
	require.NoError(t, json.Unmarshal([]byte(text), &got))
	require.Contains(t, got.Rejected.Reason, "an approval needs evidence for tests")
}

func TestReviewTools_AVerdictThatIsNotValidJSONForTheToolIsRejectedAndNeverReachesTheAgent(t *testing.T) {
	box, client, reviewer := reviewRig(t)
	access, _ := box.OpenReview(t.Context(), "run-1", reviewer)

	for name, args := range map[string]string{
		"an unknown member": `{"verdict":"approved","reasoning":"I read the diff and checked every category.","categories":[],"mood":"happy"}`,
		"a wrong type":      `{"verdict":"approved","reasoning":"I read the diff and checked every category.","categories":"all"}`,
		"a line as text":    `{"verdict":"approved","reasoning":"I read the diff and checked every category.","categories":[{"category":"tests","result":"pass","evidence":[{"path":"a","line":"4","quote":"x"}]}]}`,
	} {
		_, body := call(client, tokenOf(t, access), "review_verdict", args)

		text, isError := resultText(t, body)
		require.True(t, isError, name)
		require.Contains(t, text, `"rejected"`, name)
	}
	require.Empty(t, reviewer.verdicts)
}

func TestReviewTools_ClosingARunRevokesItsReviewToolsToo(t *testing.T) {
	box, client, reviewer := reviewRig(t)
	access, _ := box.OpenReview(t.Context(), "run-1", reviewer)
	token := tokenOf(t, access)

	box.Close("run-1")
	status, _ := call(client, token, "review_context", `{}`)

	require.Equal(t, 401, status)
}

func TestReviewTools_ARunThatOpensAgainLosesItsOldToken(t *testing.T) {
	box, client, reviewer := reviewRig(t)
	first, _ := box.OpenReview(t.Context(), "run-1", reviewer)
	second, _ := box.OpenReview(t.Context(), "run-1", reviewer)

	oldStatus, _ := call(client, tokenOf(t, first), "review_context", `{}`)
	newStatus, _ := call(client, tokenOf(t, second), "review_context", `{}`)

	require.Equal(t, 401, oldStatus)
	require.Equal(t, 200, newStatus)
}

func TestReviewTools_OpeningWithoutAnAgentIsRefused(t *testing.T) {
	box, _, _ := reviewRig(t)

	_, err := box.OpenReview(t.Context(), "run-1", nil)

	require.Error(t, err)
}
