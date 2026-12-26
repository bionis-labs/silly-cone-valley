package domain_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestProfileFor_TheReviewLevelDecidesTheReviewGateOfEveryKind(t *testing.T) {
	roots := []domain.Root{repositoryRoot(t, "repo", "/work/repo", "main")}
	checks := map[domain.TaskKind][]domain.GateKind{
		domain.KindCode:     {domain.GateDiffGuard, domain.GateChecklist},
		domain.KindDocument: {domain.GateDiffGuard, domain.GateChecklist, domain.GateArtifact},
		domain.KindResearch: {domain.GateDiffGuard, domain.GateChecklist, domain.GateArtifact},
	}
	full := map[domain.TaskKind][]string{
		domain.KindCode:     {"correctness", "tests", "scope", "conflicts"},
		domain.KindDocument: {"accuracy", "completeness", "scope", "conflicts"},
		domain.KindResearch: {"sources", "labels", "question", "scope"},
	}
	light := map[domain.TaskKind][]string{
		domain.KindCode:     {"correctness", "scope"},
		domain.KindDocument: {"accuracy", "scope"},
		domain.KindResearch: {"sources", "question"},
	}
	for kind, want := range checks {
		t.Run(kind.String(), func(t *testing.T) {
			none := domain.ProfileFor(kind, roots, reviewBy(t, "none", domain.ChosenByHost))
			require.Equal(t, want, kindsOf(none))

			lightGates := domain.ProfileFor(kind, roots, reviewBy(t, "light", domain.ChosenByHost)).Gates()
			review := lightGates[len(lightGates)-1]
			require.Equal(t, domain.GateReview, review.Kind())
			require.Equal(t, "review", review.ID().String())
			require.True(t, review.Light())
			require.Equal(t, light[kind], review.Categories())

			for _, choice := range []domain.ReviewChoice{{}, reviewBy(t, "full", domain.ChosenByHost)} {
				gates := domain.ProfileFor(kind, roots, choice).Gates()
				review := gates[len(gates)-1]
				require.False(t, review.Light())
				require.Equal(t, full[kind], review.Categories())
				require.Equal(t, append(want, domain.GateReview), kindsOf(domain.ProfileFor(kind, roots, choice)))
			}
		})
	}
}

func TestGateParseVerdict_ALightReviewSendsWorkBackOnlyForABlockerOrAMajorFinding(t *testing.T) {
	roots := []domain.Root{repositoryRoot(t, "repo", "/work/repo", "main")}
	reviewOf := func(level string) domain.Gate {
		gates := domain.ProfileFor(domain.KindCode, roots, reviewBy(t, level, domain.ChosenByHost)).Gates()
		return gates[len(gates)-1]
	}
	minor := finding("a.go", 3)
	minor.Severity = "minor"
	blocker := finding("a.go", 4)
	blocker.Severity = "blocker"

	_, err := reviewOf("light").ParseVerdict(requestChanges(minor))
	require.ErrorIs(t, err, domain.ErrInvalid)
	require.Contains(t, err.Error(), "only for a blocker or a major finding")

	for _, in := range []domain.VerdictInput{requestChanges(finding("a.go", 3)), requestChanges(blocker), requestChanges(minor, blocker)} {
		review, err := reviewOf("light").ParseVerdict(in)
		require.NoError(t, err)
		require.Equal(t, domain.ReviewChangesRequested, review.Verdict())
	}

	_, err = reviewOf("full").ParseVerdict(requestChanges(minor))
	require.NoError(t, err, "a full review may send work back for a minor finding, as before")

	approved := domain.VerdictInput{Verdict: "approved", Categories: []domain.CategoryInput{
		{Category: "correctness", Result: "pass", Evidence: []domain.CitationInput{cite("a.go", 3)}},
		{Category: "scope", Result: "pass", Evidence: []domain.CitationInput{cite("a.go", 3)}},
	}, Findings: []domain.FindingInput{minor}}
	review, err := reviewOf("light").ParseVerdict(approved)
	require.NoError(t, err, "a light approval lists the minor findings")
	require.Equal(t, domain.ReviewApproved, review.Verdict())
}

func TestParseReviewChoice_TheHostAndTheBuilderGiveAReasonAndTheOwnerMay(t *testing.T) {
	for _, by := range []domain.ReviewChooser{domain.ChosenByHost, domain.ChosenByBuilder} {
		_, err := domain.ParseReviewChoice(domain.ReviewChoiceInput{Level: "none"}, by)
		require.ErrorIs(t, err, domain.ErrInvalid, by)
	}
	owner, err := domain.ParseReviewChoice(domain.ReviewChoiceInput{Level: " light "}, domain.ChosenByOwner)
	require.NoError(t, err)
	require.Equal(t, domain.ReviewRecord{Level: domain.ReviewLight, By: domain.ChosenByOwner}, owner.Record())

	for name, in := range map[string]domain.ReviewChoiceInput{
		"an unknown level": {Level: "medium", Reason: "why"},
		"a long reason":    {Level: "full", Reason: strings.Repeat("x", 1001)},
		"two lines":        {Level: "full", Reason: "one\ntwo"},
	} {
		_, err := domain.ParseReviewChoice(in, domain.ChosenByOwner)
		require.ErrorIs(t, err, domain.ErrInvalid, name)
	}

	require.Equal(t, domain.ReviewFull, domain.ReviewChoice{}.Level(), "a task nobody chose for has the whole review")
}

