package standup

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/schedule"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

const (
	suggestionUUID = "9b8f4c1e-6a2d-4e57-8c3b-2d1a0f9e8c7b"
	shippedGoal    = "goal-shipped"
	landedTask     = "task-landed"
)

var (
	dayStart = time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC)
	dayEnd   = dayStart.Add(24 * time.Hour)
)

type fakeGoals struct {
	list    goal.GoalList
	details map[string]goal.Detail
}

func (f fakeGoals) List(context.Context) (goal.GoalList, error) { return f.list, nil }

func (f fakeGoals) Detail(_ context.Context, id string) (goal.Detail, error) {
	return f.details[id], nil
}

type fakeTasks struct {
	board    task.BoardView
	receipts map[string][]task.ReceiptView
}

func (f fakeTasks) Board(context.Context) (task.BoardView, error) { return f.board, nil }

func (f fakeTasks) Receipts(_ context.Context, id string) ([]task.ReceiptView, error) {
	return f.receipts[id], nil
}

type fakeRuns struct {
	desk   run.DeskView
	usage  run.UsageView
	sinces []time.Time
}

func (f *fakeRuns) Snapshot(context.Context) (run.DeskView, error) { return f.desk, nil }

func (f *fakeRuns) Usage(_ context.Context, since time.Time) (run.UsageView, error) {
	f.sinces = append(f.sinces, since)
	return f.usage, nil
}

type fakeRoster struct{}

func (fakeRoster) List(context.Context) (roster.RosterView, error) {
	return roster.RosterView{Personas: []roster.PersonaView{
		{ID: "erlich", Name: "Erlich", Role: string(domain.RoleHost)},
		{ID: "dinesh", Name: "Dinesh", Role: string(domain.RoleBuilder)},
	}}, nil
}

type fakePersonas struct {
	suggestions bool
	requestedBy domain.PersonaID
}

func (f fakePersonas) Get(_ context.Context, id domain.PersonaID) (domain.Persona, error) {
	p := domain.NewPersona(id, domain.Name{}, domain.RoleHost)
	if !f.suggestions {
		return p, nil
	}
	suggestion, err := domain.ParseSuggestionID(suggestionUUID)
	if err != nil {
		return p, err
	}
	brief, err := domain.ParseBrief("Cache the session lookups")
	if err != nil {
		return p, err
	}
	if f.requestedBy != "" {
		p, _, err = p.RequestGoal(suggestion, f.requestedBy, "", brief, dayStart)
		return p, err
	}
	p, _, err = p.SuggestGoal(suggestion, brief, "", dayStart)
	return p, err
}

type fakeReasons map[domain.TaskID]schedule.Reason

func (f fakeReasons) Reasons(context.Context) map[domain.TaskID]schedule.Reason { return f }

type fakeHistories struct {
	shipped   map[string]time.Time
	published map[string]time.Time
	landed    map[string]time.Time
}

func (f fakeHistories) GoalHistory(_ context.Context, id domain.GoalID, after uint64, _ int) ([]feed.Entry, error) {
	if at, ok := f.shipped[string(id)]; ok && after == 0 {
		return []feed.Entry{{Seq: 1, Event: domain.GoalShipped{GoalScope: domain.GoalScope{GoalID: id}, At: at}}}, nil
	}
	if at, ok := f.published[string(id)]; ok && after == 0 {
		return []feed.Entry{{Seq: 1, Event: domain.GoalPublished{GoalScope: domain.GoalScope{GoalID: id}, At: at}}}, nil
	}
	return nil, nil
}

func (f fakeHistories) TaskHistory(_ context.Context, id domain.TaskID, after uint64, _ int) ([]feed.Entry, error) {
	if at, ok := f.landed[string(id)]; ok && after == 0 {
		return []feed.Entry{{Seq: 1, Event: domain.TaskLanded{TaskScope: domain.TaskScope{TaskID: id}, At: at}}}, nil
	}
	return nil, nil
}

type world struct {
	goals     fakeGoals
	tasks     fakeTasks
	runs      *fakeRuns
	reasons   fakeReasons
	histories fakeHistories
	personas  fakePersonas
}

func newWorld() *world {
	return &world{
		goals:     fakeGoals{details: map[string]goal.Detail{}},
		tasks:     fakeTasks{receipts: map[string][]task.ReceiptView{}},
		runs:      &fakeRuns{},
		reasons:   fakeReasons{},
		histories: fakeHistories{shipped: map[string]time.Time{}, published: map[string]time.Time{}, landed: map[string]time.Time{}},
	}
}

