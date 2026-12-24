package domain

import "time"

func StateAfter(e Event) (TaskState, bool) {
	switch e.(type) {
	case TaskCreated:
		return TaskStateDraft, true
	case GoalTaskCreated, TaskMadeReady, TaskBlocked, TaskReleased, TaskUnfrozen, TaskUndeferred:
		return TaskStateReady, true
	case TaskStarted:
		return TaskStateActive, true
	case TaskSubmitted:
		return TaskStateVerifying, true
	case TaskChangesRequested, TaskMergeFailed, TaskSentBack:
		return TaskStateChangesRequested, true
	case TaskVerified:
		return TaskStateVerified, true
	case TaskLanded, TaskMerged, TaskPublished:
		return TaskStateDone, true
	case TaskFrozen:
		return TaskStateFrozen, true
	case TaskDeferred:
		return TaskStateDeferred, true
	case TaskCancelled:
		return TaskStateCancelled, true
	}
	return "", false
}

func StateSince(history []Event) (time.Time, bool) {
	var since time.Time
	found := false
	for _, e := range history {
		if _, changes := StateAfter(e); changes {
			since, found = e.OccurredAt(), true
		}
	}
	return since, found
}
