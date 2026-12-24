package asks_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/asks"
)

func toRole(role domain.Role, blocking bool) domain.AskInput {
	in := question(blocking)
	in.To = role
	return in
}

func (w *world) askColleague(t *testing.T, origin domain.AskOrigin, in domain.AskInput) domain.AskID {
	t.Helper()
	w.places.set(origin, true)
	text, err := w.svc.Ask(t.Context(), origin.Run, in)
	require.NoError(t, err)
	_, rest, found := strings.Cut(text, " as question ")
	require.True(t, found, text)
	id, _, _ := strings.Cut(rest, ".")
	return domain.AskID(id)
}

func (w *world) handedTo(t *testing.T, id domain.AskID, persona domain.PersonaID) domain.Ask {
	t.Helper()
	var got domain.Ask
	eventually.Until(t, func() bool {
		a, err := w.store.GetAsk(t.Context(), id)
		require.NoError(t, err)
		got = a
		return a.HandedTo().Persona == persona
	}, 5*time.Second, 5*time.Millisecond, "%s is handed to %s", id, persona)
	return got
}

func (w *world) chat(persona domain.PersonaID) domain.RunID {
	id := domain.RunID("chat-" + persona.String())
	w.places.set(domain.AskOrigin{Persona: persona, Run: id, In: domain.AskedInConversation}, true)
	return id
}

func TestColleagueQuestion_IsHandedToAFreePersonaOfTheRoleWhoseAnswerReachesTheAskingRun(t *testing.T) {
	w := newWorld(t)
	w.runs.setLive("dinesh", "run-1")
	id := w.askColleague(t, taskRun, toRole(domain.RolePM, true))

	handed := w.handedTo(t, id, "jared")
	require.Equal(t, domain.AskHandOff{Persona: "jared", Run: "chat-jared", At: noon}, handed.HandedTo())
	offers := w.runs.handOffs()
	require.Len(t, offers, 1)
	require.Equal(t, "jared", offers[0].run)
	require.Contains(t, offers[0].text, "Question "+id.String()+" for a PM, from Dinesh (a builder), in the task \"Add a cache\".")
	require.Contains(t, offers[0].text, "mcp__scv__colleague_answer, ask_id "+id.String())
	view, err := w.svc.Get(t.Context(), id.String())
	require.NoError(t, err)
	require.Empty(t, view.Waits, "a handed question waits for nobody")

	reply, err := w.svc.AnswerAs(t.Context(), w.chat("jared"), id.String(), postgres)

	require.NoError(t, err)
	require.Equal(t, "Answered question "+id.String()+". Dinesh gets your answer as a message. Go back to what you were doing.", reply)
	w.reads(t, "run-1")
	require.Equal(t, domain.AskDelivery{Run: "run-1", Route: domain.AskRouteRun, At: noon}, w.delivered(t, id))
	inbox := w.runs.inbox()
	require.Len(t, inbox, 1)
	require.True(t, strings.HasPrefix(inbox[0].text, "Answer to question "+id.String()+" (you asked a PM at 15:00 +00:00, in the task \"Add a cache\"), from Jared:"), inbox[0].text)
	answered, err := w.store.GetAsk(t.Context(), id)
	require.NoError(t, err)
	require.Equal(t, domain.PersonaID("jared"), answered.AnsweredBy())
	require.Equal(t, []bool{false}, w.runs.saidByOwner(), "a colleague's answer is not the owner's")
	require.Len(t, w.runs.handOffs(), 1, "a question is handed once")
}

func TestColleagueQuestion_AnAnswerGivenBeforeTheHandOffIsRecordedStillCounts(t *testing.T) {
	w := newWorld(t)
	w.runs.setLive("dinesh", "run-1")
	jared := w.chat("jared")
	answered := make(chan error, 1)
	w.runs.onHand = func(domain.PersonaID) {
		open, err := w.store.Asks(t.Context(), 0)
		if err != nil || len(open.Open) != 1 {
			answered <- fmt.Errorf("%d questions are open: %w", len(open.Open), err)
			return
		}
		replied := make(chan struct{})
		go func() {
			_, err := w.svc.AnswerAs(t.Context(), jared, open.Open[0].ID().String(), postgres)
			answered <- err
			close(replied)
		}()
		select {
		case <-replied:
		case <-time.After(50 * time.Millisecond):
		}
	}

	id := w.askColleague(t, taskRun, toRole(domain.RolePM, true))

	require.NoError(t, <-answered)
	got, err := w.store.GetAsk(t.Context(), id)
	require.NoError(t, err)
	require.Equal(t, domain.PersonaID("jared"), got.AnsweredBy())
}