func (w *world) gather(t *testing.T) Gathered {
	t.Helper()
	state := Sources{Goals: w.goals, Tasks: w.tasks, Runs: w.runs, Roster: fakeRoster{}, Personas: w.personas, Reasons: w.reasons, Histories: w.histories}
	got, err := state.Gather(t.Context(), Window{Since: dayStart, Until: dayEnd})
	require.NoError(t, err)
	return got
}

func receipt(id, gate, verdict, commit string, ended time.Time) task.ReceiptView {
	return task.ReceiptView{ID: id, Gate: gate, Verdict: verdict, Commit: commit, EndedAt: ended}
}

func doneTask(id, commit string) task.TaskView {
	return task.TaskView{ID: id, Title: "Landed " + id, State: string(domain.TaskStateDone), Commit: commit, Branch: "scv/" + id, Landings: []task.LandingView{{Root: "api", Branch: "scv/" + id, PullRequest: "https://github.com/acme/api/pull/1"}}}
}

func TestSources_AGoalShippedExactlyAtTheStartOfTheWindowOrAtItsEndIsListedAndOneOutsideIsNot(t *testing.T) {
	for name, at := range map[string]time.Time{"at the start": dayStart, "at the end": dayEnd} {
		w := newWorld()
		w.goals.list.Goals = []goal.GoalView{{ID: shippedGoal, State: string(domain.GoalStateShipped), Brief: "Ship it"}}
		w.histories.shipped[shippedGoal] = at
		require.Len(t, w.gather(t).Shipped, 1, name)
	}
	for name, at := range map[string]time.Time{"before": dayStart.Add(-time.Nanosecond), "after": dayEnd.Add(time.Nanosecond)} {
		w := newWorld()
		w.goals.list.Goals = []goal.GoalView{{ID: shippedGoal, State: string(domain.GoalStateShipped), Brief: "Ship it"}}
		w.histories.shipped[shippedGoal] = at
		require.Empty(t, w.gather(t).Shipped, name)
	}
}

func TestSources_AShippedGoalListsTheReceiptsOfItsTasksAndTheirVerdicts(t *testing.T) {
	w := newWorld()
	w.goals.list.Goals = []goal.GoalView{{ID: shippedGoal, State: string(domain.GoalStateShipped), Brief: "Ship it\nwith details", Branch: "scv/goal-x", Landings: []task.LandingView{{Root: "api", Branch: "scv/goal-x", Compare: "https://github.com/acme/api/compare/a...b"}}}}
	w.histories.shipped[shippedGoal] = dayStart.Add(time.Hour)
	w.goals.details[shippedGoal] = goal.Detail{Ship: &goal.ShipCard{Tasks: []goal.ShipTask{{
		Task: "t1", Title: "One",
		Own: []task.ReceiptView{receipt("own-pass", "clean", "pass", "c1", dayStart), receipt("own-fail", "review", "fail", "c1", dayStart)},
	}}}}

	got := w.gather(t).Shipped

	require.Equal(t, []Delivery{{
		At: dayStart.Add(time.Hour), Goal: true, ID: shippedGoal, Title: "Ship it", Branch: "scv/goal-x", Landings: []Landing{{Root: "api", Compare: "https://github.com/acme/api/compare/a...b"}},
		Tasks: []DeliveredTask{{ID: "t1", Title: "One", Receipts: []Receipt{
			{ID: "own-pass", Gate: "clean", Passed: true}, {ID: "own-fail", Gate: "review"},
		}}},
	}}, got)
}

func TestSources_APublishedGoalIsListedAtThePublishTimeWithNoBranchAndTheRecordOfEachResearchTask(t *testing.T) {
	w := newWorld()
	w.goals.list.Goals = []goal.GoalView{{ID: shippedGoal, State: string(domain.GoalStateShipped), Published: true, Brief: "Compare libraries\nthree of them", Branch: "scv/goal-x"}}
	w.histories.published[shippedGoal] = dayStart.Add(time.Hour)
	w.goals.details[shippedGoal] = goal.Detail{Ship: &goal.ShipCard{Tasks: []goal.ShipTask{{
		Task: "t1", Title: "Compare", Record: "research/2026-11-27-compare",
		Own: []task.ReceiptView{receipt("own-pass", "artifact", "pass", "c1", dayStart)},
	}}}}

	got := w.gather(t).Shipped

	require.Equal(t, []Delivery{{
		At: dayStart.Add(time.Hour), Goal: true, Published: true, ID: shippedGoal, Title: "Compare libraries",
		Tasks: []DeliveredTask{{ID: "t1", Title: "Compare", Receipts: []Receipt{{ID: "own-pass", Gate: "artifact", Passed: true}}, Record: "research/2026-11-27-compare"}},
	}}, got)
}

