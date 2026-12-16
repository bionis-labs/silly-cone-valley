package contract

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func Progress(t *testing.T, newStore StoreFactory) {
	t.Helper()
	t.Run("a task's list and a persona's list come back as they were set, with their run and time", func(t *testing.T) { progressRoundTrip(t, newStore) })
	t.Run("a second list replaces the first and each list is one event", func(t *testing.T) { progressReplaced(t, newStore) })
	t.Run("a new conversation and a send-home clear the persona's list and leave the task's", func(t *testing.T) { progressCleared(t, newStore) })
	t.Run("a save of the task or the persona keeps its list", func(t *testing.T) { progressSurvivesSaves(t, newStore) })
	t.Run("only a task or a persona the store knows keeps a list", func(t *testing.T) { progressUnknownOwner(t, newStore) })
}

func progressList(texts ...string) []domain.ProgressItem {
	items := make([]domain.ProgressItem, len(texts))
	for i, text := range texts {
		items[i] = domain.ProgressItem{Text: text, State: domain.ProgressPending}
	}
	items[0].State = domain.ProgressDoing
	return items
}

func progressWorld(t *testing.T, newStore StoreFactory) (Store, workFixture, domain.Task) {
	t.Helper()
	s := newStore(t)
	require.NoError(t, s.Seed(t.Context(), team(t, 3)))
	w := newWork(t)
	seedProject(t, s, w)
	task := w.active(t, taskOne)
	require.NoError(t, s.SaveTask(t.Context(), task))
	return s, w, task
}

func progressRoundTrip(t *testing.T, newStore StoreFactory) {
	s, _, task := progressWorld(t, newStore)
	persona := team(t, 3)[1].ID()
	later := at.Add(3*time.Minute + 7*time.Nanosecond)
	taskItems := progressList("Write the cache tests", "Wire the cache \"quoted\" <tag> é")
	require.NoError(t, s.SetProgress(t.Context(), domain.ProgressSet{PersonaID: persona, RunID: sampleRunID, TaskID: task.ID(), Items: taskItems, At: at}))
	require.NoError(t, s.SetProgress(t.Context(), domain.ProgressSet{PersonaID: persona, RunID: "run-chat", Items: progressList("Answer Richard"), At: later}))

	tasks, err := s.TasksProgress(t.Context())
	require.NoError(t, err)
	require.Len(t, tasks, 1)
	require.Equal(t, taskItems, tasks[task.ID()].Items)
	require.Equal(t, domain.RunID(sampleRunID), tasks[task.ID()].Run)
	require.True(t, at.Equal(tasks[task.ID()].At))
	one, err := s.TaskProgress(t.Context(), task.ID())
	require.NoError(t, err)
	require.Equal(t, tasks[task.ID()].Items, one.Items)

	personas, err := s.PersonaProgress(t.Context())
	require.NoError(t, err)
	require.Len(t, personas, 1)
	require.Equal(t, progressList("Answer Richard"), personas[persona].Items)
	require.Equal(t, domain.RunID("run-chat"), personas[persona].Run)
	require.True(t, later.Equal(personas[persona].At), "nanoseconds survive storage, got %s", personas[persona].At)

	none, err := s.TaskProgress(t.Context(), taskTwo)
	require.NoError(t, err)
	require.False(t, none.Kept())
}

func progressReplaced(t *testing.T, newStore StoreFactory) {
	s, _, task := progressWorld(t, newStore)
	persona := team(t, 3)[1].ID()
	first := domain.ProgressSet{PersonaID: persona, RunID: sampleRunID, TaskID: task.ID(), Items: progressList("One", "Two", "Three"), At: at}
	second := domain.ProgressSet{PersonaID: persona, RunID: sampleRunID, TaskID: task.ID(), Items: []domain.ProgressItem{{Text: "One", State: domain.ProgressDone}}, At: at.Add(time.Minute)}
	require.NoError(t, s.SetProgress(t.Context(), first))
	require.NoError(t, s.SetProgress(t.Context(), second))

	got, err := s.TaskProgress(t.Context(), task.ID())
	require.NoError(t, err)
	require.Equal(t, second.Items, got.Items)

	entries, err := s.After(t.Context(), 0, 1000)
	require.NoError(t, err)
	var sets []domain.ProgressSet
	for _, e := range entries {
		if set, ok := e.Event.(domain.ProgressSet); ok {
			sets = append(sets, set)
		}
	}
	require.Len(t, sets, 2)
	require.Equal(t, first.Items, sets[0].Items)
	require.Equal(t, task.ID(), sets[1].TaskID)
	require.True(t, second.At.Equal(sets[1].At))
}

