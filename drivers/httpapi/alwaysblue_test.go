package httpapi_test

import (
	"context"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/alwaysblue"
)

type boardMemory struct {
	mu    sync.Mutex
	board domain.Board
	saves int
}

func (m *boardMemory) Load(context.Context) (domain.Board, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.saves == 0 {
		return domain.EmptyBoard(), nil
	}
	return m.board, nil
}

func (m *boardMemory) Save(_ context.Context, board domain.Board) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.board = board
	m.saves++
	return nil
}

type knownPeople []string

func (k knownPeople) Known(_ context.Context, id domain.PersonaID) (bool, error) {
	return slices.Contains(k, id.String()), nil
}

func alwaysBlueForTests() *alwaysblue.Service {
	now := func() time.Time { return time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC) }
	return alwaysblue.New(&boardMemory{}, knownPeople{"dinesh", "gilfoyle", "jared"}, now)
}

type blueBoard struct {
	Version int `json:"version"`
	Office  struct {
		Games   int `json:"games"`
		Blue    int `json:"blue"`
		Yellow  int `json:"yellow"`
		Longest *struct {
			Streak  int      `json:"streak"`
			Players []string `json:"players"`
			At      string   `json:"at"`
		} `json:"longest"`
	} `json:"office"`
	Ranking []struct {
		Persona string `json:"persona"`
		Best    int    `json:"best"`
		Games   int    `json:"games"`
		Blue    int    `json:"blue"`
		Yellow  int    `json:"yellow"`
	} `json:"ranking"`
}

type blueRecorded struct {
	Recorded bool `json:"recorded"`
}

const blueGame = `{"type":"always_blue.record","payload":{"game_id":"%s","players":["dinesh","gilfoyle"],"catches":[{"persona":"dinesh","colour":"blue"},{"persona":"gilfoyle","colour":"blue"},{"persona":"dinesh","colour":"yellow"}]}}`

func (h *harness) blueGame(t *testing.T, key, id string) *http.Response {
	t.Helper()
	return h.command(t, key, strings.Replace(blueGame, "%s", id, 1))
}

func (h *harness) blueSnapshot(t *testing.T) blueBoard {
	t.Helper()
	resp := h.do(t, http.MethodGet, "/api/v1/snapshot/always-blue", "", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, "no-store", resp.Header.Get("Cache-Control"))
	return decode[blueBoard](t, resp)
}

func TestAlwaysBlue_AFreshBoardIsEmptyAndRanksNobody(t *testing.T) {
	h := start(t)
	h.login(t)

	board := h.blueSnapshot(t)

	require.Equal(t, 1, board.Version)
	require.Zero(t, board.Office.Games)
	require.Nil(t, board.Office.Longest)
	require.NotNil(t, board.Ranking)
	require.Empty(t, board.Ranking)
}

func TestAlwaysBlue_ARecordedGameShowsInTheSnapshotRankedWithTheOfficeRecords(t *testing.T) {
	h := start(t)
	h.login(t)

	resp := h.blueGame(t, "blue-1", "game-1")

	require.Equal(t, http.StatusOK, resp.StatusCode)
	got := decode[commandResult[blueRecorded]](t, resp)
	require.True(t, got.Accepted)
	require.True(t, got.Result.Recorded)
	snapshot := h.blueSnapshot(t)
	require.Equal(t, 1, snapshot.Office.Games)
	require.Equal(t, 2, snapshot.Office.Blue)
	require.Equal(t, 1, snapshot.Office.Yellow)
	require.NotNil(t, snapshot.Office.Longest)
	require.Equal(t, 2, snapshot.Office.Longest.Streak)
	require.Equal(t, []string{"dinesh", "gilfoyle"}, snapshot.Office.Longest.Players)
	require.Equal(t, "2026-12-02T10:00:00Z", snapshot.Office.Longest.At)
	require.Len(t, snapshot.Ranking, 2)
	require.Equal(t, "dinesh", snapshot.Ranking[0].Persona)
	require.Equal(t, 1, snapshot.Ranking[0].Best)
	require.Equal(t, 1, snapshot.Ranking[0].Yellow)
	require.Equal(t, "gilfoyle", snapshot.Ranking[1].Persona)
}

