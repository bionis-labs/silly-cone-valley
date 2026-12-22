package e2e_test

import (
	"encoding/json/v2"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/bridges"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/internal/fakeclock"
)

type snoozeWorld struct {
	w        *taskWorld
	a        *api
	firebase *fakeFirebase
	clock    *fakeclock.Clock
}

func newSnoozeWorld(t *testing.T) *snoozeWorld {
	t.Helper()
	firebase := newFakeFirebase(t)
	clock := fakeclock.New(time.Now())
	options := []bridges.Option{bridges.WithPushEndpoints(firebase.endpoints()), bridges.WithPushInterval(pushLook), bridges.WithStandupClock(clock)}
	w := newTaskWorldLogged(t, true, nil, options, nil, "SCV_FAKE_CLAUDE=autoapprove")
	a := serveAPI(t, w)
	enablePush(t, w, a)
	a.ok("notify.set", `{"disabled":[],"quiet":""}`)
	return &snoozeWorld{w: w, a: a, firebase: firebase, clock: clock}
}

func (s *snoozeWorld) askForApproval(t *testing.T) string {
	t.Helper()
	s.a.ok("thread.send", `{"persona_id":"dinesh","text":"fake:regular ask Bash {\"command\":\"make deploy\"}"}`)
	var card string
	eventually.Until(t, func() bool {
		desk, err := s.w.b.Run.Snapshot(t.Context())
		require.NoError(t, err)
		for _, r := range desk.Runs {
			if r.PersonaID == "dinesh" && len(r.Approvals) == 1 {
				card = r.Approvals[0].ID
				return true
			}
		}
		return false
	}, time.Minute, 20*time.Millisecond, "the approval card opens")
	return card
}

func (s *snoozeWorld) stillWaiting(t *testing.T, card string) {
	t.Helper()
	desk, err := s.w.b.Run.Snapshot(t.Context())
	require.NoError(t, err)
	for _, r := range desk.Runs {
		for _, approval := range r.Approvals {
			if approval.ID == card {
				require.True(t, r.Waiting, "a snoozed card leaves its run waiting")
				return
			}
		}
	}
	t.Fatalf("the card %s is not open any more", card)
}

func (s *snoozeWorld) snooze(t *testing.T, key, choice string) time.Time {
	t.Helper()
	var answer struct {
		Result struct {
			Key   string    `json:"key"`
			Until time.Time `json:"until"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal(s.a.ok("need.snooze", fmt.Sprintf(`{"key":%q,"for":%q}`, key, choice)), &answer))
	require.Equal(t, key, answer.Result.Key)
	return answer.Result.Until
}

func TestSnoozeWalk_ASnoozedCardIsHiddenAndQuietAndStillWaitingThenAnnouncedOnceWhenTheHourIsOverAndWakeNowAnnouncesItOnce(t *testing.T) {
	t.Parallel()
	s := newSnoozeWorld(t)
	card := s.askForApproval(t)
	key := "approval:" + card
	s.firebase.awaitPushes(t, 1)
	s.firebase.stillPushes(t, 1)

	until := s.snooze(t, key, "hour")

	require.True(t, s.clock.Now().Add(time.Hour).Equal(until), "the engine worked out the time")
	require.NotContains(t, s.a.needs(), key)
	s.stillWaiting(t, card)
	s.firebase.stillPushes(t, 1)

	s.clock.Advance(time.Hour)
	require.Contains(t, s.a.needs(), key)
	s.firebase.awaitPushes(t, 2)
	s.firebase.stillPushes(t, 2)

	s.snooze(t, key, "four_hours")
	require.NotContains(t, s.a.needs(), key)
	s.firebase.stillPushes(t, 2)
	s.a.ok("need.wake", fmt.Sprintf(`{"key":%q}`, key))
	require.Contains(t, s.a.needs(), key)
	s.firebase.awaitPushes(t, 3)
	s.firebase.stillPushes(t, 3)
	s.stillWaiting(t, card)
}

func TestSnoozeWalk_ASnoozeSetInQuietHoursStaysQuietWhenQuietEndsAndPostsWhenTheHourIsOver(t *testing.T) {
	t.Parallel()
	s := newSnoozeWorld(t)
	s.a.ok("notify.set", fmt.Sprintf(`{"disabled":[],"quiet":%q}`, quietAround(time.Now())))
	card := s.askForApproval(t)
	key := "approval:" + card
	s.firebase.stillPushes(t, 0)

	s.snooze(t, key, "hour")
	require.NotContains(t, s.a.needs(), key)
	s.a.ok("notify.set", `{"disabled":[],"quiet":""}`)
	s.firebase.stillPushes(t, 0)
	s.stillWaiting(t, card)

	s.clock.Advance(time.Hour)
	require.Contains(t, s.a.needs(), key)
	s.firebase.awaitPushes(t, 1)
	s.firebase.stillPushes(t, 1)
}

func TestSnoozeWalk_ASnoozeEndsWithItsNeedSoItCannotHideALaterNeedWithTheSameKey(t *testing.T) {
	t.Parallel()
	s := newSnoozeWorld(t)
	card := s.askForApproval(t)
	key := "approval:" + card
	s.snooze(t, key, "four_hours")

	s.a.ok("approval.decide", fmt.Sprintf(`{"approval_id":%q,"decision":"deny","note":""}`, card))

	eventually.Until(t, func() bool {
		var list struct {
			Snoozes []struct {
				Key string `json:"key"`
			} `json:"snoozes"`
		}
		s.a.get("/api/v1/snapshot/snoozes", &list)
		return len(list.Snoozes) == 0
	}, time.Minute, 50*time.Millisecond, "the snooze goes with its card")
	require.NotContains(t, s.a.needs(), key)
	require.Equal(t, 1, s.w.eventCount(t, "need.woken"))
}
