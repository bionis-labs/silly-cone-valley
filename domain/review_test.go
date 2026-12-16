package domain_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

var reviewCategories = []string{"correctness", "tests", "scope", "conflicts"}

func cite(path string, line int) domain.CitationInput {
	return domain.CitationInput{Path: path, Line: line, Quote: "return limit"}
}

func passingCategories() []domain.CategoryInput {
	var in []domain.CategoryInput
	for _, name := range reviewCategories {
		in = append(in, domain.CategoryInput{Category: name, Result: "pass", Evidence: []domain.CitationInput{cite("a.go", 3)}})
	}
	return in
}

func finding(path string, line int) domain.FindingInput {
	return domain.FindingInput{Severity: "major", Category: "correctness", Path: path, Line: line, Text: "Off by one.", Fix: "Use <=."}
}

func approval() domain.VerdictInput {
	return domain.VerdictInput{Verdict: "approved", Categories: passingCategories()}
}

func requestChanges(findings ...domain.FindingInput) domain.VerdictInput {
	return domain.VerdictInput{Verdict: "changes_requested", Findings: findings}
}

func TestParseVerdict_AnApprovalWithEvidenceForEveryCategoryPasses(t *testing.T) {
	review, err := domain.ParseVerdict(approval(), reviewCategories)

	require.NoError(t, err)
	require.Equal(t, domain.ReviewApproved, review.Verdict())
	require.Len(t, review.Results(), 4)
	require.Equal(t, domain.CategoryPass, review.Results()[0].Result)
	require.Equal(t, domain.Citation{Path: "a.go", Line: 3, Quote: "return limit"}, review.Results()[0].Evidence[0])
	require.Zero(t, review.Dropped())
}

func TestParseVerdict_AnApprovalNeedsAResultAndEvidenceForEveryDeclaredCategory(t *testing.T) {
	for _, missing := range reviewCategories {
		t.Run("no result for "+missing, func(t *testing.T) {
			in := approval()
			in.Categories = nil
			for _, c := range passingCategories() {
				if c.Category != missing {
					in.Categories = append(in.Categories, c)
				}
			}

			_, err := domain.ParseVerdict(in, reviewCategories)

			require.ErrorIs(t, err, domain.ErrInvalid)
			require.Contains(t, err.Error(), missing)
		})
		t.Run("no evidence for "+missing, func(t *testing.T) {
			in := approval()
			for i := range in.Categories {
				if in.Categories[i].Category == missing {
					in.Categories[i].Evidence = nil
				}
			}

			_, err := domain.ParseVerdict(in, reviewCategories)

			require.ErrorIs(t, err, domain.ErrInvalid)
			require.Contains(t, err.Error(), "evidence for "+missing)
		})
	}
}

