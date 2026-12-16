package domain_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func planWithNeeds(needs ...domain.TeamNeedInput) domain.PlanInput {
	in := codeItems(2, "S")
	in.TeamNeeds = needs
	return in
}

func need(role string, count int, reason string) domain.TeamNeedInput {
	return domain.TeamNeedInput{Role: role, Count: count, Reason: reason}
}

func TestParsePlan_TeamNeedsAreOptionalAndKeptWithThePlan(t *testing.T) {
	plain, err := domain.ParsePlan(codeItems(1, "S"))
	require.NoError(t, err)
	require.Empty(t, plain.TeamNeeds())
	require.Empty(t, plain.Input().TeamNeeds)

	plan, err := domain.ParsePlan(planWithNeeds(need("builder", 2, "  Two code tasks can run side by side.  "), need("reviewer", 1, "Someone has to read them.")))

	require.NoError(t, err)
	needs := plan.TeamNeeds()
	require.Len(t, needs, 2)
	require.Equal(t, domain.RoleBuilder, needs[0].Role())
	require.Equal(t, 2, needs[0].Count())
	require.Equal(t, "Two code tasks can run side by side.", needs[0].Reason())
	require.Equal(t, []domain.TeamNeedInput{need("builder", 2, "Two code tasks can run side by side."), need("reviewer", 1, "Someone has to read them.")}, plan.Input().TeamNeeds)
}

func TestParsePlan_TeamNeedsAreCheckedWithThePlanAndEveryProblemIsListed(t *testing.T) {
	long := strings.Repeat("x", 201)
	for name, tt := range map[string]struct {
		needs  []domain.TeamNeedInput
		expect string
	}{
		"the host":               {[]domain.TeamNeedInput{need("host", 1, "A second host.")}, "team need 1 role: must be a known role other than host"},
		"an unknown role":        {[]domain.TeamNeedInput{need("wizard", 1, "Magic.")}, "team need 1 role: must be a known role other than host"},
		"a role twice":           {[]domain.TeamNeedInput{need("builder", 1, "One."), need("builder", 1, "Two.")}, "names builder twice"},
		"a count of zero":        {[]domain.TeamNeedInput{need("builder", 0, "None.")}, "team need 1 count: must be 1 to 16"},
		"a count past the desks": {[]domain.TeamNeedInput{need("builder", 17, "Too many.")}, "team need 1 count: must be 1 to 16"},
		"no reason":              {[]domain.TeamNeedInput{need("builder", 1, "  ")}, "team need 1 reason: needs a reason"},
		"a long reason":          {[]domain.TeamNeedInput{need("builder", 1, long)}, "at most 200 characters"},
		"two paragraphs":         {[]domain.TeamNeedInput{need("builder", 1, "One.\n\nTwo.")}, "one paragraph"},
		"a control":              {[]domain.TeamNeedInput{need("builder", 1, "bell\a")}, "one paragraph"},
		"a C1 control":           {[]domain.TeamNeedInput{need("builder", 1, "nel\u0085here")}, "one paragraph"},
		"a bidi override":        {[]domain.TeamNeedInput{need("builder", 1, "bidi \u202eflip")}, "one paragraph"},
		"a zero width mark":      {[]domain.TeamNeedInput{need("builder", 1, "zero\u200bwidth")}, "one paragraph"},
		"a line separator":       {[]domain.TeamNeedInput{need("builder", 1, "line\u2028sep")}, "one paragraph"},
		"a blank line":           {[]domain.TeamNeedInput{need("builder", 1, "two\n \nparagraphs")}, "one paragraph"},
		"five items":             {[]domain.TeamNeedInput{need("builder", 1, "a"), need("qa", 1, "a"), need("pm", 1, "a"), need("ux", 1, "a"), need("legal", 1, "a")}, "has 5 items and at most 4 are allowed"},
		"the item is later":      {[]domain.TeamNeedInput{need("builder", 1, "Fine."), need("host", 1, "Bad.")}, "team need 2 role"},
	} {
		_, err := domain.ParsePlan(planWithNeeds(tt.needs...))

		require.ErrorIs(t, err, domain.ErrInvalid, name)
		require.ErrorContains(t, err, tt.expect, name)
	}
	_, err := domain.ParsePlan(planWithNeeds(need("host", 1, "x"), need("builder", 17, "y")))
	require.ErrorContains(t, err, "the plan has 2 problems")
}

func TestParsePlan_FourNeedsOfFourWithAReasonOfExactlyTwoHundredAreAllowed(t *testing.T) {
	reason := strings.Repeat("é", 200)

	_, err := domain.ParsePlan(planWithNeeds(need("builder", 4, reason), need("qa", 1, "a"), need("pm", 1, "a"), need("ux", 1, "a")))

	require.NoError(t, err)
}

