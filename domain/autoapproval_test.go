package domain_test

import (
	"math"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func sizedItem(key, size, kind string) domain.PlanItemInput {
	role := map[string]string{"": "builder", "code": "builder", "document": "architect", "research": "researcher"}[kind]
	return domain.PlanItemInput{
		Key: key, Kind: kind, Role: role, Size: size,
		Contract: domain.ContractInput{Title: "Task " + key, Objective: "Do " + key + ".", Criteria: []string{"It works."}},
		Review:   domain.ReviewChoiceInput{Level: "full", Reason: "The test plan asks for the whole review."},
	}
}

func planOf(items ...domain.PlanItemInput) domain.PlanInput {
	return domain.PlanInput{Rationale: "small", Items: items}
}

func codeItems(n int, size string) domain.PlanInput {
	in := domain.PlanInput{Rationale: "small"}
	for i := range n {
		in.Items = append(in.Items, sizedItem("t"+strconv.Itoa(i), size, "code"))
	}
	return in
}

func settings(t *testing.T, on bool, items int, size string, kinds ...string) domain.AutoApprovalSettings {
	t.Helper()
	s, err := domain.ParseAutoApprovalSettings(domain.AutoApprovalSettingsInput{On: on, MaxItems: items, MaxSize: size, Kinds: kinds})
	require.NoError(t, err)
	return s
}

func TestDefaultAutoApproval_IsOnWithTwelveItemsUpToSizeLOfEveryKindAndAThirtySecondHold(t *testing.T) {
	s := domain.DefaultAutoApproval()

	require.True(t, s.On())
	require.Equal(t, 12, s.MaxItems())
	require.Equal(t, domain.SizeL, s.MaxSize())
	require.Equal(t, []domain.TaskKind{domain.KindCode, domain.KindDocument, domain.KindResearch}, s.Kinds())
	require.Equal(t, 30*time.Second, s.Hold())
	require.Equal(t, domain.AutoApprovalSettingsInput{On: true, MaxItems: 12, MaxSize: "L", Kinds: []string{"code", "document", "research"}, HoldSeconds: 30}, s.Input())
}

func TestParseAutoApprovalSettings_TheHoldIsZeroToAnHourInWholeSeconds(t *testing.T) {
	for _, seconds := range []int{0, 1, 30, 3600} {
		s, err := domain.ParseAutoApprovalSettings(domain.AutoApprovalSettingsInput{On: true, MaxItems: 4, MaxSize: "M", Kinds: []string{"code"}, HoldSeconds: seconds})
		require.NoError(t, err)
		require.Equal(t, time.Duration(seconds)*time.Second, s.Hold())
		require.Equal(t, seconds, s.Input().HoldSeconds)
	}
	for _, seconds := range []int{-1, 3601, 9223372037, math.MaxInt} {
		_, err := domain.ParseAutoApprovalSettings(domain.AutoApprovalSettingsInput{On: true, MaxItems: 4, MaxSize: "M", Kinds: []string{"code"}, HoldSeconds: seconds})
		require.ErrorIs(t, err, domain.ErrInvalid)
		require.Contains(t, err.Error(), "hold_seconds")
	}
}

func TestParseAutoApprovalSettings_RefusesEachBadLimitWithItsField(t *testing.T) {
	for name, tt := range map[string]struct {
		in    domain.AutoApprovalSettingsInput
		field string
	}{
		"no items":           {domain.AutoApprovalSettingsInput{On: true, MaxItems: 0, MaxSize: "M", Kinds: []string{"code"}}, "max_items"},
		"thirty-one items":   {domain.AutoApprovalSettingsInput{On: true, MaxItems: 31, MaxSize: "M", Kinds: []string{"code"}}, "max_items"},
		"a size of XL":       {domain.AutoApprovalSettingsInput{On: true, MaxItems: 4, MaxSize: "XL", Kinds: []string{"code"}}, "max_size"},
		"no size":            {domain.AutoApprovalSettingsInput{On: true, MaxItems: 4, MaxSize: "", Kinds: []string{"code"}}, "max_size"},
		"no kind":            {domain.AutoApprovalSettingsInput{On: true, MaxItems: 4, MaxSize: "M"}, "kinds"},
		"an empty kind":      {domain.AutoApprovalSettingsInput{On: true, MaxItems: 4, MaxSize: "M", Kinds: []string{""}}, "kinds"},
		"an unknown kind":    {domain.AutoApprovalSettingsInput{On: true, MaxItems: 4, MaxSize: "M", Kinds: []string{"poetry"}}, "kinds"},
		"a kind named twice": {domain.AutoApprovalSettingsInput{On: true, MaxItems: 4, MaxSize: "M", Kinds: []string{"code", "code"}}, "kinds"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := domain.ParseAutoApprovalSettings(tt.in)
			require.ErrorIs(t, err, domain.ErrInvalid)
			var ve *domain.ValidationError
			require.ErrorAs(t, err, &ve)
			require.Equal(t, tt.field, ve.Field)
		})
	}
}

