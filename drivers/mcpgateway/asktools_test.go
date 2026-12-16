package mcpgateway_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/room"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

type stubAsker struct {
	mu        sync.Mutex
	runs      []domain.RunID
	asked     []domain.AskInput
	withdrawn []string
	answered  []domain.AskAnswer
	refuse    error
}

func (a *stubAsker) AnswerAs(_ context.Context, run domain.RunID, id string, answer domain.AskAnswer) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if id != "q-1" {
		return "", domain.NotFound("question", domain.AskID(id))
	}
	a.runs = append(a.runs, run)
	a.answered = append(a.answered, answer)
	return "Answered question " + id + ".", nil
}

func (a *stubAsker) Ask(_ context.Context, run domain.RunID, in domain.AskInput) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.refuse != nil {
		return "", a.refuse
	}
	if _, err := domain.ParseAsk(in); err != nil {
		return "", err
	}
	a.runs = append(a.runs, run)
	a.asked = append(a.asked, in)
	return "Asked as question q-1.", nil
}

func (a *stubAsker) Withdraw(_ context.Context, run domain.RunID, id, reason string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.runs = append(a.runs, run)
	a.withdrawn = append(a.withdrawn, id+": "+reason)
	return "Withdrew question " + id + ".", nil
}

func TestAskTools_EveryRunWithFilesMayAskAndOnlyAConversationOrATaskMayProposeAPlan(t *testing.T) {
	box, client, builder := toolboxRig(t)
	box.WithAsks(&stubAsker{})
	_, _, researcher := researchRig(t)
	names := func(access run.GatewayAccess, err error) []string {
		require.NoError(t, err)
		return toolNames(t, client, tokenOf(t, access))
	}
	asks := []string{"owner_ask", "owner_ask_withdraw", "colleague_ask", "colleague_answer"}
	withPlans := []string{"owner_ask", "owner_ask_withdraw", "owner_propose", "colleague_ask", "colleague_answer"}

	require.Subset(t, names(box.Open(t.Context(), "run-build", builder)), withPlans)
	require.Subset(t, names(box.OpenPersona(t.Context(), "run-chat", &stubPersona{})), withPlans)
	for kind, got := range map[string][]string{
		"research":        names(box.OpenResearch(t.Context(), "run-research", researcher)),
		"review":          names(box.OpenReview(t.Context(), "run-review", &stubReviewer{})),
		"research review": names(box.OpenResearchReview(t.Context(), "run-research-review", &stubResearchReviewer{})),
		"planning":        names(box.OpenHost(t.Context(), "run-host", &stubHost{})),
		"room turn":       names(box.OpenRoomTurn(t.Context(), "run-say", room.ToolSay, &stubRoom{}, true)),
	} {
		require.Subset(t, got, asks, kind)
		require.NotContains(t, got, "owner_propose", kind)
	}
	require.Equal(t, []string{"room_say"}, names(box.OpenRoomTurn(t.Context(), "run-confined", room.ToolSay, &stubRoom{}, false)))
	require.Equal(t, []string{"room_moderate"}, names(box.OpenRoomTurn(t.Context(), "run-moderate", room.ToolModerate, &stubRoom{}, false)))
}

