package mcpgateway_test

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/mcpgateway"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
)

var _ goal.Toolbox = (*mcpgateway.Toolbox)(nil)

type stubHost struct {
	mu      sync.Mutex
	runs    []domain.RunID
	plans   []domain.PlanInput
	answers []string
	failure error
}

func (a *stubHost) Reply(_ context.Context, run domain.RunID, answer string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.runs = append(a.runs, run)
	a.answers = append(a.answers, answer)
	return a.failure
}

func (a *stubHost) Propose(_ context.Context, run domain.RunID, in domain.PlanInput) (goal.PlanAck, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.runs = append(a.runs, run)
	a.plans = append(a.plans, in)
	if a.failure != nil {
		return goal.PlanAck{}, a.failure
	}
	return goal.PlanAck{Tasks: len(in.Items)}, nil
}

const onePlan = `{"rationale":"small","items":[{"key":"api","title":"Add the endpoint","objective":"Serve /version","criteria":["GET /version is 200","a test covers it"],` +
	`"constraints":["no new dependency"],"scope":["internal/api/**"],"role":"builder","size":"M","depends_on":[],"review":{"level":"full","reason":"The test plan asks for the whole review."}},` +
	`{"key":"docs","title":"Document it","objective":"README line","criteria":["README mentions /version"],"role":"builder","size":"S","depends_on":["api"],"review":{"level":"none","reason":"A README line."}}]}`

func listedTool(t *testing.T, body map[string]any, name string) map[string]any {
	t.Helper()
	for _, tool := range body["result"].(map[string]any)["tools"].([]any) {
		if tool.(map[string]any)["name"] == name {
			return tool.(map[string]any)
		}
	}
	t.Fatalf("tools/list has no %s", name)
	return nil
}

func hostRig(t *testing.T) (*mcpgateway.Toolbox, rpc, *stubHost) {
	t.Helper()
	box, client, _ := toolboxRig(t)
	return box, client, &stubHost{}
}

func TestHostTools_AHostRunGetsExactlyPlanProposeAndGoalReplyAndNothingElse(t *testing.T) {
	box, client, host := hostRig(t)

	access, err := box.OpenHost(t.Context(), "run-1", host)

	require.NoError(t, err)
	require.Equal(t, []string{"goal_reply", "plan_propose"}, toolNames(t, client, tokenOf(t, access)))
}

func TestHostTools_GoalReplyHandsTheAnswerToTheAgentWithTheRunAndAnswersAccepted(t *testing.T) {
	box, client, host := hostRig(t)
	access, _ := box.OpenHost(t.Context(), "run-1", host)

	_, body := call(client, tokenOf(t, access), "goal_reply", `{"answer":"It lives in **internal/limit**."}`)

	text, isError := resultText(t, body)
	require.False(t, isError, text)
	require.Contains(t, text, "close the goal or ask for a plan")
	require.Equal(t, []domain.RunID{"run-1"}, host.runs)
	require.Equal(t, []string{"It lives in **internal/limit**."}, host.answers)
}

func TestHostTools_AGoalReplyTheGoalRefusesComesBackRejectedWithTheReason(t *testing.T) {
	box, client, host := hostRig(t)
	host.failure = fmt.Errorf("%w: the owner read your answer and asked for a plan, so propose a plan", domain.ErrConflict)
	access, _ := box.OpenHost(t.Context(), "run-1", host)

	_, body := call(client, tokenOf(t, access), "goal_reply", `{"answer":"Again."}`)

	text, isError := resultText(t, body)
	require.True(t, isError)
	require.Contains(t, text, "asked for a plan, so propose a plan")
}

