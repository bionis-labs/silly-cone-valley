package domain_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const uxAsk = "Does the empty state say what to do next?"

func consults(t *testing.T, kind domain.TaskKind, own domain.Role, in ...domain.ConsultInput) []domain.Consult {
	t.Helper()
	out, err := domain.ParseConsults(in, kind, own)
	require.NoError(t, err)
	return out
}

func consultVerdict(t *testing.T, gate domain.Gate, commit string, approve bool) domain.Receipt {
	t.Helper()
	in := domain.VerdictInput{Verdict: "approved", Categories: []domain.CategoryInput{{Category: "question", Result: "pass", Evidence: []domain.CitationInput{cite("a.go", 3)}}}}
	if !approve {
		in = domain.VerdictInput{Verdict: "changes_requested", Findings: []domain.FindingInput{{Severity: "major", Category: "question", Path: "a.go", Line: 3, Text: "The empty state is blank."}}}
	}
	review, err := gate.ParseVerdict(in)
	require.NoError(t, err)
	subject, err := domain.ParseSubject(commit, treeB)
	require.NoError(t, err)
	receipt, err := domain.NewReviewReceipt(taskID(t), gate.ID(), subject, review, at, at.Add(time.Second))
	require.NoError(t, err)
	return receipt
}

func TestProfileFor_EachConsultIsALightReviewGateOfItsRoleAfterTheMainReview(t *testing.T) {
	roots := []domain.Root{repositoryRoot(t, "repo", "/work/repo", "main")}
	asked := consults(t, domain.KindCode, domain.RoleBuilder, domain.ConsultInput{Role: "ux", Ask: uxAsk}, domain.ConsultInput{Role: "qa", Ask: "Which edge cases are untested?"})

	for _, level := range []string{"none", "light", "full"} {
		t.Run(level, func(t *testing.T) {
			choice := reviewBy(t, level, domain.ChosenByHost).WithConsults(asked)
			gates := domain.ProfileFor(domain.KindCode, roots, choice).Gates()
			ux, qa := gates[len(gates)-2], gates[len(gates)-1]

			require.Equal(t, "consult-ux", ux.ID().String())
			require.Equal(t, domain.GateReview, ux.Kind())
			require.Equal(t, domain.RoleUX, ux.Role())
			require.Equal(t, uxAsk, ux.Ask())
			require.True(t, ux.Light())
			require.Equal(t, []string{"question"}, ux.Categories())
			require.Equal(t, "consult-qa", qa.ID().String())
			require.Equal(t, domain.RoleQA, qa.Role())
			require.True(t, choice.Wants(domain.KindCode, ux.ID()))
			if level != "none" {
				main := gates[len(gates)-3]
				require.Equal(t, "review", main.ID().String())
				require.Equal(t, domain.RoleReviewer, main.Role())
				require.Empty(t, main.Ask())
			}
		})
	}

	withoutUX := reviewBy(t, "none", domain.ChosenByOwner).WithConsults(asked[1:])
	require.False(t, withoutUX.Wants(domain.KindCode, asked[0].Gate()), "a consult the owner removed is no longer wanted")
	require.False(t, withoutUX.Wants(domain.KindCode, mustGate(t, "review")), "nor is the main review at none")

	research := domain.ProfileFor(domain.KindResearch, roots, reviewBy(t, "full", domain.ChosenByHost).WithConsults(asked))
	require.False(t, slices.ContainsFunc(research.Gates(), func(g domain.Gate) bool { return strings.HasPrefix(g.ID().String(), "consult-") }), "research has no consults")
}

