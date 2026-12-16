package shellnotify_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
)

const card = "6f1c2f0e-3a55-4d0b-9f0e-0c1f2a3b4c5d"

func plainApproval() string {
	return `{"as_of_seq":7,"needs":[{"key":"approval:` + card + `","kind":"approval","detail":"Richard is waiting for your approval.","href":"#/inbox","card":"` + card + `"}]}`
}

func (e *engine) sent() []sentCommand {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]sentCommand(nil), e.commands...)
}

func (e *engine) refusing(code int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.refuse = code
}

func started(t *testing.T) (*engine, *shell, *clock) {
	e := newEngine(t)
	s, c := start()
	run(t, e, s, c)
	e.settle(t)
	eventually.Until(t, s.wired, 5*time.Second, 5*time.Millisecond)
	return e, s, c
}

func TestWatcher_APlainApprovalIsPostedWithItsCardSoTheNoticeCarriesTheButtons(t *testing.T) {
	e, s, c := started(t)
	c.advance(time.Minute)

	e.set(plainApproval(), "")

	eventually.Until(t, func() bool { return len(s.notices()) == 1 }, 5*time.Second, 5*time.Millisecond)
	got := s.notices()[0]
	require.Equal(t, domain.Notice{Title: "Needs your approval", Body: "Richard is waiting for your approval.", Href: "#/inbox", Keys: []string{"approval:" + card}, Card: card}, got)
	require.Equal(t, []domain.NoticeAction{domain.NoticeApprove, domain.NoticeDeny}, got.Actions())
}

func TestWatcher_ApproveSendsTheAllowOnceTheInboxSendsThroughTheKeptSessionWhileTheWindowIsAway(t *testing.T) {
	e, s, _ := started(t)
	s.focus(false)
	sessions := e.sessionCount()

	s.press(card, domain.NoticeApprove)

	eventually.Until(t, func() bool { return len(e.sent()) == 1 }, 5*time.Second, 5*time.Millisecond)
	got := e.sent()[0]
	require.JSONEq(t, `{"type":"approval.decide","payload":{"approval_id":"`+card+`","decision":"allow","note":""}}`, got.Body)
	require.Equal(t, e.server.URL, got.Origin)
	require.Equal(t, "1", got.Client)
	require.Equal(t, "notice-approve-"+card, got.Key)
	require.Equal(t, sessions, e.sessionCount(), "the kept session is used, no new one is opened")
}

func TestWatcher_DenySendsTheSameDenyTheInboxSends(t *testing.T) {
	e, s, _ := started(t)

	s.press(card, domain.NoticeDeny)

	eventually.Until(t, func() bool { return len(e.sent()) == 1 }, 5*time.Second, 5*time.Millisecond)
	require.JSONEq(t, `{"type":"approval.decide","payload":{"approval_id":"`+card+`","decision":"deny","note":""}}`, e.sent()[0].Body)
	require.Equal(t, "notice-deny-"+card, e.sent()[0].Key)
}

func TestWatcher_AnAnswerTheEngineRefusesIsDroppedOnceWithNothingSentBackAndTheWatcherGoesOn(t *testing.T) {
	for _, code := range []int{http.StatusNotFound, http.StatusConflict, http.StatusAccepted, http.StatusInternalServerError} {
		t.Run(http.StatusText(code), func(t *testing.T) {
			e, s, c := started(t)
			e.refusing(code)

			s.press(card, domain.NoticeApprove)

			eventually.Until(t, func() bool { return len(e.sent()) == 1 }, 5*time.Second, 5*time.Millisecond)
			e.passed(t, 5)
			require.Len(t, e.sent(), 1, "a refusal is never retried")
			require.Empty(t, s.notices(), "and nothing follows it")
			c.advance(time.Minute)
			e.set(goalsWith("proposed", "x"), "")
			eventually.Until(t, func() bool { return len(s.notices()) == 1 }, 5*time.Second, 5*time.Millisecond)
		})
	}
}

func TestWatcher_ASessionTheEngineForgotIsOpenedAgainOnceAndTheAnswerGoesThrough(t *testing.T) {
	e, s, _ := started(t)
	e.revoke()

	s.press(card, domain.NoticeApprove)

	eventually.Until(t, func() bool { return len(e.sent()) == 1 }, 5*time.Second, 5*time.Millisecond)
	require.Greater(t, e.sessionCount(), 1)
}

func TestWatcher_AnIdThatIsNotAnApprovalIdSendsNothing(t *testing.T) {
	e, s, _ := started(t)

	for _, bad := range []string{"", "ap1", "../../x", card + "x"} {
		s.press(bad, domain.NoticeApprove)
	}
	e.passed(t, 3)

	require.Empty(t, e.sent())
}
