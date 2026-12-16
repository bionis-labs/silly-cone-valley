package httpapi_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/thread"
)

type stubRoomCards struct{}

func (stubRoomCards) Cards(_ context.Context, persona domain.PersonaID) ([]thread.RoomCard, error) {
	if persona != "richard" {
		return nil, nil
	}
	return []thread.RoomCard{{Seq: 4, Room: "9c1d2e3f-4a5b-4c6d-8e7f-0a1b2c3d4e5f", Topic: "Where does the limiter live?", Role: thread.RoomParty, State: "decided", Decision: "Keep it in the middleware.", Task: "t1", Goal: "g1"}}, nil
}

type threadRoomShape struct {
	Items []struct {
		Kind string `json:"kind"`
		Seq  uint64 `json:"seq"`
		Room *struct {
			ID       string `json:"id"`
			Topic    string `json:"topic"`
			Role     string `json:"role"`
			State    string `json:"state"`
			Decision string `json:"decision"`
			TaskID   string `json:"task_id"`
			GoalID   string `json:"goal_id"`
		} `json:"room"`
	} `json:"items"`
}

func TestThread_ARoomCardCarriesItsRoomItsRoleTheStateAndTheDecisionOnTheWire(t *testing.T) {
	h := start(t)
	h.login(t)

	got := decode[threadRoomShape](t, h.do(t, http.MethodGet, "/api/v1/snapshot/thread/richard", "", nil))
	none := decode[threadRoomShape](t, h.do(t, http.MethodGet, "/api/v1/snapshot/thread/dinesh", "", nil))

	require.Len(t, got.Items, 1)
	require.Equal(t, "room", got.Items[0].Kind)
	require.Equal(t, uint64(4), got.Items[0].Seq)
	require.Equal(t, "9c1d2e3f-4a5b-4c6d-8e7f-0a1b2c3d4e5f", got.Items[0].Room.ID)
	require.Equal(t, "Where does the limiter live?", got.Items[0].Room.Topic)
	require.Equal(t, "party", got.Items[0].Room.Role)
	require.Equal(t, "decided", got.Items[0].Room.State)
	require.Equal(t, "Keep it in the middleware.", got.Items[0].Room.Decision)
	require.Equal(t, "t1", got.Items[0].Room.TaskID)
	require.Equal(t, "g1", got.Items[0].Room.GoalID)
	require.Empty(t, none.Items)
}

type roomsUsageShape struct {
	Rooms *struct {
		Opened     int `json:"opened"`
		Decided    int `json:"decided"`
		ToYou      int `json:"to_you"`
		Closed     int `json:"closed"`
		Runs       int `json:"runs"`
		Turns      int `json:"turns"`
		Input      int `json:"input_tokens"`
		Output     int `json:"output_tokens"`
		CacheRead  int `json:"cache_read_tokens"`
		CacheWrite int `json:"cache_write_tokens"`
	} `json:"rooms"`
}

func TestUsage_CarriesTheRoomsFigureOverTheSamePeriodAsThePersonas(t *testing.T) {
	h := start(t)
	h.login(t)
	empty := decode[roomsUsageShape](t, h.do(t, http.MethodGet, "/api/v1/snapshot/usage", "", nil))
	talking := h.openRoom(t, "Where does the limiter live?")
	decided := h.openRoom(t, "Which helper do we share?")
	h.send(t, "room.decide", fmt.Sprintf(`{"room_id":%q,"decision":"Use the shared helper."}`, decided.ID))
	closed := h.openRoom(t, "Closed one")
	h.send(t, "room.close", fmt.Sprintf(`{"room_id":%q}`, closed.ID))

	got := decode[roomsUsageShape](t, h.do(t, http.MethodGet, "/api/v1/snapshot/usage", "", nil))

	require.NotNil(t, empty.Rooms)
	require.Zero(t, *empty.Rooms)
	require.NotEmpty(t, talking.ID)
	require.Equal(t, 3, got.Rooms.Opened)
	require.Equal(t, 1, got.Rooms.Decided)
	require.Equal(t, 1, got.Rooms.Closed)
	require.Zero(t, got.Rooms.ToYou)
	require.Zero(t, got.Rooms.Runs, "no turn has run")
}

func TestUsage_NothingOnTheRoomsFigureIsMoney(t *testing.T) {
	h := start(t)
	h.login(t)

	raw := decode[map[string]any](t, h.do(t, http.MethodGet, "/api/v1/snapshot/usage", "", nil))

	for key := range raw["rooms"].(map[string]any) {
		require.NotRegexp(t, `(?i)cost|price|dollar|usd|money|spend|\$`, key)
	}
}
