package run_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

type fakeChecklists struct {
	mu      sync.Mutex
	list    domain.Progress
	failure error
	asked   []domain.RunID
}

func (f *fakeChecklists) Checklist(_ context.Context, id domain.RunID) (domain.Progress, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, id)
	return f.list, f.failure
}

func (f *fakeChecklists) askedFor() []domain.RunID {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]domain.RunID(nil), f.asked...)
}

var keptList = domain.Progress{Run: "run-before", Items: []domain.ProgressItem{
	{Text: "Read the store", State: domain.ProgressDone},
	{Text: "Write the cache tests", State: domain.ProgressDoing},
}}

func checklistRequest() run.StartInRequest {
	req := skilledRequest()
	req.Task.ForTask = true
	req.Task.Gateway = []string{"mcp__scv__work_submit", "mcp__scv__owner_ask", "mcp__scv__task_progress"}
	return req
}

func TestStartIn_TheNextRunOfATaskReadsItsLastChecklistAfterItsPromptAndTheThreadKeepsOnlyThePrompt(t *testing.T) {
	r, _ := skilledRig(t)
	lists := &fakeChecklists{list: keptList}
	r.svc.WithChecklists(lists)

	view, err := r.svc.StartIn(t.Context(), checklistRequest())

	require.NoError(t, err)
	section := domain.ProgressSection(domain.RunID(view.ID), keptList)
	require.Equal(t, []string{"do the task\n\nSKILLS-SECTION " + view.ID + "\n\n" + section}, r.rt.last().sentTexts())
	require.Equal(t, "do the task", ownerSaidOf(t, r, view.ID))
	require.Contains(t, r.rt.last().spec.Prompt, "Keep your checklist with mcp__scv__task_progress.")
}

func TestStartIn_NoChecklistIsReadForARunWithoutTheToolOrThatIsNotATasksAndAFailedReadNeverStopsARun(t *testing.T) {
	for name, c := range map[string]struct {
		change func(*run.StartInRequest)
		lists  *fakeChecklists
	}{
		"a review": {func(req *run.StartInRequest) {
			req.Task.ForTask = false
			req.Task.Gateway = []string{"mcp__scv__review_verdict"}
		}, &fakeChecklists{list: keptList}},
		"a conversation":      {func(req *run.StartInRequest) { req.Task.ForTask = false; req.Task.Chat = true }, &fakeChecklists{list: keptList}},
		"a task without it":   {func(req *run.StartInRequest) { req.Task.Gateway = []string{"mcp__scv__work_submit"} }, &fakeChecklists{list: keptList}},
		"a task with no list": {func(*run.StartInRequest) {}, &fakeChecklists{}},
		"a list that failed":  {func(*run.StartInRequest) {}, &fakeChecklists{list: keptList, failure: errors.New("disk on fire")}},
	} {
		t.Run(name, func(t *testing.T) {
			r, _ := skilledRig(t)
			r.svc.WithChecklists(c.lists)
			req := checklistRequest()
			c.change(&req)

			view, err := r.svc.StartIn(t.Context(), req)

			require.NoError(t, err)
			require.Equal(t, []string{"do the task\n\nSKILLS-SECTION " + view.ID}, r.rt.last().sentTexts())
		})
	}
}

func TestResume_AResumedRunThatKeepsAChecklistReadsItInItsFirstMessage(t *testing.T) {
	r, _ := skilledRig(t)
	lists := &fakeChecklists{list: keptList}
	r.svc.WithChecklists(lists)
	view, session := r.goLiveRegular(t)
	chat := run.TaskRun{Chat: true, Regular: true, Gateway: []string{"mcp__scv__owner_ask", "mcp__scv__task_progress"}}
	r.svc.WithTaskRuns(&fakeTaskRuns{known: map[domain.RunID]run.TaskRun{domain.RunID(view.ID): chat}})
	session.crash(137)
	r.waitFor(t, view.ID, func(v run.RunView) bool { return v.State == "interrupted" })

	_, err := r.svc.Resume(t.Context(), view.ID)

	require.NoError(t, err)
	sent := r.rt.last().sentTexts()
	require.Equal(t, []string{"The engine restarted. Your last tool call may not have finished. Your last approval request was cancelled. Check what happened, then continue.\n\n" + domain.ProgressSection(domain.RunID(view.ID), keptList)}, sent)
	require.Equal(t, []domain.RunID{domain.RunID(view.ID)}, lists.askedFor(), "a conversation's list is read on resume only")
}

func TestResume_ARunWithoutTheToolResumesWithThePlainRestartTurn(t *testing.T) {
	r, _ := skilledRig(t)
	lists := &fakeChecklists{list: keptList}
	r.svc.WithChecklists(lists)
	view, session := r.goLiveRegular(t)
	r.svc.WithTaskRuns(&fakeTaskRuns{known: map[domain.RunID]run.TaskRun{domain.RunID(view.ID): {Regular: true, Gateway: []string{"mcp__scv__review_verdict"}}}})
	session.crash(137)
	r.waitFor(t, view.ID, func(v run.RunView) bool { return v.State == "interrupted" })

	_, err := r.svc.Resume(t.Context(), view.ID)

	require.NoError(t, err)
	require.Equal(t, []string{"The engine restarted. Your last tool call may not have finished. Your last approval request was cancelled. Check what happened, then continue."}, r.rt.last().sentTexts())
	require.Empty(t, lists.askedFor())
}
