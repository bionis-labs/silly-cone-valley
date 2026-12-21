package httpapi_test

import (
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type snoozeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *snoozeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *snoozeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

type snoozesShape struct {
	AsOfSeq uint64 `json:"as_of_seq"`
	Snoozes []struct {
		Key   string `json:"key"`
		Until string `json:"until"`
	} `json:"snoozes"`
}

func (h *harness) snoozes(t *testing.T) snoozesShape {
	t.Helper()
	resp := h.do(t, http.MethodGet, "/api/v1/snapshot/snoozes", "", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	return decode[snoozesShape](t, resp)
}

func TestNeedsSnapshot_OmitsASnoozedNeedUntilItWakes(t *testing.T) {
	r := startConfirming(t)
	card := r.seedCard(t, 1, "dinesh", domain.CauseRuntimeAsk, "Read", `{"file_path":"/srv/outside"}`)
	key := "approval:" + card
	require.Contains(t, r.needs(t).keys(), key)

	resp := r.command(t, "snooze-1", `{"type":"need.snooze","payload":{"key":"`+key+`","for":"hour"}}`)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	snoozed := decode[commandResult[struct {
		Key   string `json:"key"`
		Until string `json:"until"`
	}]](t, resp).Result
	until := r.clock.Now().Add(time.Hour).UTC()

	require.Equal(t, key, snoozed.Key)
	require.Equal(t, until.Format(time.RFC3339Nano), snoozed.Until)
	require.NotContains(t, r.needs(t).keys(), key)
	require.Equal(t, []string{key}, snoozedKeys(r.snoozes(t)))
	r.clock.Advance(time.Hour)
	require.Contains(t, r.needs(t).keys(), key, "the hour is over, so the need is back with nothing sent")
	require.Empty(t, r.snoozes(t).Snoozes)
}

func TestNeedWake_ShowsTheNeedAgainAndAWakeOfAnythingElseIsAccepted(t *testing.T) {
	r := startConfirming(t)
	card := r.seedCard(t, 1, "dinesh", domain.CauseRuntimeAsk, "Read", `{"file_path":"/srv/outside"}`)
	key := "approval:" + card
	require.Equal(t, http.StatusOK, r.command(t, "snooze-1", `{"type":"need.snooze","payload":{"key":"`+key+`","for":"four_hours"}}`).StatusCode)

	require.Equal(t, http.StatusOK, r.command(t, "wake-1", `{"type":"need.wake","payload":{"key":"`+key+`"}}`).StatusCode)
	require.Equal(t, http.StatusOK, r.command(t, "wake-2", `{"type":"need.wake","payload":{"key":"nothing:here"}}`).StatusCode)

	require.Contains(t, r.needs(t).keys(), key)
	require.Empty(t, r.snoozes(t).Snoozes)
}

func TestNeedSnooze_RefusesWhatIsNotWaitingAndWhatCannotBeSnoozed(t *testing.T) {
	r := startConfirming(t)
	r.seedCard(t, 1, "dinesh", domain.CauseRuntimeAsk, "Read", `{"file_path":"/srv/outside"}`)
	r.finished.Record("task:t1", "Task done.", "")
	var doneKey string
	for key, kind := range r.needs(t).keys() {
		if kind == "done" {
			doneKey = key
		}
	}
	require.NotEmpty(t, doneKey)

	gone := r.command(t, "snooze-gone", `{"type":"need.snooze","payload":{"key":"approval:nope","for":"hour"}}`)
	require.Equal(t, http.StatusConflict, gone.StatusCode)
	require.Contains(t, decode[failure](t, gone).Error.Message, "that is not waiting for you now")

	cannot := r.command(t, "snooze-done", `{"type":"need.snooze","payload":{"key":"`+doneKey+`","for":"hour"}}`)
	require.Equal(t, http.StatusConflict, cannot.StatusCode)
	require.Contains(t, decode[failure](t, cannot).Error.Message, "that cannot be snoozed")

	odd := r.command(t, "snooze-odd", `{"type":"need.snooze","payload":{"key":"approval:nope","for":"next week"}}`)
	require.Equal(t, http.StatusBadRequest, odd.StatusCode)
	require.Contains(t, decode[failure](t, odd).Error.Message, "is not hour, four_hours or tomorrow")
}

func TestSnoozes_NeedASession(t *testing.T) {
	h := start(t)

	require.Equal(t, http.StatusUnauthorized, h.do(t, http.MethodGet, "/api/v1/snapshot/snoozes", "", nil).StatusCode)
}

func snoozedKeys(s snoozesShape) []string {
	var keys []string
	for _, row := range s.Snoozes {
		keys = append(keys, row.Key)
	}
	return keys
}

func TestSnoozes_TheHelloNamesTheSnapshotAndTheTwoCommands(t *testing.T) {
	h := start(t)
	hello := decode[struct {
		Capabilities []string `json:"capabilities"`
	}](t, h.do(t, http.MethodGet, "/api/v1/hello", "", nil))

	for _, name := range []string{"snapshot.snoozes", "need.snooze", "need.wake"} {
		require.Contains(t, hello.Capabilities, name)
	}
}

func TestSnoozes_TheSnapshotIsAsOfAtLeastTheSnoozeItShows(t *testing.T) {
	r := startConfirming(t)
	card := r.seedCard(t, 1, "dinesh", domain.CauseRuntimeAsk, "Read", `{"file_path":"/srv/outside"}`)
	require.Equal(t, http.StatusOK, r.command(t, "snooze-seq", `{"type":"need.snooze","payload":{"key":"approval:`+card+`","for":"hour"}}`).StatusCode)

	entries, err := r.store.After(t.Context(), 0, 1000)
	require.NoError(t, err)
	var snoozedAt uint64
	for _, entry := range entries {
		if _, ok := entry.Event.(domain.NeedSnoozed); ok {
			snoozedAt = entry.Seq
		}
	}
	require.NotZero(t, snoozedAt)

	require.GreaterOrEqual(t, r.snoozes(t).AsOfSeq, snoozedAt)
}
