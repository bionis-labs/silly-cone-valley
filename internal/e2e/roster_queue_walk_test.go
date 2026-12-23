package e2e_test

import (
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
)

func (w *taskWorld) persona(t *testing.T, id string) (roster.PersonaView, bool) {
	t.Helper()
	list, err := w.b.Roster.List(t.Context())
	require.NoError(t, err)
	i := slices.IndexFunc(list.Personas, func(p roster.PersonaView) bool { return p.ID == id })
	if i < 0 {
		return roster.PersonaView{}, false
	}
	return list.Personas[i], true
}

func (w *taskWorld) liveHostRun(t *testing.T, not string) hostRecord {
	t.Helper()
	var live hostRecord
	eventually.Until(t, func() bool {
		for _, r := range w.hostRecords(t) {
			if r.id != not && r.state == "live" {
				live = r
				return true
			}
		}
		return false
	}, time.Minute, 50*time.Millisecond, "the host's planning run goes live")
	return live
}

func TestRosterQueueWalk_MakeHostWhileTheHostPlansWaitsSurvivesARestartAndHappensWhenPlanningEnds(t *testing.T) {
	t.Parallel()
	w := newHostWorld(t, "hostsleep")
	submitted := w.submitGoal(t)
	first := w.liveHostRun(t, "")

	change, err := w.b.Roster.MakeHost(t.Context(), roster.MakeHostInput{PersonaID: "jared"})

	require.NoError(t, err)
	require.Equal(t, []string{"Erlich"}, change.WaitingFor)
	jared, _ := w.persona(t, "jared")
	require.Equal(t, "pm", jared.Role)
	require.Equal(t, "pm", jared.HostSwapRole, "Jared waits to become host, and Erlich will take Jared's role")
	erlich, _ := w.persona(t, "erlich")
	require.Equal(t, "host", erlich.Role)

	w.restart(t)
	second := w.liveHostRun(t, first.id)
	jared, _ = w.persona(t, "jared")
	require.Equal(t, "pm", jared.HostSwapRole, "the swap that waits is kept across a restart")
	eventually.Never(t, func() bool {
		erlich, _ := w.persona(t, "erlich")
		return erlich.Role != "host"
	}, time.Second, 100*time.Millisecond, "nothing swaps while the restarted engine plans again")

	require.NoError(t, w.b.Run.Stop(t.Context(), second.id))
	w.awaitPlanFailure(t, submitted.ID)

	eventually.Until(t, func() bool {
		jared, _ := w.persona(t, "jared")
		return jared.Role == "host"
	}, time.Minute, 50*time.Millisecond, "the swap happens by itself once the host is free")
	jared, _ = w.persona(t, "jared")
	erlich, _ = w.persona(t, "erlich")
	require.Empty(t, jared.HostSwapRole)
	require.Equal(t, "pm", erlich.Role)
}

func TestRosterQueueWalk_SendHomeWhileABuilderRunsWaitsAndTheyLeaveWhenTheRunEndsWhileTheTaskCarriesOn(t *testing.T) {
	t.Parallel()
	f := newFloor(t, []floorTask{{key: "x"}})
	f.b.Schedule.Kick()
	started := f.awaitLive(t, "x")
	builder := started.Persona

	waiting, err := f.b.Roster.SendHome(t.Context(), roster.SendHomeInput{PersonaID: builder})

	require.NoError(t, err)
	require.True(t, waiting.GoingHome)
	require.False(t, waiting.Dismissed)
	on, still := f.persona(t, builder)
	require.True(t, still, "they stay on the floor while their run is live")
	require.True(t, on.GoingHome)

	f.deliver(t, "x", "x.txt")

	eventually.Until(t, func() bool {
		_, still := f.persona(t, builder)
		return !still
	}, time.Minute, 50*time.Millisecond, "they go home by themselves when the run ends")
	f.awaitState(t, "x", "done")
	list, err := f.b.Roster.List(t.Context())
	require.NoError(t, err)
	require.True(t, slices.ContainsFunc(list.Hirable, func(h roster.HirableView) bool { return h.ID == builder && h.Dismissed }))
}