func progressCleared(t *testing.T, newStore StoreFactory) {
	s, _, task := progressWorld(t, newStore)
	cast := team(t, 3)
	chatty, leaving := cast[1], cast[2]
	session, err := domain.ParseSessionID("6f1d8a52-0b1e-4b7e-9a51-2f0c3c1d0a99")
	require.NoError(t, err)
	chatty, started, err := chatty.StartConversation(session, at)
	require.NoError(t, err)
	require.NoError(t, s.Save(t.Context(), chatty, started...))
	require.NoError(t, s.SetProgress(t.Context(), domain.ProgressSet{PersonaID: chatty.ID(), RunID: "run-chat", Items: progressList("Answer Richard"), At: at}))
	require.NoError(t, s.SetProgress(t.Context(), domain.ProgressSet{PersonaID: leaving.ID(), RunID: "run-leaving", Items: progressList("Pack up"), At: at}))
	require.NoError(t, s.SetProgress(t.Context(), domain.ProgressSet{PersonaID: leaving.ID(), RunID: sampleRunID, TaskID: task.ID(), Items: progressList("Finish the cache"), At: at}))

	ended, endedEvents := chatty.EndConversation(at.Add(time.Minute))
	require.NoError(t, s.Save(t.Context(), ended, endedEvents...))
	gone, goneEvents := leaving.GoHome(at.Add(time.Minute))
	require.NoError(t, s.Save(t.Context(), gone, goneEvents...))

	personas, err := s.PersonaProgress(t.Context())
	require.NoError(t, err)
	require.Empty(t, personas)
	kept, err := s.TaskProgress(t.Context(), task.ID())
	require.NoError(t, err)
	require.Equal(t, progressList("Finish the cache"), kept.Items, "a task keeps its last list whoever leaves")
}

func progressSurvivesSaves(t *testing.T, newStore StoreFactory) {
	s, w, task := progressWorld(t, newStore)
	persona := team(t, 3)[1]
	require.NoError(t, s.SetProgress(t.Context(), domain.ProgressSet{PersonaID: persona.ID(), RunID: sampleRunID, TaskID: task.ID(), Items: progressList("Finish the cache"), At: at}))
	require.NoError(t, s.SetProgress(t.Context(), domain.ProgressSet{PersonaID: persona.ID(), RunID: "run-chat", Items: progressList("Answer Richard"), At: at}))

	_, err := s.UpdateTask(t.Context(), task.ID(), func(domain.Task) (domain.Task, []domain.Event, error) {
		return w.verifying(t, taskOne), nil, nil
	})
	require.NoError(t, err)
	require.NoError(t, s.SaveTask(t.Context(), w.done(t, taskOne)))
	rename(t, s, persona, "Dinesh C.")

	kept, err := s.TaskProgress(t.Context(), task.ID())
	require.NoError(t, err)
	require.Equal(t, progressList("Finish the cache"), kept.Items, "a finished task keeps its last list")
	personas, err := s.PersonaProgress(t.Context())
	require.NoError(t, err)
	require.Equal(t, progressList("Answer Richard"), personas[persona.ID()].Items)
}

func progressUnknownOwner(t *testing.T, newStore StoreFactory) {
	s, _, _ := progressWorld(t, newStore)
	require.NoError(t, s.SetProgress(t.Context(), domain.ProgressSet{PersonaID: "nobody", RunID: "run-x", Items: progressList("Ghost work"), At: at}))
	require.NoError(t, s.SetProgress(t.Context(), domain.ProgressSet{PersonaID: "nobody", RunID: "run-x", TaskID: taskTwo, Items: progressList("Ghost task"), At: at}))

	personas, err := s.PersonaProgress(t.Context())
	require.NoError(t, err)
	require.Empty(t, personas)
	tasks, err := s.TasksProgress(t.Context())
	require.NoError(t, err)
	require.Empty(t, tasks)
}