func TestColleagueQuestion_WaitsForABusyColleagueAndIsHandedWhenTheyAreFree(t *testing.T) {
	w := newWorld(t)
	w.personas.set("jared", false, true)
	id := w.askColleague(t, taskRun, toRole(domain.RolePM, false))

	require.NoError(t, w.svc.Deliver(t.Context()))
	require.Empty(t, w.runs.handOffs())
	view, err := w.svc.Get(t.Context(), id.String())
	require.NoError(t, err)
	require.Equal(t, asks.WaitsForFree, view.Waits)

	w.personas.set("jared", false, false)
	w.emit(t, domain.RunEnded{RunScope: domain.RunScope{RunID: "chat-jared"}, Outcome: domain.OutcomeStopped, At: noon})

	w.handedTo(t, id, "jared")
}

func TestColleagueQuestion_WithNobodyOfTheRoleOnTheFloorWaitsForAHireAndIsHandedToTheHire(t *testing.T) {
	w := newWorld(t)
	w.personas.set("jared", true, false)
	id := w.askColleague(t, taskRun, toRole(domain.RolePM, true))

	require.NoError(t, w.svc.Deliver(t.Context()))
	require.Empty(t, w.runs.handOffs())
	view, err := w.svc.Get(t.Context(), id.String())
	require.NoError(t, err)
	require.Equal(t, asks.WaitsForHire, view.Waits)

	w.personas.set("jared", false, false)
	w.emit(t, domain.PersonaRehired{PersonaID: "jared", At: noon})

	w.handedTo(t, id, "jared")
}

func TestColleagueQuestion_GoesToAnotherOfTheRoleWhenTheOneItWasHandedToIsSentHome(t *testing.T) {
	w := newWorld(t)
	pm := domain.AskOrigin{Persona: "jared", Run: "run-7", In: domain.AskedInTask, Task: "task-7"}
	id := w.askColleague(t, pm, toRole(domain.RoleBuilder, false))
	w.handedTo(t, id, "bighead")

	w.personas.set("bighead", true, false)
	w.emit(t, domain.PersonaDismissed{PersonaID: "bighead", At: noon})

	w.handedTo(t, id, "carla")
	_, err := w.svc.AnswerAs(t.Context(), w.chat("bighead"), id.String(), postgres)
	require.ErrorIs(t, err, domain.ErrNotFound, "only the persona it is handed to answers it")
}

func TestColleagueQuestion_TheOwnersAnswerIsTheOwnersAndTheColleagueIsToldItIsClosed(t *testing.T) {
	w := newWorld(t)
	w.runs.setLive("dinesh", "run-1")
	id := w.askColleague(t, taskRun, toRole(domain.RolePM, false))
	w.handedTo(t, id, "jared")

	_, err := w.svc.Answer(t.Context(), id.String(), postgres)
	require.NoError(t, err)

	_, err = w.svc.AnswerAs(t.Context(), w.chat("jared"), id.String(), postgres)
	require.ErrorIs(t, err, domain.ErrConflict)
	require.ErrorContains(t, err, "Already answered: Postgres.")
	answered, err := w.store.GetAsk(t.Context(), id)
	require.NoError(t, err)
	require.Empty(t, answered.AnsweredBy())
	w.reads(t, "run-1")
	w.delivered(t, id)
	require.Contains(t, w.runs.inbox()[0].text, ", from the owner:")
	require.Equal(t, []bool{true}, w.runs.saidByOwner())
}

func TestColleagueQuestion_IsRefusedForTheAskersOwnRoleAndASecondOpenOneToTheSameRole(t *testing.T) {
	w := newWorld(t)
	w.places.set(taskRun, true)
	_, err := w.svc.Ask(t.Context(), taskRun.Run, toRole(domain.RoleBuilder, false))
	require.ErrorContains(t, err, "you are a builder: ask another role, or the owner with owner_ask")

	first := w.askColleague(t, taskRun, toRole(domain.RolePM, false))
	again, err := w.svc.Ask(t.Context(), taskRun.Run, toRole(domain.RolePM, false))
	require.NoError(t, err)
	require.Contains(t, again, "You already asked this as question "+first.String())

	other := toRole(domain.RolePM, false)
	other.Body.Items[0].Question = "Which one, really?"
	_, err = w.svc.Ask(t.Context(), taskRun.Run, other)
	require.ErrorIs(t, err, domain.ErrConflict)
	require.ErrorContains(t, err, "Your question "+first.String()+" to a PM is still open")

	raised, err := w.svc.Ask(t.Context(), taskRun.Run, toRole(domain.RolePM, true))
	require.NoError(t, err, "the same question asked again to wait replaces the first")
	require.Contains(t, raised, "You chose to wait")
}

