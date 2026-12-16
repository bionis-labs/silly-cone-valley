package domain_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func colleagueQuestion(to domain.Role) domain.AskInput {
	in := cacheQuestion()
	in.To = to
	return in
}

func handedAsk(t *testing.T) domain.Ask {
	t.Helper()
	a := openAsk(t, colleagueQuestion(domain.RolePM))
	handed, events, err := a.HandTo("jared", "run-9", askAt)
	require.NoError(t, err)
	require.Equal(t, []domain.Event{domain.AskDelivered{AskID: askID, RunID: "run-9", Route: domain.AskRouteColleague, Persona: "jared", At: askAt}}, events)
	return handed
}

func colleagueTexts(t *testing.T, place domain.AskPlace) []string {
	t.Helper()
	blocking := colleagueQuestion(domain.RolePM)
	blocking.Blocking = true
	blocking.Body.Items[0].Options[0].Preview = "cache.db\nnext to the binary"
	asked := openAsk(t, blocking)
	handed := handedAsk(t)
	byColleague, _, err := handed.RespondAs("jared", domain.AskAnswer{Picks: []domain.AskPick{{Other: "Postgres: we run it already."}}, Note: "Ask Gilfoyle for the login."}, askAt)
	require.NoError(t, err)
	byOwner, _, err := handed.Respond(domain.AskAnswer{Picks: []domain.AskPick{{Picked: []string{"SQLite"}}}}, askAt)
	require.NoError(t, err)
	dismissed, _, err := handed.Dismiss("Decide yourself.", askAt)
	require.NoError(t, err)
	toHost := openAsk(t, colleagueQuestion(domain.RoleHost))
	return []string{
		"asked a colleague, blocking: " + asked.AskedText(askZone),
		"asked the host: " + toHost.AskedText(askZone),
		"handed to the colleague, blocking:\n" + asked.HandedText("Dinesh", domain.RoleBuilder, place),
		"handed to the colleague, async, from a chat:\n" + handed.HandedText("Dinesh", domain.RoleBuilder, domain.AskPlace{In: domain.AskedInConversation}),
		"answered, to the colleague: " + byColleague.AnsweredText("Dinesh"),
		"answer from the colleague:\n" + byColleague.AnswerText(domain.AskPlace{In: place.In, Title: place.Title, By: "Jared"}, askZone),
		"answer from the owner to a colleague question:\n" + byOwner.AnswerText(place, askZone),
		"colleague question dismissed:\n" + dismissed.AnswerText(place, askZone),
		"colleague question withdrawn: " + mustWithdraw(t, handed).WithdrawnText(),
	}
}

func mustWithdraw(t *testing.T, a domain.Ask) domain.Ask {
	t.Helper()
	withdrawn, _, err := a.Withdraw("run-1", askOrigin, "", askAt)
	require.NoError(t, err)
	return withdrawn
}

func TestColleagueAsk_TakesAQuestionToAKnownRoleAndNeverAPlan(t *testing.T) {
	_, err := domain.ParseAsk(colleagueQuestion("intern"))
	require.ErrorContains(t, err, "role: is not a known role")

	plan := cachePlan()
	plan.To = domain.RolePM
	_, err = domain.ParseAsk(plan)
	require.ErrorContains(t, err, "propose a plan to the owner with owner_propose")

	parsed, err := domain.ParseAsk(colleagueQuestion(domain.RoleUX))
	require.NoError(t, err)
	require.Equal(t, domain.RoleUX, parsed.To)
}

func TestColleagueAsk_IsNeverToTheAskersOwnRoleAndOneOpenPerRole(t *testing.T) {
	in := colleagueQuestion(domain.RolePM)
	require.ErrorContains(t, domain.CheckColleagueAsk(domain.RolePM, askOrigin, in, nil), "you are a PM: ask another role, or the owner with owner_ask")
	require.NoError(t, domain.CheckColleagueAsk(domain.RoleBuilder, askOrigin, in, nil))
	require.NoError(t, domain.CheckColleagueAsk(domain.RolePM, askOrigin, cacheQuestion(), nil), "a question to the owner is not a colleague question")

	open := openAsk(t, colleagueQuestion(domain.RolePM))
	err := domain.CheckColleagueAsk(domain.RoleBuilder, askOrigin, in, []domain.Ask{open})
	require.ErrorIs(t, err, domain.ErrConflict)
	require.ErrorContains(t, err, "Your question "+string(askID)+" to a PM is still open")

	require.NoError(t, domain.CheckColleagueAsk(domain.RoleBuilder, "gilfoyle", in, []domain.Ask{open}), "another asker has a question of their own")
	require.NoError(t, domain.CheckColleagueAsk(domain.RoleBuilder, askOrigin, colleagueQuestion(domain.RoleUX), []domain.Ask{open}), "another role has a question of its own")
	require.NoError(t, domain.CheckColleagueAsk(domain.RoleBuilder, askOrigin, in, []domain.Ask{mustWithdraw(t, open)}), "a closed question frees the role")
	require.NoError(t, domain.CheckColleagueAsk(domain.RoleBuilder, askOrigin, in, []domain.Ask{openAsk(t, cacheQuestion())}), "a question to the owner does not count")
}