func TestPlanFingerprint_ChangesWithTheTeamNeedsAndStaysTheSameWithoutThem(t *testing.T) {
	without, err := domain.ParsePlan(codeItems(2, "S"))
	require.NoError(t, err)
	one, err := domain.ParsePlan(planWithNeeds(need("builder", 1, "Help.")))
	require.NoError(t, err)
	two, err := domain.ParsePlan(planWithNeeds(need("builder", 2, "Help.")))
	require.NoError(t, err)

	require.NotEqual(t, without.Fingerprint(), one.Fingerprint())
	require.NotEqual(t, one.Fingerprint(), two.Fingerprint())
	again, err := domain.ParsePlan(codeItems(2, "S"))
	require.NoError(t, err)
	require.Equal(t, without.Fingerprint(), again.Fingerprint())
}

func floorOf(roles ...domain.Role) []domain.Persona {
	var floor []domain.Persona
	for i, role := range roles {
		floor = append(floor, domain.NewPersona(domain.PersonaID("p"+string(rune('a'+i))), domain.Name{}, role))
	}
	return floor
}

func TestAutoApproval_APlanWhoseTeamNeedsTheFloorCannotMeetNeverAutoApproves(t *testing.T) {
	asks := planWithNeeds(need("builder", 2, "Two code tasks can run side by side."))
	cases := map[string][]domain.Persona{
		"nobody of the role":  floorOf(domain.RoleHost),
		"fewer than asked":    floorOf(domain.RoleHost, domain.RoleBuilder),
		"another role holder": floorOf(domain.RoleHost, domain.RoleReviewer, domain.RoleReviewer),
	}
	for name, floor := range cases {
		verdict := domain.AutoApproval(domain.AutoApprovalCase{Plan: asks, Settings: domain.DefaultAutoApproval(), Floor: floor})

		require.False(t, verdict.Qualifies(), name)
		require.Contains(t, verdict.Reason(), "The plan asks for 2 builders and the floor has", name)
		require.Contains(t, verdict.Reason(), "hiring is your call", name)
	}
}

func TestAutoApproval_ATeamNeedTheFloorAlreadyMeetsDoesNotStopAnOtherwiseQualifyingPlan(t *testing.T) {
	asks := planWithNeeds(need("builder", 2, "Two code tasks can run side by side."))

	verdict := domain.AutoApproval(domain.AutoApprovalCase{Plan: asks, Settings: domain.DefaultAutoApproval(), Floor: floorOf(domain.RoleHost, domain.RoleBuilder, domain.RoleBuilder)})

	require.True(t, verdict.Qualifies(), verdict.Reason())
	one := planWithNeeds(need("builder", 1, "One."))
	require.Contains(t, domain.AutoApproval(domain.AutoApprovalCase{Plan: one, Settings: domain.DefaultAutoApproval(), Floor: floorOf(domain.RoleHost)}).Reason(), "asks for 1 builder and the floor has 0")
}

func TestAutoApproval_APlanWithNoTeamNeedsIsJudgedAsBeforeWhateverTheFloorHolds(t *testing.T) {
	verdict := domain.AutoApproval(domain.AutoApprovalCase{Plan: codeItems(2, "S"), Settings: domain.DefaultAutoApproval(), Floor: floorOf(domain.RoleHost, domain.RoleBuilder)})

	require.True(t, verdict.Qualifies())
}

func TestAutoApproval_APlanWithATaskForARoleNobodyOnTheFloorHoldsNeverAutoApprovesEvenWithNoTeamNeeds(t *testing.T) {
	plan := planOf(sizedItem("a", "S", "code"), sizedItem("b", "S", "document"))

	waits := domain.AutoApproval(domain.AutoApprovalCase{Plan: plan, Settings: domain.DefaultAutoApproval(), Floor: floorOf(domain.RoleHost, domain.RoleBuilder)})
	staffed := domain.AutoApproval(domain.AutoApprovalCase{Plan: plan, Settings: domain.DefaultAutoApproval(), Floor: floorOf(domain.RoleHost, domain.RoleBuilder, domain.RoleArchitect)})
	empty := domain.AutoApproval(domain.AutoApprovalCase{Plan: plan, Settings: domain.DefaultAutoApproval()})

	require.False(t, waits.Qualifies())
	require.Equal(t, "The plan has an architect task and nobody on the floor is an architect; hiring is your call, so the plan waits for you", waits.Reason())
	require.True(t, staffed.Qualifies(), staffed.Reason())
	require.False(t, empty.Qualifies())
}
