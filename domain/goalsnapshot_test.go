package domain_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestRestoreGoal_EveryStateSurvivesASnapshot(t *testing.T) {
	for _, state := range allGoalStates {
		t.Run(string(state), func(t *testing.T) {
			goal := goalIn(t, state)

			restored, err := domain.RestoreGoal(goal.Snapshot())

			require.NoError(t, err)
			require.Equal(t, goal, restored)
		})
	}
}

func TestRestoreGoal_TheGoalsThatCarryLeftoversSurviveToo(t *testing.T) {
	sentBack, ev, err := goalIn(t, domain.GoalStateProposed).SendBack("split it up", at)
	require.NoError(t, err)
	require.NotEmpty(t, ev)
	failedAfter, ev, err := sentBack.PlanFailed("the host did not answer", at)
	require.NoError(t, err)
	require.NotEmpty(t, ev)
	failedFirst, _, err := mustGoal(t).PlanFailed("the host did not answer", at)
	require.NoError(t, err)
	cancelledRunning, _, err := goalIn(t, domain.GoalStateRunning).Cancel(at)
	require.NoError(t, err)
	cancelledProposed, _, err := goalIn(t, domain.GoalStateProposed).Cancel(at)
	require.NoError(t, err)
	cancelledSentBack, _, err := sentBack.Cancel(at)
	require.NoError(t, err)

	for name, goal := range map[string]domain.Goal{
		"sent back": sentBack, "failed after a send back": failedAfter, "failed first": failedFirst,
		"cancelled while running": cancelledRunning, "cancelled while proposed": cancelledProposed, "cancelled after a send back": cancelledSentBack,
	} {
		t.Run(name, func(t *testing.T) {
			restored, err := domain.RestoreGoal(goal.Snapshot())

			require.NoError(t, err)
			require.Equal(t, goal, restored)
		})
	}
}

func TestGoal_ASnapshotIsACopy(t *testing.T) {
	goal := goalIn(t, domain.GoalStateRunning)

	snapshot := goal.Snapshot()
	snapshot.Tasks[0] = "x"
	snapshot.Plan.Items[0].Key = "x"

	require.Equal(t, goalTaskIDs(t), goal.Tasks())
	require.Equal(t, "api", goal.Plan().Items()[0].Key().String())
}

func TestRestoreGoal_AStoredPlanMayNameAKindAndARoleThatAProposedPlanCannotYet(t *testing.T) {
	s := goalIn(t, domain.GoalStateRunning).Snapshot()
	s.Plan.Items[0].Kind = "document"
	s.Plan.Items[0].Role = "architect"
	s.Plan.Items[1].Kind = "research"
	s.Plan.Items[1].Role = "researcher"

	restored, err := domain.RestoreGoal(s)

	require.NoError(t, err)
	items := restored.Plan().Items()
	require.Equal(t, []domain.TaskKind{domain.KindDocument, domain.KindResearch}, []domain.TaskKind{items[0].Kind(), items[1].Kind()})
	require.Equal(t, []domain.Role{domain.RoleArchitect, domain.RoleResearcher}, []domain.Role{items[0].Role(), items[1].Role()})
	require.Equal(t, s.Plan.Items[:2], restored.Snapshot().Plan.Items[:2])
}

func TestRestoreGoal_AStoredPlanWhoseResearchItemWaitsForCodeStillLoadsBecauseOnlyAProposedPlanIsHeldToTheRule(t *testing.T) {
	s := goalIn(t, domain.GoalStateRunning).Snapshot()
	s.Plan.Items[0].Kind, s.Plan.Items[0].Role = "", "builder"
	s.Plan.Items[1].Kind, s.Plan.Items[1].Role = "research", "researcher"
	s.Plan.Items[1].DependsOn = []string{s.Plan.Items[0].Key}

	restored, err := domain.RestoreGoal(s)

	require.NoError(t, err)
	require.Equal(t, domain.KindResearch, restored.Plan().Items()[1].Kind())
	_, proposeErr := domain.ParsePlan(restored.Plan().Input())
	require.ErrorIs(t, proposeErr, domain.ErrInvalid, "the same plan proposed today is refused")
}

func TestRestoreGoal_AStoredPlanWithAKindOrARoleNobodyKnowsIsStillRefused(t *testing.T) {
	for name, mutate := range map[string]func(*domain.PlanItemInput){
		"kind": func(i *domain.PlanItemInput) { i.Kind = "poetry" },
		"role": func(i *domain.PlanItemInput) { i.Role = "nobody" },
	} {
		s := goalIn(t, domain.GoalStateRunning).Snapshot()
		mutate(&s.Plan.Items[0])

		_, err := domain.RestoreGoal(s)

		require.ErrorIs(t, err, domain.ErrInvalid, name)
		require.Contains(t, err.Error(), "is not a known "+name, name)
	}
}

