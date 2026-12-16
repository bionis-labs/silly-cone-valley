package schedule_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/schedule"
)

func TestDecide_ATaskWhoseRoleNobodyHoldsWaitsForAHireAndNeverForAnIdlePerson(t *testing.T) {
	s := snapshot([]schedule.Persona{{ID: "erlich", Role: domain.RoleHost}}, ready("a"))

	reason := schedule.Reasons(s, limits())[id("a")]

	require.Equal(t, "no builder on the floor yet", reason.Text)
	require.False(t, reason.NeedsYou, "a hire is the owner's call, it is a wait and the Hire need is the one item")
	require.Equal(t, schedule.HireAsk{Role: domain.RoleBuilder}, reason.Hire)
	require.Empty(t, starts(s))
}

func TestDecide_ABusyBuilderIsAnIdleWaitNotAHire(t *testing.T) {
	s := snapshot([]schedule.Persona{busy(builders("dinesh")[0])}, ready("a"))

	reason := schedule.Reasons(s, limits())[id("a")]

	require.Equal(t, "no idle builder", reason.Text)
	require.True(t, reason.Hire.IsZero())
}

func TestDecide_NoBuilderOnTheFloorIsAHireEvenWhileTheLaneIsPausedOrTheSlotsAreFull(t *testing.T) {
	for name, change := range map[string]func(*schedule.Snapshot){
		"lane paused": func(s *schedule.Snapshot) { s.LaneOpen = false },
		"slots full":  func(s *schedule.Snapshot) { s.LiveRuns = 99 },
		"unusable":    func(s *schedule.Snapshot) { s.Unusable = "claude is not signed in" },
	} {
		s := snapshot(nil, ready("a"))
		change(&s)

		require.Equal(t, schedule.HireAsk{Role: domain.RoleBuilder}, schedule.Reasons(s, limits())[id("a")].Hire, name)
	}
}

func TestDecide_ATaskBoundToAPersonaWhoWasSentHomeWaitsForThatPersonaToComeBack(t *testing.T) {
	bound := ready("a")
	bound.Room = domain.RoomHold{Kind: domain.RoomHoldBound, Persona: "dinesh"}
	s := snapshot(builders("carla"), bound)
	s.Gone = []schedule.Persona{{ID: "dinesh", Name: "Dinesh", Role: domain.RoleBuilder}}

	reason := schedule.Reasons(s, limits())[id("a")]

	require.Equal(t, "Dinesh was sent home", reason.Text)
	require.Equal(t, schedule.HireAsk{Role: domain.RoleBuilder, Persona: "dinesh"}, reason.Hire)
	require.Empty(t, starts(s), "carla does not take a task a war room bound to someone else")
}

func TestDecide_ARunStoppedForAPersonaWhoWasSentHomeDoesNotResumeUntilTheyAreHiredBack(t *testing.T) {
	stopped := in(domain.TaskStateActive, worked("dinesh", ready("a")))
	stopped.RunStopped = true
	s := snapshot(builders("carla"), stopped)
	s.Gone = []schedule.Persona{{ID: "dinesh", Name: "Dinesh", Role: domain.RoleBuilder}}

	require.Empty(t, starts(s))
	require.Equal(t, schedule.HireAsk{Role: domain.RoleBuilder, Persona: "dinesh"}, schedule.Reasons(s, limits())[id("a")].Hire)

	s.Gone, s.Personas = nil, builders("dinesh")
	require.Equal(t, []string{"a>dinesh"}, starts(s))
}

