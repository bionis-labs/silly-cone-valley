package e2e_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/asks"
)

func TestRealClaude_APMAnswersADevelopersColleagueQuestionAndTheAnswerReachesTheAskingRun(t *testing.T) {
	t.Parallel()
	b := realAskBridges(t, "scv-e2e-real-colleague")
	sent, err := b.Thread.Send(t.Context(), "dinesh", "Call the colleague_ask tool once, not blocking, with role \"pm\" and one question: header \"Launch\", "+
		"question \"Should the first release ship the export button?\", options Yes and No (each with a one-line description), recommended Yes, "+
		"and why \"It decides what I build first.\". Then end your turn without any other tool. "+
		"When a message that starts with \"Answer to question\" reaches you, reply with only the option your colleague picked, in lowercase, and use no tool.")
	require.NoError(t, err)

	var asked asks.View
	eventually.Until(t, func() bool {
		var ok bool
		asked, ok = realOpenAsk(t, b, "dinesh")
		return ok
	}, 3*time.Minute, 200*time.Millisecond, "no colleague question was asked; is claude logged in?")
	require.Equal(t, domain.RolePM, asked.Ask.To())

	var answered asks.View
	eventually.Until(t, func() bool {
		answered, err = b.Asks.Get(t.Context(), asked.Ask.ID().String())
		require.NoError(t, err)
		return answered.Ask.State() == domain.AskStateAnswered && answered.Ask.Delivered()
	}, 6*time.Minute, time.Second, "the PM did not answer with colleague_answer, or the answer was not delivered")
	require.Equal(t, domain.PersonaID("jared"), answered.Ask.HandedTo().Persona)
	require.Equal(t, domain.PersonaID("jared"), answered.Ask.AnsweredBy())
	picks := answered.Ask.Answer().Picks
	t.Logf("Jared answered %+v, delivered by %s into %s", picks, answered.Ask.Delivery().Route, answered.Ask.Delivery().Run)

	eventually.Until(t, func() bool { return turnOver(t, b, sent.RunID, 2) }, 4*time.Minute, time.Second, "the answer did not start a turn of the asking run")
	reply := lastReplyOf(t, b, sent.RunID)
	t.Logf("Dinesh replied %q", reply)
	require.Equal(t, sent.RunID, answered.Ask.Delivery().Run.String())
	require.NotEmpty(t, reply)
}
