package e2e_test

import (
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/thread"
)

func (w *taskWorld) threadOf(t *testing.T, persona string) thread.View {
	t.Helper()
	view, err := w.b.Thread.Thread(t.Context(), persona)
	require.NoError(t, err)
	return view
}

func (w *taskWorld) awaitTurns(t *testing.T, runID string, turns int) {
	t.Helper()
	eventually.Until(t, func() bool {
		detail, err := w.b.Run.Detail(t.Context(), runID, 0, 1)
		require.NoError(t, err)
		return detail.Run.Turns >= turns && !detail.Run.TurnRunning
	}, time.Minute, 50*time.Millisecond, "the run has not finished %d turns", turns)
}

func kinds(items []thread.Item) []string {
	var out []string
	for _, item := range items {
		out = append(out, item.Kind)
	}
	return out
}

func TestThreadWalk_ATalkAndAGoalShareTheHostsConversationAndAnotherTalkContinuesIt(t *testing.T) {
	t.Parallel()
	w := newHostWorld(t, "hostplan")

	talk, err := w.b.Thread.Send(t.Context(), "erlich", "hello Erlich")
	require.NoError(t, err)
	require.False(t, talk.Queued)
	w.awaitTurns(t, talk.RunID, 1)
	conversation := w.threadOf(t, "erlich").Conversation
	require.NotEmpty(t, conversation, "the first completed turn opens the host's conversation")

	submitted := w.submitGoal(t)
	proposed := w.awaitGoal(t, submitted.ID, "proposed")
	require.Len(t, proposed.Plan.Items, 5)
	chat, err := w.b.Run.Detail(t.Context(), talk.RunID, 0, 1)
	require.NoError(t, err)
	require.Equal(t, "ended", chat.Run.State, "planning took over the idle chat run instead of waiting for it")
	require.Equal(t, "stopped", chat.Run.EndedAs)

	view := w.threadOf(t, "erlich")
	require.Equal(t, conversation, view.Conversation, "planning is a turn of the same conversation")
	require.Contains(t, kinds(view.Items), thread.ItemGoal)
	require.Equal(t, thread.ItemOwner, view.Items[0].Kind)
	require.Equal(t, "hello Erlich", view.Items[0].Text)

	again, err := w.b.Thread.Send(t.Context(), "erlich", "and now?")
	require.NoError(t, err)
	eventually.Until(t, func() bool { return !slices.Contains(kinds(w.threadOf(t, "erlich").Items), thread.ItemQueued) }, time.Minute, 50*time.Millisecond, "the message is still waiting for the host")
	final := w.threadOf(t, "erlich")
	require.Equal(t, conversation, final.Conversation)
	var owner []string
	for _, item := range final.Items {
		if item.Kind == thread.ItemOwner {
			owner = append(owner, item.Text)
		}
	}
	require.Equal(t, []string{"hello Erlich", "and now?"}, owner[len(owner)-2:])
	_ = again
}

func TestThreadWalk_APersonaSavesANoteAndRecallsItAndAHostReadsAnotherPersonasLogButABuilderCannot(t *testing.T) {
	t.Parallel()
	w := newHostWorld(t, "hostplan")
	talk, err := w.b.Thread.Send(t.Context(), "erlich", "hello Erlich")
	require.NoError(t, err)
	w.awaitTurns(t, talk.RunID, 1)

	require.NoError(t, w.b.Run.Send(t.Context(), talk.RunID, `fake:mcp memory_save {"title":"Habits","text":"The owner likes small tasks."}`))
	w.awaitTurns(t, talk.RunID, 2)
	require.NoError(t, w.b.Run.Send(t.Context(), talk.RunID, `fake:mcp memory_recall {"query":"small tasks"}`))
	w.awaitTurns(t, talk.RunID, 3)
	require.NoError(t, w.b.Run.Send(t.Context(), talk.RunID, `fake:mcp memory_recall {"persona":"dinesh"}`))
	w.awaitTurns(t, talk.RunID, 4)

	texts, _ := w.runTexts(t, talk.RunID)
	require.True(t, hasText(texts, "Saved the note"), "%v", texts)
	require.True(t, hasText(texts, "The owner likes small tasks."), "the host recalls its own note: %v", texts)
	require.True(t, hasText(texts, "Memory of dinesh (builder)"), "a host may read a builder's memory: %v", texts)
	notes, err := w.b.Memory.Notes(t.Context(), "erlich")
	require.NoError(t, err)
	require.Len(t, notes, 1)
	require.Equal(t, "Habits", notes[0].Title)
	teammate, err := w.b.Memory.Recall(t.Context(), "bighead", "erlich", "")
	require.NoError(t, err, "a builder reads another persona's memory")
	require.Len(t, teammate.Notes, 1)
	_, err = w.b.Memory.Recall(t.Context(), "bighead", "nobody", "")
	require.ErrorIs(t, err, domain.ErrNotFound)
}

func TestThreadWalk_AChatRunResumedAfterAnEngineRestartStillHasItsMemoryTools(t *testing.T) {
	t.Parallel()
	w := newHostWorld(t, "hostplan")
	talk, err := w.b.Thread.Send(t.Context(), "erlich", "hello Erlich")
	require.NoError(t, err)
	w.awaitTurns(t, talk.RunID, 1)

	w.restart(t)
	_, err = w.b.Run.Resume(t.Context(), talk.RunID)
	require.NoError(t, err)
	eventually.Until(t, func() bool {
		detail, err := w.b.Run.Detail(t.Context(), talk.RunID, 0, 1)
		return err == nil && detail.Run.State == "live"
	}, time.Minute, 50*time.Millisecond, "the chat run is live again")
	require.NoError(t, w.b.Run.Send(t.Context(), talk.RunID, `fake:mcp memory_save {"title":"After restart","text":"Still here."}`))

	eventually.Until(t, func() bool {
		notes, err := w.b.Memory.Notes(t.Context(), "erlich")
		return err == nil && len(notes) == 1
	}, time.Minute, 50*time.Millisecond, "the resumed run can still call memory_save")
}

func TestThreadWalk_TheHostSuggestsAGoalInTheTalkAndTheOwnerAcceptsItOnAProjectOrDismissesIt(t *testing.T) {
	t.Parallel()
	w := newHostWorld(t, "hostplan")
	talk, err := w.b.Thread.Send(t.Context(), "erlich", "we should ship a logo")
	require.NoError(t, err)
	w.awaitTurns(t, talk.RunID, 1)

	require.NoError(t, w.b.Run.Send(t.Context(), talk.RunID, `fake:mcp goal_suggest {"brief":"Add a logo to the landing page"}`))
	w.awaitTurns(t, talk.RunID, 2)
	require.NoError(t, w.b.Run.Send(t.Context(), talk.RunID, `fake:mcp goal_suggest {"brief":"Write the launch post"}`))
	w.awaitTurns(t, talk.RunID, 3)

	view := w.threadOf(t, "erlich")
	require.Len(t, view.Suggestions, 2, "both suggestions wait on the host's page")
	require.Equal(t, "Add a logo to the landing page", view.Suggestions[0].Brief)

	require.NoError(t, w.b.Suggestion.Dismiss(t.Context(), "erlich", view.Suggestions[1].ID))
	started, err := w.b.Suggestion.Accept(t.Context(), "erlich", view.Suggestions[0].ID, w.project)
	require.NoError(t, err)
	require.Equal(t, "Add a logo to the landing page", w.goalView(t, started.ID).Brief)
	require.Empty(t, w.threadOf(t, "erlich").Suggestions)
	w.awaitGoal(t, started.ID, "proposed")
}
