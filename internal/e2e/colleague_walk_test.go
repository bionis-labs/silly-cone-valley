package e2e_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/asks"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
	"github.com/bionis-labs/silly-cone-valley/usecases/thread"
)

const colleagueArguments = `{"questions":[{"header":"Cache store","question":"Which store should the cache use?%s","options":[{"label":"SQLite","description":"One file next to the app."},{"label":"Postgres","description":"The database we already run."}],"recommended":["SQLite"]}],"why":"It decides where the cache lives.","blocking":false,"role":%q}`

func colleagueCall(role, extra string) string {
	return "fake:mcponce colleague_ask " + fmt.Sprintf(colleagueArguments, extra, role)
}

func (f *floor) askColleague(t *testing.T, role, extra string) (string, asks.View) {
	t.Helper()
	f.b.Schedule.Kick()
	first := f.awaitLive(t, "x")
	require.NoError(t, f.b.Run.Send(t.Context(), first.Run, colleagueCall(role, extra)))
	asked := f.awaitOpenAskIn(t, domain.AskedInTask)
	require.Equal(t, domain.Role(role), asked.Ask.To())
	require.Equal(t, domain.PersonaID(first.Persona), asked.Ask.Origin().Persona)
	return first.Run, asked
}

func (f *floor) awaitAnswerIn(t *testing.T, run string, id domain.AskID) string {
	t.Helper()
	prefix := "Answer to question " + id.String()
	eventually.Until(t, func() bool {
		texts, _ := f.runTexts(t, run)
		return messagesStarting(texts, prefix) > 0
	}, time.Minute, 20*time.Millisecond, "the answer reaches the asking run")
	texts, _ := f.runTexts(t, run)
	require.Equal(t, 1, messagesStarting(texts, prefix), "the answer is sent once")
	i := slices.IndexFunc(texts, func(s string) bool { return strings.HasPrefix(s, prefix) })
	return texts[i]
}

func (f *floor) awaitHanded(t *testing.T, id domain.AskID) domain.AskHandOff {
	t.Helper()
	var view asks.View
	eventually.Until(t, func() bool {
		var err error
		view, err = f.b.Asks.Get(t.Context(), id.String())
		require.NoError(t, err)
		return view.Ask.HandedTo().Handed()
	}, time.Minute, 20*time.Millisecond, "the question is handed to a colleague")
	return view.Ask.HandedTo()
}

func askCardsOf(t *testing.T, threads *thread.Service, persona string) []thread.AskCard {
	t.Helper()
	view, err := threads.Thread(t.Context(), persona)
	require.NoError(t, err)
	var cards []thread.AskCard
	for _, item := range view.Items {
		if item.Ask != nil {
			cards = append(cards, *item.Ask)
		}
	}
	return cards
}

func TestColleagueWalk_ABuilderAsksThePMThePMAnswersAndTheAnswerReachesTheBuildersLiveRun(t *testing.T) {
	t.Parallel()
	f := newFloor(t, []floorTask{{key: "x"}})
	run, asked := f.askColleague(t, "pm", "")
	id := asked.Ask.ID()

	delivered := f.awaitDelivered(t, id)
	require.Equal(t, domain.AskRouteRun, delivered.Ask.Delivery().Route)
	require.Equal(t, run, delivered.Ask.Delivery().Run.String())
	require.Equal(t, domain.PersonaID("jared"), delivered.Ask.AnsweredBy())
	require.Equal(t, []string{"SQLite"}, delivered.Ask.Answer().Picks[0].Picked)
	handed := delivered.Ask.HandedTo()
	require.Equal(t, domain.PersonaID("jared"), handed.Persona)

	answer := f.awaitAnswerIn(t, run, id)
	require.Contains(t, answer, ", from Jared:")
	require.Contains(t, answer, "SQLite")
	texts, _ := f.runTexts(t, handed.Run.String())
	require.True(t, hasText(texts, "Question "+id.String()+" for a PM, from "), "the PM reads the question as a message")
	require.True(t, hasText(texts, "Answered question "+id.String()+"."), "the PM's answer is recorded")

	cards := askCardsOf(t, f.b.Thread, "jared")
	require.Len(t, cards, 1, "the PM's conversation carries the question as a card")
	require.Equal(t, id.String(), cards[0].Ask)
	require.Equal(t, "pm", cards[0].To)
	require.Equal(t, asked.Ask.Origin().Persona.String(), cards[0].From)

	require.Equal(t, 1, f.get(t, "x").Attempts, "a colleague question spends no attempt")
	require.Equal(t, 1, f.eventsNamed(t, "task.created"), "answering is a turn of the PM's conversation, not a task")
}

