package e2e_test

import (
	"encoding/json/v2"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/sqlite"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
)

const ownerRoomPayload = `{"persona_ids":["dinesh","gilfoyle"],"topic":%q}`

type warRoom struct {
	ID         string `json:"id"`
	State      string `json:"state"`
	Kind       string `json:"kind"`
	Topic      string `json:"topic"`
	Ending     string `json:"ending"`
	Waiting    string `json:"waiting"`
	Statements int    `json:"statements"`
	Said       []struct {
		Turn      int    `json:"turn"`
		Part      string `json:"part"`
		PersonaID string `json:"persona_id"`
		Stance    string `json:"stance"`
		Text      string `json:"text"`
		Rationale string `json:"rationale"`
	} `json:"said"`
	Decision *struct {
		Text     string `json:"text"`
		By       string `json:"by"`
		Record   string `json:"record"`
		Replaces string `json:"replaces"`
	} `json:"decision"`
	ClosedBy string `json:"closed_by"`
}

type warRoomRun struct {
	ID        string `json:"id"`
	PersonaID string `json:"persona_id"`
	State     string `json:"state"`
	Workspace string `json:"workspace"`
	Model     string `json:"model"`
	Resumes   bool   `json:"resumes_session"`
}

func startRoomEngine(t *testing.T, root, home string) *engine {
	t.Helper()
	bin := filepath.Join(filepath.Dir(root), "warroom-bin")
	require.NoError(t, os.MkdirAll(bin, 0o700))
	once := filepath.Join(filepath.Dir(root), "warroom-once")
	wrapper := filepath.Join(bin, "claude")
	script := fmt.Sprintf("#!/bin/sh\nSCV_FAKE_CLAUDE=warroom SCV_FAKE_ONCE_FILE='%s' exec '%s' \"$@\"\n", once, fakeBinary)
	require.NoError(t, os.WriteFile(wrapper, []byte(script), 0o700))
	return startEngineWith(t, root, home, []string{"SCV_CLAUDE_BIN=" + wrapper})
}

func (e *client) openWarRoom(topic string) string {
	e.t.Helper()
	var opened struct {
		Result warRoom `json:"result"`
	}
	require.NoError(e.t, json.Unmarshal(e.ok("room.open", fmt.Sprintf(ownerRoomPayload, topic)), &opened))
	require.Equal(e.t, "open", opened.Result.State)
	return opened.Result.ID
}

func (e *client) warRoom(id string) warRoom {
	e.t.Helper()
	var r warRoom
	e.get("/api/v1/snapshot/room/"+id, &r)
	return r
}

func (e *client) awaitWarRoom(id, state string) warRoom {
	e.t.Helper()
	var r warRoom
	eventually.Until(e.t, func() bool {
		r = e.warRoom(id)
		return r.State == state
	}, 2*time.Minute, 25*time.Millisecond, "the war room reaches "+state)
	return r
}

func (e *client) await(what string, ok func() bool) {
	e.t.Helper()
	eventually.Until(e.t, ok, 2*time.Minute, 25*time.Millisecond, what)
}

func (e *client) roomRuns(id string) []warRoomRun {
	e.t.Helper()
	var d struct {
		Runs []warRoomRun `json:"runs"`
	}
	e.get("/api/v1/snapshot/runs?limit=200", &d)
	return slices.DeleteFunc(d.Runs, func(r warRoomRun) bool { return !strings.HasPrefix(filepath.Base(r.Workspace), "room-"+id+"-") })
}

type roomRecord struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Item  string `json:"item"`
}

func (e *client) roomRecords(id string) []roomRecord {
	e.t.Helper()
	var listing struct {
		Records []roomRecord `json:"records"`
	}
	e.get("/api/v1/snapshot/records?type=decision", &listing)
	return slices.DeleteFunc(listing.Records, func(r roomRecord) bool { return r.Item != id })
}

func (e *client) roomRecord(recordID string) (decidedBy, body string) {
	e.t.Helper()
	var one struct {
		Record struct {
			DecidedBy string `json:"decided_by"`
		} `json:"record"`
		Body string `json:"body"`
	}
	e.get("/api/v1/snapshot/record/"+recordID, &one)
	return one.Record.DecidedBy, one.Body
}

func (e *client) threadText(persona string) string {
	e.t.Helper()
	return e.peek("/api/v1/snapshot/thread/" + persona)
}