func TestParseAutoApprovalSettings_NoKindAsksToTurnItOffOnlyWhileItIsOn(t *testing.T) {
	reason := func(on bool) string {
		_, err := domain.ParseAutoApprovalSettings(domain.AutoApprovalSettingsInput{On: on, MaxItems: 4, MaxSize: "M"})
		var ve *domain.ValidationError
		require.ErrorAs(t, err, &ve)
		require.Equal(t, "kinds", ve.Field)
		return ve.Reason
	}

	require.Equal(t, "pick at least one kind, or turn auto-approval off", reason(true))
	require.Equal(t, "pick at least one kind, so the limits are ready when auto-approval is turned on", reason(false))
}

func TestParseAutoApprovalSettings_AcceptsEveryEdgeAndKeepsKindsInTheirOwnOrder(t *testing.T) {
	for _, items := range []int{1, 12} {
		s := settings(t, false, items, "l", "research", "code")
		require.False(t, s.On())
		require.Equal(t, items, s.MaxItems())
		require.Equal(t, domain.SizeL, s.MaxSize())
		require.Equal(t, []domain.TaskKind{domain.KindCode, domain.KindResearch}, s.Kinds())
	}
}

func TestAutoApproval_TheDefaultLimits(t *testing.T) {
	defaults := domain.DefaultAutoApproval()
	for name, tt := range map[string]struct {
		plan   domain.PlanInput
		reason string
	}{
		"one S item qualifies":                   {codeItems(1, "S"), ""},
		"twelve L items qualify":                 {codeItems(12, "L"), ""},
		"thirteen items do not":                  {codeItems(13, "S"), "The plan has 13 items; this project allows up to 12"},
		"a document and a research item qualify": {planOf(sizedItem("a", "L", "code"), sizedItem("doc", "L", "document"), sizedItem("facts", "L", "research")), ""},
		"an item with no kind counts as code":    {planOf(sizedItem("a", "S", "")), ""},
	} {
		t.Run(name, func(t *testing.T) {
			verdict := domain.AutoApproval(domain.AutoApprovalCase{Floor: domain.Cast(), Plan: tt.plan, Settings: defaults})
			require.True(t, verdict.Checked())
			require.Equal(t, tt.reason, verdict.Reason())
			require.Equal(t, tt.reason == "", verdict.Qualifies())
		})
	}
}

func TestAutoApproval_ThePlansThatAlwaysAskComeFirstInThisOrder(t *testing.T) {
	small := codeItems(2, "S")
	for name, tt := range map[string]struct {
		c      domain.AutoApprovalCase
		reason string
	}{
		"the switch is off": {domain.AutoApprovalCase{Floor: domain.Cast(), Plan: small, Settings: settings(t, false, 4, "M", "code"), FirstPlan: true, Replan: true},
			"Auto-approval is off for this project"},
		"the first plan of the project": {domain.AutoApprovalCase{Floor: domain.Cast(), Plan: small, Settings: domain.DefaultAutoApproval(), FirstPlan: true, Replan: true},
			"This is the first plan for this project, and the first plan always waits for you"},
		"a plan made again after changes": {domain.AutoApprovalCase{Floor: domain.Cast(), Plan: codeItems(9, "L"), Settings: domain.DefaultAutoApproval(), Replan: true},
			"This plan was made again after you sent one back, and a plan made again always waits for you"},
		"a plan that fails validation": {domain.AutoApprovalCase{Floor: domain.Cast(), Plan: planOf(sizedItem("a", "S", "code"), sizedItem("a", "S", "code")), Settings: domain.DefaultAutoApproval()},
			"The plan did not pass validation"},
		"an empty plan": {domain.AutoApprovalCase{Floor: domain.Cast(), Settings: domain.DefaultAutoApproval()},
			"The plan did not pass validation"},
		"the zero settings": {domain.AutoApprovalCase{Floor: domain.Cast(), Plan: small},
			"Auto-approval is off for this project"},
	} {
		t.Run(name, func(t *testing.T) {
			verdict := domain.AutoApproval(tt.c)
			require.False(t, verdict.Qualifies())
			require.Equal(t, tt.reason, verdict.Reason())
		})
	}
}

