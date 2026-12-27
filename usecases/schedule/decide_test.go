package schedule_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/schedule"
)

const goalA = domain.GoalID("goal-a")

func id(name string) domain.TaskID { return domain.TaskID(name) }

func ready(name string, deps ...string) schedule.Task {
	t := schedule.Task{ID: id(name), Title: name, Goal: goalA, State: domain.TaskStateReady, Role: domain.RoleBuilder, Priority: 3}
	for _, d := range deps {
		t.Deps = append(t.Deps, id(d))
	}
	return t
}

func in(state domain.TaskState, t schedule.Task) schedule.Task {
	t.State = state
	return t
}

func worked(persona string, t schedule.Task) schedule.Task {
	t.Persona = domain.PersonaID(persona)
	return t
}

func builders(names ...string) []schedule.Persona {
	var out []schedule.Persona
	for _, n := range names {
		out = append(out, schedule.Persona{ID: domain.PersonaID(n), Role: domain.RoleBuilder})
	}
	return out
}

func busy(p schedule.Persona) schedule.Persona {
	p.Busy = true
	return p
}

func snapshot(personas []schedule.Persona, tasks ...schedule.Task) schedule.Snapshot {
	for i := range tasks {
		tasks[i].Position = i
	}
	var members []domain.TaskID
	for _, t := range tasks {
		if t.Goal == goalA {
			members = append(members, t.ID)
		}
	}
	return schedule.Snapshot{
		Tasks: tasks, Personas: personas, LaneOpen: true,
		Goals: []schedule.Goal{{ID: goalA, State: domain.GoalStateRunning, Tasks: members}},
	}
}

func limits() schedule.Limits { return schedule.Limits{Cap: 4, MaxAttempts: 3, MaxResumes: 3} }

func texts(reasons map[domain.TaskID]schedule.Reason) map[domain.TaskID]string {
	out := make(map[domain.TaskID]string, len(reasons))
	for task, reason := range reasons {
		out[task] = reason.Text
	}
	return out
}

func starts(s schedule.Snapshot) []string {
	var out []string
	for _, start := range schedule.Decide(s, limits()) {
		out = append(out, fmt.Sprintf("%s>%s", start.Task, start.Persona))
	}
	return out
}

func TestDecide_StartsOnlyReadyAndSentBackTasksOfARunningGoal(t *testing.T) {
	cases := map[string]struct {
		mutate func(*schedule.Snapshot)
		want   []string
	}{
		"a ready task": {func(*schedule.Snapshot) {}, []string{"a>dinesh"}},
		"a sent back task": {func(s *schedule.Snapshot) {
			s.Tasks[0].State = domain.TaskStateChangesRequested
		}, []string{"a>dinesh"}},
		"an active task":     {func(s *schedule.Snapshot) { s.Tasks[0].State = domain.TaskStateActive }, nil},
		"a verifying task":   {func(s *schedule.Snapshot) { s.Tasks[0].State = domain.TaskStateVerifying }, nil},
		"a verified task":    {func(s *schedule.Snapshot) { s.Tasks[0].State = domain.TaskStateVerified }, nil},
		"a done task":        {func(s *schedule.Snapshot) { s.Tasks[0].State = domain.TaskStateDone }, nil},
		"a frozen task":      {func(s *schedule.Snapshot) { s.Tasks[0].State = domain.TaskStateFrozen }, nil},
		"a deferred task":    {func(s *schedule.Snapshot) { s.Tasks[0].State = domain.TaskStateDeferred }, nil},
		"a cancelled task":   {func(s *schedule.Snapshot) { s.Tasks[0].State = domain.TaskStateCancelled }, nil},
		"a standalone task":  {func(s *schedule.Snapshot) { s.Tasks[0].Goal = "" }, nil},
		"a goal in planning": {func(s *schedule.Snapshot) { s.Goals[0].State = domain.GoalStatePlanning }, nil},
		"a goal ready to ship": {func(s *schedule.Snapshot) {
			s.Goals[0].State = domain.GoalStateReadyToShip
		}, nil},
		"a cancelled goal":             {func(s *schedule.Snapshot) { s.Goals[0].State = domain.GoalStateCancelled }, nil},
		"an unknown goal":              {func(s *schedule.Snapshot) { s.Goals = nil }, nil},
		"a task with a block":          {func(s *schedule.Snapshot) { s.Tasks[0].Blocker = "the API key is missing" }, nil},
		"a role that is not a builder": {func(s *schedule.Snapshot) { s.Tasks[0].Role = domain.RoleArchitect }, nil},
		"the lane paused":              {func(s *schedule.Snapshot) { s.LaneOpen = false }, nil},
		"a held task":                  {func(s *schedule.Snapshot) { s.Tasks[0].Held = schedule.Reason{Text: "could not start: boom"} }, nil},
		"all attempts used":            {func(s *schedule.Snapshot) { s.Tasks[0].Attempts = 3 }, nil},
		"sent back by a merge":         {func(s *schedule.Snapshot) { s.Tasks[0].Attempts, s.Tasks[0].Unmerged = 3, true }, []string{"a>dinesh"}},
		"attempts left":                {func(s *schedule.Snapshot) { s.Tasks[0].Attempts = 2 }, []string{"a>dinesh"}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			s := snapshot(builders("dinesh"), ready("a"))
			c.mutate(&s)

			require.Equal(t, c.want, starts(s))
		})
	}
}

