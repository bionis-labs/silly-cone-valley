package domain_test

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func spotDocument(t *testing.T, observed int, others ...domain.ClaimInput) domain.ResearchDocument {
	t.Helper()
	var sources []domain.SourceInput
	var opened []domain.WebAddress
	claims := slices.Clone(others)
	for i := range observed {
		id := fmt.Sprintf("s%d", i+1)
		address := fmt.Sprintf("https://example.org/page/%d", i+1)
		sources = append(sources, domain.SourceInput{ID: id, URL: address, Title: "Page " + id})
		opened = append(opened, addresses(t, address)...)
		claims = append(claims, domain.ClaimInput{ID: fmt.Sprintf("c%d", i+1), Label: "observed", Text: "A fact.", Sources: []string{id}})
	}
	if len(others) > 0 {
		sources = append(sources, domain.SourceInput{ID: "s40", URL: "https://example.com/unopened", Title: "Unopened"})
	}
	report, err := domain.ParseResearchReportFrom(domain.ResearchInput{
		Summary: "Facts.", Claims: claims, Sources: sources, Checklist: []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "c1"}},
	}, domain.ResearchEvidence{Opened: opened})
	require.NoError(t, err)
	doc, err := domain.ParseResearchMarkdown(domain.RenderResearch("A question?", "Laurie", report))
	require.NoError(t, err)
	return doc
}

func chosenIDs(spot []domain.SpotClaim) []string {
	ids := make([]string, len(spot))
	for i, s := range spot {
		ids[i] = s.Claim.ID().String()
	}
	return ids
}

func TestSpotCheck_TakesEveryObservedClaimWhenThereAreThreeOrFewerAndNothingElse(t *testing.T) {
	single := domain.ClaimInput{ID: "c40", Label: "single-source", Text: "Said once.", Sources: []string{"s40"}}
	doc := spotDocument(t, 3, single)

	spot := domain.SpotCheck(hash(t, commitB), doc)

	require.ElementsMatch(t, []string{"c1", "c2", "c3"}, chosenIDs(spot))
	lines := strings.Split(doc.Markdown(), "\n")
	for _, s := range spot {
		require.True(t, strings.HasPrefix(lines[s.Line-1], "- "+s.Claim.ID().String()+" (observed: "), "the line is the claim's own line of report.md")
		require.Len(t, s.Sources, 1)
		require.Equal(t, "s"+strings.TrimPrefix(s.Claim.ID().String(), "c"), s.Sources[0].ID().String())
	}
}

func TestSpotCheck_TakesTheThreeObservedClaimsWithTheSmallestHashOfTheCommitAndTheClaimID(t *testing.T) {
	doc := spotDocument(t, 12)
	for _, commit := range []domain.GitHash{hash(t, commitB), hash(t, commitC)} {
		ids := make([]string, 12)
		for i := range ids {
			ids[i] = fmt.Sprintf("c%d", i+1)
		}
		slices.SortFunc(ids, func(a, b string) int {
			x, y := sha256.Sum256([]byte(commit.String()+"\x00"+a)), sha256.Sum256([]byte(commit.String()+"\x00"+b))
			return bytes.Compare(x[:], y[:])
		})

		spot := domain.SpotCheck(commit, doc)

		require.Equal(t, ids[:3], chosenIDs(spot), commit)
		require.Equal(t, chosenIDs(spot), chosenIDs(domain.SpotCheck(commit, doc)), "the same commit always chooses the same claims")
	}
	require.NotEqual(t, chosenIDs(domain.SpotCheck(hash(t, commitB), doc)), chosenIDs(domain.SpotCheck(hash(t, commitC), doc)), "another commit chooses afresh")
}

func TestSpotCheck_AReportWithNoObservedClaimHasNothingToCheck(t *testing.T) {
	doc := spotDocument(t, 0, domain.ClaimInput{ID: "c1", Label: "single-source", Text: "Said once.", Sources: []string{"s40"}})

	require.Empty(t, domain.SpotCheck(hash(t, commitB), doc))
}

