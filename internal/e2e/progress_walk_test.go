package e2e_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
)

const restartTurn = "The engine restarted. Your last tool call may not have finished. Your last approval request was cancelled. Check what happened, then continue."

var (
	firstChecklist = []domain.ProgressItem{{Text: "Read the store", State: domain.ProgressDoing}, {Text: "Write the cache tests", State: domain.ProgressPending}, {Text: "Wire it", State: domain.ProgressPending}}
	laterChecklist = []domain.ProgressItem{{Text: "Read the store", State: domain.ProgressDone}, {Text: "Write the cache tests", State: domain.ProgressDoing}}
)

const (
	firstChecklistCall = `fake:mcp task_progress {"items":[{"text":"Read the store","state":"doing"},{"text":"Write the cache tests","state":"pending"},{"text":"Wire it","state":"pending"}]}`
	laterChecklistCall = `fake:mcp task_progress {"items":[{"text":"Read the store","state":"done"},{"text":"Write the cache tests","state":"doing"}]}`
)

func (f *floor) awaitChecklist(t *testing.T, key string, want []domain.ProgressItem) domain.Progress {
	t.Helper()
	var list domain.Progress
	eventually.Until(t, func() bool {
		var err error
		list, err = f.b.Progress.OfTask(t.Context(), f.tasks[key].String())
		require.NoError(t, err)
		return slices.Equal(list.Items, want)
	}, time.Minute, 20*time.Millisecond, "task %s keeps the list %v, it has %v", key, want, list.Items)
	return list
}

func (f *floor) ownerTexts(t *testing.T, run string) []string {
	t.Helper()
	detail, err := f.b.Run.Detail(t.Context(), run, 0, 1000)
	require.NoError(t, err)
	var texts []string
	for _, e := range detail.Events {
		if said, ok := e.Event.(domain.RunMessage); ok && said.Role == domain.RoleOwner {
			texts = append(texts, said.Text)
		}
	}
	return texts
}

func TestProgressWalk_ATaskRunsChecklistIsKeptOnItsTaskSurvivesAResumeAndReachesTheNextAttempt(t *testing.T) {
	t.Parallel()
	inputs := filepath.Join(t.TempDir(), "inputs.jsonl")
	f := newFloor(t, []floorTask{{key: "x"}}, "SCV_FAKE_CLAUDE=reviewbug", "SCV_FAKE_INPUT_FILE="+inputs)
	f.b.Schedule.Kick()
	first := f.awaitLive(t, "x")

	require.NoError(t, f.b.Run.Send(t.Context(), first.Run, firstChecklistCall))
	f.awaitChecklist(t, "x", firstChecklist)
	require.NoError(t, f.b.Run.Send(t.Context(), first.Run, laterChecklistCall))
	kept := f.awaitChecklist(t, "x", laterChecklist)
	require.Equal(t, domain.RunID(first.Run), kept.Run)
	require.Equal(t, 2, f.eventsNamed(t, "progress.set"), "each call is one event")
	texts, _ := f.runTexts(t, first.Run)
	require.True(t, hasText(texts, "Kept 2 items: 1 done, 1 doing."), "the tool answers with the count")

	a := serveAPI(t, f.taskWorld)
	var snapshot struct {
		Task struct {
			Progress *struct {
				RunID string `json:"run_id"`
				Items []struct {
					Text  string `json:"text"`
					State string `json:"state"`
				} `json:"items"`
			} `json:"progress"`
		} `json:"task"`
	}
	a.get("/api/v1/snapshot/task/"+f.tasks["x"].String(), &snapshot)
	require.NotNil(t, snapshot.Task.Progress)
	require.Equal(t, first.Run, snapshot.Task.Progress.RunID)
	require.Len(t, snapshot.Task.Progress.Items, 2)
	require.Equal(t, "doing", snapshot.Task.Progress.Items[1].State)

	require.NoError(t, f.b.Run.Send(t.Context(), first.Run, "fake:crash"))
	eventually.Until(t, func() bool { return f.runEvents(t, "x", "run.resumed") == 1 }, time.Minute, 50*time.Millisecond, "the scheduler resumes the run")
	section := domain.ProgressSection(domain.RunID(first.Run), domain.Progress{Items: laterChecklist})
	eventually.Until(t, func() bool {
		texts, _ := f.runTexts(t, first.Run)
		return hasText(texts, "echo: "+restartTurn+"\n\n"+section)
	}, time.Minute, 20*time.Millisecond, "the resumed run reads its checklist in its first message")

	root := worktreeOfTask(t, f.store, f.tasks["x"])
	writeFile(t, root, "result.txt", "not yet\n")
	shell(t, root, "git", "add", "-A")
	shell(t, root, "git", "commit", "--quiet", "-m", "not yet")
	require.NoError(t, f.b.Run.Send(t.Context(), first.Run, submitMet))
	var second string
	eventually.Until(t, func() bool {
		view := f.get(t, "x")
		second = view.Run
		if view.State != "active" || view.Run == "" || view.Run == first.Run || view.Attempts != 2 {
			return false
		}
		_, err := f.b.Run.Detail(t.Context(), second, 0, 1)
		return err == nil
	}, time.Minute, 50*time.Millisecond, "the task goes back for a second attempt")
	nextSection := domain.ProgressSection(domain.RunID(second), domain.Progress{Items: laterChecklist})
	awaitInput(t, inputs, func(text string) bool {
		return strings.HasSuffix(text, "\n\n"+nextSection)
	}, "the last checklist after the prompt of the next run of the task")
	for _, said := range f.ownerTexts(t, second) {
		require.NotContains(t, said, "===== CHECKLIST", "the checklist is context, not the owner's words")
	}
}

func TestProgressWalk_AConversationKeepsItsChecklistOnThePersonaAndANewConversationClearsIt(t *testing.T) {
	t.Parallel()
	f := newFloor(t, []floorTask{{key: "x"}})
	sent, err := f.b.Thread.Send(t.Context(), "dinesh", laterChecklistCall)
	require.NoError(t, err)

	eventually.Until(t, func() bool {
		lists, err := f.b.Progress.OfPersonas(t.Context())
		require.NoError(t, err)
		return slices.Equal(lists["dinesh"].Items, laterChecklist) && lists["dinesh"].Run == domain.RunID(sent.RunID)
	}, time.Minute, 20*time.Millisecond, "the conversation's list is kept on the persona")
	tasks, err := f.b.Progress.OfTasks(t.Context())
	require.NoError(t, err)
	require.Empty(t, tasks)

	_, err = f.b.Thread.Send(t.Context(), "dinesh", "/clear")
	require.NoError(t, err)
	eventually.Until(t, func() bool {
		lists, err := f.b.Progress.OfPersonas(t.Context())
		require.NoError(t, err)
		return !lists["dinesh"].Kept()
	}, time.Minute, 20*time.Millisecond, "a new conversation starts with no list")
}