func TestDecide_AFrozenTaskWithAllItsAttemptsUsedIsNeitherStartedNorGivenASecondNeedsYouReason(t *testing.T) {
	frozen := ready("a")
	frozen.State, frozen.Attempts = domain.TaskStateFrozen, 3
	s := snapshot(builders("dinesh"), frozen)

	require.Empty(t, starts(s))
	require.NotContains(t, schedule.Reasons(s, limits()), id("a"), "the frozen card is the only card")
}

func TestDecide_ATaskStartsOnlyWhenEveryDependencyIsDone(t *testing.T) {
	s := snapshot(builders("dinesh", "carla"),
		in(domain.TaskStateDone, ready("a")),
		in(domain.TaskStateVerified, ready("b")),
		ready("c", "a", "b"),
		ready("d", "a"),
	)

	require.Equal(t, []string{"d>dinesh"}, starts(s), "c waits for b, which is verified but not merged")
	require.Equal(t, "waiting for b", schedule.Reasons(s, limits())[id("c")].Text)
}

func TestDecide_AChainStartsOneLinkAtATime(t *testing.T) {
	chain := func(a, b, c domain.TaskState) schedule.Snapshot {
		return snapshot(builders("dinesh", "carla"), in(a, ready("a")), in(b, ready("b", "a")), in(c, ready("c", "b")))
	}

	require.Equal(t, []string{"a>dinesh"}, starts(chain(domain.TaskStateReady, domain.TaskStateReady, domain.TaskStateReady)))
	require.Empty(t, starts(chain(domain.TaskStateActive, domain.TaskStateReady, domain.TaskStateReady)))
	require.Empty(t, starts(chain(domain.TaskStateVerified, domain.TaskStateReady, domain.TaskStateReady)))
	require.Equal(t, []string{"b>dinesh"}, starts(chain(domain.TaskStateDone, domain.TaskStateReady, domain.TaskStateReady)))
	require.Equal(t, []string{"c>dinesh"}, starts(chain(domain.TaskStateDone, domain.TaskStateDone, domain.TaskStateReady)))
}

func TestDecide_ADiamondStartsItsTwoMiddlesTogetherAndItsTailAfterBoth(t *testing.T) {
	diamond := func(b, c domain.TaskState) schedule.Snapshot {
		return snapshot(builders("dinesh", "carla", "gabe"),
			in(domain.TaskStateDone, ready("top")), in(b, ready("left", "top")), in(c, ready("right", "top")), ready("tail", "left", "right"))
	}

	require.Equal(t, []string{"left>dinesh", "right>carla"}, starts(diamond(domain.TaskStateReady, domain.TaskStateReady)))
	require.Empty(t, starts(diamond(domain.TaskStateDone, domain.TaskStateActive)))
	require.Equal(t, []string{"tail>dinesh"}, starts(diamond(domain.TaskStateDone, domain.TaskStateDone)))
}