func TestParsePlan_EveryProposedItemNamesAReviewLevelAndAReason(t *testing.T) {
	missing := planItem("a")
	missing.Review = domain.ReviewChoiceInput{}
	noReason := planItem("b")
	noReason.Review = domain.ReviewChoiceInput{Level: "none"}
	wrong := planItem("c")
	wrong.Review = domain.ReviewChoiceInput{Level: "skim", Reason: "small"}

	problems := problemsOf(t, domain.PlanInput{Items: []domain.PlanItemInput{missing, noReason, wrong}})

	require.Len(t, problems, 3)
	for _, p := range problems {
		require.Equal(t, "review", p.Field)
	}

	light := planItem("a")
	light.Review = domain.ReviewChoiceInput{Level: "light", Reason: "A small endpoint with its tests."}
	plan, err := domain.ParsePlan(domain.PlanInput{Items: []domain.PlanItemInput{light}})
	require.NoError(t, err)
	require.Equal(t, domain.ReviewRecord{Level: domain.ReviewLight, By: domain.ChosenByHost, Reason: "A small endpoint with its tests."}, plan.Items()[0].Review().Record())
	require.Equal(t, light.Review, plan.Input().Items[0].Review)
}

func TestTask_OnlyTheOwnerSetsAnyLevelAndTheOthersOnlyRaise(t *testing.T) {
	task := taskIn(t, domain.TaskStateVerifying)

	lowered, events, err := task.SetReview(reviewBy(t, "none", domain.ChosenByOwner), at)
	require.NoError(t, err)
	require.Equal(t, []domain.Event{domain.TaskReviewSet{TaskScope: domain.TaskScope{TaskID: task.ID()}, From: domain.ReviewFull, To: domain.ReviewNone, By: domain.ChosenByOwner, Reason: "The tests choose it.", At: at}}, events)
	require.Equal(t, domain.ReviewNone, lowered.Review().Level())

	_, events, err = lowered.SetReview(reviewBy(t, "none", domain.ChosenByOwner), at)
	require.NoError(t, err)
	require.Empty(t, events, "the same choice again changes nothing")

	for _, by := range []domain.ReviewChooser{domain.ChosenByHost, domain.ChosenByBuilder, domain.ChosenByEngine} {
		_, _, err := task.SetReview(reviewBy(t, "none", by), at)
		require.ErrorIs(t, err, domain.ErrInvalid, by)
	}
	for _, by := range []domain.ReviewChooser{domain.ChosenByHost, domain.ChosenByOwner} {
		_, _, err := lowered.AskForReview(reviewBy(t, "full", by), at)
		require.ErrorIs(t, err, domain.ErrInvalid, by)
	}

	light := reviewBy(t, "light", domain.ChosenByBuilder)
	raised, events, err := lowered.AskForReview(light, at)
	require.NoError(t, err)
	require.Len(t, events, 1)
	require.Equal(t, light, raised.Review())

	for _, level := range []string{"none", "light"} {
		same, events, err := raised.AskForReview(reviewBy(t, level, domain.ChosenByBuilder), at)
		require.NoError(t, err)
		require.Empty(t, events, "a builder cannot lower the review or ask for the same")
		require.Equal(t, light, same.Review())
	}

	verified := taskIn(t, domain.TaskStateVerified)
	_, _, err = verified.SetReview(reviewBy(t, "none", domain.ChosenByOwner), at)
	require.ErrorIs(t, err, domain.ErrConflict)
}

func TestTask_ANoneTaskIsVerifiedOnItsChecksAndTheEventSaysSo(t *testing.T) {
	task, _, err := taskIn(t, domain.TaskStateVerifying).SetReview(reviewBy(t, "none", domain.ChosenByOwner), at)
	require.NoError(t, err)
	profile := domain.ProfileFor(domain.KindCode, []domain.Root{repositoryRoot(t, "repo", "/work/repo", "main")}, task.Review())

	verified, events, err := task.Settle(profile, passReceipts(t, profile, subjectB(t), ""), at)

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateVerified, verified.State())
	require.Equal(t, domain.ReviewNone, events[len(events)-1].(domain.TaskVerified).Review)
}