func reviewOf(t *testing.T, verdict string, sources []domain.CitationInput) domain.Review {
	t.Helper()
	in := domain.VerdictInput{Verdict: verdict, Reasoning: "read it"}
	for _, name := range []string{"sources", "labels", "question", "scope"} {
		evidence := []domain.CitationInput{{Path: "report.md", Line: 1, Quote: "notice"}}
		if name == "sources" {
			evidence = sources
		}
		in.Categories = append(in.Categories, domain.CategoryInput{Category: name, Result: "pass", Evidence: evidence})
	}
	if verdict == string(domain.ReviewChangesRequested) {
		in.Categories[0].Result = "fail"
		in.Findings = []domain.FindingInput{{Severity: "major", Category: "sources", Path: "report.md", Line: 3, Text: "wrong"}}
	}
	review, err := domain.ParseVerdict(in, []string{"sources", "labels", "question", "scope"})
	require.NoError(t, err)
	return review
}

func TestUncheckedClaims_NamesEachChosenClaimWhoseLineIsNotCitedOrWhoseSourcesThisReviewDidNotOpen(t *testing.T) {
	spot := domain.SpotCheck(hash(t, commitB), spotDocument(t, 2))
	c1, c2 := spot[slices.IndexFunc(spot, func(s domain.SpotClaim) bool { return s.Claim.ID() == "c1" })], spot[slices.IndexFunc(spot, func(s domain.SpotClaim) bool { return s.Claim.ID() == "c2" })]
	opened := domain.ResearchEvidence{Opened: addresses(t, "https://example.org/page/1")}
	cite := func(path string, line int) domain.CitationInput {
		return domain.CitationInput{Path: path, Line: line, Quote: "claim"}
	}

	problems := domain.UncheckedClaims(spot, reviewOf(t, "approved", []domain.CitationInput{cite("report.md", c1.Line), cite("notes.md", c2.Line)}), opened)

	require.Equal(t, []string{
		fmt.Sprintf("c2: the sources category does not cite its line %d of report.md, and this review opened none of its sources (s2 https://example.org/page/2)", c2.Line),
	}, problems, "c1 is cited and opened, and a citation of another file does not count")
	require.Empty(t, domain.UncheckedClaims(spot, reviewOf(t, "approved", []domain.CitationInput{cite("report.md", c1.Line), cite("report.md", c2.Line)}), domain.ResearchEvidence{Opened: addresses(t, "https://example.org/page/1", "https://example.org/page/2")}))
	require.Empty(t, domain.UncheckedClaims(spot, reviewOf(t, "changes_requested", []domain.CitationInput{cite("report.md", 2)}), domain.ResearchEvidence{}), "a request for changes needs no spot check")
}

func TestUncheckedClaims_ACitationInAnotherCategoryDoesNotCount(t *testing.T) {
	spot := domain.SpotCheck(hash(t, commitB), spotDocument(t, 1))
	in := domain.VerdictInput{Verdict: "approved", Reasoning: "read it"}
	for _, name := range []string{"sources", "labels", "question", "scope"} {
		in.Categories = append(in.Categories, domain.CategoryInput{Category: name, Result: "pass", Evidence: []domain.CitationInput{{Path: "report.md", Line: 1, Quote: "notice"}}})
	}
	in.Categories[1].Evidence = append(in.Categories[1].Evidence, domain.CitationInput{Path: "report.md", Line: spot[0].Line, Quote: "claim"})
	review, err := domain.ParseVerdict(in, []string{"sources", "labels", "question", "scope"})
	require.NoError(t, err)

	problems := domain.UncheckedClaims(spot, review, domain.ResearchEvidence{Opened: addresses(t, "https://example.org/page/1")})

	require.Len(t, problems, 1)
	require.Contains(t, problems[0], "c1: the sources category does not cite its line")
}