func TestDecide_ACancelledOrFrozenDependencyLeavesItsDependentsWaitingAndNamesIt(t *testing.T) {
	for _, state := range []domain.TaskState{domain.TaskStateCancelled, domain.TaskStateFrozen} {
		t.Run(string(state), func(t *testing.T) {
			s := snapshot(builders("dinesh"), in(state, ready("a")), ready("b", "a"), ready("c", "b"))

			require.Empty(t, starts(s))
			waiting := texts(schedule.Reasons(s, limits()))
			want := map[domain.TaskState]string{
				domain.TaskStateCancelled: "needs you: waiting on a, which was cancelled. Cancel this task too to finish the goal without it, or cancel the goal.",
				domain.TaskStateFrozen:    "waiting on a, which is frozen",
			}[state]
			require.Equal(t, want, waiting[id("b")])
			require.Equal(t, "waiting for b", waiting[id("c")])
		})
	}
}

func TestDecide_ADependencyMissingFromTheBoardNeverStartsTheTask(t *testing.T) {
	s := snapshot(builders("dinesh"), ready("b", "ghost"))

	require.Empty(t, starts(s))
	require.Equal(t, "needs you: waiting on task ghost, which is not on the board. Cancel this task or the goal.", schedule.Reasons(s, limits())[id("b")].Text)
}

func TestDecide_ManyUnmetDependenciesAreSummarised(t *testing.T) {
	s := snapshot(builders("dinesh"), ready("a"), ready("b"), ready("c"), ready("d", "a", "b", "c"))

	require.Equal(t, "waiting for a and 2 more", schedule.Reasons(s, limits())[id("d")].Text)
}

func TestDecide_OneTaskPerPersonaAtOnce(t *testing.T) {
	s := snapshot(builders("dinesh", "carla"), ready("a"), ready("b"), ready("c"))

	require.Equal(t, []string{"a>dinesh", "b>carla"}, starts(s))
	require.Equal(t, "no idle builder", schedule.Reasons(s, limits())[id("c")].Text)
}

func TestDecide_ABusyPersonaIsNeverChosen(t *testing.T) {
	personas := builders("dinesh", "carla")
	personas[0] = busy(personas[0])
	s := snapshot(personas, ready("a"), ready("b"))

	require.Equal(t, []string{"a>carla"}, starts(s))
}

func TestDecide_PersonasOfAnotherRoleAreNeverChosen(t *testing.T) {
	personas := []schedule.Persona{{ID: "gilfoyle", Role: domain.RoleReviewer}, {ID: "richard", Role: domain.RoleArchitect}}
	s := snapshot(personas, ready("a"))

	require.Empty(t, starts(s))
	require.Equal(t, "no builder on the floor yet", schedule.Reasons(s, limits())[id("a")].Text)
}

func TestDecide_ADocumentTaskForTheArchitectGoesToRichardBesideACodeTaskForABuilder(t *testing.T) {
	architectTask := ready("design")
	architectTask.Role = domain.RoleArchitect
	personas := append(builders("dinesh"), schedule.Persona{ID: "richard", Role: domain.RoleArchitect})
	s := snapshot(personas, architectTask, ready("build"))

	require.ElementsMatch(t, []string{"design>richard", "build>dinesh"}, starts(s))
}

func TestDecide_ADocumentTaskForABuilderGoesToABuilderAndNeverToTheArchitect(t *testing.T) {
	personas := append(builders("dinesh"), schedule.Persona{ID: "richard", Role: domain.RoleArchitect})
	s := snapshot(personas, ready("docs"))

	require.Equal(t, []string{"docs>dinesh"}, starts(s))
}

func TestDecide_ABlockReportedOnAnArchitectTaskNamesTheArchitectNotABuilder(t *testing.T) {
	blocked := ready("design")
	blocked.Role = domain.RoleArchitect
	blocked.Blocker = "no access to the spec"
	s := snapshot(append(builders("dinesh"), schedule.Persona{ID: "richard", Role: domain.RoleArchitect}), blocked)

	require.Empty(t, starts(s))
	require.Equal(t, "needs you: the architect reported a block", schedule.Reasons(s, limits())[id("design")].Text)
}

func TestDecide_ATaskTheEngineStoppedShowsTheEnginesReasonAndNotAReportedBlock(t *testing.T) {
	stopped := ready("loop")
	stopped.Blocker = domain.BreakerTrip{Detail: "repeated the same call 8 times"}.StopReason()
	s := snapshot(builders("dinesh"), stopped)

	require.Empty(t, starts(s))
	reason := schedule.Reasons(s, limits())[id("loop")]
	require.Equal(t, "needs you: Stopped: repeated the same call 8 times", reason.Text)
	require.True(t, reason.NeedsYou)
}

