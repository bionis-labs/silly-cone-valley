package progress_test

import (
	"context"
	"maps"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/progress"
)

var noon = time.Date(2026, 12, 8, 15, 0, 0, 0, time.UTC)

type places map[domain.RunID]domain.AskOrigin

func (p places) OriginOf(_ context.Context, id domain.RunID) (domain.AskOrigin, error) {
	o, ok := p[id]
	if !ok {
		return domain.AskOrigin{}, domain.NotFound("run", id)
	}
	return o, nil
}

const (
	taskOne     domain.TaskID = "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a01"
	taskTwo     domain.TaskID = "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a02"
	taskRun     domain.RunID  = "run-task"
	nextRun     domain.RunID  = "run-task-next"
	researchRun domain.RunID  = "run-research"
	chatRun     domain.RunID  = "run-chat"
	reviewRun   domain.RunID  = "run-review"
	planRun     domain.RunID  = "run-plan"
	roomRun     domain.RunID  = "run-room"
)

type lists struct {
	sets     []domain.ProgressSet
	tasks    map[domain.TaskID]domain.Progress
	personas map[domain.PersonaID]domain.Progress
}

func (l *lists) SetProgress(_ context.Context, set domain.ProgressSet) error {
	l.sets = append(l.sets, set)
	mark, _ := domain.ProgressAfter(set)
	if mark.Task != "" {
		l.tasks[mark.Task] = mark.List
		return nil
	}
	l.personas[mark.Persona] = mark.List
	return nil
}

func (l *lists) PersonaProgress(context.Context) (map[domain.PersonaID]domain.Progress, error) {
	return maps.Clone(l.personas), nil
}

func (l *lists) TasksProgress(context.Context) (map[domain.TaskID]domain.Progress, error) {
	return maps.Clone(l.tasks), nil
}

func (l *lists) TaskProgress(_ context.Context, id domain.TaskID) (domain.Progress, error) {
	return l.tasks[id], nil
}

func rig(t *testing.T) (*progress.Service, *lists) {
	t.Helper()
	store := &lists{tasks: map[domain.TaskID]domain.Progress{}, personas: map[domain.PersonaID]domain.Progress{}}
	at := noon
	clock := func() time.Time { at = at.Add(time.Minute); return at }
	where := places{
		taskRun:     {Persona: "dinesh", Run: taskRun, In: domain.AskedInTask, Task: taskOne, Goal: "goal-1"},
		nextRun:     {Persona: "gilfoyle", Run: nextRun, In: domain.AskedInTask, Task: taskOne, Goal: "goal-1"},
		researchRun: {Persona: "laurie", Run: researchRun, In: domain.AskedInResearch, Task: taskTwo},
		chatRun:     {Persona: "dinesh", Run: chatRun, In: domain.AskedInConversation},
		reviewRun:   {Persona: "gilfoyle", Run: reviewRun, In: domain.AskedInReview, Task: taskOne},
		planRun:     {Persona: "erlich", Run: planRun, In: domain.AskedInPlanning, Goal: "goal-1"},
		roomRun:     {Persona: "dinesh", Run: roomRun, In: domain.AskedInRoom, Room: "room-1"},
	}
	return progress.New(store, where, clock), store
}

func items(texts ...string) []domain.ProgressItem {
	out := make([]domain.ProgressItem, len(texts))
	for i, text := range texts {
		out[i] = domain.ProgressItem{Text: text, State: domain.ProgressPending}
	}
	out[0].State = domain.ProgressDoing
	return out
}

func progressEvents(_ *testing.T, store *lists) []domain.ProgressSet { return store.sets }

