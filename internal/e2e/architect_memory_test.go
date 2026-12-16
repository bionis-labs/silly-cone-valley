package e2e_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/domain"
)

type workedRun struct {
	persona      domain.PersonaID
	session      domain.SessionID
	conversation domain.SessionID
	compactions  []string
}

func runOfTask(t *testing.T, w *taskWorld, tl timeline, key string) workedRun {
	t.Helper()
	started := tl.started(key)[0]
	detail, err := w.b.Run.Detail(t.Context(), started.RunID.String(), 0, 1000)
	require.NoError(t, err)
	persona, err := w.store.Get(t.Context(), domain.PersonaID(detail.Run.PersonaID))
	require.NoError(t, err)
	got := workedRun{persona: persona.ID(), session: domain.SessionID(detail.Run.Session), conversation: persona.Conversation()}
	for _, e := range detail.Events {
		if c, ok := e.Event.(domain.RunCompacted); ok {
			got.compactions = append(got.compactions, c.Result)
		}
	}
	return got
}

func talkTo(t *testing.T, w *taskWorld, persona string) domain.SessionID {
	t.Helper()
	talk, err := w.b.Thread.Send(t.Context(), persona, "hello")
	require.NoError(t, err)
	w.awaitTurns(t, talk.RunID, 1)
	conversation := w.threadOf(t, persona).Conversation
	require.NotEmpty(t, conversation, "the first turn opens %s's conversation", persona)
	require.NoError(t, w.b.Run.Stop(t.Context(), talk.RunID))
	return domain.SessionID(conversation)
}

func runDocumentsGoal(t *testing.T, tune func(*config.Config)) (*taskWorld, timeline, map[string]domain.SessionID) {
	t.Helper()
	w := newTaskWorldTuned(t, true, tune, "SCV_FAKE_CLAUDE=documents")
	chats := map[string]domain.SessionID{"richard": talkTo(t, w, "richard"), "dinesh": talkTo(t, w, "dinesh")}
	a := serveAPI(t, w)
	submitted := a.submit(w)
	a.awaitGoal(submitted.ID, "proposed")
	a.ok("goal.approve", fmt.Sprintf(`{"goal_id":%q}`, submitted.ID))
	a.awaitGoal(submitted.ID, "ready_to_ship")
	var page kindedGoalPage
	a.get("/api/v1/snapshot/goal/"+submitted.ID, &page)
	ids := map[string]string{}
	for _, tk := range page.Goal.Tasks {
		ids[tk.Key] = tk.TaskID
	}
	return w, w.timelineOf(t, submitted.ID, ids), chats
}

func TestArchitectMemory_RichardsTaskRunResumesHisChatConversationAndIsCompactedExactlyLikeABuildersByDefault(t *testing.T) {
	t.Parallel()
	w, tl, chats := runDocumentsGoal(t, nil)

	richard := runOfTask(t, w, tl, "contract")
	builder := runOfTask(t, w, tl, "limiter")

	require.Equal(t, domain.PersonaID("richard"), richard.persona)
	require.Equal(t, chats["richard"], richard.session, "the architect's task run is his one conversation")
	require.Equal(t, chats[builder.persona.String()], builder.session, "so is a builder's")
	require.NotEmpty(t, builder.compactions, "a builder's conversation is compacted after its task")
	require.Equal(t, builder.compactions, richard.compactions, "and so is the architect's")
}

func TestArchitectMemory_WithBuilderMemoryOffNeitherRichardNorABuilderResumesItsChatConversation(t *testing.T) {
	t.Parallel()
	w, tl, chats := runDocumentsGoal(t, func(cfg *config.Config) { cfg.BuilderMemory = false })

	richard := runOfTask(t, w, tl, "contract")
	builder := runOfTask(t, w, tl, "limiter")

	require.NotEqual(t, chats["richard"], richard.session, "the architect's task run is fresh")
	require.NotEqual(t, chats[builder.persona.String()], builder.session)
	require.Empty(t, richard.compactions)
	require.Empty(t, builder.compactions)
}