func TestDecide_AnArchitectTaskWaitsWithTheRoleInItsReasonWhenRichardIsBusyOrNotThere(t *testing.T) {
	architectTask := ready("design")
	architectTask.Role = domain.RoleArchitect
	for name, want := range map[string]string{"busy": "no idle architect", "missing": "no architect on the floor yet"} {
		personas := builders("dinesh")
		if name == "busy" {
			personas = append(personas, busy(schedule.Persona{ID: "richard", Role: domain.RoleArchitect}))
		}
		s := snapshot(personas, architectTask)

		require.Empty(t, starts(s), name)
		require.Equal(t, want, schedule.Reasons(s, limits())[id("design")].Text, name)
	}
}

func TestDecide_AResearchTaskGoesToLaurieBesideACodeTaskForABuilderAndNeverToABuilder(t *testing.T) {
	researchTask := ready("survey")
	researchTask.Role = domain.RoleResearcher
	personas := append(builders("dinesh"), schedule.Persona{ID: "laurie", Role: domain.RoleResearcher})
	s := snapshot(personas, researchTask, ready("build"))

	require.ElementsMatch(t, []string{"survey>laurie", "build>dinesh"}, starts(s))
	require.Equal(t, []string{"survey>laurie"}, starts(snapshot(personas, researchTask)), "a builder never takes it")
}

func TestDecide_AResearchTaskWaitsWithTheRoleInItsReasonWhenLaurieIsBusyOrNotThere(t *testing.T) {
	researchTask := ready("survey")
	researchTask.Role = domain.RoleResearcher
	for name, want := range map[string]string{"busy": "no idle researcher", "missing": "no researcher on the floor yet"} {
		personas := builders("dinesh")
		if name == "busy" {
			personas = append(personas, busy(schedule.Persona{ID: "laurie", Role: domain.RoleResearcher}))
		}
		s := snapshot(personas, researchTask)

		require.Empty(t, starts(s), name)
		require.Equal(t, want, schedule.Reasons(s, limits())[id("survey")].Text, name)
	}
}

func TestDecide_ALauriWithOneResearchTaskRunningTakesTheNextOneOnlyWhenSheIsFree(t *testing.T) {
	first, second := ready("one"), ready("two")
	first.Role, second.Role = domain.RoleResearcher, domain.RoleResearcher
	personas := []schedule.Persona{{ID: "laurie", Role: domain.RoleResearcher}}

	require.Equal(t, []string{"one>laurie"}, starts(snapshot(personas, first, second)), "one at a time")
	personas[0] = busy(personas[0])
	require.Empty(t, starts(snapshot(personas, first, second)))
}

func TestDecide_ABlockReportedOnAResearchTaskNamesTheResearcher(t *testing.T) {
	blocked := ready("survey")
	blocked.Role = domain.RoleResearcher
	blocked.Blocker = "the question needs a time frame"
	s := snapshot([]schedule.Persona{{ID: "laurie", Role: domain.RoleResearcher}}, blocked)

	require.Equal(t, "needs you: the researcher reported a block", schedule.Reasons(s, limits())[id("survey")].Text)
}

func TestDecide_APersonaOfARoleThatTakesNoTasksIsNeverGivenOne(t *testing.T) {
	for _, role := range []domain.Role{domain.RoleHost, domain.RoleReviewer} {
		task := ready("a")
		task.Role = role
		s := snapshot([]schedule.Persona{{ID: "someone", Role: role}}, task)

		require.Empty(t, starts(s), role)
	}
}

func TestDecide_ASentBackTaskPrefersThePersonaWhoWorkedItAndOtherwiseAnyIdleBuilder(t *testing.T) {
	sentBack := worked("gabe", in(domain.TaskStateChangesRequested, ready("a")))
	personas := builders("dinesh", "carla", "gabe")

	require.Equal(t, []string{"a>gabe"}, starts(snapshot(personas, sentBack)))

	personas[2] = busy(personas[2])
	require.Equal(t, []string{"a>dinesh"}, starts(snapshot(personas, sentBack)))
}

