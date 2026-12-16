package room_test

import (
	"context"
	"path"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/room"
)

type heldTurns struct {
	mu    sync.Mutex
	asked []domain.Ask
}

func (h *heldTurns) Holds(context.Context) (domain.AskHolds, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return domain.HoldsOf(h.asked), nil
}

func (h *heldTurns) WaitedIn(_ context.Context, run domain.RunID) (bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.ContainsFunc(h.asked, func(a domain.Ask) bool { return a.WaitedIn(run) }), nil
}

func (h *heldTurns) askFrom(t *testing.T, c *call, blocking bool) {
	t.Helper()
	name := strings.TrimPrefix(path.Base(c.Req.Folder), room.FolderPrefix)
	id := domain.RoomID(name[:strings.LastIndex(name, "-")])
	in := domain.AskInput{Kind: domain.AskQuestion, Blocking: blocking, Body: domain.AskBody{Items: []domain.AskItem{{
		Header: "Helper", Question: "Which package keeps the helper?", Recommended: []string{"domain"},
		Options: []domain.AskOption{{Label: "domain", Description: "Pure code."}, {Label: "usecases", Description: "Next to its caller."}},
	}}}}
	a, _, err := domain.OpenAsk("a5c00000-0000-4000-8000-000000000002", domain.AskOrigin{Persona: c.Req.Persona.ID(), Run: c.Req.RunID, In: domain.AskedInRoom, Room: id}, in, time.Now())
	require.NoError(t, err)
	h.mu.Lock()
	defer h.mu.Unlock()
	h.asked = append(h.asked, a)
}

func (h *heldTurns) answer(t *testing.T) {
	t.Helper()
	h.mu.Lock()
	defer h.mu.Unlock()
	for i, a := range h.asked {
		if !a.Open() {
			continue
		}
		answered, _, err := a.Respond(domain.AskAnswer{Picks: []domain.AskPick{{Picked: []string{"domain"}}}}, time.Now())
		require.NoError(t, err)
		h.asked[i] = answered
	}
}

func TestRoom_APartyWhoWaitedAndWasAnsweredBeforeItsTurnEndedTakesTheTurnAgainInsteadOfFailingIt(t *testing.T) {
	r := newRig(t)
	holds := &heldTurns{}
	r.svc.WithAsks(holds)
	var first sync.Once
	r.runs.setScript(func(c *call) {
		asked := false
		if c.Turn == 1 {
			first.Do(func() {
				holds.askFrom(t, c, true)
				holds.answer(t)
				asked = true
			})
		}
		if asked {
			c.endWithoutTool()
			return
		}
		goodTurn(c)
	})

	view := r.open("Which helper do we share?")
	r.await(view.ID, "decided")

	require.Equal(t, 2, count1(r.runs.turnsStarted(), 1), "the turn that asked starts again for its answer")
	require.Zero(t, count(r.eventNames(view.ID), "room.turn_failed"))
}

func TestRoom_APartyWaitingForTheOwnersAnswerIsNoFailedTurnAndTheSameTurnStartsAgainWhenTheAnswerComes(t *testing.T) {
	r := newRig(t)
	holds := &heldTurns{}
	r.svc.WithAsks(holds)
	var first sync.Once
	r.runs.setScript(func(c *call) {
		asked := false
		if c.Turn == 1 {
			first.Do(func() {
				holds.askFrom(t, c, true)
				asked = true
			})
		}
		if asked {
			c.endWithoutTool()
			return
		}
		goodTurn(c)
	})

	view := r.open("Which helper do we share?")
	eventually.Until(t, func() bool { return r.state(view.ID).Waiting == room.WaitAnswer }, 10*time.Second, time.Millisecond, "the room says it waits for the owner's answer")
	require.Equal(t, []int{1}, r.runs.turnsStarted())
	require.Zero(t, count(r.eventNames(view.ID), "room.turn_failed"))

	holds.answer(t)
	r.svc.AsksChanged()

	r.await(view.ID, "decided")
	require.Equal(t, 2, count1(r.runs.turnsStarted(), 1), "the turn that asked starts again as the same turn")
	require.Zero(t, count(r.eventNames(view.ID), "room.turn_failed"))
}

func TestRoom_AQuestionThatDoesNotBlockLeavesASilentTurnAFailedTurn(t *testing.T) {
	r := newRig(t)
	holds := &heldTurns{}
	r.svc.WithAsks(holds)
	var first sync.Once
	r.runs.setScript(func(c *call) {
		asked := false
		if c.Turn == 1 {
			first.Do(func() {
				holds.askFrom(t, c, false)
				asked = true
			})
		}
		if asked {
			c.endWithoutTool()
			return
		}
		goodTurn(c)
	})

	view := r.open("Which helper do we share?")
	r.await(view.ID, "decided")

	require.Equal(t, 1, count(r.eventNames(view.ID), "room.turn_failed"))
}
