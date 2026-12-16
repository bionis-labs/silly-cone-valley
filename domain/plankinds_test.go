package domain_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestPlanFingerprint_ADocumentPlanDiffersFromTheCodePlanWithTheSameItems(t *testing.T) {
	code, err := domain.ParsePlan(domain.PlanInput{Rationale: "why", Items: []domain.PlanItemInput{planItem("a"), planItem("b", "a")}})
	require.NoError(t, err)
	doc := planItem("a")
	doc.Kind = "document"
	document, err := domain.ParsePlan(domain.PlanInput{Rationale: "why", Items: []domain.PlanItemInput{doc, planItem("b", "a")}})
	require.NoError(t, err)

	require.NotEqual(t, code.Fingerprint(), document.Fingerprint())
	require.Equal(t, "70c6c12d5bbb96bb8927cc95a439079ec15d9ebd78f0d13842db90fc47a8325e", code.Fingerprint())
}

func TestPlanFingerprint_ADocumentAndAResearchPlanEachDifferFromTheCodePlanAndFromEachOther(t *testing.T) {
	fingerprints := map[string]string{}
	for _, kind := range []string{"", "document", "research"} {
		s := goalIn(t, domain.GoalStateRunning).Snapshot()
		s.Plan.Items[0].Kind = kind

		restored, err := domain.RestoreGoal(s)
		require.NoError(t, err)

		fingerprints[restored.Plan().Fingerprint()] = kind
	}
	require.Len(t, fingerprints, 3, "each kind gives its own fingerprint")
}

func TestPlanFingerprint_TheKindAloneChangesItEvenWithTheSameRoleAndText(t *testing.T) {
	build := func(kind string) string {
		item := planItem("a")
		item.Kind = kind
		plan, err := domain.ParsePlan(domain.PlanInput{Items: []domain.PlanItemInput{item}})
		require.NoError(t, err)
		return plan.Fingerprint()
	}

	require.Equal(t, build(""), build("code"))
	require.NotEqual(t, build("code"), build("document"))
}