func TestSources_APublishedGoalOutsideTheWindowIsNotListed(t *testing.T) {
	w := newWorld()
	w.goals.list.Goals = []goal.GoalView{{ID: shippedGoal, State: string(domain.GoalStateShipped), Published: true, Brief: "Compare"}}
	w.histories.published[shippedGoal] = dayStart.Add(-time.Nanosecond)

	require.Empty(t, w.gather(t).Shipped)
}

func TestSources_ALandedStandaloneTaskListsTheLatestReceiptPerGateOnItsOwnCommitOnly(t *testing.T) {
	w := newWorld()
	w.tasks.board.Tasks = []task.TaskView{doneTask(landedTask, "c2")}
	w.histories.landed[landedTask] = dayStart.Add(time.Hour)
	w.tasks.receipts[landedTask] = []task.ReceiptView{
		receipt("old-clean", "clean", "fail", "c1", dayStart.Add(1*time.Minute)),
		receipt("first-clean", "clean", "fail", "c2", dayStart.Add(2*time.Minute)),
		receipt("last-clean", "clean", "pass", "c2", dayStart.Add(3*time.Minute)),
		receipt("review", "review", "pass", "c2", dayStart.Add(4*time.Minute)),
	}

	got := w.gather(t).Shipped

	require.Len(t, got, 1)
	require.False(t, got[0].Goal)
	require.Equal(t, "https://github.com/acme/api/pull/1", got[0].Landings[0].PullRequest)
	require.Equal(t, []Receipt{{ID: "last-clean", Gate: "clean", Passed: true}, {ID: "review", Gate: "review", Passed: true}}, got[0].Tasks[0].Receipts)
}

func TestSources_ATaskOfAGoalIsNeverListedAsAStandaloneTaskEvenWhenItIsDone(t *testing.T) {
	w := newWorld()
	inGoal := doneTask("task-in-goal", "c1")
	inGoal.Goal = "goal-1"
	w.tasks.board.Tasks = []task.TaskView{inGoal}
	w.histories.landed["task-in-goal"] = dayStart.Add(time.Hour)

	require.Empty(t, w.gather(t).Shipped)
}

func TestSources_AnOpenTaskOnItsSecondAttemptIsAtRiskAndOnItsFirstIsNot(t *testing.T) {
	w := newWorld()
	w.tasks.board.Tasks = []task.TaskView{
		{ID: "first", Title: "First try", State: string(domain.TaskStateActive), Attempts: 1},
		{ID: "second", Title: "Second try", State: string(domain.TaskStateVerifying), Attempts: 2},
		{ID: "stalled", Title: "Stuck checks", State: string(domain.TaskStateVerifying), Attempts: 1, Stalled: "the build check"},
		{ID: "done", Title: "Finished", State: string(domain.TaskStateDone), Attempts: 3},
	}

	got := w.gather(t).Risks

	require.Equal(t, []Risk{
		{Kind: RiskRetry, ID: "second", Title: "Second try", Attempt: 2},
		{Kind: RiskStalled, ID: "stalled", Title: "Stuck checks", Detail: "the build check"},
	}, got)
}