func TestAutoApproval_CustomLimitsMoveEveryEdge(t *testing.T) {
	for name, tt := range map[string]struct {
		s      domain.AutoApprovalSettings
		plan   domain.PlanInput
		reason string
	}{
		"one item allowed, one item":         {settings(t, true, 1, "S", "code"), codeItems(1, "S"), ""},
		"one item allowed, two items":        {settings(t, true, 1, "S", "code"), codeItems(2, "S"), "The plan has 2 items; this project allows up to 1"},
		"thirty items allowed, thirty items": {settings(t, true, 30, "S", "code"), codeItems(30, "S"), ""},
		"size S allowed, an M item":          {settings(t, true, 4, "S", "code"), codeItems(1, "M"), `"Task t0" is size M; this project allows up to S`},
		"size S allowed, an S item":          {settings(t, true, 4, "S", "code"), codeItems(1, "S"), ""},
		"size L allowed, an L item":          {settings(t, true, 4, "L", "code"), codeItems(4, "L"), ""},
		"research allowed":                   {settings(t, true, 4, "M", "research"), planOf(sizedItem("facts", "S", "research")), ""},
		"only research allowed, a code item": {settings(t, true, 4, "M", "research"), codeItems(1, "S"), `"Task t0" is a code task; this project allows only research`},
		"only code allowed, a document item": {settings(t, true, 4, "M", "code"), planOf(sizedItem("doc", "S", "document")), `"Task doc" is a document task; this project allows only code`},
		"all three kinds named":              {settings(t, true, 4, "M", "code", "research"), planOf(sizedItem("doc", "S", "document")), `"Task doc" is a document task; this project allows only code and research`},
	} {
		t.Run(name, func(t *testing.T) {
			verdict := domain.AutoApproval(domain.AutoApprovalCase{Floor: domain.Cast(), Plan: tt.plan, Settings: tt.s})
			require.Equal(t, tt.reason, verdict.Reason())
			require.Equal(t, tt.reason == "", verdict.Qualifies())
		})
	}
}

func TestAutoApproval_ALongTitleIsClippedAndQuotedInTheReason(t *testing.T) {
	item := sizedItem("big", "L", "code")
	item.Contract.Title = `Make the "fast" path faster for every request that reaches the API gateway today`
	verdict := domain.AutoApproval(domain.AutoApprovalCase{Floor: domain.Cast(), Plan: planOf(item), Settings: settings(t, true, 4, "M", "code")})

	require.Equal(t, `"Make the \"fast\" path faster for every request that reaches t" is size L; this project allows up to M`, verdict.Reason())
}

func TestAutoApprovalVerdict_TheZeroVerdictIsUncheckedAndDoesNotQualify(t *testing.T) {
	var verdict domain.AutoApprovalVerdict

	require.False(t, verdict.Checked())
	require.False(t, verdict.Qualifies())
	require.Empty(t, verdict.Reason())
}

func TestAutoApprovalNote_NamesTheHostTheCountTheSizesAndTheRule(t *testing.T) {
	host, err := domain.ParseName("Erlich")
	require.NoError(t, err)
	three, err := domain.ParsePlan(planOf(sizedItem("a", "S", "code"), sizedItem("b", "M", "code"), sizedItem("c", "S", "document")))
	require.NoError(t, err)
	one, err := domain.ParsePlan(codeItems(1, "M"))
	require.NoError(t, err)

	require.Equal(t, "Approved automatically by Erlich: 3 items, sizes S M S, rule: project auto-approval", domain.AutoApprovalNote(three, host))
	require.Equal(t, "Approved automatically by Erlich: 1 item, size M, rule: project auto-approval", domain.AutoApprovalNote(one, host))
}