func TestNeeds_OneItemPerRoleNamesItsTasksAndTheCastBeforeTheTombstones(t *testing.T) {
	first, second := ready("first"), ready("second")
	review := in(domain.TaskStateVerifying, ready("review"))
	design := ready("design")
	design.Role = domain.RoleArchitect
	s := snapshot([]schedule.Persona{{ID: "erlich", Role: domain.RoleHost}}, first, second, review, design)
	s.Candidates = []schedule.Persona{
		{ID: "dinesh", Name: "Dinesh", Role: domain.RoleBuilder},
		{ID: "gilfoyle", Name: "Gilfoyle", Role: domain.RoleReviewer},
		{ID: "richard", Name: "Richard", Role: domain.RoleArchitect},
		{ID: "gwart", Name: "Gwart", Role: domain.RoleBuilder},
	}
	waiting := schedule.Reasons(s, limits())
	waiting[id("review")] = schedule.Reason{Text: "no reviewer on the floor yet", Hire: schedule.HireAsk{Role: domain.RoleReviewer}}

	needs := schedule.Needs(s, waiting)

	require.Equal(t, []schedule.HireNeed{
		{Role: domain.RoleArchitect, Reason: "1 task is waiting for an architect.", Tasks: []schedule.TaskRef{{ID: id("design"), Title: "design"}}, Candidates: []domain.PersonaID{"richard"}},
		{Role: domain.RoleBuilder, Reason: "2 tasks are waiting for a builder.", Tasks: []schedule.TaskRef{{ID: id("first"), Title: "first"}, {ID: id("second"), Title: "second"}}, Candidates: []domain.PersonaID{"dinesh", "gwart"}},
		{Role: domain.RoleReviewer, Reason: "1 task is waiting for a reviewer.", Tasks: []schedule.TaskRef{{ID: id("review"), Title: "review"}}, Candidates: []domain.PersonaID{"gilfoyle"}},
	}, needs)
}

func TestNeeds_APersonaAGoalNeedsBackComesFirst(t *testing.T) {
	stopped := in(domain.TaskStateActive, worked("gwart", ready("a")))
	stopped.RunStopped = true
	s := snapshot(nil, stopped)
	s.Gone = []schedule.Persona{{ID: "gwart", Name: "Gwart", Role: domain.RoleBuilder}}
	s.Candidates = []schedule.Persona{{ID: "dinesh", Role: domain.RoleBuilder}, {ID: "gwart", Role: domain.RoleBuilder}}

	needs := schedule.Needs(s, schedule.Reasons(s, limits()))

	require.Len(t, needs, 1)
	require.Equal(t, []domain.PersonaID{"gwart", "dinesh"}, needs[0].Candidates)
}

func TestNeeds_NothingWaitingForAHireIsNoNeed(t *testing.T) {
	s := snapshot(builders("dinesh"), ready("a"))

	require.Empty(t, schedule.Needs(s, schedule.Reasons(s, limits())))
}

func TestDecide_AStoppedRunForAPersonaSentHomeSaysSoBeforeItSaysItsRunStopped(t *testing.T) {
	stopped := in(domain.TaskStateActive, worked("dinesh", ready("a")))
	stopped.RunStopped, stopped.Resumes = true, 3
	s := snapshot(nil, stopped)
	s.Gone = []schedule.Persona{{ID: "dinesh", Name: "Dinesh", Role: domain.RoleBuilder}}

	reason := schedule.Reasons(s, limits())[id("a")]

	require.Equal(t, "Dinesh was sent home", reason.Text)
	require.False(t, reason.NeedsYou)
	require.Equal(t, schedule.HireAsk{Role: domain.RoleBuilder, Persona: "dinesh"}, reason.Hire)
}

func TestNeeds_WithTheOfficeFullThereIsNoOneToHireAndTheReasonSaysSo(t *testing.T) {
	s := snapshot([]schedule.Persona{{ID: "erlich", Role: domain.RoleHost}}, ready("a"))
	s.OfficeFull = true
	s.Candidates = []schedule.Persona{{ID: "dinesh", Role: domain.RoleBuilder}}

	needs := schedule.Needs(s, schedule.Reasons(s, limits()))

	require.Len(t, needs, 1)
	require.Empty(t, needs[0].Candidates)
	require.Equal(t, "1 task is waiting for a builder, and the office has no free desk.", needs[0].Reason)
}