func TestColleagueAsk_IsHandedToAnotherPersonaAndAnsweredOnlyByThem(t *testing.T) {
	_, _, err := openAsk(t, cacheQuestion()).HandTo("jared", "run-9", askAt)
	require.ErrorIs(t, err, domain.ErrInvalid, "a question to the owner is never handed")
	_, _, err = openAsk(t, colleagueQuestion(domain.RolePM)).HandTo(askOrigin, "run-9", askAt)
	require.ErrorIs(t, err, domain.ErrInvalid, "never to the asker")

	handed := handedAsk(t)
	again, events, err := handed.HandTo("jared", "run-9", askAt.Add(time.Minute))
	require.NoError(t, err)
	require.Empty(t, events, "the same hand-off again records nothing")
	require.Equal(t, handed, again)

	_, _, err = handed.RespondAs("richard", domain.AskAnswer{Picks: []domain.AskPick{{Picked: []string{"SQLite"}}}}, askAt)
	require.ErrorIs(t, err, domain.ErrNotFound)
	_, _, err = openAsk(t, colleagueQuestion(domain.RolePM)).RespondAs("jared", domain.AskAnswer{Picks: []domain.AskPick{{Picked: []string{"SQLite"}}}}, askAt)
	require.ErrorIs(t, err, domain.ErrNotFound, "not handed yet")

	answered, events, err := handed.RespondAs("jared", domain.AskAnswer{Picks: []domain.AskPick{{Picked: []string{"SQLite"}}}}, askAt)
	require.NoError(t, err)
	require.Equal(t, []domain.Event{domain.AskAnswered{AskID: askID, Answers: []domain.AskPick{{Picked: []string{"SQLite"}}}, By: "jared", At: askAt}}, events)
	require.Equal(t, domain.PersonaID("jared"), answered.AnsweredBy())
	require.True(t, answered.AwaitsDelivery())

	_, _, err = answered.RespondAs("jared", domain.AskAnswer{Picks: []domain.AskPick{{Picked: []string{"SQLite"}}}}, askAt)
	require.ErrorContains(t, err, "Already answered: SQLite.")

	byOwner, _, err := handed.Respond(domain.AskAnswer{Picks: []domain.AskPick{{Picked: []string{"Postgres"}}}}, askAt)
	require.NoError(t, err)
	require.Empty(t, byOwner.AnsweredBy(), "the owner's answer is the owner's")
	_, _, err = byOwner.RespondAs("jared", domain.AskAnswer{Picks: []domain.AskPick{{Picked: []string{"SQLite"}}}}, askAt)
	require.ErrorContains(t, err, "Already answered: Postgres.")

	_, _, err = byOwner.HandTo("richard", "run-10", askAt)
	require.ErrorIs(t, err, domain.ErrConflict, "a closed question is not handed on")
}

func TestColleagueAsk_RestoresAsItWasAndRefusesAHandOffWithoutARole(t *testing.T) {
	answered, _, err := handedAsk(t).RespondAs("jared", domain.AskAnswer{Picks: []domain.AskPick{{Picked: []string{"SQLite"}}}}, askAt)
	require.NoError(t, err)
	restored, err := domain.RestoreAsk(answered.Snapshot())
	require.NoError(t, err)
	require.Equal(t, answered, restored)

	broken := answered.Snapshot()
	broken.To = ""
	_, err = domain.RestoreAsk(broken)
	require.ErrorIs(t, err, domain.ErrInvalid)

	open := handedAsk(t).Snapshot()
	open.AnsweredBy = "jared"
	_, err = domain.RestoreAsk(open)
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestColleagueAsk_AnswersGoIntoARunNeverBackToTheColleague(t *testing.T) {
	answered, _, err := handedAsk(t).RespondAs("jared", domain.AskAnswer{Picks: []domain.AskPick{{Picked: []string{"SQLite"}}}}, askAt)
	require.NoError(t, err)
	_, _, err = answered.Deliver("run-1", domain.AskRouteColleague, askAt)
	require.ErrorIs(t, err, domain.ErrInvalid)
	delivered, events, err := answered.Deliver("run-1", domain.AskRouteRun, askAt)
	require.NoError(t, err)
	require.Len(t, events, 1)
	require.Equal(t, domain.PersonaID("jared"), delivered.HandedTo().Persona, "the hand-off stays on record")
}

func TestAskGuidance_NamesTheColleagueToolsWhenIssued(t *testing.T) {
	guidance := domain.AskGuidance([]string{"mcp__scv__owner_ask", "mcp__scv__colleague_ask", "mcp__scv__colleague_answer"})
	require.Contains(t, guidance, "To ask another role (a PM, a UX designer, the host) the same way, call mcp__scv__colleague_ask with role; answer a question put to you with mcp__scv__colleague_answer.")
}

func TestColleagueAsk_IsTheOwnersNeedOnlyWhileItWaitsForAHire(t *testing.T) {
	needs := domain.NeedsOf(domain.NeedFacts{Asks: []domain.NeedAskFact{
		{ID: "a1", Kind: "question", Persona: "Dinesh", To: "pm", Hire: true, Blocking: true},
		{ID: "a2", Kind: "question", Persona: "Dinesh", To: "ux"},
		{ID: "a3", Kind: "question", Persona: "Dinesh", Blocking: true},
	}})

	require.Equal(t, []domain.Need{
		{Key: "ask:a1", Kind: domain.NeedAsk, Detail: "Dinesh's question for a PM waits for you to hire one.", Href: "#/questions/a1"},
		{Key: "ask:a3", Kind: domain.NeedAsk, Detail: "Dinesh is waiting for your answer.", Href: "#/questions/a3"},
	}, needs)
}