func TestDecide_AReadyTaskPrefersThePersonaOfItsLastPredecessorThenTheLeastLoadedThenRosterOrder(t *testing.T) {
	predecessors := func(personas []schedule.Persona) schedule.Snapshot {
		return snapshot(personas,
			worked("carla", in(domain.TaskStateDone, ready("a"))),
			worked("gabe", in(domain.TaskStateDone, ready("b"))),
			ready("c", "a", "b"),
		)
	}
	all := builders("dinesh", "carla", "gabe")

	require.Equal(t, []string{"c>gabe"}, starts(predecessors(all)), "the last predecessor listed")

	gabeBusy := builders("dinesh", "carla", "gabe")
	gabeBusy[2] = busy(gabeBusy[2])
	require.Equal(t, []string{"c>carla"}, starts(predecessors(gabeBusy)), "the one before it when the last is busy")

	neither := builders("dinesh", "bighead", "carla", "gabe")
	neither[2], neither[3] = busy(neither[2]), busy(neither[3])
	require.Equal(t, []string{"c>dinesh"}, starts(predecessors(neither)), "roster order when no predecessor persona is idle and nobody is loaded")
}

func TestDecide_APersonaWithMoreOutstandingWorkIsLessPreferred(t *testing.T) {
	waitingForOwner := worked("dinesh", in(domain.TaskStateChangesRequested, ready("y")))
	waitingForOwner.Blocker = "needs you"
	s := snapshot(builders("dinesh", "carla"),
		worked("dinesh", in(domain.TaskStateVerifying, ready("x"))),
		waitingForOwner,
		worked("carla", in(domain.TaskStateVerifying, ready("z"))),
		ready("a"),
	)

	got := starts(s)

	require.Equal(t, []string{"a>carla"}, got)
}

func TestDecide_TasksStartByPriorityThenByBoardPosition(t *testing.T) {
	urgent := ready("late-but-urgent")
	urgent.Priority = 1
	low := ready("early-but-low")
	low.Priority = 4
	s := snapshot(builders("dinesh", "carla", "gabe", "gwart"), low, ready("middle-old"), ready("middle-new"), urgent)

	require.Equal(t, []string{"late-but-urgent>dinesh", "middle-old>carla", "middle-new>gabe", "early-but-low>gwart"}, starts(s))
}

func TestDecide_ASentBackTaskDoesNotJumpTheQueue(t *testing.T) {
	s := snapshot(builders("dinesh"), ready("first"), in(domain.TaskStateChangesRequested, ready("second")))

	require.Equal(t, []string{"first>dinesh"}, starts(s))
}

func TestDecide_BuildersGetTheCapMinusLiveRunsMinusTheReviewsWaitingForASlotAndNoCapLimitsNothing(t *testing.T) {
	cases := []struct {
		name         string
		live, review int
		cap          int
		want         int
	}{
		{"empty floor", 0, 0, 4, 4},
		{"two live", 2, 0, 4, 2},
		{"a review waiting reserves a slot", 0, 1, 4, 3},
		{"live and waiting add up", 1, 2, 4, 1},
		{"every slot reserved", 0, 4, 4, 0},
		{"more reviews than slots is capped at the cap", 0, 9, 4, 0},
		{"over capacity floors at zero", 5, 0, 4, 0},
		{"live plus reserve past the cap floors at zero", 3, 3, 4, 0},
		{"a cap of one", 0, 0, 1, 1},
		{"a cap of one with a review waiting", 0, 1, 1, 0},
		{"no cap starts every ready task with a free builder", 3, 2, 0, 6},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var tasks []schedule.Task
			for i := range 6 {
				tasks = append(tasks, ready(fmt.Sprintf("t%d", i)))
			}
			s := snapshot(builders("p1", "p2", "p3", "p4", "p5", "p6"), tasks...)
			s.LiveRuns, s.WaitingReviews = c.live, c.review

			got := schedule.Decide(s, schedule.Limits{Cap: c.cap, MaxAttempts: 3})

			require.Len(t, got, c.want)
			if c.want < len(tasks) {
				require.Equal(t, fmt.Sprintf("all %d slots are busy", c.cap), schedule.Reasons(s, schedule.Limits{Cap: c.cap, MaxAttempts: 3})[id(fmt.Sprintf("t%d", c.want))].Text)
			}
		})
	}
}