func TestHostTools_ThePlanProposeDescriptionNamesTheReviewLevelsAndWhoMayChangeThem(t *testing.T) {
	box, client, host := hostRig(t)
	access, err := box.OpenHost(t.Context(), "run-1", host)
	require.NoError(t, err)

	_, body := client.post(tokenOf(t, access), `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)

	tool := listedTool(t, body, "plan_propose")
	require.Contains(t, tool["description"], "Each task also has review {level: none, light or full, reason: one line of at most 1000 characters that the owner reads}, which the builder and the engine may raise and the owner may change.")
	require.Contains(t, tool["description"], "A code or document task may have consults [{role, ask}]")
	item := tool["inputSchema"].(map[string]any)["properties"].(map[string]any)["items"].(map[string]any)["items"].(map[string]any)["properties"].(map[string]any)
	consult := item["consults"].(map[string]any)["items"].(map[string]any)["properties"].(map[string]any)
	require.NotContains(t, consult["role"].(map[string]any)["enum"], "reviewer")
	require.NotContains(t, consult["role"].(map[string]any)["enum"], "host")
	require.Contains(t, consult["role"].(map[string]any)["enum"], "ux")
}

func TestHostTools_AHostRunCannotCallWorkOrReviewToolsAndTheirRunsCannotCallPlanPropose(t *testing.T) {
	box, client, host := hostRig(t)
	builder := &stubAgent{commit: "c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0"}
	reviewer := &stubReviewer{}
	hostAccess, err := box.OpenHost(t.Context(), "run-1", host)
	require.NoError(t, err)
	builderAccess, err := box.Open(t.Context(), "run-2", builder)
	require.NoError(t, err)
	reviewAccess, err := box.OpenReview(t.Context(), "run-3", reviewer)
	require.NoError(t, err)

	for _, tool := range []string{"work_submit", "work_block", "work_note", "review_context", "review_diff", "review_verdict"} {
		_, body := call(client, tokenOf(t, hostAccess), tool, `{"text":"x","reason":"x","checklist":[]}`)
		require.Contains(t, body["error"].(map[string]any)["message"], "unknown tool", tool)
	}
	for name, token := range map[string]string{"builder": tokenOf(t, builderAccess), "reviewer": tokenOf(t, reviewAccess)} {
		_, body := call(client, token, "plan_propose", onePlan)
		require.Contains(t, body["error"].(map[string]any)["message"], "unknown tool", name)
	}

	require.Empty(t, host.plans)
	require.Empty(t, builder.submitted)
	require.Empty(t, builder.noted)
	require.Empty(t, builder.blocked)
	require.Empty(t, reviewer.briefs)
	require.Empty(t, reviewer.verdicts)
}

func TestHostTools_ProposePassesTheWholePlanToTheAgentWithTheRunAndAnswersAccepted(t *testing.T) {
	box, client, host := hostRig(t)
	access, _ := box.OpenHost(t.Context(), "run-1", host)

	_, body := call(client, tokenOf(t, access), "plan_propose", onePlan)

	text, isError := resultText(t, body)
	require.False(t, isError, text)
	require.Contains(t, text, `"accepted":{`)
	require.Contains(t, text, `"tasks":2`)
	require.Equal(t, []domain.RunID{"run-1"}, host.runs)
	require.Equal(t, []domain.PlanInput{{
		Rationale: "small",
		Items: []domain.PlanItemInput{
			{
				Key: "api", Role: "builder", Size: "M", DependsOn: []string{},
				Contract: domain.ContractInput{Title: "Add the endpoint", Objective: "Serve /version", Criteria: []string{"GET /version is 200", "a test covers it"}, Constraints: []string{"no new dependency"}, Scope: []string{"internal/api/**"}},
				Review:   domain.ReviewChoiceInput{Level: "full", Reason: "The test plan asks for the whole review."},
			},
			{
				Key: "docs", Role: "builder", Size: "S", DependsOn: []string{"api"},
				Contract: domain.ContractInput{Title: "Document it", Objective: "README line", Criteria: []string{"README mentions /version"}},
				Review:   domain.ReviewChoiceInput{Level: "none", Reason: "A README line."},
			},
		},
	}}, host.plans)
}

func TestHostTools_TheSchemaOffersOnlyTheKindsAndRolesThatWorkAndDoesNotRequireAKind(t *testing.T) {
	box, client, host := hostRig(t)
	access, _ := box.OpenHost(t.Context(), "run-1", host)

	_, body := client.post(tokenOf(t, access), `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)

	schema := listedTool(t, body, "plan_propose")["inputSchema"].(map[string]any)
	item := schema["properties"].(map[string]any)["items"].(map[string]any)["items"].(map[string]any)
	kind := item["properties"].(map[string]any)["kind"].(map[string]any)
	require.Equal(t, []any{"code", "document", "research"}, kind["enum"])
	require.Equal(t, []any{"builder", "qa", "devops", "ux", "architect", "pm", "legal", "growth", "researcher"}, item["properties"].(map[string]any)["role"].(map[string]any)["enum"])
	require.NotContains(t, item["required"], "kind")
}

func TestHostTools_AKindOnAnItemReachesTheAgentAndAMissingKindStaysEmpty(t *testing.T) {
	box, client, host := hostRig(t)
	access, _ := box.OpenHost(t.Context(), "run-1", host)

	_, body := call(client, tokenOf(t, access), "plan_propose",
		`{"items":[{"key":"a","title":"A","objective":"o","criteria":["c"],"kind":"document","role":"builder","size":"S"},{"key":"b","title":"B","objective":"o","criteria":["c"],"role":"builder","size":"S"}]}`)

	text, isError := resultText(t, body)
	require.False(t, isError, text)
	require.Equal(t, "document", host.plans[0].Items[0].Kind)
	require.Empty(t, host.plans[0].Items[1].Kind)
}

func TestHostTools_AnInvalidPlanComesBackRejectedWithEveryProblemSoTheModelCanFixItInTheSameRun(t *testing.T) {
	box, client, host := hostRig(t)
	_, parseErr := domain.ParsePlan(domain.PlanInput{Items: []domain.PlanItemInput{{Key: "a", Role: "builder", Size: "S", Contract: domain.ContractInput{Title: "A"}, Review: domain.ReviewChoiceInput{Level: "full", Reason: "The test plan asks for the whole review."}}}})
	require.Error(t, parseErr)
	host.failure = parseErr
	access, _ := box.OpenHost(t.Context(), "run-1", host)

	_, body := call(client, tokenOf(t, access), "plan_propose", onePlan)

	text, isError := resultText(t, body)
	require.True(t, isError)
	require.Contains(t, text, `"rejected"`)
	require.Contains(t, text, "the plan has")
	require.Contains(t, text, "criteria")
}

func TestHostTools_ArgumentsThatAreNotTheToolShapeAreRejectedAndNeverReachTheAgent(t *testing.T) {
	box, client, host := hostRig(t)
	access, _ := box.OpenHost(t.Context(), "run-1", host)

	for name, args := range map[string]string{
		"an unknown member": `{"items":[],"mood":"happy"}`,
		"a wrong type":      `{"items":"all"}`,
		"criteria as text":  `{"items":[{"key":"a","title":"A","objective":"o","criteria":"one","role":"builder","size":"S"}]}`,
	} {
		_, body := call(client, tokenOf(t, access), "plan_propose", args)

		text, isError := resultText(t, body)
		require.True(t, isError, name)
		require.Contains(t, text, `"rejected"`, name)
	}
	require.Empty(t, host.plans)
}

func TestHostTools_AnAgentFailureThatIsNotAPlanProblemIsNotShownAsARejection(t *testing.T) {
	box, client, host := hostRig(t)
	host.failure = context.DeadlineExceeded
	access, _ := box.OpenHost(t.Context(), "run-1", host)

	_, body := call(client, tokenOf(t, access), "plan_propose", onePlan)

	_, hasError := body["error"]
	require.True(t, hasError)
}

func TestHostTools_ClosingARunRevokesItsToken(t *testing.T) {
	box, client, host := hostRig(t)
	access, _ := box.OpenHost(t.Context(), "run-1", host)
	token := tokenOf(t, access)

	box.Close("run-1")
	status, _ := call(client, token, "plan_propose", onePlan)

	require.Equal(t, 401, status)
}

func TestHostTools_OpeningWithoutAnAgentIsRefused(t *testing.T) {
	box, _, _ := hostRig(t)

	_, err := box.OpenHost(t.Context(), "run-1", nil)

	require.Error(t, err)
}
