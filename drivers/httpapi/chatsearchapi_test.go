package httpapi_test

import (
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/contract"
)

type chatSearchShape struct {
	Results []struct {
		Seq     uint64 `json:"seq"`
		At      string `json:"at"`
		Kind    string `json:"kind"`
		Persona string `json:"persona"`
		Run     string `json:"run"`
		Room    string `json:"room"`
		Role    string `json:"role"`
		Snippet []struct {
			Text  string `json:"text"`
			Match bool   `json:"match"`
		} `json:"snippet"`
	} `json:"results"`
	Next string `json:"next"`
}

func TestChatSearchSnapshot_AnswersWhoSaidWhatWithTheMatchMarked(t *testing.T) {
	h := start(t)
	h.login(t)
	r := contract.SampleRun(t)
	require.NoError(t, h.store.SaveRun(t.Context(), r, r.Said(domain.RoleOwner, "Ship <b>today</b>", time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC))))

	got := decode[chatSearchShape](t, h.do(t, http.MethodGet, "/api/v1/snapshot/chat-search?q=toda&persona=erlich", "", nil))

	require.Len(t, got.Results, 1)
	result := got.Results[0]
	require.Equal(t, []string{"chat", "erlich", r.ID().String(), "", "owner"}, []string{result.Kind, result.Persona, result.Run, result.Room, result.Role})
	require.Equal(t, "2026-12-01T09:00:00Z", result.At)
	require.Positive(t, result.Seq)
	require.Len(t, result.Snippet, 3)
	require.Equal(t, "today", result.Snippet[1].Text)
	require.True(t, result.Snippet[1].Match)
	require.Empty(t, got.Next)
}

func TestChatSearchSnapshot_HostileInputAnswersAndABadFilterIsRefused(t *testing.T) {
	h := start(t)
	h.login(t)

	for _, query := range []string{"", " ", `"`, "*", "NEAR(", "AND", "🙂", "a"} {
		resp := h.do(t, http.MethodGet, "/api/v1/snapshot/chat-search?q="+url.QueryEscape(query), "", nil)
		require.Equal(t, http.StatusOK, resp.StatusCode, query)
		require.Empty(t, decode[chatSearchShape](t, resp).Results, query)
	}
	require.Equal(t, http.StatusBadRequest, h.do(t, http.MethodGet, "/api/v1/snapshot/chat-search?q=a&before=x", "", nil).StatusCode)
	require.Equal(t, http.StatusBadRequest, h.do(t, http.MethodGet, "/api/v1/snapshot/chat-search?q=a&persona=No+One", "", nil).StatusCode)
}

func TestChatSearchSnapshot_FollowingNextReachesEveryMatchOnce(t *testing.T) {
	h := start(t)
	h.login(t)
	r := contract.SampleRun(t)
	var events []domain.Event
	for range 75 {
		events = append(events, r.Said(domain.RoleOwner, "again", time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)))
	}
	require.NoError(t, h.store.SaveRun(t.Context(), r, events...))

	seen := map[uint64]bool{}
	var order []uint64
	for before := ""; ; {
		page := decode[chatSearchShape](t, h.do(t, http.MethodGet, "/api/v1/snapshot/chat-search?q=again&before="+before, "", nil))
		for _, result := range page.Results {
			require.False(t, seen[result.Seq], "seq %d came twice", result.Seq)
			seen[result.Seq] = true
			order = append(order, result.Seq)
		}
		if before = page.Next; before == "" {
			break
		}
	}

	require.Len(t, order, 75)
	for i := 1; i < len(order); i++ {
		require.Equal(t, order[i-1]-1, order[i])
	}
}

func TestChatSearchSnapshot_NeedsTheSession(t *testing.T) {
	h := start(t)

	require.Equal(t, http.StatusUnauthorized, h.do(t, http.MethodGet, "/api/v1/snapshot/chat-search?q=a", "", nil).StatusCode)
}