func TestRosterQueueWalk_ABuilderAskedToChangeRoleFinishesTheTaskAsABuilderThenChangesAndGetsNoMoreBuildingWork(t *testing.T) {
	t.Parallel()
	f := newFloor(t, []floorTask{{key: "x"}, {key: "y", deps: []string{"x"}}})
	f.b.Schedule.Kick()
	builder := f.awaitLive(t, "x").Persona

	waiting, err := f.b.Roster.SetRole(t.Context(), builder, "qa")

	require.NoError(t, err)
	require.Equal(t, "builder", waiting.Role)
	require.Equal(t, "qa", waiting.NextRole)

	f.deliver(t, "x", "x.txt")

	eventually.Until(t, func() bool {
		on, _ := f.persona(t, builder)
		return on.Role == "qa" && on.NextRole == ""
	}, time.Minute, 50*time.Millisecond, "the role changes by itself when their work ends")
	f.awaitState(t, "x", "done")
	require.NotEqual(t, builder, f.awaitLive(t, "y").Persona, "the next code task goes to a builder")
}

func TestRosterQueueWalk_SendingTheWaitingHostHomeDropsTheSwapAndCancelKeepsThemOnTheFloorAfterTheirRun(t *testing.T) {
	t.Parallel()
	f := newFloor(t, []floorTask{{key: "x"}})
	f.b.Schedule.Kick()
	started := f.awaitLive(t, "x")
	builder := started.Persona

	change, err := f.b.Roster.MakeHost(t.Context(), roster.MakeHostInput{PersonaID: builder})
	require.NoError(t, err)
	require.Len(t, change.WaitingFor, 1, "the swap waits for the builder's task")
	queued, err := f.b.Roster.SendHome(t.Context(), roster.SendHomeInput{PersonaID: builder})
	require.NoError(t, err)
	require.True(t, queued.GoingHome)
	require.Empty(t, queued.HostSwapRole, "someone going home does not wait to become host")

	kept, err := f.b.Roster.CancelPending(t.Context(), builder)
	require.NoError(t, err)
	require.False(t, kept.GoingHome)

	f.deliver(t, "x", "x.txt")
	f.awaitState(t, "x", "done")
	eventually.Never(t, func() bool {
		on, still := f.persona(t, builder)
		return !still || on.Role == "host"
	}, 2*time.Second, 100*time.Millisecond, "a cancelled send-home and a dropped swap stay cancelled and dropped after the run ends")
	erlich, _ := f.persona(t, "erlich")
	require.Equal(t, "host", erlich.Role)
}

func (w *taskWorld) chatDone(t *testing.T, persona string) string {
	t.Helper()
	sent, err := w.b.Thread.Send(t.Context(), persona, "hello")
	require.NoError(t, err)
	w.awaitTurns(t, sent.RunID, 1)
	return sent.RunID
}

func (w *taskWorld) stateOfRun(t *testing.T, runID string) string {
	t.Helper()
	detail, err := w.b.Run.Detail(t.Context(), runID, 0, 1)
	require.NoError(t, err)
	return detail.Run.State
}

func (w *taskWorld) said(t *testing.T, runID, text string) bool {
	t.Helper()
	detail, err := w.b.Run.Detail(t.Context(), runID, 0, 1000)
	require.NoError(t, err)
	for _, e := range detail.Events {
		if message, ok := e.Event.(domain.RunMessage); ok && message.Text == text {
			return true
		}
	}
	return false
}