func roomEventNames(t *testing.T, root, home, id string) []string {
	t.Helper()
	store, err := sqlite.Open(t.Context(), config.Defaults(root, home).DatabasePath())
	require.NoError(t, err)
	defer store.Close()
	entries, err := store.RoomHistory(t.Context(), domain.RoomID(id), 0, 1000)
	require.NoError(t, err)
	names := make([]string, len(entries))
	for i, entry := range entries {
		names[i] = entry.Event.EventName()
	}
	return names
}

func newRoomWorld(t *testing.T) (*taskWorld, *api) {
	t.Helper()
	w := newTaskWorldOn(t, true, "SCV_FAKE_CLAUDE=warroom")
	return w, serveAPI(t, w)
}

func TestRoomWalk_AnOwnerRoomRunsFromOpenToDecidedWithEightFreshRunsAndNoTurnTextInAnyThread(t *testing.T) {
	t.Parallel()
	_, a := newRoomWorld(t)

	id := a.openWarRoom("Where does the limiter live?")
	decided := a.awaitWarRoom(id, "decided")

	require.Equal(t, "owner", decided.Kind)
	require.Equal(t, "engine", decided.Decision.By)
	require.Equal(t, "Ship the smaller change first, with a note about the rest.", decided.Decision.Text)
	var parts []string
	for _, said := range decided.Said {
		parts = append(parts, fmt.Sprintf("%d:%s:%s", said.Turn, said.Part, said.PersonaID))
	}
	slices.Sort(parts)
	require.Equal(t, []string{
		"1:statement:dinesh", "2:statement:gilfoyle", "3:summary:erlich", "4:statement:gilfoyle", "5:statement:dinesh", "6:proposal:erlich", "7:answer:dinesh", "8:answer:gilfoyle",
	}, parts)
	a.await("every turn's run is stopped", func() bool {
		runs := a.roomRuns(id)
		return len(runs) == 8 && !slices.ContainsFunc(runs, func(r warRoomRun) bool { return r.State != "ended" })
	})
	models := map[string]string{}
	for _, r := range a.roomRuns(id) {
		models[strings.TrimPrefix(filepath.Base(r.Workspace), "room-"+id+"-")] = r.Model
		require.False(t, r.Resumes, "a room turn never resumes a persona's conversation")
	}
	require.Equal(t, "haiku", models["3"], "the summary runs on the fast tier")
	require.Equal(t, "opus", models["6"], "the proposal runs on the host tier")
	require.Equal(t, "sonnet", models["1"], "a builder speaks on the builder tier")
	for _, persona := range []string{"dinesh", "gilfoyle", "erlich"} {
		text := a.threadText(persona)
		require.NotContains(t, text, "room_say", persona)
		require.NotContains(t, text, "[scv-room]", persona)
		require.NotContains(t, text, "I would rather ship both parts", persona)
		require.NotContains(t, text, "A note about the rest keeps", persona)
		require.Contains(t, text, `"kind":"room"`, persona)
		require.Contains(t, text, id, persona)
	}
	a.await("the decision is a record on the Records page", func() bool { return len(a.roomRecords(id)) == 1 })
	records := a.roomRecords(id)
	require.Equal(t, "War room: Where does the limiter live?", records[0].Title)
	decidedBy, body := a.roomRecord(records[0].ID)
	require.Equal(t, "engine", decidedBy)
	require.Contains(t, body, "Ship the smaller change first, with a note about the rest.")
	require.Contains(t, body, "Dinesh answered agree.")
	require.Contains(t, body, "- Room: #/rooms/"+id)
	require.Equal(t, records[0].ID, a.warRoom(id).Decision.Record, "the room knows its record")
}