func TestSources_EveryNeedHasItsOwnKindAndATaskIsNeededOnceInTheOrderOfWhatBlocksIt(t *testing.T) {
	w := newWorld()
	w.personas = fakePersonas{suggestions: true}
	w.goals.list.Goals = []goal.GoalView{
		{ID: "g-proposed", State: string(domain.GoalStateProposed), Brief: "Plan me\nmore"},
		{ID: "g-ready", State: string(domain.GoalStateReadyToShip), Brief: "Push me"},
		{ID: "g-running", State: string(domain.GoalStateRunning), Brief: "Nothing needed"},
	}
	w.tasks.board.Tasks = []task.TaskView{
		{ID: "t-approve", Title: "Approve", State: string(domain.TaskStateVerified), Attention: task.AttentionApprove},
		{ID: "t-blocked", Title: "Blocked", State: string(domain.TaskStateReady), Attention: task.AttentionBlocked, Blocker: "needs a key"},
		{ID: "t-frozen", Title: "Frozen", State: string(domain.TaskStateFrozen), Attention: task.AttentionFrozen, Frozen: "the base moved"},
		{ID: "t-both", Title: "Blocked and waiting", State: string(domain.TaskStateReady), Attention: task.AttentionBlocked, Blocker: "needs a key"},
		{ID: "t-waiting", Title: "Waiting", State: string(domain.TaskStateReady)},
		{ID: "t-quiet", Title: "Quiet", State: string(domain.TaskStateReady)},
		{ID: "t-done", Title: "Done", State: string(domain.TaskStateDone), Attention: task.AttentionBlocked},
	}
	w.reasons["t-both"] = schedule.Reason{Text: "ignored", NeedsYou: true}
	w.reasons["t-waiting"] = schedule.Reason{Text: "it ran out of attempts", NeedsYou: true}
	w.reasons["t-quiet"] = schedule.Reason{Text: "waiting for a builder"}
	w.runs.desk.Runs = []run.RunView{{PersonaID: "dinesh", Approvals: []run.ApprovalView{{ID: "ap-1", Tool: "Bash", OpenedAt: dayStart}}}}

	got := w.gather(t).Needs

	require.Equal(t, []Need{
		{Kind: NeedPlan, ID: "g-proposed", Title: "Plan me"},
		{Kind: NeedPushGoal, ID: "g-ready", Title: "Push me"},
		{Kind: NeedPushTask, ID: "t-approve", Title: "Approve"},
		{Kind: NeedBlocked, ID: "t-blocked", Title: "Blocked", Detail: "needs a key"},
		{Kind: NeedFrozen, ID: "t-frozen", Title: "Frozen", Detail: "the base moved"},
		{Kind: NeedBlocked, ID: "t-both", Title: "Blocked and waiting", Detail: "needs a key"},
		{Kind: NeedWaiting, ID: "t-waiting", Title: "Waiting", Detail: "it ran out of attempts"},
		{At: dayStart, Kind: NeedApproval, ID: "ap-1", Title: "Bash", Persona: "Dinesh"},
		{At: dayStart, Kind: NeedSuggestion, ID: suggestionUUID, Title: "Cache the session lookups", Persona: "Erlich"},
	}, got)
}

func TestSources_AGoalWhosePlanningFailedNeedsAReplanAndIsNotBeingPlanned(t *testing.T) {
	w := newWorld()
	w.goals.list.Goals = []goal.GoalView{
		{ID: "g-failed", State: string(domain.GoalStatePlanning), Brief: "Failed plan", Problem: "the host stopped without proposing a plan"},
		{ID: "g-planning", State: string(domain.GoalStatePlanning), Brief: "Planning now"},
	}

	got := w.gather(t)

	require.Equal(t, []Need{{Kind: NeedReplan, ID: "g-failed", Title: "Failed plan", Detail: "the host stopped without proposing a plan"}}, got.Needs)
	require.Equal(t, []Progress{{Goal: true, ID: "g-planning", Title: "Planning now", State: string(domain.GoalStatePlanning)}}, got.Progress)
}

func TestSources_ActiveAndVerifyingTasksAndRunningGoalsAreInProgressWithThePersonasName(t *testing.T) {
	w := newWorld()
	w.goals.list.Goals = []goal.GoalView{{ID: "g-running", State: string(domain.GoalStateRunning), Brief: "Build it", Merged: 1, Total: 3}}
	w.tasks.board.Tasks = []task.TaskView{
		{ID: "t-active", Title: "Active", State: string(domain.TaskStateActive), Persona: "dinesh", Attempts: 1},
		{ID: "t-ready", Title: "Ready", State: string(domain.TaskStateReady), Persona: "dinesh"},
	}

	got := w.gather(t).Progress

	require.Equal(t, []Progress{
		{Goal: true, ID: "g-running", Title: "Build it", State: string(domain.GoalStateRunning), Done: 1, Total: 3},
		{ID: "t-active", Title: "Active", State: string(domain.TaskStateActive), Persona: "Dinesh", Attempt: 1},
	}, got)
}