func TestParseConsults_OneQuestionPerRoleNeverTheAuthorsRoleTheHostOrTheReviewerAndNoResearch(t *testing.T) {
	ux := domain.ConsultInput{Role: "ux", Ask: uxAsk}
	for name, tc := range map[string]struct {
		kind domain.TaskKind
		own  domain.Role
		in   []domain.ConsultInput
		want string
	}{
		"research":        {domain.KindResearch, domain.RoleResearcher, []domain.ConsultInput{ux}, "code and document tasks only"},
		"the task's role": {domain.KindCode, domain.RoleUX, []domain.ConsultInput{ux}, "the task's own role"},
		"the host":        {domain.KindCode, domain.RoleBuilder, []domain.ConsultInput{{Role: "host", Ask: uxAsk}}, "cannot ask the host"},
		"the reviewer":    {domain.KindDocument, domain.RoleArchitect, []domain.ConsultInput{{Role: "reviewer", Ask: uxAsk}}, "cannot ask the reviewer"},
		"twice":           {domain.KindCode, domain.RoleBuilder, []domain.ConsultInput{ux, {Role: "ux", Ask: "Another?"}}, "one consult per role"},
		"no such role":    {domain.KindCode, domain.RoleBuilder, []domain.ConsultInput{{Role: "designer", Ask: uxAsk}}, `"designer" is not a role`},
		"no question":     {domain.KindCode, domain.RoleBuilder, []domain.ConsultInput{{Role: "ux", Ask: "  "}}, "one question of 1 to 4000 characters"},
		"a long question": {domain.KindCode, domain.RoleBuilder, []domain.ConsultInput{{Role: "ux", Ask: strings.Repeat("é", 4001)}}, "one question of 1 to 4000 characters"},
		"two lines":       {domain.KindCode, domain.RoleBuilder, []domain.ConsultInput{{Role: "ux", Ask: "One?\nTwo?"}}, "on one line"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := domain.ParseConsults(tc.in, tc.kind, tc.own)
			require.ErrorIs(t, err, domain.ErrInvalid)
			require.Contains(t, err.Error(), tc.want)
		})
	}

	got := consults(t, domain.KindDocument, domain.RolePM, domain.ConsultInput{Role: " legal ", Ask: "  Does the licence allow this use?  "}, domain.ConsultInput{Role: "ux", Ask: strings.Repeat("é", 200)})
	require.Len(t, got, 2)
	require.Equal(t, domain.RoleLegal, got[0].Role())
	require.Equal(t, "Does the licence allow this use?", got[0].Ask())
	empty, err := domain.ParseConsults(nil, domain.KindResearch, domain.RoleResearcher)
	require.NoError(t, err)
	require.Empty(t, empty)
}

func TestJudge_AConsultThatApprovedStaysApprovedForLaterHandInsAndOneThatSentWorkBackRunsAgain(t *testing.T) {
	roots := []domain.Root{repositoryRoot(t, "repo", "/work/repo", "main")}
	choice := reviewBy(t, "full", domain.ChosenByHost).WithConsults(consults(t, domain.KindCode, domain.RoleBuilder, domain.ConsultInput{Role: "ux", Ask: uxAsk}))
	task := taskIn(t, domain.TaskStateVerifying)
	profile := domain.ProfileFor(domain.KindCode, roots, choice)
	gates := profile.Gates()
	consult := gates[len(gates)-1]
	checks := passReceipts(t, profile, subjectB(t), "consult-ux")
	checks = checks[:len(checks)-1]

	require.Equal(t, domain.Judgement{Outcome: domain.JudgementPending, Gate: consult.ID()}, profile.Judge(task.Delivery(), checks), "the consult runs after the main review")

	approvedEarlier := append(slices.Clone(checks), consultVerdict(t, consult, commitOf("e"), true))
	require.Equal(t, domain.JudgementPassed, profile.Judge(task.Delivery(), approvedEarlier).Outcome, "an approval of an earlier hand-in still counts")

	sentBackEarlier := append(slices.Clone(checks), consultVerdict(t, consult, commitOf("e"), false))
	require.Equal(t, domain.JudgementPending, profile.Judge(task.Delivery(), sentBackEarlier).Outcome, "a consult that sent work back reads the new hand-in")

	sentBackNow := append(slices.Clone(checks), consultVerdict(t, consult, commitB, false))
	require.Equal(t, domain.Judgement{Outcome: domain.JudgementFailed, Gate: consult.ID()}, profile.Judge(task.Delivery(), sentBackNow))

	main := gates[len(gates)-2]
	mainOnly := slices.DeleteFunc(slices.Clone(checks), func(r domain.Receipt) bool { return r.Gate() == main.ID() })
	require.Equal(t, domain.Judgement{Outcome: domain.JudgementPending, Gate: main.ID()}, profile.Judge(task.Delivery(), append(mainOnly, consultVerdict(t, consult, commitOf("e"), true))), "the main review reads every hand-in")
}

