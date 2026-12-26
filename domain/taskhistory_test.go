package domain_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestStateAfter_NamesTheStateEveryTaskMoveLeavesItIn(t *testing.T) {
	for _, tr := range taskTriggers() {
		for _, from := range allTaskStates {
			want, allowed := tr.moves[from]
			if !allowed {
				continue
			}
			t.Run(tr.name+" from "+string(from), func(t *testing.T) {
				task, events, err := tr.apply(t, taskIn(t, from))
				require.NoError(t, err)
				require.Len(t, events, 1)

				state, changes := domain.StateAfter(events[0])

				require.Equal(t, want, task.State())
				sentAgain := tr.name == "send back" && want == from
				require.Equal(t, want != from || sentAgain, changes, "an event that does not change the state must not claim a state, except more comments, which start the wait again")
				if changes {
					require.Equal(t, want, state)
				}
			})
		}
	}
}

func TestStateAfter_ACreationLeavesADraftOrAReadyTask(t *testing.T) {
	project, _ := domain.ParseProjectID(projectUID)
	_, created := domain.CreateTask(taskID(t), project, goodContract(t), at)
	state, ok := domain.StateAfter(created[0])
	require.True(t, ok)
	require.Equal(t, domain.TaskStateDraft, state)

	goal, _ := domain.ParseGoalID("9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	goalTask, goalCreated, err := domain.CreateGoalTask(taskID(t), project, goal, nil, "", domain.KindCode, domain.SizeS, 0, goodContract(t), at)
	require.NoError(t, err)
	state, ok = domain.StateAfter(goalCreated[0])
	require.True(t, ok)
	require.Equal(t, goalTask.State(), state)
}

const sinceGoalUID = "9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"

func sinceGoalTaskIn(t *testing.T, kind domain.TaskKind, state domain.TaskState) domain.Task {
	t.Helper()
	project, _ := domain.ParseProjectID(projectUID)
	goal, _ := domain.ParseGoalID(sinceGoalUID)
	role := domain.RoleBuilder
	if kind == domain.KindResearch {
		role = domain.RoleResearcher
	}
	ready, _, err := domain.CreateGoalTask(taskID(t), project, goal, nil, role, kind, domain.SizeS, 0, goodContract(t), at)
	require.NoError(t, err)
	return walkTask(t, ready, state)
}

type sinceGoalTrigger struct {
	method string
	name   string
	kind   domain.TaskKind
	from   domain.TaskState
	apply  func(*testing.T, domain.Task) (domain.Task, []domain.Event, error)
}

func sinceGoalTriggers() []sinceGoalTrigger {
	record := func(t *testing.T) domain.RecordID {
		id, err := domain.ParseRecordID("research/2026-11-27-rate-limit-libraries")
		require.NoError(t, err)
		return id
	}
	trip := domain.BreakerTrip{Breaker: domain.BreakerGateFailures, Action: domain.BreakerFreeze, Count: 3, Detail: domain.GateFailuresFreezeReason()}
	return []sinceGoalTrigger{
		{"Merged", "merged into the goal", domain.KindCode, domain.TaskStateVerified, func(_ *testing.T, k domain.Task) (domain.Task, []domain.Event, error) { return k.Merged(at) }},
		{"Publish", "published to Records", domain.KindResearch, domain.TaskStateVerified, func(t *testing.T, k domain.Task) (domain.Task, []domain.Event, error) {
			return k.Publish(record(t), at)
		}},
		{"MergeFailed", "merge failed", domain.KindCode, domain.TaskStateVerified, func(t *testing.T, k domain.Task) (domain.Task, []domain.Event, error) {
			return k.MergeFailed("a conflict in main.go", goodPin(t).Base(""), at)
		}},
		{"MergeFailedOn", "merge failed on named files", domain.KindCode, domain.TaskStateVerified, func(t *testing.T, k domain.Task) (domain.Task, []domain.Event, error) {
			return k.MergeFailedOn("", "a conflict in main.go", []string{"main.go"}, goodPin(t).Base(""), at)
		}},
		{"PageFetched", "a page was fetched", domain.KindResearch, domain.TaskStateActive, func(t *testing.T, k domain.Task) (domain.Task, []domain.Event, error) {
			address, err := domain.ParseWebAddress("https://example.com/limits")
			require.NoError(t, err)
			return k.PageFetched(runID("r1"), address, address, 200, at)
		}},
		{"ReviewPageFetched", "the review fetched a page", domain.KindResearch, domain.TaskStateVerifying, func(t *testing.T, k domain.Task) (domain.Task, []domain.Event, error) {
			address, err := domain.ParseWebAddress("https://example.com/limits")
			require.NoError(t, err)
			return k.ReviewPageFetched(runID("review-1"), address, address, 200, at)
		}},
		{"Settle", "settled failing", domain.KindCode, domain.TaskStateVerifying, func(t *testing.T, k domain.Task) (domain.Task, []domain.Event, error) {
			p := goodProfile(t)
			return k.Settle(p, passReceipts(t, p, subjectB(t), "checklist"), at)
		}},
		{"TripBreaker", "gate breaker freezes it", domain.KindCode, domain.TaskStateVerifying, func(_ *testing.T, k domain.Task) (domain.Task, []domain.Event, error) {
			return k.TripBreaker(trip, true, at)
		}},
		{"TripBreaker", "gate breaker only logs", domain.KindCode, domain.TaskStateVerifying, func(_ *testing.T, k domain.Task) (domain.Task, []domain.Event, error) {
			return k.TripBreaker(trip, false, at)
		}},
	}
}

func TestStateAfter_TheLastEventOfEveryGoalTaskMoveNamesTheStateItLeft(t *testing.T) {
	for _, tr := range sinceGoalTriggers() {
		t.Run(tr.name, func(t *testing.T) {
			before := sinceGoalTaskIn(t, tr.kind, tr.from)

			after, events, err := tr.apply(t, before)

			require.NoError(t, err)
			require.NotEmpty(t, events)
			state, changes := domain.StateAfter(events[len(events)-1])
			require.Equal(t, after.State() != before.State(), changes, "the last event names a state exactly when the state changed")
			if changes {
				require.Equal(t, after.State(), state)
			}
		})
	}
}

func TestStateAfter_EveryMethodThatMovesATaskHasAnEntryInOneOfTheTables(t *testing.T) {
	covered := map[string]bool{}
	for _, tr := range taskTriggers() {
		covered[methodOf(tr.name)] = true
	}
	for _, tr := range sinceGoalTriggers() {
		covered[tr.method] = true
	}
	moving := reflect.TypeFor[domain.Task]()
	for i := range moving.NumMethod() {
		method := moving.Method(i)
		signature := method.Type
		if signature.NumOut() != 3 || signature.Out(0) != reflect.TypeFor[domain.Task]() || signature.Out(1) != reflect.TypeFor[[]domain.Event]() {
			continue
		}
		require.True(t, covered[method.Name], "Task.%s changes a task and has no entry in taskTriggers or sinceGoalTriggers", method.Name)
	}
}

var methodNames = map[string]string{
	"edit": "Edit", "make ready": "MakeReady", "start": "Start", "submit": "Submit", "submit delivery": "SubmitDelivery", "block": "Block", "note": "Note", "release": "Release",
	"settle passing": "Settle", "land": "Land", "deliver": "Deliver", "check stalled": "CheckStalled", "review waiting": "ReviewWaiting", "freeze": "Freeze", "unfreeze": "Unfreeze", "defer": "Defer",
	"undefer": "Undefer", "cancel": "Cancel", "set review": "SetReview", "ask for review": "AskForReview", "ask for consult": "AskForConsult", "send back": "SendBack",
}

func methodOf(trigger string) string { return methodNames[trigger] }

func TestStateSince_IsTheTimeOfTheLastEventThatChangedTheState(t *testing.T) {
	first := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	minute := func(n int) time.Time { return first.Add(time.Duration(n) * time.Minute) }
	scope := domain.TaskScope{TaskID: taskID(t)}
	cases := []struct {
		name    string
		history []domain.Event
		want    time.Time
		known   bool
	}{
		{"no history", nil, time.Time{}, false},
		{"created", []domain.Event{domain.TaskCreated{TaskScope: scope, At: minute(0)}}, minute(0), true},
		{"started", []domain.Event{domain.TaskCreated{TaskScope: scope, At: minute(0)}, domain.TaskMadeReady{TaskScope: scope, At: minute(1)}, domain.TaskStarted{TaskScope: scope, At: minute(5)}}, minute(5), true},
		{"an edit and a note do not move it", []domain.Event{domain.TaskCreated{TaskScope: scope, At: minute(0)}, domain.TaskEdited{TaskScope: scope, At: minute(3)}, domain.TaskNoted{TaskScope: scope, At: minute(4)}}, minute(0), true},
		{"submitted then sent back", []domain.Event{
			domain.TaskStarted{TaskScope: scope, At: minute(5)}, domain.TaskSubmitted{TaskScope: scope, At: minute(20)}, domain.TaskChangesRequested{TaskScope: scope, At: minute(25)},
		}, minute(25), true},
		{"sent back and started again", []domain.Event{
			domain.TaskStarted{TaskScope: scope, At: minute(5)}, domain.TaskSubmitted{TaskScope: scope, At: minute(20)}, domain.TaskChangesRequested{TaskScope: scope, At: minute(25)}, domain.TaskStarted{TaskScope: scope, At: minute(30)},
		}, minute(30), true},
		{"a receipt and a stalled check do not move it", []domain.Event{
			domain.TaskSubmitted{TaskScope: scope, At: minute(20)}, domain.ReceiptRecorded{TaskScope: scope, At: minute(21)}, domain.TaskCheckStalled{TaskScope: scope, At: minute(22)},
		}, minute(20), true},
		{"deferred then brought back", []domain.Event{
			domain.TaskMadeReady{TaskScope: scope, At: minute(1)}, domain.TaskDeferred{TaskScope: scope, At: minute(2)}, domain.TaskUndeferred{TaskScope: scope, At: minute(60)},
		}, minute(60), true},
		{"deferred and still deferred", []domain.Event{domain.TaskMadeReady{TaskScope: scope, At: minute(1)}, domain.TaskDeferred{TaskScope: scope, At: minute(2)}}, minute(2), true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			since, known := domain.StateSince(c.history)

			require.Equal(t, c.known, known)
			require.True(t, c.want.Equal(since))
		})
	}
}