func guardNoted(t *testing.T, rules ...domain.GuardRule) domain.Receipt {
	t.Helper()
	var counts []domain.RuleCount
	for _, r := range rules {
		counts = append(counts, domain.RuleCount{Rule: r, Count: 1})
	}
	receipt, err := domain.NewReceipt(taskID(t), mustGate(t, "guard"), subjectB(t), domain.VerdictPass,
		[]domain.Evidence{{Kind: domain.EvidenceDiff, Summary: "noted", Rules: counts, Notes: []string{"a_test.go was emptied."}}}, at, at.Add(time.Second))
	require.NoError(t, err)
	return receipt
}

func TestRaiseReview_TheGuardsEvidenceRaisesTheLevelAndNothingElseDoes(t *testing.T) {
	submitted := domain.TaskSubmitted{TaskScope: domain.TaskScope{TaskID: taskID(t)}, At: at}
	none, _, err := taskIn(t, domain.TaskStateVerifying).SetReview(reviewBy(t, "none", domain.ChosenByOwner), at)
	require.NoError(t, err)
	ownerSet := domain.TaskReviewSet{TaskScope: domain.TaskScope{TaskID: taskID(t)}, From: domain.ReviewFull, To: domain.ReviewNone, By: domain.ChosenByOwner, At: at}
	failed := domain.TaskChangesRequested{TaskScope: domain.TaskScope{TaskID: taskID(t)}, Gate: "checklist", At: at}

	for name, tc := range map[string]struct {
		history  []domain.Event
		receipts []domain.Receipt
		want     domain.ReviewLevel
	}{
		"a deleted protected test":   {[]domain.Event{submitted}, []domain.Receipt{guardNoted(t, domain.GuardDeleted)}, domain.ReviewFull},
		"an emptied protected test":  {[]domain.Event{submitted}, []domain.Receipt{guardNoted(t, domain.GuardGutted)}, domain.ReviewFull},
		"a replaced protected test":  {[]domain.Event{submitted}, []domain.Receipt{guardNoted(t, domain.GuardReplaced)}, domain.ReviewFull},
		"a file outside the scope":   {[]domain.Event{submitted}, []domain.Receipt{guardNoted(t, domain.GuardOutsideScope)}, domain.ReviewLight},
		"not a document":             {[]domain.Event{submitted}, []domain.Receipt{guardNoted(t, domain.GuardNotDocument)}, domain.ReviewLight},
		"both":                       {[]domain.Event{submitted}, []domain.Receipt{guardNoted(t, domain.GuardOutsideScope, domain.GuardDeleted)}, domain.ReviewFull},
		"an earlier failed gate":     {[]domain.Event{submitted, failed, submitted}, nil, domain.ReviewLight},
		"a clean hand-in":            {[]domain.Event{submitted}, []domain.Receipt{guardNoted(t)}, ""},
		"no hand-in yet":             {nil, []domain.Receipt{guardNoted(t, domain.GuardDeleted)}, ""},
		"only before the owner":      {[]domain.Event{submitted, failed, submitted, ownerSet}, []domain.Receipt{guardNoted(t, domain.GuardDeleted)}, ""},
		"after the owner's choice":   {[]domain.Event{submitted, ownerSet, submitted}, []domain.Receipt{guardNoted(t, domain.GuardDeleted)}, domain.ReviewFull},
		"a failure before the owner": {[]domain.Event{submitted, failed, ownerSet, submitted}, nil, ""},
	} {
		t.Run(name, func(t *testing.T) {
			choice, raised := domain.RaiseReview(none, tc.history, tc.receipts)

			require.Equal(t, tc.want != "", raised)
			if raised {
				require.Equal(t, tc.want, choice.Level())
				require.Equal(t, domain.ChosenByEngine, choice.By())
				require.NotEmpty(t, choice.Reason())
			}
		})
	}

	choice, raised := domain.RaiseReview(none, []domain.Event{submitted}, []domain.Receipt{guardNoted(t, domain.GuardGutted)})
	require.True(t, raised)
	require.Equal(t, "a_test.go was emptied.", choice.Reason(), "the guard's own note is the reason")

	_, raised = domain.RaiseReview(taskIn(t, domain.TaskStateVerifying), []domain.Event{submitted}, []domain.Receipt{guardNoted(t, domain.GuardDeleted)})
	require.False(t, raised, "a full review is never raised")
}

func TestRestoreReviewChoice_ReadsBackWhatAChoiceRecords(t *testing.T) {
	for _, c := range []domain.ReviewChoice{{}, reviewBy(t, "none", domain.ChosenByHost), reviewBy(t, "light", domain.ChosenByOwner)} {
		back, err := domain.RestoreReviewChoice(c.Record())
		require.NoError(t, err)
		require.Equal(t, c, back)
	}
	_, err := domain.RestoreReviewChoice(domain.ReviewRecord{Level: "medium"})
	require.ErrorIs(t, err, domain.ErrInvalid)
}