func TestRosterQueueWalk_AnIdleChatWithTheHostOrTheIncomingPersonaDoesNotHoldMakeHost(t *testing.T) {
	t.Parallel()
	w := newHostWorld(t, "hostplan")
	hostChat := w.chatDone(t, "erlich")
	incomingChat := w.chatDone(t, "jared")

	change, err := w.b.Roster.MakeHost(t.Context(), roster.MakeHostInput{PersonaID: "jared"})

	require.NoError(t, err)
	require.Empty(t, change.WaitingFor, "a finished reply is not work")
	require.Equal(t, "host", change.NewHost.Role)
	jared, _ := w.persona(t, "jared")
	require.Equal(t, "host", jared.Role)
	require.Equal(t, "ended", w.stateOfRun(t, hostChat), "the host's idle chat was stopped")
	require.Equal(t, "ended", w.stateOfRun(t, incomingChat), "the incoming persona's idle chat was stopped")
}

func TestRosterQueueWalk_AnIdleChatDoesNotHoldSendHome(t *testing.T) {
	t.Parallel()
	w := newHostWorld(t, "hostplan")
	chat := w.chatDone(t, "jared")

	sent, err := w.b.Roster.SendHome(t.Context(), roster.SendHomeInput{PersonaID: "jared"})

	require.NoError(t, err)
	require.True(t, sent.Dismissed, "they go home at once")
	require.False(t, sent.GoingHome)
	_, still := w.persona(t, "jared")
	require.False(t, still)
	require.Equal(t, "ended", w.stateOfRun(t, chat))
}

func TestRosterQueueWalk_MakeHostWhileTheHostIsMidReplyWaitsAndHappensWhenTheTurnEnds(t *testing.T) {
	t.Parallel()
	w := newHostWorld(t, "hostplan")
	chat := w.chatDone(t, "erlich")
	require.NoError(t, w.b.Run.Send(t.Context(), chat, "fake:interrupt go"))
	eventually.Until(t, func() bool { return w.said(t, chat, "past the init window, waiting for an interrupt") }, time.Minute, 50*time.Millisecond, "the host is mid-reply")

	change, err := w.b.Roster.MakeHost(t.Context(), roster.MakeHostInput{PersonaID: "jared"})

	require.NoError(t, err)
	require.Equal(t, []string{"Erlich"}, change.WaitingFor)
	eventually.Never(t, func() bool {
		jared, _ := w.persona(t, "jared")
		return jared.Role == "host"
	}, time.Second, 100*time.Millisecond, "nothing swaps while the host replies")

	_, err = w.b.Run.Interrupt(t.Context(), chat)
	require.NoError(t, err)

	eventually.Until(t, func() bool {
		jared, _ := w.persona(t, "jared")
		return jared.Role == "host"
	}, time.Minute, 50*time.Millisecond, "the swap happens by itself once the reply ends")
	erlich, _ := w.persona(t, "erlich")
	require.Equal(t, "pm", erlich.Role)
}

func TestRosterQueueWalk_SendHomeOfABuilderWhoseRunARestartStoppedWaitsForTheResumedRunAndTheTaskFinishes(t *testing.T) {
	t.Parallel()
	f := newFloor(t, []floorTask{{key: "x"}})
	f.b.Schedule.Kick()
	first := f.awaitLive(t, "x")
	builder := first.Persona
	waiting, err := f.b.Roster.SendHome(t.Context(), roster.SendHomeInput{PersonaID: builder})
	require.NoError(t, err)
	require.True(t, waiting.GoingHome)

	f.restart(t)

	eventually.Until(t, func() bool { return f.runEvents(t, "x", "run.resumed") == 1 }, time.Minute, 50*time.Millisecond, "the run comes back by itself, it is %s", f.runState(t, "x"))
	on, still := f.persona(t, builder)
	require.True(t, still, "a stopped run they will resume holds them on the floor")
	require.True(t, on.GoingHome)
	require.Equal(t, first.Run, f.get(t, "x").Run)

	f.deliver(t, "x", "x.txt")
	f.awaitState(t, "x", "done")
	eventually.Until(t, func() bool {
		_, still := f.persona(t, builder)
		return !still
	}, time.Minute, 50*time.Millisecond, "they go home once the resumed run ends")
}