func TestRoomWalk_ADeadlockEscalatesAndTheOwnersDecisionSettlesIt(t *testing.T) {
	t.Parallel()
	_, a := newRoomWorld(t)

	id := a.openWarRoom("[deadlock] Where does the limiter live?")
	escalated := a.awaitWarRoom(id, "escalated")

	require.Equal(t, "Gilfoyle objected: The decision drops a part I still need.", escalated.Ending)
	a.await("both answers' runs are stopped", func() bool {
		runs := a.roomRuns(id)
		return len(runs) == 8 && !slices.ContainsFunc(runs, func(r warRoomRun) bool { return r.State != "ended" })
	})
	a.ok("room.post", fmt.Sprintf(`{"room_id":%q,"text":"Put it in the middleware."}`, id))
	a.refused("room.close", `{"room_id":"nope"}`, http.StatusBadRequest, "invalid")
	a.ok("room.decide", fmt.Sprintf(`{"room_id":%q,"decision":"Put it in the middleware."}`, id))

	decided := a.warRoom(id)
	require.Equal(t, "decided", decided.State)
	require.Equal(t, "owner", decided.Decision.By)
	a.refused("room.close", fmt.Sprintf(`{"room_id":%q}`, id), http.StatusConflict, "conflict")
	a.await("the owner's decision is a record", func() bool { return len(a.roomRecords(id)) == 1 })
	decidedBy, _ := a.roomRecord(a.roomRecords(id)[0].ID)
	require.Equal(t, "owner", decidedBy)
}

func TestRoomWalk_AnOverruleIsASecondRecordThatLinksTheFirstAndAnEscalatedOrClosedRoomHasNone(t *testing.T) {
	t.Parallel()
	_, a := newRoomWorld(t)
	id := a.openWarRoom("Where does the limiter live?")
	a.awaitWarRoom(id, "decided")
	a.await("the agreement is a record", func() bool { return a.warRoom(id).Decision.Record != "" })
	first := a.warRoom(id).Decision.Record
	time.Sleep(1100 * time.Millisecond)

	a.ok("room.decide", fmt.Sprintf(`{"room_id":%q,"decision":"Put the limiter in its own package."}`, id))

	a.await("the overrule is a second record", func() bool { return len(a.roomRecords(id)) == 2 })
	overruled := a.warRoom(id)
	require.Equal(t, first, overruled.Decision.Replaces)
	var second roomRecord
	for _, r := range a.roomRecords(id) {
		if r.ID != first {
			second = r
		}
	}
	decidedBy, body := a.roomRecord(second.ID)
	require.Equal(t, "owner", decidedBy)
	require.Contains(t, body, "This replaces [["+first+"]].")
	a.await("the room names the overrule's record", func() bool { return a.warRoom(id).Decision.Record == second.ID })

	escalated := a.openWarRoom("[deadlock] Which helper do we share?")
	a.awaitWarRoom(escalated, "escalated")
	a.ok("lane.hold", `{}`)
	closed := a.openWarRoom("Closed before it speaks")
	a.ok("room.close", fmt.Sprintf(`{"room_id":%q}`, closed))
	a.ok("lane.resume", `{}`)
	time.Sleep(500 * time.Millisecond)
	require.Empty(t, a.roomRecords(escalated), "a room sent to the owner has no record")
	require.Empty(t, a.roomRecords(closed), "a closed room has no record")
}

func TestRoomWalk_AnOwnerWhoClosesARoomWhileItWaitsStartsNoTurn(t *testing.T) {
	t.Parallel()
	_, a := newRoomWorld(t)
	a.ok("lane.hold", `{}`)
	id := a.openWarRoom("Where does the limiter live?")
	a.await("the room waits for the lane", func() bool { return a.warRoom(id).Waiting == "paused" })

	a.ok("room.close", fmt.Sprintf(`{"room_id":%q}`, id))
	a.ok("lane.resume", `{}`)

	closed := a.warRoom(id)
	require.Equal(t, "closed", closed.State)
	require.Equal(t, "owner", closed.ClosedBy)
	time.Sleep(500 * time.Millisecond)
	require.Empty(t, a.roomRuns(id), "a closed room starts no turn")
}

func TestRoomWalk_AHeldLaneMakesTheNextTurnWaitAndTheRoomGoesOnAfterTheLaneResumes(t *testing.T) {
	t.Parallel()
	_, a := newRoomWorld(t)
	id := a.openWarRoom("Where does the limiter live?")
	a.await("four statements are said", func() bool {
		if a.warRoom(id).Statements < 4 {
			return false
		}
		a.ok("lane.hold", `{}`)
		return true
	})

	a.await("the room says it waits for the lane", func() bool { return a.warRoom(id).Waiting == "paused" })
	held := a.warRoom(id)
	require.NotEqual(t, "decided", held.State)
	time.Sleep(300 * time.Millisecond)
	require.Equal(t, held.Statements, a.warRoom(id).Statements, "nothing is said while the lane is held")
	a.ok("lane.resume", `{}`)

	a.awaitWarRoom(id, "decided")
}