func TestColleagueWalk_WithNoPMOnTheFloorTheQuestionIsTheOwnersNeedUntilOneIsHired(t *testing.T) {
	t.Parallel()
	f := newFloor(t, []floorTask{{key: "x"}})
	a := serveAPI(t, f.taskWorld)
	_, err := f.b.Roster.SendHome(t.Context(), roster.SendHomeInput{PersonaID: "jared"})
	require.NoError(t, err)

	run, asked := f.askColleague(t, "pm", "")
	id := asked.Ask.ID()
	eventually.Until(t, func() bool {
		view, err := f.b.Asks.Get(t.Context(), id.String())
		require.NoError(t, err)
		return view.Waits == asks.WaitsForHire
	}, time.Minute, 20*time.Millisecond, "the question waits for a hire")
	var needs struct {
		Needs []need `json:"needs"`
	}
	a.get("/api/v1/snapshot/needs", &needs)
	i := slices.IndexFunc(needs.Needs, func(n need) bool { return n.Key == "ask:"+id.String() })
	require.GreaterOrEqual(t, i, 0, "the question is the owner's need: %+v", needs.Needs)
	require.Equal(t, "ask", needs.Needs[i].Kind)
	require.Contains(t, needs.Needs[i].Detail, "'s question for a PM waits for you to hire one.")
	require.Equal(t, "#/questions/"+id.String(), needs.Needs[i].Href)

	_, err = f.b.Roster.Hire(t.Context(), roster.HireInput{PersonaID: "jared"})
	require.NoError(t, err)

	require.Equal(t, domain.PersonaID("jared"), f.awaitHanded(t, id).Persona)
	delivered := f.awaitDelivered(t, id)
	require.Equal(t, run, delivered.Ask.Delivery().Run.String())
	require.Contains(t, f.awaitAnswerIn(t, run, id), ", from Jared:")
	a.get("/api/v1/snapshot/needs", &needs)
	for _, n := range needs.Needs {
		require.NotEqual(t, "ask:"+id.String(), n.Key, "an answered question is no longer a need")
	}
}

func TestColleagueWalk_AQuestionToTheHostIsACardInTheHostsChatAndTheOwnersAnswerReachesTheAsker(t *testing.T) {
	t.Parallel()
	f := newFloor(t, []floorTask{{key: "x"}})
	run, asked := f.askColleague(t, "host", " [leave to the owner]")
	id := asked.Ask.ID()

	handed := f.awaitHanded(t, id)
	require.Equal(t, domain.PersonaID("erlich"), handed.Persona, "the host is asked like any colleague")
	cards := askCardsOf(t, f.b.Thread, "erlich")
	require.Len(t, cards, 1, "the question is a card in the host's chat, which is the owner's")
	require.Equal(t, "host", cards[0].To)
	require.Equal(t, "open", cards[0].State)

	_, err := f.b.Asks.Answer(t.Context(), id.String(), picked("Postgres"))
	require.NoError(t, err)

	delivered := f.awaitDelivered(t, id)
	require.Equal(t, run, delivered.Ask.Delivery().Run.String())
	require.Empty(t, delivered.Ask.AnsweredBy(), "the owner answered")
	answer := f.awaitAnswerIn(t, run, id)
	require.Contains(t, answer, "you asked the host")
	require.Contains(t, answer, ", from the owner:")
	require.Contains(t, answer, "Postgres")
	require.Equal(t, "answered", askCardsOf(t, f.b.Thread, "erlich")[0].State)
}
