package bridges

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/room"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

type refusingGate struct{ reason string }

func (g *refusingGate) Refusal() string { return g.reason }
func (g *refusingGate) Suspect()        {}

type quietRoom struct{}

func (quietRoom) Say(context.Context, domain.RunID, room.SayInput) (room.Ack, error) {
	return room.Ack{}, nil
}

func (quietRoom) Moderate(context.Context, domain.RunID, room.ModerateInput) (room.Ack, error) {
	return room.Ack{}, nil
}

func roomRunsOf(b *Bridges) roomRuns {
	return roomRuns{runs: b.Run, toolbox: b.Toolbox, workspaces: b.Workspaces, models: config.Defaults("", "").Models, live: b.Settings.Live}
}

func TestRoomRuns_PausedWhenTheLaneIsHeldOrTheRuntimeCheckRefusesAndNotOtherwise(t *testing.T) {
	b := envRecordingBridges(t)
	gate := &refusingGate{}
	b.Run.WithProvider(domain.RuntimeClaude, run.Provider{Gate: gate})
	for _, kind := range domain.RuntimeKinds[1:] {
		b.Run.WithProvider(kind, run.Provider{Gate: &refusingGate{reason: string(kind) + " is not installed"}})
	}
	rooms := roomRunsOf(b)
	require.False(t, rooms.Paused())

	b.Run.HoldLane()
	require.True(t, rooms.Paused(), "the owner's hold pauses the turn clock")
	require.NoError(t, b.Run.ResumeLane(t.Context()))
	require.False(t, rooms.Paused())

	gate.reason = "claude is signed out"
	require.True(t, rooms.Paused(), "a claude that cannot be used pauses it too")
	gate.reason = ""
	require.False(t, rooms.Paused())
}

func TestRoomRuns_AnIdleChatOfThePersonaDoesNotBlockItsTurnAndIsStoppedWhenTheTurnStarts(t *testing.T) {
	b := envRecordingBridges(t)
	rooms := roomRunsOf(b)
	chat, err := b.Thread.Send(t.Context(), "erlich", "hello")
	require.NoError(t, err)
	eventually.Until(t, func() bool {
		live, held, err := b.Run.LiveOf(t.Context(), "erlich")
		return err == nil && held && live.State == string(domain.RunStateLive) && !live.TurnRunning && live.Chat
	}, 30*time.Second, 10*time.Millisecond, "the chat run is idle")
	require.ErrorIs(t, b.Run.CanStart("erlich"), run.ErrPersonaBusy, "an idle chat holds the persona")
	require.NoError(t, rooms.CanStart(t.Context(), "erlich"), "but it does not block a room turn")
	name, err := domain.ParseName("Erlich")
	require.NoError(t, err)
	id, err := domain.ParseRunID(b.Environment.NewID())
	require.NoError(t, err)

	require.NoError(t, rooms.Start(t.Context(), room.StartTurn{
		RunID: id, Persona: domain.NewPersona("erlich", name, domain.RoleHost), Tier: domain.RoomTierFast, Folder: room.FolderPrefix + b.Environment.NewID() + "-3",
		Prompt: room.PromptMarker + " War room, turn 3 of 8.", Tool: room.ToolModerate, Agent: quietRoom{},
	}))
	t.Cleanup(func() { _ = b.Run.Stop(context.Background(), id.String()) })

	detail, err := b.Run.Detail(t.Context(), chat.RunID, 0, 1)
	require.NoError(t, err)
	require.Equal(t, string(domain.RunStateEnded), detail.Run.State, "the idle chat was stopped to make room for the turn")
	started, err := b.Run.Detail(t.Context(), id.String(), 0, 1)
	require.NoError(t, err)
	require.Equal(t, "erlich", started.Run.PersonaID)
	require.Equal(t, "haiku", started.Run.Model, "the fast tier")
}

func TestRoomRuns_ABusyPersonaWithoutAnIdleChatStillBlocksItsTurn(t *testing.T) {
	b := envRecordingBridges(t)
	rooms := roomRunsOf(b)
	busy, err := b.Thread.Send(t.Context(), "dinesh", "fake:interrupt wait")
	require.NoError(t, err)
	t.Cleanup(func() { _ = b.Run.Stop(context.Background(), busy.RunID) })
	eventually.Until(t, func() bool {
		live, held, err := b.Run.LiveOf(t.Context(), "dinesh")
		return err == nil && held && live.TurnRunning
	}, 30*time.Second, 10*time.Millisecond, "the run is mid turn")

	require.ErrorIs(t, rooms.CanStart(t.Context(), "dinesh"), run.ErrPersonaBusy)
}