func TestRestoreGoal_RefusesWhatNoSequenceOfActionsCouldHaveMade(t *testing.T) {
	other, err := domain.ParseBranch("main")
	require.NoError(t, err)
	cases := map[string]struct {
		from   domain.GoalState
		mutate func(*domain.GoalSnapshot)
	}{
		"unknown state":                      {domain.GoalStateRunning, func(s *domain.GoalSnapshot) { s.State = "limbo" }},
		"bad brief":                          {domain.GoalStateRunning, func(s *domain.GoalSnapshot) { s.Brief = "  " }},
		"a root base with no commit":         {domain.GoalStateRunning, func(s *domain.GoalSnapshot) { s.RootBases = []domain.RootCommit{{Root: "repo"}} }},
		"no id":                              {domain.GoalStateRunning, func(s *domain.GoalSnapshot) { s.ID = "" }},
		"no project":                         {domain.GoalStateRunning, func(s *domain.GoalSnapshot) { s.ProjectID = "" }},
		"invalid plan":                       {domain.GoalStateRunning, func(s *domain.GoalSnapshot) { s.Plan.Items[0].Size = "XL" }},
		"rationale without items":            {domain.GoalStatePlanning, func(s *domain.GoalSnapshot) { s.Plan = domain.PlanInput{Rationale: "why"} }},
		"proposed without a plan":            {domain.GoalStateProposed, func(s *domain.GoalSnapshot) { s.Plan = domain.PlanInput{} }},
		"running without a plan":             {domain.GoalStateRunning, func(s *domain.GoalSnapshot) { s.Plan = domain.PlanInput{}; s.Tasks = nil }},
		"shipped without a plan":             {domain.GoalStateShipped, func(s *domain.GoalSnapshot) { s.Plan = domain.PlanInput{}; s.Tasks = nil }},
		"note without a plan":                {domain.GoalStatePlanning, func(s *domain.GoalSnapshot) { s.Note = "split it" }},
		"problem while running":              {domain.GoalStateRunning, func(s *domain.GoalSnapshot) { s.Problem = "why" }},
		"note while proposed":                {domain.GoalStateProposed, func(s *domain.GoalSnapshot) { s.Note = "why" }},
		"problem that is not trimmed":        {domain.GoalStatePlanning, func(s *domain.GoalSnapshot) { s.Problem = " why " }},
		"problem that is too long":           {domain.GoalStatePlanning, func(s *domain.GoalSnapshot) { s.Problem = strings.Repeat("a", 1001) }},
		"tasks while planning":               {domain.GoalStatePlanning, func(s *domain.GoalSnapshot) { s.Tasks = []domain.TaskID{"a"} }},
		"tasks while proposed":               {domain.GoalStateProposed, func(s *domain.GoalSnapshot) { s.Tasks = []domain.TaskID{"a", "b"} }},
		"running without tasks":              {domain.GoalStateRunning, func(s *domain.GoalSnapshot) { s.Tasks = nil }},
		"running with too few tasks":         {domain.GoalStateRunning, func(s *domain.GoalSnapshot) { s.Tasks = s.Tasks[:1] }},
		"cancelled with some of its tasks":   {domain.GoalStateCancelled, func(s *domain.GoalSnapshot) { s.Tasks = []domain.TaskID{"a"} }},
		"a task twice":                       {domain.GoalStateRunning, func(s *domain.GoalSnapshot) { s.Tasks[1] = s.Tasks[0] }},
		"an empty task id":                   {domain.GoalStateRunning, func(s *domain.GoalSnapshot) { s.Tasks[1] = "" }},
		"landing while running":              {domain.GoalStateRunning, func(s *domain.GoalSnapshot) { s.Landings = goalLanding(t, s.ID.Branch()) }},
		"landing on another branch":          {domain.GoalStateShipped, func(s *domain.GoalSnapshot) { s.Landings = goalLanding(t, other) }},
		"landing while ready to ship":        {domain.GoalStateReadyToShip, func(s *domain.GoalSnapshot) { s.Landings = goalLanding(t, s.ID.Branch()) }},
		"cancelled with a landing":           {domain.GoalStateCancelled, func(s *domain.GoalSnapshot) { s.Landings = goalLanding(t, s.ID.Branch()) }},
		"running that kept a problem":        {domain.GoalStateRunning, func(s *domain.GoalSnapshot) { s.Problem = "x" }},
		"ready to ship with a stray note":    {domain.GoalStateReadyToShip, func(s *domain.GoalSnapshot) { s.Note = "x" }},
		"shipped with fewer tasks than plan": {domain.GoalStateShipped, func(s *domain.GoalSnapshot) { s.Tasks = s.Tasks[:1] }},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			s := goalIn(t, c.from).Snapshot()
			c.mutate(&s)

			_, err := domain.RestoreGoal(s)

			require.ErrorIs(t, err, domain.ErrInvalid)
		})
	}
}