func TestConsultGate_SendsWorkBackOnlyForABlockerOrAMajorFinding(t *testing.T) {
	gates := domain.ProfileFor(domain.KindCode, nil, domain.ReviewChoice{}.WithConsults(consults(t, domain.KindCode, domain.RoleBuilder, domain.ConsultInput{Role: "ux", Ask: uxAsk})))
	consult := gates.Gates()[len(gates.Gates())-1]

	_, err := consult.ParseVerdict(domain.VerdictInput{Verdict: "changes_requested", Findings: []domain.FindingInput{{Severity: "minor", Category: "question", Path: "a.go", Line: 1, Text: "Wording."}}})
	require.ErrorIs(t, err, domain.ErrInvalid)
	require.Contains(t, err.Error(), "only for a blocker or a major finding")
}

func TestParsePlan_AnItemMayNameConsultsWhichAreCheckedAgainstItsKindAndRole(t *testing.T) {
	asked := planItem("a")
	asked.Consults = []domain.ConsultInput{{Role: "ux", Ask: uxAsk}}
	plan, err := domain.ParsePlan(domain.PlanInput{Items: []domain.PlanItemInput{asked}})
	require.NoError(t, err)
	review := plan.Items()[0].Review()
	require.Equal(t, []domain.ConsultRecord{{Role: domain.RoleUX, Ask: uxAsk}}, review.Record().Consults)
	require.Equal(t, domain.ChosenByHost, review.By())
	require.Equal(t, asked.Consults, plan.Input().Items[0].Consults)
	require.Equal(t, plan.Fingerprint(), mustPlan(t, planItem("a")).Fingerprint(), "consults are not part of the plan's identity")

	own := planItem("b")
	own.Consults = []domain.ConsultInput{{Role: "builder", Ask: uxAsk}}
	research := planItem("c")
	research.Kind, research.Role = "research", "researcher"
	research.Consults = []domain.ConsultInput{{Role: "ux", Ask: uxAsk}}
	problems := problemsOf(t, domain.PlanInput{Items: []domain.PlanItemInput{own, research}})
	require.Len(t, problems, 2)
	for _, p := range problems {
		require.Equal(t, "consults", p.Field)
	}
}

func mustPlan(t *testing.T, items ...domain.PlanItemInput) domain.Plan {
	t.Helper()
	plan, err := domain.ParsePlan(domain.PlanInput{Items: items})
	require.NoError(t, err)
	return plan
}