func TestDecide_AReviewWaitingForASlotIsNeverStarvedByNewBuilderWork(t *testing.T) {
	s := snapshot(builders("dinesh", "carla"), ready("a"))
	s.LiveRuns, s.WaitingReviews = 3, 1

	require.Empty(t, starts(s), "the one free slot belongs to the review")
	s.WaitingReviews = 0
	require.Equal(t, []string{"a>dinesh"}, starts(s))
}

func TestDecide_APausedLaneStartsNothingAndSaysWhy(t *testing.T) {
	s := snapshot(builders("dinesh"), ready("a"), ready("b", "a"))
	s.LaneOpen = false

	require.Empty(t, starts(s))
	waiting := texts(schedule.Reasons(s, limits()))
	require.Equal(t, "the usage lane is paused", waiting[id("a")])
	require.Equal(t, "waiting for a", waiting[id("b")])
}

func TestDecide_AnUnusableClaudeStartsNothingAndItsReasonComesBeforeTheLane(t *testing.T) {
	s := snapshot(builders("dinesh"), ready("a"), ready("b", "a"))
	s.Unusable = "Claude Code was not found"
	s.LaneOpen = false

	require.Empty(t, starts(s))
	waiting := texts(schedule.Reasons(s, limits()))
	require.Equal(t, "Claude Code was not found", waiting[id("a")])
	require.Equal(t, "waiting for a", waiting[id("b")])
	s.Unusable = ""
	s.LaneOpen = true
	require.Equal(t, []string{"a>dinesh"}, starts(s))
}

func TestWaiting_GivesAShortPlainReasonForEveryTaskThatDoesNotStart(t *testing.T) {
	blocked := ready("blocked")
	blocked.Blocker = "needs a token"
	spent := ready("spent")
	spent.Attempts = 3
	held := ready("held")
	held.Held = schedule.Reason{Text: "could not start: no disk"}
	s := snapshot(builders("dinesh"), ready("runs"), blocked, spent, held, in(domain.TaskStateActive, ready("working")))

	require.Equal(t, []string{"runs>dinesh"}, starts(s))
	waiting := texts(schedule.Reasons(s, limits()))
	require.Equal(t, map[domain.TaskID]string{
		id("blocked"): "needs you: the builder reported a block",
		id("spent"):   "needs you: it has used its 3 attempts",
		id("held"):    "could not start: no disk",
	}, waiting)
}

func TestWaiting_NamesAGoalThatIsNotRunning(t *testing.T) {
	s := snapshot(builders("dinesh"), ready("a"))
	s.Goals[0].State = domain.GoalStateProposed

	require.Equal(t, "the goal is not running", schedule.Reasons(s, limits())[id("a")].Text)
}

func TestDecide_TheSameInputAlwaysGivesTheSameOutput(t *testing.T) {
	personas := builders("dinesh", "carla", "gabe", "gwart", "bighead")
	tasks := []schedule.Task{
		worked("carla", in(domain.TaskStateDone, ready("a"))),
		ready("b", "a"), ready("c", "a"), ready("d"), in(domain.TaskStateChangesRequested, worked("gwart", ready("e"))), ready("f", "b", "c"),
	}
	tasks[3].Priority = 1
	s := snapshot(personas, tasks...)
	want := starts(s)

	for range 200 {
		require.Equal(t, want, starts(s))
		require.Equal(t, schedule.Reasons(s, limits()), schedule.Reasons(s, limits()))
	}
}

func TestDecide_DoesNotChangeItsInput(t *testing.T) {
	s := snapshot(builders("dinesh", "carla"), ready("b"), ready("a"))
	before := fmt.Sprintf("%+v", s)

	schedule.Decide(s, limits())
	schedule.Reasons(s, limits())

	require.Equal(t, before, fmt.Sprintf("%+v", s))
}

func TestDecide_NeverStartsATaskThatIsNotInTheTaskListTheGoalWasApprovedWith(t *testing.T) {
	s := snapshot(builders("dinesh", "gilfoyle"), ready("approved"), ready("orphan"))
	s.Goals[0].Tasks = []domain.TaskID{id("approved")}

	require.Equal(t, []string{"approved>dinesh"}, starts(s))
	require.Equal(t, "this task is not part of the plan the goal was approved with", schedule.Reasons(s, limits())[id("orphan")].Text)
}

func TestDecide_ATaskWhoseGoalListsNoTasksIsNeverStarted(t *testing.T) {
	s := snapshot(builders("dinesh"), ready("a"))
	s.Goals[0].Tasks = nil

	require.Empty(t, starts(s))
}

