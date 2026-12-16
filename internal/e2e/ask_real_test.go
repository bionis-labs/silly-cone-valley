package e2e_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/bridges"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/asks"
)

func realAskBridges(t *testing.T, folder string) *bridges.Bridges {
	t.Helper()
	requireRealCLI(t, "to run against the real claude CLI and your login")
	realHome, err := os.UserHomeDir()
	require.NoError(t, err)
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { removeCliFolders(t, realHome, base) })
	cfg := realConfig(filepath.Join(base, folder), realHome, []string{"HOME=" + realHome, "PATH=" + os.Getenv("PATH"), "USER=" + os.Getenv("USER"), "LOGNAME=" + os.Getenv("LOGNAME")})
	cfg = cfg.WithLoginEnvironment(os.Environ())
	cfg.Models.Host, cfg.Models.Builder, cfg.Models.Reviewer = "haiku", "haiku", "haiku"
	b, err := bridges.New(t.Context(), cfg, testLogger(), bridges.WithStore(memory.NewStore()))
	require.NoError(t, err)
	require.NoError(t, b.Recover(t.Context()))
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	return b
}

func realOpenAsk(t *testing.T, b *bridges.Bridges, persona domain.PersonaID) (asks.View, bool) {
	t.Helper()
	listing, err := b.Asks.List(t.Context())
	require.NoError(t, err)
	for _, group := range listing.Open {
		for _, view := range group {
			if view.Ask.PersonaID() == persona {
				return view, true
			}
		}
	}
	return asks.View{}, false
}

func turnOver(t *testing.T, b *bridges.Bridges, runID string, turns int) bool {
	t.Helper()
	detail, err := b.Run.Detail(t.Context(), runID, 0, 1)
	require.NoError(t, err)
	return detail.Run.Turns >= turns && !detail.Run.TurnRunning
}

func TestRealClaude_AnAnswerSentRightAfterTheToolResultReachesTheRunInsideTheTurnThatAsked(t *testing.T) {
	t.Parallel()
	b := realAskBridges(t, "scv-e2e-real-ask-midturn")
	sent, err := b.Thread.Send(t.Context(), "dinesh", "Call the owner_ask tool once, not blocking, with one question: header \"Fruit\", question \"Which fruit should I name?\", "+
		"options Apple and Kiwi (each with a one-line description), recommended Apple. Then run the Bash command `sleep 20` up to three times, one after another, "+
		"and stop as soon as a message that starts with \"Answer to question\" has reached you. Then reply with only the fruit the owner chose, in lowercase, and use no other tool.")
	require.NoError(t, err)

	var asked asks.View
	eventually.Until(t, func() bool {
		var ok bool
		asked, ok = realOpenAsk(t, b, "dinesh")
		return ok
	}, 3*time.Minute, 200*time.Millisecond, "no question reached the owner; is claude logged in?")
	t.Logf("asked %s, blocking %t, recommended %v", asked.Ask.ID(), asked.Ask.Blocking(), asked.Ask.Body().Items[0].Recommended)
	_, err = b.Asks.Answer(t.Context(), asked.Ask.ID().String(), picked("Kiwi"))
	require.NoError(t, err)

	eventually.Until(t, func() bool { return turnOver(t, b, sent.RunID, 1) }, 4*time.Minute, time.Second, "the turn does not end")
	var delivered asks.View
	eventually.Until(t, func() bool {
		delivered, err = b.Asks.Get(t.Context(), asked.Ask.ID().String())
		require.NoError(t, err)
		return delivered.Ask.Delivered()
	}, 10*time.Second, 100*time.Millisecond, "the run read the answer but it is not recorded as delivered")
	detail, err := b.Run.Detail(t.Context(), sent.RunID, 0, 1)
	require.NoError(t, err)
	reply := lastReplyOf(t, b, sent.RunID)
	t.Logf("delivered %t by %s into %s, the run had %d turns, it replied %q", delivered.Ask.Delivered(), delivered.Ask.Delivery().Route, delivered.Ask.Delivery().Run, detail.Run.Turns, reply)
	require.Equal(t, domain.AskRouteRun, delivered.Ask.Delivery().Route)
	require.Equal(t, sent.RunID, delivered.Ask.Delivery().Run.String())
	require.Contains(t, strings.ToLower(reply), "kiwi", "the run did not go on with the owner's answer")
	require.NotContains(t, strings.ToLower(reply), "apple")
}

func TestRealClaude_ABlockingQuestionAnsweredAfterTheTurnEndedStartsATurnThatGoesOnWithTheOptionTheModelDidNotRecommend(t *testing.T) {
	t.Parallel()
	b := realAskBridges(t, "scv-e2e-real-ask-blocking")
	sent, err := b.Thread.Send(t.Context(), "dinesh", "Call the owner_ask tool once with blocking true and one question: header \"Fruit\", question \"Which fruit should I name?\", "+
		"options Apple and Kiwi (each with a one-line description), recommended Apple. Then end your turn without any other tool. "+
		"When the answer arrives, reply with only the fruit the owner chose, in lowercase, and use no tool.")
	require.NoError(t, err)

	var asked asks.View
	eventually.Until(t, func() bool {
		var ok bool
		asked, ok = realOpenAsk(t, b, "dinesh")
		return ok && turnOver(t, b, sent.RunID, 1)
	}, 3*time.Minute, 500*time.Millisecond, "no blocking question, or the turn did not end; is claude logged in?")
	require.True(t, asked.Ask.Blocking())
	require.Equal(t, []string{"Apple"}, asked.Ask.Body().Items[0].Recommended)
	_, err = b.Asks.Answer(t.Context(), asked.Ask.ID().String(), picked("Kiwi"))
	require.NoError(t, err)

	eventually.Until(t, func() bool { return turnOver(t, b, sent.RunID, 2) }, 4*time.Minute, time.Second, "the answer did not start a turn")
	reply := lastReplyOf(t, b, sent.RunID)
	t.Logf("answered Kiwi against the recommended Apple, the run replied %q", reply)
	require.Contains(t, strings.ToLower(reply), "kiwi")
	require.NotContains(t, strings.ToLower(reply), "apple")
}