func TestAskTools_AQuestionReachesTheEngineAsTheRunOfTheTokenWithEveryFieldTheModelGave(t *testing.T) {
	box, client, builder := toolboxRig(t)
	asker := &stubAsker{}
	box.WithAsks(asker)
	access, err := box.Open(t.Context(), "run-7", builder)
	require.NoError(t, err)

	_, body := call(client, tokenOf(t, access), "owner_ask", `{"questions":[{"header":"Database","question":"Which one?","options":[{"label":"SQLite","description":"One file.","preview":"db.sqlite"},{"label":"Postgres","description":"A server."}],"recommended":["SQLite"]}],"why":"The cache.","blocking":true,"decide_by_minutes":30}`)
	text, isError := resultText(t, body)
	require.False(t, isError, text)
	require.Equal(t, "Asked as question q-1.", text)
	require.Equal(t, []domain.RunID{"run-7"}, asker.runs)
	require.Equal(t, domain.AskInput{
		Kind: domain.AskQuestion, Why: "The cache.", Blocking: true, DecideByMinutes: 30,
		Body: domain.AskBody{Items: []domain.AskItem{{
			Header: "Database", Question: "Which one?", Recommended: []string{"SQLite"},
			Options: []domain.AskOption{{Label: "SQLite", Description: "One file.", Preview: "db.sqlite"}, {Label: "Postgres", Description: "A server."}},
		}}},
	}, asker.asked[0])

	_, body = call(client, tokenOf(t, access), "owner_propose", `{"title":"Cache layer","plan":"1. Add it."}`)
	text, isError = resultText(t, body)
	require.False(t, isError, text)
	require.Equal(t, domain.AskInput{Kind: domain.AskPlan, Body: domain.AskBody{Title: "Cache layer", Plan: "1. Add it."}}, asker.asked[1])

	_, body = call(client, tokenOf(t, access), "owner_ask_withdraw", `{"ask_id":"q-1","reason":"Found it in the docs."}`)
	text, _ = resultText(t, body)
	require.Equal(t, "Withdrew question q-1.", text)
	require.Equal(t, []string{"q-1: Found it in the docs."}, asker.withdrawn)
	require.Equal(t, []domain.RunID{"run-7", "run-7", "run-7"}, asker.runs)
}

func TestAskTools_AColleagueQuestionNamesItsRoleAndAColleaguesAnswerReachesTheEngineAsTheRunOfTheToken(t *testing.T) {
	box, client, builder := toolboxRig(t)
	asker := &stubAsker{}
	box.WithAsks(asker)
	access, err := box.Open(t.Context(), "run-7", builder)
	require.NoError(t, err)

	_, body := call(client, tokenOf(t, access), "colleague_ask", `{"role":"pm","questions":[{"header":"Scope","question":"Is export in scope?","options":[{"label":"Yes","description":"Ship it now."},{"label":"No","description":"Later."}],"recommended":["No"]}],"blocking":true}`)
	text, isError := resultText(t, body)
	require.False(t, isError, text)
	require.Equal(t, domain.AskInput{
		Kind: domain.AskQuestion, Blocking: true, To: domain.RolePM,
		Body: domain.AskBody{Items: []domain.AskItem{{
			Header: "Scope", Question: "Is export in scope?", Recommended: []string{"No"},
			Options: []domain.AskOption{{Label: "Yes", Description: "Ship it now."}, {Label: "No", Description: "Later."}},
		}}},
	}, asker.asked[0])

	_, body = call(client, tokenOf(t, access), "colleague_ask", `{"questions":[{"header":"Scope","question":"Q?","options":[{"label":"A","description":"a"},{"label":"B","description":"b"}],"recommended":["A"]}]}`)
	text, isError = resultText(t, body)
	require.True(t, isError, "a colleague question names a role")
	require.Contains(t, text, "role")
	_, body = call(client, tokenOf(t, access), "colleague_ask", `{"role":"intern","questions":[{"header":"Scope","question":"Q?","options":[{"label":"A","description":"a"},{"label":"B","description":"b"}],"recommended":["A"]}]}`)
	_, isError = resultText(t, body)
	require.True(t, isError)
	require.Len(t, asker.asked, 1)

	_, body = call(client, tokenOf(t, access), "colleague_answer", `{"ask_id":"q-1","answers":[{"picked":["No"]}],"note":"Export is next quarter."}`)
	text, isError = resultText(t, body)
	require.False(t, isError, text)
	require.Equal(t, "Answered question q-1.", text)
	require.Equal(t, []domain.AskAnswer{{Picks: []domain.AskPick{{Picked: []string{"No"}}}, Note: "Export is next quarter."}}, asker.answered)
	require.Equal(t, []domain.RunID{"run-7", "run-7"}, asker.runs)

	_, body = call(client, tokenOf(t, access), "colleague_answer", `{"ask_id":"q-2","answers":[{"other":"Yes"}]}`)
	text, isError = resultText(t, body)
	require.True(t, isError)
	require.Contains(t, text, "not found")
}

