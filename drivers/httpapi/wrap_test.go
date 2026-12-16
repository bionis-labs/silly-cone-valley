package httpapi_test

import (
	"encoding/json/v2"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type wrapShape struct {
	Week     string `json:"week"`
	Start    string `json:"start"`
	End      string `json:"end"`
	Previous string `json:"previous"`
	Next     string `json:"next"`
	Current  bool   `json:"current"`
	Partial  bool   `json:"partial"`
	Verified int    `json:"verified"`
	Days     []struct {
		Date     string `json:"date"`
		Verified int    `json:"verified"`
		Starts   int    `json:"starts"`
	} `json:"days"`
	Shipments []struct {
		Goal      string `json:"goal"`
		Published bool   `json:"published"`
	} `json:"shipments"`
	Busiest struct {
		Count    int      `json:"count"`
		Personas []string `json:"personas"`
	} `json:"busiest"`
	Rooms     []map[string]any `json:"rooms"`
	Longest   *map[string]any  `json:"longest"`
	Decisions []map[string]any `json:"decisions"`
}

const (
	wrapTask = "11111111-1111-4111-8111-111111111111"
	wrapGoal = "33333333-3333-4333-8333-333333333333"
)

func TestWrapSnapshot_DefaultsToTheWeekThatJustEndedAndSaysWhatTheEventLogHolds(t *testing.T) {
	h := start(t)
	h.login(t)
	at := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	require.NoError(t, h.store.Seed(t.Context(), nil,
		domain.TaskStarted{TaskScope: domain.TaskScope{TaskID: wrapTask}, PersonaID: "dinesh", At: at},
		domain.TaskVerified{TaskScope: domain.TaskScope{TaskID: wrapTask}, At: at.Add(time.Hour)},
		domain.GoalShipped{GoalScope: domain.GoalScope{GoalID: wrapGoal}, At: at.Add(2 * time.Hour)},
	))

	resp := h.do(t, http.MethodGet, "/api/v1/snapshot/wrap", "", nil)

	require.Equal(t, http.StatusOK, resp.StatusCode)
	got := decode[wrapShape](t, resp)
	require.Equal(t, "2026-W50", got.Week)
	require.Equal(t, "2026-12-07", got.Start)
	require.Equal(t, "2026-12-13", got.End)
	require.Equal(t, "2026-W49", got.Previous)
	require.Equal(t, "2026-W51", got.Next)
	require.False(t, got.Current)
	require.Equal(t, 1, got.Verified)
	require.Len(t, got.Days, 7)
	require.Equal(t, "2026-12-09", got.Days[2].Date)
	require.Equal(t, 1, got.Days[2].Verified)
	require.Len(t, got.Shipments, 1)
	require.Equal(t, wrapGoal, got.Shipments[0].Goal)
	require.Equal(t, 1, got.Busiest.Count)
	require.Equal(t, []string{"dinesh"}, got.Busiest.Personas)
	require.NotNil(t, got.Rooms)
	require.NotNil(t, got.Decisions)
	require.Nil(t, got.Longest)
}

func TestWrapSnapshot_TheCurrentWeekSoFarHasNoNextWeek(t *testing.T) {
	h := start(t)
	h.login(t)

	got := decode[wrapShape](t, h.do(t, http.MethodGet, "/api/v1/snapshot/wrap?week=2026-12-14", "", nil))

	require.Equal(t, "2026-W51", got.Week)
	require.True(t, got.Current)
	require.Empty(t, got.Next)
}

func TestWrapSnapshot_RefusesAFutureWeekAndNonsenseAndNeedsTheOwnersSession(t *testing.T) {
	h := start(t)
	require.Equal(t, http.StatusUnauthorized, h.do(t, http.MethodGet, "/api/v1/snapshot/wrap", "", nil).StatusCode)
	h.login(t)

	for _, week := range []string{"2026-W52", "2027-01-20", "soon", "2026-W54"} {
		require.Equalf(t, http.StatusBadRequest, h.do(t, http.MethodGet, "/api/v1/snapshot/wrap?week="+week, "", nil).StatusCode, week)
	}
}

func TestWrapSnapshot_TheWireMatchesThePinnedSampleTheClientReads(t *testing.T) {
	h := start(t)
	h.login(t)
	day := func(d, hour int) time.Time { return time.Date(2026, 12, d, hour, 0, 0, 0, time.UTC) }
	room := domain.RoomScope{RoomID: "55555555-5555-4555-8555-555555555555"}
	require.NoError(t, h.store.Seed(t.Context(), nil,
		domain.TaskStarted{TaskScope: domain.TaskScope{TaskID: wrapTask}, PersonaID: "dinesh", At: day(7, 15)},
		domain.TaskStarted{TaskScope: domain.TaskScope{TaskID: wrapTask}, PersonaID: "dinesh", At: day(9, 15)},
		domain.TaskStarted{TaskScope: domain.TaskScope{TaskID: wrapTask}, PersonaID: "gilfoyle", At: day(9, 16)},
		domain.TaskVerified{TaskScope: domain.TaskScope{TaskID: wrapTask}, At: day(9, 18)},
		domain.GoalShipped{GoalScope: domain.GoalScope{GoalID: wrapGoal}, At: day(10, 15)},
		domain.RoomOpened{RoomScope: room, Trigger: domain.RoomTrigger{Kind: domain.RoomTriggerOwner}, Parties: [2]domain.PersonaID{"dinesh", "gilfoyle"}, Moderator: "erlich", Topic: "Tabs or spaces", State: domain.RoomStateOpen, At: day(8, 15)},
		domain.RoomDecided{RoomScope: room, By: domain.RoomByEngine, At: day(8, 16)},
	))

	resp := h.do(t, http.MethodGet, "/api/v1/snapshot/wrap?week=2026-W50", "", nil)

	require.Equal(t, http.StatusOK, resp.StatusCode)
	var got map[string]any
	require.NoError(t, json.UnmarshalRead(resp.Body, &got))
	want, err := os.ReadFile("testdata/wrap_wire.json")
	require.NoError(t, err)
	var pinned map[string]any
	require.NoError(t, json.Unmarshal(want, &pinned))
	require.Equal(t, pinned, got)
}