func TestDecide_APlanningGoalWithNoHostRunYetKeepsOneSlotSoTheHostIsNeverStarvedByBuilders(t *testing.T) {
	s := snapshot(builders("dinesh", "carla"), ready("a"))
	s.LiveRuns, s.WaitingHosts = 3, 1

	require.Empty(t, starts(s), "the one free slot belongs to the host")
	require.Equal(t, "all 4 slots are busy", schedule.Reasons(s, limits())[id("a")].Text)
	s.WaitingHosts = 0
	require.Equal(t, []string{"a>dinesh"}, starts(s))
}

func TestDecide_ReservedHostsAndReviewsAddUpAndNeverGoBelowZero(t *testing.T) {
	s := snapshot(builders("dinesh", "carla", "gabe"), ready("a"), ready("b"))
	s.LiveRuns, s.WaitingReviews, s.WaitingHosts = 1, 1, 1

	require.Equal(t, []string{"a>dinesh"}, starts(s), "four slots, one live, one for a review, one for a host: one is left")
	s.WaitingHosts = 5
	require.Empty(t, starts(s))
}

func stopped(t schedule.Task) schedule.Task {
	t.State = domain.TaskStateActive
	t.RunStopped = true
	t.Persona = "dinesh"
	return t
}

func actions(s schedule.Snapshot) []string {
	var out []string
	for _, start := range schedule.Decide(s, limits()) {
		verb := "start"
		if start.Resume {
			verb = "resume"
		}
		out = append(out, fmt.Sprintf("%s %s>%s", verb, start.Task, start.Persona))
	}
	return out
}

func TestDecide_ResumesAGoalTaskWhoseRunStoppedAndSaysWhyWhenItCannot(t *testing.T) {
	cases := map[string]struct {
		mutate func(*schedule.Snapshot)
		want   []string
		reason string
	}{
		"a stopped run is resumed on its own persona": {func(*schedule.Snapshot) {}, []string{"resume a>dinesh"}, ""},
		"a live run is left alone":                    {func(s *schedule.Snapshot) { s.Tasks[0].RunStopped = false }, nil, ""},
		"a standalone task is left to the owner":      {func(s *schedule.Snapshot) { s.Tasks[0].Goal = "" }, nil, ""},
		"a goal that is not running is left alone":    {func(s *schedule.Snapshot) { s.Goals[0].State = domain.GoalStateCancelled }, nil, "the goal is not running"},
		"a paused lane waits for the lane":            {func(s *schedule.Snapshot) { s.LaneOpen = false }, nil, "the usage lane is paused"},
		"an unusable claude waits for it":             {func(s *schedule.Snapshot) { s.Unusable = "Claude Code is not signed in" }, nil, "Claude Code is not signed in"},
		"no free slot waits for one":                  {func(s *schedule.Snapshot) { s.LiveRuns = 4 }, nil, "all 4 slots are busy"},
		"a failed resume backs off":                   {func(s *schedule.Snapshot) { s.Tasks[0].Held = schedule.Reason{Text: "could not resume: boom"} }, nil, "could not resume: boom"},
		"two resumes left":                            {func(s *schedule.Snapshot) { s.Tasks[0].Resumes = 2 }, []string{"resume a>dinesh"}, ""},
		"every resume used asks the owner":            {func(s *schedule.Snapshot) { s.Tasks[0].Resumes = 3 }, nil, "needs you: its run stopped, resume or stop it"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			s := snapshot(builders("dinesh"), stopped(ready("a")))
			s.Personas[0].Busy = true
			c.mutate(&s)

			require.Equal(t, c.want, actions(s))
			require.Equal(t, c.reason, schedule.Reasons(s, limits())[id("a")].Text)
		})
	}
}

func TestDecide_AResumeTakesASlotBeforeANewStart(t *testing.T) {
	s := snapshot(builders("dinesh", "carla"), stopped(ready("a")), ready("b"))
	s.Personas[0].Busy = true
	s.LiveRuns = 3

	require.Equal(t, []string{"resume a>dinesh"}, actions(s))
	require.Equal(t, "all 4 slots are busy", schedule.Reasons(s, limits())[id("b")].Text)
}