func TestAskTools_ARefusedAskIsAToolErrorThatNamesTheProblemAndAnUnknownFieldNeverReachesTheEngine(t *testing.T) {
	box, client, builder := toolboxRig(t)
	asker := &stubAsker{}
	box.WithAsks(asker)
	access, err := box.Open(t.Context(), "run-7", builder)
	require.NoError(t, err)

	_, body := call(client, tokenOf(t, access), "owner_ask", `{"questions":[{"header":"Database","question":"Which one?","options":[{"label":"SQLite","description":"x"},{"label":"Postgres","description":"y"}],"recommended":[]}]}`)
	text, isError := resultText(t, body)
	require.True(t, isError)
	require.Contains(t, text, "Mark the option you recommend in recommended.")

	_, body = call(client, tokenOf(t, access), "owner_ask", `{"questions":[],"persona":"richard"}`)
	text, isError = resultText(t, body)
	require.True(t, isError)
	require.Contains(t, text, "persona")
	require.Empty(t, asker.asked)

	asker.refuse = errors.New("disk on fire")
	_, body = call(client, tokenOf(t, access), "owner_propose", `{"title":"T","plan":"P"}`)
	require.NotNil(t, body["error"])
	require.NotContains(t, body["error"].(map[string]any)["message"], "disk on fire")
}

type stubRequester struct {
	mu   sync.Mutex
	runs []domain.RunID
	got  [][3]string
	err  error
}

func (r *stubRequester) Request(_ context.Context, run domain.RunID, what, why, role string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.err != nil {
		return "", r.err
	}
	r.runs = append(r.runs, run)
	r.got = append(r.got, [3]string{what, why, role})
	return "Asked the host for this.", nil
}

func TestWorkRequestTool_IsIssuedToAConversationAndATaskWithTheRunOfTheTokenAndNoHostRoleInItsSchema(t *testing.T) {
	box, client, builder := toolboxRig(t)
	requester := &stubRequester{}
	box.WithAsks(&stubAsker{}).WithRequests(requester)
	_, _, researcher := researchRig(t)
	names := func(access run.GatewayAccess, err error) []string {
		require.NoError(t, err)
		return toolNames(t, client, tokenOf(t, access))
	}

	require.Contains(t, names(box.OpenPersona(t.Context(), "run-chat", &stubPersona{})), "work_request")
	require.NotContains(t, names(box.OpenResearch(t.Context(), "run-research", researcher)), "work_request")
	require.NotContains(t, names(box.OpenReview(t.Context(), "run-review", &stubReviewer{})), "work_request")
	access, err := box.Open(t.Context(), "run-build", builder)
	require.NoError(t, err)
	require.Contains(t, toolNames(t, client, tokenOf(t, access)), "work_request")

	_, body := call(client, tokenOf(t, access), "work_request", `{"what":"Redo the header","why":"Spacing","role":"ux"}`)
	text, isError := resultText(t, body)
	require.False(t, isError, text)
	require.Equal(t, "Asked the host for this.", text)
	require.Equal(t, []domain.RunID{"run-build"}, requester.runs)
	require.Equal(t, [][3]string{{"Redo the header", "Spacing", "ux"}}, requester.got)

	requester.err = domain.NotFound("host", domain.RoleHost)
	_, body = call(client, tokenOf(t, access), "work_request", `{"what":"x"}`)
	_, isError = resultText(t, body)
	require.True(t, isError)
}

type hostPersona struct{ stubPersona }

func (*hostPersona) MayRequestWork(context.Context) bool { return false }

func TestWorkRequestTool_IsNotIssuedToAPersonaWhoMayNotRequest(t *testing.T) {
	box, client, _ := toolboxRig(t)
	box.WithAsks(&stubAsker{}).WithRequests(&stubRequester{})

	access, err := box.OpenPersona(t.Context(), "run-host-chat", &hostPersona{})

	require.NoError(t, err)
	require.NotContains(t, toolNames(t, client, tokenOf(t, access)), "work_request")
}