func TestRoomWalk_AClaudeThatCannotBeUsedMakesTheRoomWaitUntilItCan(t *testing.T) {
	t.Parallel()
	w, a := newRoomWorld(t)
	setFakeCheck(t, w.cfg.Home, "old")
	a.ok("runtime.check", `{}`)

	id := a.openWarRoom("Where does the limiter live?")
	a.await("the room says it waits for claude", func() bool { return a.warRoom(id).Waiting == "claude" })
	require.Empty(t, a.roomRuns(id))

	setFakeCheck(t, w.cfg.Home, "ok")
	a.ok("runtime.check", `{}`)

	a.awaitWarRoom(id, "decided")
}

func TestRoomWalk_ATurnThatLoopsIsStoppedByTheBreakerAndTheRoomGoesToTheOwnerWithItsReason(t *testing.T) {
	t.Parallel()
	_, a := newRoomWorld(t)

	id := a.openWarRoom("[loop] Where does the limiter live?")
	escalated := a.awaitWarRoom(id, "escalated")

	require.Contains(t, escalated.Ending, "Dinesh was stopped by a circuit breaker in turn 1: ")
	require.Contains(t, escalated.Ending, "identical tool calls failed or were refused in a row")
	require.Empty(t, escalated.Said)
	require.Len(t, a.roomRuns(id), 1, "a breaker's stop is never retried")
}

func TestRoomWalk_ASilentTurnRunsOnceMoreAndTheSecondSilenceGoesToTheOwner(t *testing.T) {
	t.Parallel()
	_, a := newRoomWorld(t)

	id := a.openWarRoom("[silent] Where does the limiter live?")
	escalated := a.awaitWarRoom(id, "escalated")

	require.Equal(t, "Gilfoyle did not speak in turn 2 twice.", escalated.Ending)
	require.Len(t, a.roomRuns(id), 3, "turn 1 once and turn 2 twice")
}

func TestRoomWalk_ALongFirstStatementIsRefusedAndTheShortOneInTheSameRunIsKept(t *testing.T) {
	t.Parallel()
	_, a := newRoomWorld(t)

	id := a.openWarRoom("[long] Where does the limiter live?")
	decided := a.awaitWarRoom(id, "decided")

	require.Equal(t, 60, len(strings.Fields(decided.Said[0].Text)))
	a.await("the runs are stopped", func() bool { return len(a.roomRuns(id)) == 8 })
}

func TestRoomWalk_AnEngineKilledInTurnFourContinuesAtTurnFourWithNoStatementTwice(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("builds and runs the engine")
	}
	root, home := newRoot(t)
	e := startRoomEngine(t, root, home)
	id := e.openWarRoom("[stall] Where does the limiter live?")
	once := filepath.Join(filepath.Dir(root), "warroom-once")
	e.await("turn 4 has started and its run has stalled", func() bool {
		_, stalled := os.Stat(once)
		return stalled == nil && e.warRoom(id).Statements == 3 && len(e.roomRuns(id)) == 4
	})

	e.crash()
	e = startRoomEngine(t, root, home)

	decided := e.awaitWarRoom(id, "decided")
	turns := map[int]int{}
	for _, said := range decided.Said {
		turns[said.Turn]++
	}
	for turn := 1; turn <= 8; turn++ {
		require.Equal(t, 1, turns[turn], "turn %d is said once", turn)
	}
	e.await("the run cut by the crash is ended", func() bool {
		runs := e.roomRuns(id)
		return len(runs) == 9 && !slices.ContainsFunc(runs, func(r warRoomRun) bool { return r.State != "ended" })
	})
	e.await("the decision is a record", func() bool { return len(e.roomRecords(id)) == 1 })
	require.NoError(t, e.terminate())
	e = startRoomEngine(t, root, home)
	e.await("the restarted engine lists the record", func() bool { return len(e.roomRecords(id)) == 1 })
	time.Sleep(1500 * time.Millisecond)
	require.Len(t, e.roomRecords(id), 1, "a second start writes nothing")
	require.NoError(t, e.terminate())
	names := roomEventNames(t, root, home, id)
	require.Zero(t, len(slices.DeleteFunc(slices.Clone(names), func(n string) bool { return n != "room.turn_failed" })), "a turn cut by a restart is not a failure: %v", names)
}