func TestSources_AGoalCarriesHowManyOfItsLiveTasksAreResearchAndHowManyOfThoseAreDone(t *testing.T) {
	w := newWorld()
	w.goals.list.Goals = []goal.GoalView{{
		ID: "g-mixed", State: string(domain.GoalStateRunning), Brief: "Both", Merged: 2, Cancelled: 1, Total: 5,
		Tasks: []goal.TaskProgress{
			{Task: "a", Kind: "code", State: string(domain.TaskStateDone)},
			{Task: "b", Kind: "research", State: string(domain.TaskStateDone)},
			{Task: "c", Kind: "research", State: string(domain.TaskStateActive)},
			{Task: "d", Kind: "research", State: string(domain.TaskStateCancelled)},
			{Task: "e", Kind: "document", State: string(domain.TaskStateReady)},
		},
	}}

	got := w.gather(t).Progress

	require.Equal(t, []Progress{{Goal: true, ID: "g-mixed", Title: "Both", State: string(domain.GoalStateRunning), Done: 2, Published: 1, Research: 2, Cancelled: 1, Total: 5}}, got)
}

func TestSources_TheUsageIsAskedSinceTheStartOfTheWindowAndSummedAcrossPersonas(t *testing.T) {
	w := newWorld()
	w.runs.usage = run.UsageView{Limits: 2, Personas: []run.PersonaUsage{{Runs: 1, Turns: 2, Input: 10, Output: 20}, {Runs: 3, Turns: 4, Input: 1, Output: 2}}}

	got := w.gather(t).Usage

	require.Equal(t, []time.Time{dayStart}, w.runs.sinces)
	require.Equal(t, Usage{Runs: 4, Turns: 6, InputTokens: 11, OutputTokens: 22, LimitPauses: 2, Lane: LaneOpen}, got)
}

func TestLaneOf_EveryReasonOfThePausedLaneHasItsOwnWordAndAnOpenLaneHasNone(t *testing.T) {
	resumes := dayStart.Add(time.Hour)
	cases := map[string]struct {
		lane run.LaneView
		want Lane
	}{
		"open":        {run.LaneView{}, LaneOpen},
		"open reason": {run.LaneView{Reason: run.LaneOwner}, LaneOpen},
		"usage limit": {run.LaneView{Paused: true, Reason: run.LaneUsage, ResumesAt: resumes}, LaneUsageLimit},
		"login":       {run.LaneView{Paused: true, Reason: run.LaneLogin}, LaneLogin},
		"owner":       {run.LaneView{Paused: true, Reason: run.LaneOwner}, LaneOwner},
		"unknown":     {run.LaneView{Paused: true, Reason: "something new"}, LanePaused},
	}
	for name, c := range cases {
		require.Equal(t, c.want, laneOf(c.lane), name)
	}
	w := newWorld()
	w.runs.usage = run.UsageView{Lane: cases["usage limit"].lane}
	require.Equal(t, resumes, w.gather(t).Usage.LaneResumes)
}

type rosterWithSomeoneHome struct{ fakeRoster }

func (rosterWithSomeoneHome) List(ctx context.Context) (roster.RosterView, error) {
	view, err := fakeRoster{}.List(ctx)
	view.Hirable = []roster.HirableView{
		{PersonaView: roster.PersonaView{ID: "gwart", Name: "Gwart", Role: string(domain.RoleBuilder), Dismissed: true}},
		{PersonaView: roster.PersonaView{ID: "monica", Name: "Monica", Role: string(domain.RoleUX)}},
	}
	return view, err
}

func TestSources_ThePersonOfATaskWhoWasSentHomeStillHasAName(t *testing.T) {
	w := newWorld()
	state := Sources{Goals: w.goals, Tasks: w.tasks, Runs: w.runs, Roster: rosterWithSomeoneHome{}, Personas: w.personas, Reasons: w.reasons, Histories: w.histories}

	src, err := state.sources(t.Context())

	require.NoError(t, err)
	require.Equal(t, "Gwart", src.names["gwart"], "a persona sent home keeps the name their tasks show")
	require.Equal(t, "Dinesh", src.names["dinesh"])
	require.NotContains(t, src.names, "monica", "someone never hired is no one's task owner")
	require.Equal(t, []string{"erlich"}, src.hosts)
}

func TestSources_ARequestForWorkIsCreditedToWhoAskedAndNotToTheHost(t *testing.T) {
	w := newWorld()
	w.personas = fakePersonas{suggestions: true, requestedBy: "dinesh"}

	got := w.gather(t).Needs

	require.Equal(t, []Need{{At: dayStart, Kind: NeedSuggestion, ID: suggestionUUID, Title: "Cache the session lookups", Persona: "Dinesh"}}, got)
}