func TestParseVerdict_AnApprovalWithAFailingCategoryIsContradictory(t *testing.T) {
	in := approval()
	in.Categories[1].Result = "fail"

	_, err := domain.ParseVerdict(in, reviewCategories)

	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestParseVerdict_AnApprovalNeedsOnlyTheCategoriesTheGateDeclares(t *testing.T) {
	in := domain.VerdictInput{Verdict: "approved", Categories: []domain.CategoryInput{{Category: "security", Result: "pass", Evidence: []domain.CitationInput{cite("a.go", 1)}}}}

	_, err := domain.ParseVerdict(in, []string{"security"})
	require.NoError(t, err)
	_, err = domain.ParseVerdict(in, reviewCategories)
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestParseVerdict_TheVerdictIsApprovedOrChangesRequested(t *testing.T) {
	for _, bad := range []string{"", "approve", "rejected", "APPROVED"} {
		in := approval()
		in.Verdict = bad

		_, err := domain.ParseVerdict(in, reviewCategories)

		require.ErrorIs(t, err, domain.ErrInvalid, bad)
	}
}

func TestParseVerdict_ResultsMustBePassOrFailAndOfADeclaredCategoryOnce(t *testing.T) {
	for name, mutate := range map[string]func(*domain.VerdictInput){
		"result":  func(in *domain.VerdictInput) { in.Categories[0].Result = "maybe" },
		"empty":   func(in *domain.VerdictInput) { in.Categories[0].Result = "" },
		"unknown": func(in *domain.VerdictInput) { in.Categories[0].Category = "style" },
		"twice":   func(in *domain.VerdictInput) { in.Categories[1].Category = in.Categories[0].Category },
		"in extra": func(in *domain.VerdictInput) {
			in.Categories = append(in.Categories, domain.CategoryInput{Category: "style", Result: "pass"})
		},
	} {
		in := approval()
		mutate(&in)

		_, err := domain.ParseVerdict(in, reviewCategories)

		require.ErrorIs(t, err, domain.ErrInvalid, name)
	}
}

func TestParseVerdict_EvidenceNeedsAPathALineAndAQuoteUpToThreeHundredRunes(t *testing.T) {
	for name, bad := range map[string]domain.CitationInput{
		"no path": {Path: " ", Line: 1, Quote: "q"}, "no line": {Path: "a.go", Line: 0, Quote: "q"}, "negative line": {Path: "a.go", Line: -2, Quote: "q"},
		"no quote": {Path: "a.go", Line: 1, Quote: " "}, "long quote": {Path: "a.go", Line: 1, Quote: strings.Repeat("é", 301)},
		"nul quote": {Path: "a.go", Line: 1, Quote: "a\x00"}, "control path": {Path: "a\n.go", Line: 1, Quote: "q"},
	} {
		in := approval()
		in.Categories[0].Evidence = []domain.CitationInput{bad}

		_, err := domain.ParseVerdict(in, reviewCategories)

		require.ErrorIs(t, err, domain.ErrInvalid, name)
	}
	in := approval()
	in.Categories[0].Evidence = []domain.CitationInput{{Path: "a.go", Line: 1, Quote: strings.Repeat("é", 300)}}
	_, err := domain.ParseVerdict(in, reviewCategories)
	require.NoError(t, err)
}

func TestParseVerdict_AtMostFortyEvidenceEntries(t *testing.T) {
	spread := func(total int) domain.VerdictInput {
		in := approval()
		for i := range in.Categories {
			in.Categories[i].Evidence = nil
		}
		for i := range total {
			in.Categories[i%4].Evidence = append(in.Categories[i%4].Evidence, cite("a.go", i+1))
		}
		return in
	}

	_, err := domain.ParseVerdict(spread(40), reviewCategories)
	require.NoError(t, err)
	_, err = domain.ParseVerdict(spread(41), reviewCategories)
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestParseVerdict_ChangesRequestedNeedsAtLeastOneFinding(t *testing.T) {
	_, err := domain.ParseVerdict(requestChanges(), reviewCategories)
	require.ErrorIs(t, err, domain.ErrInvalid)

	review, err := domain.ParseVerdict(requestChanges(finding("a.go", 12)), reviewCategories)

	require.NoError(t, err)
	require.Equal(t, domain.ReviewChangesRequested, review.Verdict())
	require.Equal(t, []domain.Finding{{Severity: domain.SeverityMajor, Category: "correctness", Path: "a.go", Line: 12, Text: "Off by one.", Fix: "Use <=."}}, review.Findings())
}

func TestParseVerdict_FindingsWithoutAPathAndALineAreDroppedAndCounted(t *testing.T) {
	review, err := domain.ParseVerdict(requestChanges(finding("", 4), finding("a.go", 0), finding("a.go", -1), finding("  ", 9), finding("b.go", 7)), reviewCategories)

	require.NoError(t, err)
	require.Equal(t, 4, review.Dropped())
	require.Len(t, review.Findings(), 1)
	require.Equal(t, "b.go", review.Findings()[0].Path)
	require.Contains(t, review.Summary(), "dropped: 4")
}

func TestParseVerdict_ChangesRequestedWhoseFindingsAllGotDroppedIsRefused(t *testing.T) {
	_, err := domain.ParseVerdict(requestChanges(finding("", 4)), reviewCategories)

	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestParseVerdict_AnApprovalMayCarryFindingsAndDropsTheUnlocatedOnes(t *testing.T) {
	in := approval()
	in.Findings = []domain.FindingInput{finding("a.go", 1), finding("", 0)}

	review, err := domain.ParseVerdict(in, reviewCategories)

	require.NoError(t, err)
	require.Len(t, review.Findings(), 1)
	require.Equal(t, 1, review.Dropped())
}

func TestParseVerdict_FindingsAreCheckedForSeverityCategoryTextAndFix(t *testing.T) {
	for name, mutate := range map[string]func(*domain.FindingInput){
		"severity":      func(f *domain.FindingInput) { f.Severity = "critical" },
		"no severity":   func(f *domain.FindingInput) { f.Severity = "" },
		"category":      func(f *domain.FindingInput) { f.Category = "style" },
		"no text":       func(f *domain.FindingInput) { f.Text = " " },
		"long text":     func(f *domain.FindingInput) { f.Text = strings.Repeat("é", 1001) },
		"long fix":      func(f *domain.FindingInput) { f.Fix = strings.Repeat("é", 1001) },
		"control path":  func(f *domain.FindingInput) { f.Path = "a\n.go" },
		"nul in text":   func(f *domain.FindingInput) { f.Text = "a\x00" },
		"long the path": func(f *domain.FindingInput) { f.Path = strings.Repeat("a", 501) },
	} {
		f := finding("a.go", 1)
		mutate(&f)

		_, err := domain.ParseVerdict(requestChanges(f), reviewCategories)

		require.ErrorIs(t, err, domain.ErrInvalid, name)
	}
	f := finding("a.go", 1)
	f.Text, f.Fix = strings.Repeat("é", 1000), ""
	_, err := domain.ParseVerdict(requestChanges(f), reviewCategories)
	require.NoError(t, err)
}

func TestParseVerdict_AtMostThirtyFindings(t *testing.T) {
	many := func(n int) []domain.FindingInput {
		var out []domain.FindingInput
		for i := range n {
			out = append(out, finding("a.go", i+1))
		}
		return out
	}

	_, err := domain.ParseVerdict(requestChanges(many(30)...), reviewCategories)
	require.NoError(t, err)
	_, err = domain.ParseVerdict(requestChanges(many(31)...), reviewCategories)
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestParseVerdict_ChangesRequestedMayCarryPartialResults(t *testing.T) {
	in := requestChanges(finding("a.go", 1))
	in.Categories = []domain.CategoryInput{{Category: "tests", Result: "fail"}, {Category: "correctness", Result: "fail", Evidence: []domain.CitationInput{cite("a.go", 1)}}}

	review, err := domain.ParseVerdict(in, reviewCategories)

	require.NoError(t, err)
	require.Equal(t, []string{"correctness", "tests"}, []string{review.Results()[0].Category, review.Results()[1].Category})
}

func TestReview_SummaryIsStableAndCoversEverything(t *testing.T) {
	in := requestChanges(finding("a.go", 12), finding("", 0))
	in.Categories = []domain.CategoryInput{{Category: "tests", Result: "fail", Evidence: []domain.CitationInput{{Path: "t_test.go", Line: 5, Quote: "no case\nfor 0"}}}}

	review, err := domain.ParseVerdict(in, reviewCategories)

	require.NoError(t, err)
	require.Equal(t, "verdict: changes_requested\n"+
		"tests: fail\n"+
		"  evidence t_test.go:5 \"no case\\nfor 0\"\n"+
		"finding major correctness a.go:12 \"Off by one.\" fix \"Use <=.\"\n"+
		"dropped: 1\n", review.Summary())
	again, err := domain.ParseVerdict(in, reviewCategories)
	require.NoError(t, err)
	require.Equal(t, review.Summary(), again.Summary())
}

func TestReview_GettersReturnCopies(t *testing.T) {
	review, err := domain.ParseVerdict(approval(), reviewCategories)
	require.NoError(t, err)

	review.Results()[0].Category = "x"
	review.Results()[0].Evidence[0].Path = "x"

	require.Equal(t, "correctness", review.Results()[0].Category)
	require.Equal(t, "a.go", review.Results()[0].Evidence[0].Path)
}

func TestGateProfile_TheReviewGateComesLastAndDeclaresItsCategories(t *testing.T) {
	gates := goodProfile(t).Gates()

	last := gates[len(gates)-1]
	require.Len(t, gates, 3)
	require.Equal(t, domain.GateReview, last.Kind())
	require.Equal(t, "review", last.ID().String())
	require.Equal(t, reviewCategories, last.Categories())
	require.Empty(t, gates[0].Categories())
}

func reviewSubject(t *testing.T) domain.Subject {
	t.Helper()
	return subjectB(t)
}

func TestReviewReceipt_AnApprovalIsAPassAndAChangeRequestIsAFailOnTheSubmittedCommit(t *testing.T) {
	profile := goodProfile(t)
	gate := domain.GateID{}
	for _, g := range profile.Gates() {
		if g.Kind() == domain.GateReview {
			gate = g.ID()
		}
	}
	approved, err := domain.ParseVerdict(approval(), reviewCategories)
	require.NoError(t, err)
	changes, err := domain.ParseVerdict(requestChanges(finding("a.go", 1)), reviewCategories)
	require.NoError(t, err)

	pass, err := domain.NewReviewReceipt(taskID(t), gate, reviewSubject(t), approved, at, at.Add(time.Second))
	require.NoError(t, err)
	fail, err := domain.NewReviewReceipt(taskID(t), gate, reviewSubject(t), changes, at, at.Add(time.Second))
	require.NoError(t, err)

	require.Equal(t, domain.VerdictPass, pass.Verdict())
	require.Equal(t, domain.VerdictFail, fail.Verdict())
	require.Equal(t, commitB, fail.Subject().Commit().String())
	require.Equal(t, changes.Findings(), fail.Review().Findings())
	require.NotEqual(t, pass.ID(), fail.ID())
	require.Equal(t, domain.ReceiptKey{Gate: gate, Commit: fail.Subject().Commit()}, fail.Key())
}

func TestReviewReceipt_TheIdCoversTheFindings(t *testing.T) {
	gate, err := domain.ParseGateID("review")
	require.NoError(t, err)
	one, err := domain.ParseVerdict(requestChanges(finding("a.go", 1)), reviewCategories)
	require.NoError(t, err)
	two, err := domain.ParseVerdict(requestChanges(finding("a.go", 2)), reviewCategories)
	require.NoError(t, err)

	first, err := domain.NewReviewReceipt(taskID(t), gate, reviewSubject(t), one, at, at)
	require.NoError(t, err)
	second, err := domain.NewReviewReceipt(taskID(t), gate, reviewSubject(t), two, at, at)
	require.NoError(t, err)
	again, err := domain.NewReviewReceipt(taskID(t), gate, reviewSubject(t), one, at, at)
	require.NoError(t, err)

	require.NotEqual(t, first.ID(), second.ID())
	require.Equal(t, first.ID(), again.ID())
}

func TestReviewReceipt_ARegularReceiptHasAStableIDAndNoReview(t *testing.T) {
	gate, err := domain.ParseGateID("build")
	require.NoError(t, err)
	plain, err := domain.NewReceipt(taskID(t), gate, reviewSubject(t), domain.VerdictPass, nil, at, at.Add(time.Second))
	require.NoError(t, err)

	require.Equal(t, domain.Review{}, plain.Review())
	require.Equal(t, "sha256:743bb9afb6faac5e3f84e8adb710b6f78f421f7e379f2a6c2b9277dae5169852", plain.ID())
}

func TestReviewReceipt_ARecordWithoutAVerdictIsRefused(t *testing.T) {
	gate, err := domain.ParseGateID("review")
	require.NoError(t, err)

	_, err = domain.NewReviewReceipt(taskID(t), gate, reviewSubject(t), domain.Review{}, at, at)
	require.ErrorIs(t, err, domain.ErrInvalid)
	approved, err := domain.ParseVerdict(approval(), reviewCategories)
	require.NoError(t, err)
	_, err = domain.NewReviewReceipt(taskID(t), gate, reviewSubject(t), approved, at.Add(time.Second), at)
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestJudge_AFailedReviewFailsTheTaskAndAMissingOneIsPending(t *testing.T) {
	profile := goodProfile(t)
	subject := reviewSubject(t)
	receipts := passReceipts(t, profile, subject, "")[:2]
	gate, err := domain.ParseGateID("review")
	require.NoError(t, err)

	pending := profile.Judge(oneRoot(t, subject), receipts)
	require.Equal(t, domain.JudgementPending, pending.Outcome)
	require.Equal(t, "review", pending.Gate.String())

	changes, err := domain.ParseVerdict(requestChanges(finding("a.go", 1)), reviewCategories)
	require.NoError(t, err)
	fail, err := domain.NewReviewReceipt(taskID(t), gate, subject, changes, at, at.Add(time.Second))
	require.NoError(t, err)
	failed := profile.Judge(oneRoot(t, subject), append(receipts, fail))
	require.Equal(t, domain.JudgementFailed, failed.Outcome)
	require.Equal(t, "review", failed.Gate.String())

	approved, err := domain.ParseVerdict(approval(), reviewCategories)
	require.NoError(t, err)
	pass, err := domain.NewReviewReceipt(taskID(t), gate, subject, approved, at, at.Add(2*time.Second))
	require.NoError(t, err)
	require.Equal(t, domain.JudgementPassed, profile.Judge(oneRoot(t, subject), append(append(receipts, fail), pass)).Outcome)
}

func TestRestoreReview_EveryKindOfReviewSurvivesASnapshot(t *testing.T) {
	partial := requestChanges(finding("a.go", 12), finding("", 0), finding("b.go", 4))
	partial.Categories = []domain.CategoryInput{{Category: "tests", Result: "fail", Evidence: []domain.CitationInput{{Path: "t_test.go", Line: 5, Quote: "no case"}}}}
	withFinding := approval()
	withFinding.Findings = []domain.FindingInput{finding("a.go", 9), finding("", 0)}
	custom := domain.VerdictInput{Verdict: "approved", Categories: []domain.CategoryInput{{Category: "security", Result: "pass", Evidence: []domain.CitationInput{cite("a.go", 1)}}}}
	cases := map[string]struct {
		in         domain.VerdictInput
		categories []string
	}{
		"approval":                   {approval(), reviewCategories},
		"approval with findings":     {withFinding, reviewCategories},
		"changes with partial":       {partial, reviewCategories},
		"changes without categories": {requestChanges(finding("a.go", 1)), reviewCategories},
		"custom categories":          {custom, []string{"security"}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			review, err := domain.ParseVerdict(c.in, c.categories)
			require.NoError(t, err)

			restored, err := domain.RestoreReview(review.Snapshot())

			require.NoError(t, err)
			require.Equal(t, review, restored)
			require.Equal(t, review.Summary(), restored.Summary())
		})
	}
}

func TestRestoreReview_RefusesWhatNoVerdictCouldHaveBeen(t *testing.T) {
	approved, err := domain.ParseVerdict(approval(), reviewCategories)
	require.NoError(t, err)
	changes, err := domain.ParseVerdict(requestChanges(finding("a.go", 1)), reviewCategories)
	require.NoError(t, err)
	cases := map[string]func() domain.ReviewSnapshot{
		"unknown verdict":          func() domain.ReviewSnapshot { s := approved.Snapshot(); s.Verdict = "maybe"; return s },
		"approval without results": func() domain.ReviewSnapshot { s := approved.Snapshot(); s.Results = nil; return s },
		"approval with a failing result": func() domain.ReviewSnapshot {
			s := approved.Snapshot()
			s.Results[0].Result = domain.CategoryFail
			return s
		},
		"approval without evidence": func() domain.ReviewSnapshot { s := approved.Snapshot(); s.Results[1].Evidence = nil; return s },
		"changes without findings":  func() domain.ReviewSnapshot { s := changes.Snapshot(); s.Findings = nil; return s },
		"finding without a line":    func() domain.ReviewSnapshot { s := changes.Snapshot(); s.Findings[0].Line = 0; return s },
		"finding without a path":    func() domain.ReviewSnapshot { s := changes.Snapshot(); s.Findings[0].Path = ""; return s },
		"one of two findings without a path": func() domain.ReviewSnapshot {
			s := changes.Snapshot()
			s.Findings = append(s.Findings, domain.Finding{Severity: domain.SeverityMinor, Category: "tests", Line: 3, Text: "Nowhere."})
			return s
		},
		"unknown severity":            func() domain.ReviewSnapshot { s := changes.Snapshot(); s.Findings[0].Severity = "huge"; return s },
		"negative dropped":            func() domain.ReviewSnapshot { s := changes.Snapshot(); s.Dropped = -1; return s },
		"category that is not a word": func() domain.ReviewSnapshot { s := approved.Snapshot(); s.Results[0].Category = "Bad Name"; return s },
		"result twice": func() domain.ReviewSnapshot {
			s := approved.Snapshot()
			s.Results = append(s.Results, s.Results[0])
			return s
		},
	}
	for name, build := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := domain.RestoreReview(build())

			require.ErrorIs(t, err, domain.ErrInvalid)
		})
	}
}

func TestReview_ASnapshotIsACopy(t *testing.T) {
	review, err := domain.ParseVerdict(approval(), reviewCategories)
	require.NoError(t, err)

	snapshot := review.Snapshot()
	snapshot.Results[0].Category = "x"
	snapshot.Results[0].Evidence[0].Path = "x"

	require.Equal(t, "correctness", review.Results()[0].Category)
	require.Equal(t, "a.go", review.Results()[0].Evidence[0].Path)
}
