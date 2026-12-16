package httpapi_test

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/room"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

type stubRoomRuns struct{}

func (stubRoomRuns) CanStart(context.Context, domain.PersonaID) error {
	return fmt.Errorf("%w: new runs are paused", run.ErrLanePaused)
}

func (stubRoomRuns) Start(context.Context, room.StartTurn) error { return nil }

func (stubRoomRuns) Reopen(context.Context, domain.RunID, room.Tool, room.Agent, bool) (run.TaskRun, error) {
	return run.TaskRun{}, nil
}

func (stubRoomRuns) Stop(context.Context, domain.RunID) error { return nil }
func (stubRoomRuns) Close(domain.RunID)                       {}
func (stubRoomRuns) Paused() bool                             { return true }

type roomShape struct {
	ID         string  `json:"id"`
	State      string  `json:"state"`
	Kind       string  `json:"kind"`
	TaskID     string  `json:"task_id"`
	Topic      string  `json:"topic"`
	Conversed  bool    `json:"conversed"`
	Statements int     `json:"statements"`
	Ending     string  `json:"ending"`
	ClosedBy   string  `json:"closed_by"`
	Waiting    string  `json:"waiting"`
	TurnRunID  string  `json:"turn_run_id"`
	OpenedAt   string  `json:"opened_at"`
	EndedAt    *string `json:"ended_at"`
	Parties    []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		Role string `json:"role"`
	} `json:"parties"`
	Moderator struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"moderator"`
	Facts string `json:"facts"`
	Said  []struct {
		Turn int    `json:"turn"`
		Part string `json:"part"`
		Text string `json:"text"`
	} `json:"said"`
	Decision *struct {
		Text     string `json:"text"`
		By       string `json:"by"`
		Record   string `json:"record"`
		Replaces string `json:"replaces"`
	} `json:"decision"`
}

type roomsShape struct {
	AsOfSeq uint64      `json:"as_of_seq"`
	Rooms   []roomShape `json:"rooms"`
}

func (h *harness) openRoom(t *testing.T, topic string) roomShape {
	t.Helper()
	resp := h.send(t, "room.open", fmt.Sprintf(`{"persona_ids":["dinesh","gilfoyle"],"topic":%q}`, topic))
	require.Equal(t, http.StatusOK, resp.StatusCode)
	return decode[commandResult[roomShape]](t, resp).Result
}

func (h *harness) roomEvents(t *testing.T, id string) []string {
	t.Helper()
	entries, err := h.store.RoomHistory(t.Context(), domain.RoomID(id), 0, 100)
	require.NoError(t, err)
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.Event.EventName()
	}
	return names
}

func TestRoomOpen_OpensAnOwnerRoomBetweenTwoPersonasWithTheHostAsModerator(t *testing.T) {
	h := start(t)
	h.login(t)

	got := h.openRoom(t, "Where does the limiter live?")

	require.Equal(t, "open", got.State)
	require.Equal(t, "owner", got.Kind)
	require.Empty(t, got.TaskID)
	require.True(t, got.Conversed)
	require.Equal(t, "Where does the limiter live?", got.Topic)
	require.Equal(t, "dinesh", got.Parties[0].ID)
	require.Equal(t, "builder", got.Parties[0].Role)
	require.Equal(t, "gilfoyle", got.Parties[1].ID)
	require.Equal(t, "erlich", got.Moderator.ID)
	require.Empty(t, got.Said)
	require.Nil(t, got.Decision)
	require.Equal(t, []string{"room.opened"}, h.roomEvents(t, got.ID))
}

func TestRoomOpen_AReplayWithTheSameKeyAnswersTheFirstRoomAndWritesOneEvent(t *testing.T) {
	h := start(t)
	h.login(t)
	body := `{"type":"room.open","payload":{"persona_ids":["dinesh","gilfoyle"],"topic":"Where does the limiter live?"}}`

	first := h.command(t, "open-room-1", body)
	replay := h.command(t, "open-room-1", body)

	require.Equal(t, "false", first.Header.Get("Idempotent-Replayed"))
	require.Equal(t, "true", replay.Header.Get("Idempotent-Replayed"))
	a, b := decode[commandResult[roomShape]](t, first).Result, decode[commandResult[roomShape]](t, replay).Result
	require.Equal(t, a.ID, b.ID)
	require.Equal(t, []string{"room.opened"}, h.roomEvents(t, a.ID))
	list := decode[roomsShape](t, h.do(t, http.MethodGet, "/api/v1/snapshot/rooms", "", nil))
	require.Len(t, list.Rooms, 1)
}

func TestRoomOpen_RefusesWhatNoRoomCanBeMadeOf(t *testing.T) {
	h := start(t)
	h.login(t)

	for name, c := range map[string]struct {
		payload string
		status  int
		code    string
	}{
		"one persona":       {`{"persona_ids":["dinesh"],"topic":"x"}`, http.StatusBadRequest, "invalid"},
		"three personas":    {`{"persona_ids":["dinesh","gilfoyle","jared"],"topic":"x"}`, http.StatusBadRequest, "invalid"},
		"the same persona":  {`{"persona_ids":["dinesh","dinesh"],"topic":"x"}`, http.StatusBadRequest, "invalid"},
		"the host":          {`{"persona_ids":["dinesh","erlich"],"topic":"x"}`, http.StatusBadRequest, "invalid"},
		"nobody":            {`{"persona_ids":["dinesh","nobody"],"topic":"x"}`, http.StatusNotFound, "not_found"},
		"no topic":          {`{"persona_ids":["dinesh","gilfoyle"],"topic":" "}`, http.StatusBadRequest, "invalid"},
		"an unknown member": {`{"persona_ids":["dinesh","gilfoyle"],"topic":"x","task_id":"t"}`, http.StatusBadRequest, "invalid"},
		"a bad persona id":  {`{"persona_ids":["Dinesh!","gilfoyle"],"topic":"x"}`, http.StatusBadRequest, "invalid"},
	} {
		t.Run(name, func(t *testing.T) {
			require.Equal(t, c.code, h.code(t, h.send(t, "room.open", c.payload), c.status))
		})
	}
	require.Empty(t, decode[roomsShape](t, h.do(t, http.MethodGet, "/api/v1/snapshot/rooms", "", nil)).Rooms)
}

func TestRoomPost_AddsTheOwnersWordAndRefusesWhatIsNotAMessage(t *testing.T) {
	h := start(t)
	h.login(t)
	opened := h.openRoom(t, "Where does the limiter live?")

	resp := h.send(t, "room.post", fmt.Sprintf(`{"room_id":%q,"text":"Standard library only."}`, opened.ID))

	require.Equal(t, http.StatusOK, resp.StatusCode)
	posted := decode[commandResult[roomShape]](t, resp).Result
	require.Equal(t, "open", posted.State)
	require.Len(t, posted.Said, 1)
	require.Equal(t, "owner", posted.Said[0].Part)
	require.Equal(t, "Standard library only.", posted.Said[0].Text)
	require.Equal(t, []string{"room.opened", "room.said"}, h.roomEvents(t, opened.ID))
	require.Equal(t, "invalid", h.code(t, h.send(t, "room.post", fmt.Sprintf(`{"room_id":%q,"text":"  "}`, opened.ID)), http.StatusBadRequest))
	require.Equal(t, "not_found", h.code(t, h.send(t, "room.post", `{"room_id":"6f1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b","text":"hi"}`), http.StatusNotFound))
	require.Equal(t, "invalid", h.code(t, h.send(t, "room.post", `{"room_id":"nope","text":"hi"}`), http.StatusBadRequest))
}

func TestRoomDecide_TheOwnerDecidesAndMayOverruleButNeverAClosedRoom(t *testing.T) {
	h := start(t)
	h.login(t)
	opened := h.openRoom(t, "Where does the limiter live?")

	first := h.send(t, "room.decide", fmt.Sprintf(`{"room_id":%q,"decision":"In the middleware."}`, opened.ID))
	second := h.send(t, "room.decide", fmt.Sprintf(`{"room_id":%q,"decision":"In the handler."}`, opened.ID))

	require.Equal(t, http.StatusOK, first.StatusCode)
	decided := decode[commandResult[roomShape]](t, first).Result
	require.Equal(t, "decided", decided.State)
	require.Equal(t, "owner", decided.Decision.By)
	require.Equal(t, "In the middleware.", decided.Decision.Text)
	overruled := decode[commandResult[roomShape]](t, second).Result
	require.Equal(t, "In the handler.", overruled.Decision.Text)
	require.Equal(t, []string{"room.opened", "room.decided", "room.decided"}, h.roomEvents(t, opened.ID))
	require.Equal(t, "invalid", h.code(t, h.send(t, "room.decide", fmt.Sprintf(`{"room_id":%q,"decision":" "}`, opened.ID)), http.StatusBadRequest))

	closed := h.openRoom(t, "Another question")
	require.Equal(t, http.StatusOK, h.send(t, "room.close", fmt.Sprintf(`{"room_id":%q}`, closed.ID)).StatusCode)
	require.Equal(t, "conflict", h.code(t, h.send(t, "room.decide", fmt.Sprintf(`{"room_id":%q,"decision":"x"}`, closed.ID)), http.StatusConflict))
}

func TestRoomClose_ClosesALiveRoomAnswersTheSameRoomTwiceAndRefusesADecidedOne(t *testing.T) {
	h := start(t)
	h.login(t)
	opened := h.openRoom(t, "Where does the limiter live?")

	first := h.send(t, "room.close", fmt.Sprintf(`{"room_id":%q}`, opened.ID))
	again := h.send(t, "room.close", fmt.Sprintf(`{"room_id":%q}`, opened.ID))

	require.Equal(t, http.StatusOK, first.StatusCode)
	closed := decode[commandResult[roomShape]](t, first).Result
	require.Equal(t, "closed", closed.State)
	require.Equal(t, "owner", closed.ClosedBy)
	require.NotNil(t, closed.EndedAt)
	require.Equal(t, closed.EndedAt, decode[commandResult[roomShape]](t, again).Result.EndedAt)
	require.Equal(t, []string{"room.opened", "room.closed"}, h.roomEvents(t, opened.ID))

	decided := h.openRoom(t, "Another question")
	require.Equal(t, http.StatusOK, h.send(t, "room.decide", fmt.Sprintf(`{"room_id":%q,"decision":"x"}`, decided.ID)).StatusCode)
	require.Equal(t, "conflict", h.code(t, h.send(t, "room.close", fmt.Sprintf(`{"room_id":%q}`, decided.ID)), http.StatusConflict))
	require.Equal(t, "not_found", h.code(t, h.send(t, "room.close", `{"room_id":"6f1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"}`), http.StatusNotFound))
}

func TestRoomSnapshots_ListNewestFirstFilterAndOpenOneRoomInFull(t *testing.T) {
	h := start(t)
	h.login(t)
	first := h.openRoom(t, "First question")
	second := h.openRoom(t, "Second question")
	require.Equal(t, http.StatusOK, h.send(t, "room.close", fmt.Sprintf(`{"room_id":%q}`, first.ID)).StatusCode)

	all := decode[roomsShape](t, h.do(t, http.MethodGet, "/api/v1/snapshot/rooms", "", nil))
	closed := decode[roomsShape](t, h.do(t, http.MethodGet, "/api/v1/snapshot/rooms?state=closed", "", nil))
	live := decode[roomsShape](t, h.do(t, http.MethodGet, "/api/v1/snapshot/rooms?state=open&state=deciding", "", nil))
	ofATask := decode[roomsShape](t, h.do(t, http.MethodGet, "/api/v1/snapshot/rooms?task=7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b", "", nil))

	require.Equal(t, []string{second.ID, first.ID}, []string{all.Rooms[0].ID, all.Rooms[1].ID})
	require.Positive(t, all.AsOfSeq)
	require.Equal(t, []string{first.ID}, []string{closed.Rooms[0].ID})
	require.Equal(t, []string{second.ID}, []string{live.Rooms[0].ID})
	require.Empty(t, ofATask.Rooms)
	require.Equal(t, http.StatusBadRequest, h.do(t, http.MethodGet, "/api/v1/snapshot/rooms?state=maybe", "", nil).StatusCode)
	require.Equal(t, http.StatusBadRequest, h.do(t, http.MethodGet, "/api/v1/snapshot/rooms?task=nope", "", nil).StatusCode)
	require.Equal(t, http.StatusBadRequest, h.do(t, http.MethodGet, "/api/v1/snapshot/rooms?goal=nope", "", nil).StatusCode)
	h.send(t, "room.post", fmt.Sprintf(`{"room_id":%q,"text":"Keep it small."}`, second.ID))
	full := decode[roomShape](t, h.do(t, http.MethodGet, "/api/v1/snapshot/room/"+second.ID, "", nil))
	require.Equal(t, "Keep it small.", full.Said[0].Text)
	require.Equal(t, http.StatusNotFound, h.do(t, http.MethodGet, "/api/v1/snapshot/room/6f1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b", "", nil).StatusCode)
	require.Equal(t, http.StatusBadRequest, h.do(t, http.MethodGet, "/api/v1/snapshot/room/nope", "", nil).StatusCode)
}

func TestCapabilities_NameTheRoomCommandsAndSnapshots(t *testing.T) {
	h := start(t)

	got := decode[struct {
		Capabilities []string `json:"capabilities"`
	}](t, h.do(t, http.MethodGet, "/api/v1/hello", "", nil)).Capabilities

	for _, want := range []string{"room.open", "room.post", "room.decide", "room.close", "snapshot.rooms", "snapshot.room"} {
		require.True(t, slices.Contains(got, want), want)
	}
}

func TestRoomCommands_NeedASessionAndTheClientHeaders(t *testing.T) {
	h := start(t)

	resp := h.command(t, "room-anon", `{"type":"room.open","payload":{"persona_ids":["dinesh","gilfoyle"],"topic":"x"}}`)

	require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	require.Equal(t, http.StatusUnauthorized, h.do(t, http.MethodGet, "/api/v1/snapshot/rooms", "", nil).StatusCode)
}
