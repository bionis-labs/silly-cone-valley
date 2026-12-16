package shellnotify

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/enginehttp"
)

func TestClient_TheNeedsReadThatNeverAnswersIsCutAtTheRequestTimeout(t *testing.T) {
	release := make(chan struct{})
	mux := http.NewServeMux()
	mux.HandleFunc("POST /auth/session", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.HandleFunc("GET /api/v1/snapshot/needs", func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	})
	engine := httptest.NewServer(mux)
	t.Cleanup(engine.Close)
	t.Cleanup(func() { close(release) })
	c, err := dial(t.Context(), engine.URL+"/#t=launch-token")
	require.NoError(t, err)
	require.Equal(t, enginehttp.RequestTimeout, c.Timeout, "the needs read waits as long as every shell read")
	c.Timeout = 50 * time.Millisecond
	done := make(chan error, 1)

	go func() {
		_, _, err := c.needs(t.Context())
		done <- err
	}()

	select {
	case err := <-done:
		require.ErrorContains(t, err, "deadline exceeded")
	case <-time.After(10 * time.Second):
		t.Fatal("the read waited past its timeout")
	}
}

func TestNeedsOf_KeepsTheEnginesWordsAndDropsAKindThisShellDoesNotKnow(t *testing.T) {
	var wire needsWire
	require.NoError(t, json.Unmarshal([]byte(`{"as_of_seq":9,"needs":[
		{"key":"goal:g1:plan","kind":"plan","detail":"A plan is ready for you to read.","href":"#/goals/g1"},
		{"key":"future:1","kind":"from_a_newer_engine","detail":"x","href":"#/x"}]}`), &wire))

	got := needsOf(wire)

	require.Equal(t, []domain.Need{{Key: "goal:g1:plan", Kind: domain.NeedPlan, Detail: "A plan is ready for you to read.", Href: "#/goals/g1"}}, got)
	require.EqualValues(t, 9, wire.AsOfSeq)
}

func TestNeedsOf_CleansAndCapsWhatTheEngineSaysSoNoHostileNameReachesANotification(t *testing.T) {
	var wire needsWire
	hostile := "\u202eGil\u200bfoyle\x00 is waiting\x1b[31m " + strings.Repeat("rm -rf / ", 50)
	quoted, err := json.Marshal(hostile)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal([]byte(`{"as_of_seq":1,"needs":[
		{"key":"approval:1","kind":"approval","detail":`+string(quoted)+`,"href":"javascript:alert(1)"},
		{"key":"goal:g:plan","kind":"plan","detail":"A plan is ready for you to read.","href":"#/goals/g"}]}`), &wire))

	got := needsOf(wire)

	require.Len(t, got, 2)
	require.True(t, strings.HasPrefix(got[0].Detail, "Gilfoyle is waiting"), got[0].Detail)
	require.NotContains(t, got[0].Detail, "\u202e")
	require.NotContains(t, got[0].Detail, "\x1b")
	require.LessOrEqual(t, len([]rune(got[0].Detail)), 100)
	require.Equal(t, "#/inbox", got[0].Href, "a link that is not a place in the app is the Inbox")
	require.Equal(t, "#/goals/g", got[1].Href)
}

func TestNeedsOf_CarriesTheApprovalIdOfAPlainCardAndNothingElse(t *testing.T) {
	var wire needsWire
	require.NoError(t, json.Unmarshal([]byte(`{"as_of_seq":1,"needs":[
		{"key":"approval:a1","kind":"approval","detail":"Richard is waiting for your approval.","href":"#/inbox","card":"a1"},
		{"key":"approval:a2","kind":"approval","detail":"Richard is waiting for your approval.","href":"#/inbox"}]}`), &wire))

	got := needsOf(wire)

	require.Equal(t, "a1", got[0].Card)
	require.Empty(t, got[1].Card)
}