func TestAlwaysBlue_ADuplicateGameIdAnswersRecordedFalseAndChangesNothing(t *testing.T) {
	h := start(t)
	h.login(t)
	require.Equal(t, http.StatusOK, h.blueGame(t, "blue-a", "game-1").StatusCode)

	again := decode[commandResult[blueRecorded]](t, h.blueGame(t, "blue-b", "game-1"))

	require.True(t, again.Accepted)
	require.False(t, again.Result.Recorded)
	require.Equal(t, 1, h.blueSnapshot(t).Office.Games)
}

func TestAlwaysBlue_ARepeatedKeyReplaysTheAnswerAndCountsTheGameOnce(t *testing.T) {
	h := start(t)
	h.login(t)

	first := h.blueGame(t, "blue-same-key", "game-1")
	second := h.blueGame(t, "blue-same-key", "game-1")

	require.Equal(t, http.StatusOK, first.StatusCode)
	require.Equal(t, "true", second.Header.Get("Idempotent-Replayed"))
	require.True(t, decode[commandResult[blueRecorded]](t, second).Result.Recorded)
	require.Equal(t, 1, h.blueSnapshot(t).Office.Games)
}

func TestAlwaysBlue_APersonaWhoIsNotOnTheFloorIsRefusedWithAPlainSentence(t *testing.T) {
	h := start(t)
	h.login(t)

	resp := h.command(t, "blue-stranger", `{"type":"always_blue.record","payload":{"game_id":"g","players":["dinesh","stranger"],"catches":[{"persona":"dinesh","colour":"yellow"}]}}`)

	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
	body := decode[struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
			Field   string `json:"field"`
		} `json:"error"`
	}](t, resp)
	require.Equal(t, "invalid", body.Error.Code)
	require.Equal(t, "players", body.Error.Field)
	require.Equal(t, "players: stranger is not on the floor", body.Error.Message)
	require.Zero(t, h.blueSnapshot(t).Office.Games)
}

func TestAlwaysBlue_ABrokenGameOrPayloadIsInvalid(t *testing.T) {
	h := start(t)
	h.login(t)
	for name, body := range map[string]string{
		"a blue after the yellow": `{"type":"always_blue.record","payload":{"game_id":"g","players":["dinesh","gilfoyle"],"catches":[{"persona":"dinesh","colour":"yellow"},{"persona":"dinesh","colour":"blue"}]}}`,
		"one player":              `{"type":"always_blue.record","payload":{"game_id":"g","players":["dinesh"],"catches":[{"persona":"dinesh","colour":"blue"}]}}`,
		"no catches":              `{"type":"always_blue.record","payload":{"game_id":"g","players":["dinesh","gilfoyle"],"catches":[]}}`,
		"a bad game id":           `{"type":"always_blue.record","payload":{"game_id":"../x","players":["dinesh","gilfoyle"],"catches":[{"persona":"dinesh","colour":"blue"}]}}`,
		"totals from the client":  `{"type":"always_blue.record","payload":{"game_id":"g","players":["dinesh","gilfoyle"],"catches":[{"persona":"dinesh","colour":"blue"}],"streak":9}}`,
		"an unknown member":       `{"type":"always_blue.record","payload":{"game_id":"g","players":["dinesh","gilfoyle"],"catches":[{"persona":"dinesh","colour":"blue","score":3}]}}`,
		"no payload":              `{"type":"always_blue.record"}`,
	} {
		resp := h.command(t, "blue-"+strings.ReplaceAll(name, " ", "-"), body)
		require.Equal(t, "invalid", h.code(t, resp, http.StatusBadRequest), name)
	}
	require.Zero(t, h.blueSnapshot(t).Office.Games)
}

