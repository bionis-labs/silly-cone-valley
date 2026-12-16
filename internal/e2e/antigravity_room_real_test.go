package e2e_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/usecases/room"
)

func TestRealAntigravity_AReviewPingPongRoomWithAntigravityPartiesEndsDecidedOrWithTheOwnerAndItsReferencesAreRealLines(t *testing.T) {
	requireRealCLI(t, "to run a seeded ping-pong, its war room (up to eight short runs) and one builder start against your Antigravity login")
	w := newRealRooms(t, "scv-e2e-real-antigravity-room")
	dispute := w.seedPingPong()
	for _, id := range []string{"dinesh", "gilfoyle"} {
		_, err := w.b.Roster.SetRuntime(t.Context(), id, "antigravity")
		require.NoError(t, err)
	}
	w.recoverWithARoomAlreadyOpen()
	taskID := dispute.task.ID()

	found, err := w.b.Room.Rooms(t.Context(), room.Filter{Task: taskID})
	require.NoError(t, err)
	opened := found.Rooms[0]
	require.Equal(t, "review_pingpong", opened.Kind)
	require.Equal(t, 2, opened.Attempt)
	require.True(t, opened.Conversed)
	require.Equal(t, []string{"dinesh", "gilfoyle"}, []string{opened.Parties[0].ID, opened.Parties[1].ID})

	view := w.awaitEnded(opened.ID)
	ledger := w.ledgerOf(opened.ID)
	w.logTranscript(view, ledger)
	w.requireWithinLimits(ledger)

	w.requireApprovalFree(ledger)
	w.requireRefsPointAtRealLines(ledger, func(path string) (string, string, string) { return dispute.clone, dispute.commit.String(), path })
	if firstMessage := w.requireOutcome(view, ledger, taskID, 2, dineshID); firstMessage != "" {
		require.Contains(t, firstMessage, "and the reviewer decided:")
		_, err := w.b.Goal.Cancel(t.Context(), dispute.goal.ID().String())
		require.NoError(t, err)
	}
}