func TestReasons_PinWhichWaitingReasonsNeedTheOwner(t *testing.T) {
	cases := map[string]struct {
		mutate   func(*schedule.Snapshot)
		needsYou bool
	}{
		"the builder reported a block": {func(s *schedule.Snapshot) { s.Tasks[1].Blocker = "x" }, true},
		"every attempt is used":        {func(s *schedule.Snapshot) { s.Tasks[1].Attempts = 3 }, true},
		"a dependency is not on the board": {func(s *schedule.Snapshot) {
			s.Tasks[1].Deps = []domain.TaskID{id("ghost")}
		}, true},
		"a dependency was cancelled": {func(s *schedule.Snapshot) { s.Tasks[0].State = domain.TaskStateCancelled }, true},
		"a start failed too often": {func(s *schedule.Snapshot) {
			s.Tasks[0].State = domain.TaskStateDone
			s.Tasks[1].Held = schedule.Reason{Text: "x", NeedsYou: true}
		}, true},
		"a dependency is frozen":     {func(s *schedule.Snapshot) { s.Tasks[0].State = domain.TaskStateFrozen }, false},
		"a dependency is unfinished": {func(*schedule.Snapshot) {}, false},
		"a start failed once": {func(s *schedule.Snapshot) {
			s.Tasks[0].State = domain.TaskStateDone
			s.Tasks[1].Held = schedule.Reason{Text: "x"}
		}, false},
		"the role takes no tasks": {func(s *schedule.Snapshot) { s.Tasks[1].Role = domain.RoleReviewer }, false},
		"the goal is not running": {func(s *schedule.Snapshot) { s.Goals[0].State = domain.GoalStateProposed }, false},
		"the lane is paused": {func(s *schedule.Snapshot) {
			s.Tasks[0].State = domain.TaskStateDone
			s.LaneOpen = false
		}, false},
		"every slot is busy": {func(s *schedule.Snapshot) {
			s.Tasks[0].State = domain.TaskStateDone
			s.LiveRuns = 4
		}, false},
		"no builder is idle": {func(s *schedule.Snapshot) {
			s.Tasks[0].State = domain.TaskStateDone
			s.Personas[0].Busy = true
		}, false},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			s := snapshot(builders("dinesh"), ready("a"), ready("b", "a"))
			c.mutate(&s)

			reason, waiting := schedule.Reasons(s, limits())[id("b")]

			require.True(t, waiting)
			require.Equal(t, c.needsYou, reason.NeedsYou)
		})
	}
}

func TestReasons_AStoppedRunNeedsTheOwnerOnlyOnceItsResumesAreUsed(t *testing.T) {
	for resumes, needsYou := range map[int]bool{2: false, 3: true} {
		s := snapshot(builders("dinesh"), stopped(ready("a")))
		s.Personas[0].Busy = true
		s.Tasks[0].Resumes = resumes
		s.LiveRuns = 4

		reason, waiting := schedule.Reasons(s, limits())[id("a")]

		require.True(t, waiting)
		require.Equal(t, needsYou, reason.NeedsYou, "resumes used: %d", resumes)
	}
}

func TestDecide_ADocumentTaskForAPMStartsOnAnIdlePMAndWaitsWithTheRoleWhenNoPMIsOnTheFloor(t *testing.T) {
	prd := ready("prd")
	prd.Role = domain.RolePM

	onFloor := snapshot(append(builders("dinesh"), schedule.Persona{ID: "jared", Role: domain.RolePM}), prd)
	require.Equal(t, []string{"prd>jared"}, starts(onFloor))

	alone := snapshot(builders("dinesh"), prd)
	require.Empty(t, starts(alone))
	require.Equal(t, "no pm on the floor yet", schedule.Reasons(alone, limits())[id("prd")].Text)
}

func TestDecide_ACodeTaskForAQAEngineerAndADevopsEngineerStartOnThemAndNeverOnABuilder(t *testing.T) {
	suite, pipeline := ready("suite"), ready("pipeline")
	suite.Role, pipeline.Role = domain.RoleQA, domain.RoleDevops
	personas := append(builders("dinesh"), schedule.Persona{ID: "jian-yang", Role: domain.RoleQA}, schedule.Persona{ID: "john", Role: domain.RoleDevops})

	require.ElementsMatch(t, []string{"suite>jian-yang", "pipeline>john"}, starts(snapshot(personas, suite, pipeline)))
}