func TestAlwaysBlue_ResetEmptiesTheBoardAndAnswersWithIt(t *testing.T) {
	h := start(t)
	h.login(t)
	require.Equal(t, http.StatusOK, h.blueGame(t, "blue-1", "game-1").StatusCode)

	resp := h.command(t, "blue-reset", `{"type":"always_blue.reset","payload":{}}`)

	require.Equal(t, http.StatusOK, resp.StatusCode)
	got := decode[commandResult[struct {
		Board blueBoard `json:"board"`
	}]](t, resp)
	require.Zero(t, got.Result.Board.Office.Games)
	require.Empty(t, got.Result.Board.Ranking)
	require.Zero(t, h.blueSnapshot(t).Office.Games)
	require.Equal(t, http.StatusOK, h.command(t, "blue-reset-2", `{"type":"always_blue.reset"}`).StatusCode)
	require.Equal(t, "invalid", h.code(t, h.command(t, "blue-reset-3", `{"type":"always_blue.reset","payload":{"all":true}}`), http.StatusBadRequest))
}

func TestAlwaysBlue_OnlyTheSignedInOwnerReachesTheCommandsAndTheSnapshot(t *testing.T) {
	h := start(t)

	record := h.blueGame(t, "blue-anon", "game-1")
	reset := h.command(t, "blue-anon-reset", `{"type":"always_blue.reset","payload":{}}`)
	snapshot := h.do(t, http.MethodGet, "/api/v1/snapshot/always-blue", "", nil)
	h.login(t)
	noOrigin := h.do(t, http.MethodPost, "/api/v1/commands", strings.Replace(blueGame, "%s", "game-1", 1), map[string]string{"X-SCV-Client": "1", "Idempotency-Key": "blue-no-origin", "Content-Type": "application/json"})
	foreign := h.do(t, http.MethodPost, "/api/v1/commands", strings.Replace(blueGame, "%s", "game-1", 1), map[string]string{"Origin": "http://evil.example", "X-SCV-Client": "1", "Idempotency-Key": "blue-foreign", "Content-Type": "application/json"})

	require.Equal(t, http.StatusUnauthorized, record.StatusCode)
	require.Equal(t, http.StatusUnauthorized, reset.StatusCode)
	require.Equal(t, http.StatusUnauthorized, snapshot.StatusCode)
	require.Equal(t, http.StatusForbidden, noOrigin.StatusCode)
	require.Equal(t, http.StatusForbidden, foreign.StatusCode)
	require.Zero(t, h.blueSnapshot(t).Office.Games)
}

func TestAlwaysBlue_TheHelloNamesTheCommandsAndTheSnapshot(t *testing.T) {
	h := start(t)

	got := decode[struct {
		Capabilities []string `json:"capabilities"`
	}](t, h.do(t, http.MethodGet, "/api/v1/hello", "", nil)).Capabilities

	require.Subset(t, got, []string{"always_blue.record", "always_blue.reset", "snapshot.always_blue"})
}

func TestAlwaysBlue_TheBoardIsNotInTheEventLog(t *testing.T) {
	h := start(t)
	h.login(t)
	before := decode[snapshot](t, h.do(t, http.MethodGet, "/api/v1/snapshot/roster", "", nil)).AsOfSeq

	require.Equal(t, http.StatusOK, h.blueGame(t, "blue-1", "game-1").StatusCode)
	require.Equal(t, http.StatusOK, h.command(t, "blue-reset", `{"type":"always_blue.reset","payload":{}}`).StatusCode)

	after := decode[snapshot](t, h.do(t, http.MethodGet, "/api/v1/snapshot/roster", "", nil)).AsOfSeq
	require.Equal(t, before, after)
}

func TestAlwaysBlue_TheRecordAnswerIsOnlyWhetherTheGameWasNewSoTheCommandLedgerStaysSmall(t *testing.T) {
	h := start(t)
	h.login(t)

	resp := h.blueGame(t, "blue-small", "game-1")

	require.Equal(t, http.StatusOK, resp.StatusCode)
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.JSONEq(t, `{"accepted":true,"result":{"recorded":true}}`, string(body))
}