func TestRoute_HandsToTheRankedColleagueNotTheFirst(t *testing.T) {
	pmRun := domain.AskOrigin{Persona: "jared", Run: "run-2", In: domain.AskedInTask, Task: "task-2"}
	cases := []struct {
		name   string
		setup  func(w *world)
		picked domain.PersonaID
	}{
		{"the first in the list when nothing separates them", func(w *world) {}, "bighead"},
		{"someone who worked in the ask's project comes first", func(w *world) {
			w.personas.worked["gwart"] = []domain.ProjectID{"proj-1"}
		}, "gwart"},
		{"a worker of another project does not", func(w *world) {
			w.personas.worked["gwart"] = []domain.ProjectID{"proj-2"}
			w.personas.idle["gwart"] = noon
		}, "bighead"},
		{"the one idle longest comes next", func(w *world) {
			for _, id := range []domain.PersonaID{"bighead", "carla", "dinesh", "gabe", "gwart"} {
				w.personas.idle[id] = noon.Add(time.Hour)
			}
			w.personas.idle["gabe"] = noon.Add(-time.Hour)
		}, "gabe"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			w.places.project = "proj-1"
			c.setup(w)
			id := w.askColleague(t, pmRun, toRole(domain.RoleBuilder, true))
			require.Equal(t, c.picked, w.handedTo(t, id, c.picked).HandedTo().Persona)
		})
	}
}

func TestColleagueQuestion_WhenEveryoneIsBusyTheViewNamesWhoAndWhatTheyAreOn(t *testing.T) {
	w := newWorld(t)
	w.personas.set("jared", false, true)
	w.personas.doing["jared"] = "Add the limit\nnow"
	id := w.askColleague(t, taskRun, toRole(domain.RolePM, true))

	view, err := w.svc.Get(t.Context(), id.String())

	require.NoError(t, err)
	require.Equal(t, asks.WaitsForFree, view.Waits)
	require.Equal(t, []asks.Busy{{Name: "Jared", Doing: "Add the limit now", Project: "Portfolio"}}, view.Busy)
}

func TestColleagueQuestion_WithNobodyOfTheRoleThereIsNobodyBusy(t *testing.T) {
	w := newWorld(t)
	w.personas.set("jared", true, false)
	id := w.askColleague(t, taskRun, toRole(domain.RolePM, true))

	view, err := w.svc.Get(t.Context(), id.String())

	require.NoError(t, err)
	require.Equal(t, asks.WaitsForHire, view.Waits)
	require.Empty(t, view.Busy)
}

func TestColleagueQuestion_OnlyAQuestionForTheHostCarriesWhoIsOnWhat(t *testing.T) {
	const board = "===== TEAM MARK BEGIN =====\n- Gwart, builder: free\n===== TEAM MARK END ====="
	for _, c := range []struct {
		role      domain.Role
		persona   domain.PersonaID
		withBoard bool
	}{{domain.RoleHost, "erlich", true}, {domain.RolePM, "jared", false}} {
		w := newWorld(t)
		w.personas.board = board
		id := w.askColleague(t, taskRun, toRole(c.role, true))
		w.handedTo(t, id, c.persona)

		text := w.runs.handOffs()[0].text

		require.Equal(t, c.withBoard, strings.Contains(text, "===== TEAM "+id.String()+" BEGIN ====="), text)
	}
}

func TestColleagueQuestion_AFreeColleagueIsNotListedAsBusyWhileTheQuestionWaitsToBeHanded(t *testing.T) {
	w := newWorld(t)
	w.personas.set("jared", false, false)
	w.places.set(taskRun, true)
	id := w.askColleague(t, taskRun, toRole(domain.RolePM, true))
	w.handedTo(t, id, "jared")
	w.personas.set("jared", false, true)

	view, err := w.svc.Get(t.Context(), id.String())

	require.NoError(t, err)
	require.Empty(t, view.Busy, "a handed question waits for nobody")
}