func TestTask_TheBuilderAddsAConsultOnceAndTheOwnerReplacesThem(t *testing.T) {
	task := taskIn(t, domain.TaskStateActive)

	asked, events, err := task.AskForConsult(domain.ConsultInput{Role: "ux", Ask: uxAsk}, at)
	require.NoError(t, err)
	require.Equal(t, []domain.Event{domain.TaskReviewSet{TaskScope: domain.TaskScope{TaskID: task.ID()}, From: domain.ReviewFull, To: domain.ReviewFull, By: domain.ChosenByBuilder, Consults: []domain.ConsultRecord{{Role: domain.RoleUX, Ask: uxAsk}}, At: at}}, events)
	require.Len(t, asked.Review().Consults(), 1)
	require.Equal(t, domain.ReviewFull, asked.Review().Level(), "a consult leaves the level as it was")

	again, events, err := asked.AskForConsult(domain.ConsultInput{Role: "ux", Ask: "Another question?"}, at)
	require.NoError(t, err)
	require.Empty(t, events, "one consult per role")
	require.Equal(t, uxAsk, again.Review().Consults()[0].Ask())

	_, _, err = asked.AskForConsult(domain.ConsultInput{Role: "builder", Ask: uxAsk}, at)
	require.ErrorIs(t, err, domain.ErrInvalid)

	raised, _, err := asked.AskForReview(reviewBy(t, "full", domain.ChosenByBuilder), at)
	require.NoError(t, err)
	require.Len(t, raised.Review().Consults(), 1, "a raise keeps the consults")

	cleared, events, err := asked.SetReview(reviewBy(t, "full", domain.ChosenByOwner), at)
	require.NoError(t, err)
	require.Empty(t, cleared.Review().Consults())
	require.Empty(t, events[0].(domain.TaskReviewSet).Consults)

	kept, events, err := cleared.SetReview(reviewBy(t, "full", domain.ChosenByOwner), at)
	require.NoError(t, err)
	require.Empty(t, events, "the same choice again changes nothing")
	require.True(t, kept.Review().Equal(cleared.Review()))

	_, _, err = taskIn(t, domain.TaskStateVerified).AskForConsult(domain.ConsultInput{Role: "ux", Ask: uxAsk}, at)
	require.ErrorIs(t, err, domain.ErrConflict)
}

func TestRestoreReviewChoice_ReadsBackItsConsults(t *testing.T) {
	asked := consults(t, domain.KindCode, domain.RoleBuilder, domain.ConsultInput{Role: "ux", Ask: uxAsk})
	for _, c := range []domain.ReviewChoice{domain.ReviewChoice{}.WithConsults(asked), reviewBy(t, "light", domain.ChosenByHost).WithConsults(asked)} {
		back, err := domain.RestoreReviewChoice(c.Record())
		require.NoError(t, err)
		require.True(t, c.Equal(back))
	}
	for _, bad := range [][]domain.ConsultRecord{{{Role: "host", Ask: uxAsk}}, {{Role: "ux", Ask: ""}}, {{Role: "ux", Ask: uxAsk}, {Role: "ux", Ask: uxAsk}}} {
		_, err := domain.RestoreReviewChoice(domain.ReviewRecord{Level: domain.ReviewFull, Consults: bad})
		require.ErrorIs(t, err, domain.ErrInvalid)
	}
}

func TestAutoApproval_APlanThatConsultsARoleNobodyHoldsWaitsForTheOwner(t *testing.T) {
	item := sizedItem("a", "S", "code")
	item.Consults = []domain.ConsultInput{{Role: "ux", Ask: uxAsk}}
	floor := slices.DeleteFunc(domain.Cast(), func(p domain.Persona) bool { return p.Role() == domain.RoleUX })

	verdict := domain.AutoApproval(domain.AutoApprovalCase{Floor: floor, Plan: planOf(item), Settings: domain.DefaultAutoApproval()})
	require.False(t, verdict.Qualifies())
	require.Equal(t, `"Task a" asks a UX designer for a consult and nobody on the floor is a UX designer; hiring is your call, so the plan waits for you`, verdict.Reason())

	require.True(t, domain.AutoApproval(domain.AutoApprovalCase{Floor: domain.Cast(), Plan: planOf(item), Settings: domain.DefaultAutoApproval()}).Qualifies())
}

func TestReviewPingPong_OnlyTheMainReviewCounts(t *testing.T) {
	gates := domain.ProfileFor(domain.KindCode, nil, domain.ReviewChoice{}.WithConsults(consults(t, domain.KindCode, domain.RoleBuilder, domain.ConsultInput{Role: "ux", Ask: uxAsk}))).Gates()
	consult := gates[len(gates)-1]
	receipts := []domain.Receipt{consultVerdict(t, consult, commitOf("e"), false), consultVerdict(t, consult, commitOf("f"), false)}

	require.Empty(t, domain.ReviewPingPong(receipts))
	require.Equal(t, []string{"correctness"}, domain.ReviewPingPong(append([]domain.Receipt{reviewReceipt(t, commitOf("e"), "correctness")}, append(receipts, reviewReceipt(t, commitOf("f"), "correctness"))...)))
}