func TestSet_ATaskRunsListIsKeptOnItsTaskAndTheToolAnswersWithTheCount(t *testing.T) {
	svc, store := rig(t)

	text, err := svc.Set(t.Context(), taskRun, items("Write the cache tests", "Wire the cache"))
	require.NoError(t, err)
	require.Equal(t, "Kept 2 items: 1 doing, 1 pending.", text)

	tasks, err := svc.OfTasks(t.Context())
	require.NoError(t, err)
	require.Equal(t, map[domain.TaskID]domain.Progress{taskOne: {Items: items("Write the cache tests", "Wire the cache"), Run: taskRun, At: noon.Add(time.Minute)}}, tasks)
	personas, err := svc.OfPersonas(t.Context())
	require.NoError(t, err)
	require.Empty(t, personas, "a task run's list is the task's, not the persona's")
	require.Equal(t, []domain.ProgressSet{{PersonaID: "dinesh", RunID: taskRun, TaskID: taskOne, Items: items("Write the cache tests", "Wire the cache"), At: noon.Add(time.Minute)}}, progressEvents(t, store))

	_, err = svc.Set(t.Context(), researchRun, items("Search"))
	require.NoError(t, err)
	one, err := svc.OfTask(t.Context(), taskTwo.String())
	require.NoError(t, err)
	require.Equal(t, items("Search"), one.Items, "a research run keeps its list on its task too")
}

func TestSet_EachCallReplacesTheWholeListOfAConversationOnThePersona(t *testing.T) {
	svc, store := rig(t)

	_, err := svc.Set(t.Context(), chatRun, items("Read the brief", "Draft the reply", "Send it"))
	require.NoError(t, err)
	text, err := svc.Set(t.Context(), chatRun, []domain.ProgressItem{{Text: "Read the brief", State: domain.ProgressDone}})
	require.NoError(t, err)
	require.Equal(t, "Kept 1 item: 1 done.", text)

	personas, err := svc.OfPersonas(t.Context())
	require.NoError(t, err)
	require.Equal(t, map[domain.PersonaID]domain.Progress{"dinesh": {Items: []domain.ProgressItem{{Text: "Read the brief", State: domain.ProgressDone}}, Run: chatRun, At: noon.Add(2 * time.Minute)}}, personas)
	require.Len(t, progressEvents(t, store), 2)
}

func TestSet_ARunThatKeepsNoChecklistOrABadListIsRefusedAndNothingIsRecorded(t *testing.T) {
	svc, store := rig(t)

	for _, id := range []domain.RunID{reviewRun, planRun, roomRun} {
		_, err := svc.Set(t.Context(), id, items("Look"))
		require.ErrorIs(t, err, domain.ErrConflict, id)
	}
	_, err := svc.Set(t.Context(), "run-unknown", items("Look"))
	require.ErrorIs(t, err, domain.ErrNotFound)
	_, err = svc.Set(t.Context(), taskRun, nil)
	require.ErrorIs(t, err, domain.ErrInvalid)
	_, err = svc.Set(t.Context(), taskRun, []domain.ProgressItem{{Text: "Two\nlines", State: domain.ProgressDoing}})
	require.ErrorIs(t, err, domain.ErrInvalid)
	require.Empty(t, progressEvents(t, store))
}

func TestChecklist_ARunReadsBackOnlyTheListOfTheWorkItDoes(t *testing.T) {
	svc, _ := rig(t)
	_, err := svc.Set(t.Context(), taskRun, items("Write the cache tests"))
	require.NoError(t, err)
	_, err = svc.Set(t.Context(), chatRun, items("Answer Richard"))
	require.NoError(t, err)

	next, err := svc.Checklist(t.Context(), nextRun)
	require.NoError(t, err)
	require.Equal(t, items("Write the cache tests"), next.Items, "the next run of the same task reads the task's list")
	require.Equal(t, taskRun, next.Run)

	chat, err := svc.Checklist(t.Context(), chatRun)
	require.NoError(t, err)
	require.Equal(t, items("Answer Richard"), chat.Items)

	for _, id := range []domain.RunID{researchRun, reviewRun, planRun, roomRun} {
		none, err := svc.Checklist(t.Context(), id)
		require.NoError(t, err, id)
		require.False(t, none.Kept(), id)
	}
	_, err = svc.Checklist(t.Context(), "run-unknown")
	require.ErrorIs(t, err, domain.ErrNotFound)
}
