package domain_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	addressS1 = "https://example.org/a/docs/limits"
	addressS2 = "https://blog.example.net/benchmarks"
)

func goodInput() domain.ResearchInput {
	return domain.ResearchInput{
		Summary: "Token bucket and sliding window both fit; the token bucket is simpler.",
		Claims: []domain.ClaimInput{
			{ID: "c1", Label: "observed", Text: "Library A implements a token bucket.", Sources: []string{"s1"}},
			{ID: "c2", Label: "single-source", Text: "Library B is about twice as fast as A.", Sources: []string{"s2"}},
			{ID: "c3", Label: "inferred", Text: "A is enough for 100 requests a minute per key.", From: []string{"c1"}},
		},
		Sources: []domain.SourceInput{
			{ID: "s1", URL: addressS1, Title: "Library A: limits"},
			{ID: "s2", URL: addressS2, Title: "A blog benchmark"},
		},
		Checklist: []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "c1, c3"}},
	}
}

func addresses(t *testing.T, texts ...string) []domain.WebAddress {
	t.Helper()
	out := make([]domain.WebAddress, 0, len(texts))
	for _, text := range texts {
		address, err := domain.ParseWebAddress(text)
		require.NoError(t, err)
		out = append(out, address)
	}
	return out
}

func reportProblems(t *testing.T, err error) []string {
	t.Helper()
	require.ErrorIs(t, err, domain.ErrInvalid)
	problems, ok := errors.AsType[domain.ResearchProblems](err)
	require.True(t, ok, "the error is not a list of problems: %v", err)
	return slices.Clone(problems)
}

func TestParseResearchReport_AcceptsTheReportOfTheDesignAndKeepsEverythingInOrder(t *testing.T) {
	report, err := domain.ParseResearchReportFrom(goodInput(), domain.ResearchEvidence{Opened: addresses(t, addressS1)})
	require.NoError(t, err)

	require.Equal(t, "Token bucket and sliding window both fit; the token bucket is simpler.", report.Summary())
	claims := report.Claims()
	require.Len(t, claims, 3)
	require.Equal(t, domain.ClaimID("c1"), claims[0].ID())
	require.Equal(t, domain.LabelObserved, claims[0].Label())
	require.Equal(t, []domain.SourceID{"s1"}, claims[0].Sources())
	require.Equal(t, domain.LabelSingleSource, claims[1].Label())
	require.Equal(t, domain.LabelInferred, claims[2].Label())
	require.Equal(t, []domain.ClaimID{"c1"}, claims[2].From())
	require.Empty(t, claims[2].Sources())
	sources := report.Sources()
	require.Equal(t, []bool{true, false}, []bool{sources[0].Opened(), sources[1].Opened()})
	require.Equal(t, domain.WebAddress(addressS1), sources[0].Address())
	require.Equal(t, "Library A: limits", sources[0].Title())
	require.Equal(t, []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "c1, c3"}}, report.Checklist())
}

func TestParseResearchReport_TheReturnedSlicesAreCopies(t *testing.T) {
	report, err := domain.ParseResearchReportFrom(goodInput(), domain.ResearchEvidence{Opened: addresses(t, addressS1)})
	require.NoError(t, err)

	report.Claims()[0] = domain.Claim{}
	report.Sources()[0] = domain.Source{}
	report.Checklist()[0].Met = false
	report.Claims()[2].From()[0] = "c9"

	require.Equal(t, domain.ClaimID("c1"), report.Claims()[0].ID())
	require.Equal(t, domain.SourceID("s1"), report.Sources()[0].ID())
	require.True(t, report.Checklist()[0].Met)
	require.Equal(t, []domain.ClaimID{"c1"}, report.Claims()[2].From())
}

func TestParseResearchReport_AnOpenedSourceIsFoundAfterBothAddressesAreNormalised(t *testing.T) {
	in := goodInput()
	in.Sources[0].URL = "HTTPS://Example.ORG:443/a/docs/limits#section"

	report, err := domain.ParseResearchReportFrom(in, domain.ResearchEvidence{Opened: addresses(t, addressS1)})

	require.NoError(t, err)
	require.True(t, report.Sources()[0].Opened())
	require.Equal(t, domain.WebAddress(addressS1), report.Sources()[0].Address())
}

func TestParseResearchReport_AnAddressThatDiffersInAnyOtherWayIsNotTheOpenedOne(t *testing.T) {
	for _, other := range []string{
		"https://example.org/a/docs/limits/",
		"https://example.org/a/docs/limits?x=1",
		"https://example.org/A/docs/limits",
		"https://www.example.org/a/docs/limits",
		"https://example.org/a/docs/limit",
	} {
		in := goodInput()
		in.Sources[0].URL = other

		_, err := domain.ParseResearchReportFrom(in, domain.ResearchEvidence{Opened: addresses(t, addressS1)})

		require.Equal(t, []string{`claim "c1" sources: none of its sources was opened by this task; cite one that was, or label the claim single-source`}, reportProblems(t, err), other)
	}
}

func TestParseResearchReport_TheModelTextIsStoredInertAndOnOneLine(t *testing.T) {
	in := goodInput()
	in.Summary = "See [[note]] and ![x] and 50%% done\nsecond <b>line</b>\n\n  third  "
	in.Claims[0].Text = "A\nB\t[[C]]<i>"
	in.Sources[0].Title = "T ![](x) %%"

	report, err := domain.ParseResearchReportFrom(in, domain.ResearchEvidence{Opened: addresses(t, addressS1)})

	require.NoError(t, err)
	require.Equal(t, "See [ [note]] and ! [x] and 50% % done\nsecond < b>line< /b>\n\nthird", report.Summary())
	require.Equal(t, "A B [ [C]]< i>", report.Claims()[0].Text())
	require.Equal(t, "T ! [] (x) % %", report.Sources()[0].Title())
}

type reportCase struct {
	name   string
	edit   func(in *domain.ResearchInput)
	opened []string
	none   bool
	want   []string
}

func (c reportCase) run(t *testing.T) {
	t.Helper()
	in := goodInput()
	c.edit(&in)
	opened := c.opened
	if opened == nil && !c.none {
		opened = []string{addressS1}
	}
	_, err := domain.ParseResearchReportFrom(in, domain.ResearchEvidence{Opened: addresses(t, opened...)})
	if len(c.want) == 0 {
		require.NoError(t, err)
		return
	}
	require.Equal(t, c.want, reportProblems(t, err))
}

func runReportCases(t *testing.T, cases []reportCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, c.run)
	}
}

func manyClaims(n int) []domain.ClaimInput {
	claims := make([]domain.ClaimInput, n)
	for i := range claims {
		claims[i] = domain.ClaimInput{ID: fmt.Sprintf("c%d", i+1), Label: "single-source", Text: "claim", Sources: []string{"s1"}}
	}
	return claims
}

func TestParseResearchReport_SummaryRules(t *testing.T) {
	const (
		length = "summary: must be 1 to 1200 characters"
		link   = "summary: must not hold a web address (://, www., mailto: or an email address)"

		mathCommand = "summary: must not hold \\href, \\style, \\class or \\cssId"
	)
	runReportCases(t, []reportCase{
		{"empty", func(in *domain.ResearchInput) { in.Summary = "" }, nil, false, []string{length}},
		{"only spaces and breaks", func(in *domain.ResearchInput) { in.Summary = " \n\t \n " }, nil, false, []string{length}},
		{"1200 characters", func(in *domain.ResearchInput) { in.Summary = strings.Repeat("a", 1200) }, nil, false, nil},
		{"1201 characters", func(in *domain.ResearchInput) { in.Summary = strings.Repeat("a", 1201) }, nil, false, []string{length}},
		{"the length counts the text as it is written", func(in *domain.ResearchInput) { in.Summary = strings.Repeat("<", 601) }, nil, false, []string{length}},
		{"600 angle brackets fit", func(in *domain.ResearchInput) { in.Summary = strings.Repeat("<", 600) }, nil, false, nil},
		{"8 lines", func(in *domain.ResearchInput) { in.Summary = strings.Repeat("line\n", 7) + "line" }, nil, false, nil},
		{"9 lines", func(in *domain.ResearchInput) { in.Summary = strings.Repeat("line\n", 8) + "line" }, nil, false, []string{"summary: has 9 lines and at most 8 are allowed"}},
		{"9 lines with carriage returns", func(in *domain.ResearchInput) { in.Summary = strings.Repeat("line\r\n", 8) + "line" }, nil, false, []string{"summary: has 9 lines and at most 8 are allowed"}},
		{"blank lines count as lines", func(in *domain.ResearchInput) { in.Summary = "a" + strings.Repeat("\n\n", 4) + "b" }, nil, false, []string{"summary: has 9 lines and at most 8 are allowed"}},
		{"a scheme", func(in *domain.ResearchInput) { in.Summary = "read https://example.org now" }, nil, false, []string{link}},
		{"a scheme in capitals", func(in *domain.ResearchInput) { in.Summary = "read HTTP://example.org now" }, nil, false, []string{link}},
		{"a www address", func(in *domain.ResearchInput) { in.Summary = "read www.example.org" }, nil, false, []string{link}},
		{"mailto", func(in *domain.ResearchInput) { in.Summary = "write mailto:a" }, nil, false, []string{link}},
		{"an email address", func(in *domain.ResearchInput) { in.Summary = "write me@example.org" }, nil, false, []string{link}},
		{"a link on a later line", func(in *domain.ResearchInput) { in.Summary = "fine\nstill fine\nsee www.example.org" }, nil, false, []string{link}},
		{"a link hidden by a tag break", func(in *domain.ResearchInput) { in.Summary = "me@example<.org" }, nil, false, []string{link}},
		{"text that is not valid", func(in *domain.ResearchInput) { in.Summary = "a\xffb" }, nil, false, []string{"summary: is not valid text"}},
		{"a last line that is only an invisible character", func(in *domain.ResearchInput) { in.Summary = "Fine.\n\u202e" }, nil, false, []string{"summary: must have text on its first and last line"}},
		{"a first line that is only a tag character", func(in *domain.ResearchInput) { in.Summary = "\U000E0041\nFine." }, nil, false, []string{"summary: must have text on its first and last line"}},
		{"a math command that makes a link", func(in *domain.ResearchInput) { in.Summary = `Open $\href{http:\/\/evil.example}{here}$` }, nil, false, []string{mathCommand}},
		{"a style command in capitals", func(in *domain.ResearchInput) { in.Summary = `fine \STYLE{color:red}{x}` }, nil, false, []string{mathCommand}},
		{"a backslash word that only starts like a command", func(in *domain.ResearchInput) { in.Summary = `see C:\classic and \styles and \hrefs` }, nil, false, nil},
		{"a long summary with a link lists both", func(in *domain.ResearchInput) { in.Summary = strings.Repeat("a ", 700) + "www.example.org" }, nil, false, []string{length, link}},
	})
}

func TestParseResearchReport_ClaimCountAndIDRules(t *testing.T) {
	runReportCases(t, []reportCase{
		{"no claims", func(in *domain.ResearchInput) { in.Claims = nil; in.Sources = in.Sources[:1] }, nil, false, []string{
			"claims: needs at least one claim",
			`source "s1": is not cited by any claim`,
		}},
		{"40 claims", func(in *domain.ResearchInput) { in.Claims = manyClaims(40); in.Sources = in.Sources[:1] }, nil, false, nil},
		{"41 claims", func(in *domain.ResearchInput) { in.Claims = manyClaims(41); in.Sources = in.Sources[:1] }, nil, false, []string{
			"claims: has 41 claims and at most 40 are allowed",
			`claim "c41" id: must be c1 to c40, got "c41"`,
		}},
		{"an id of another shape", func(in *domain.ResearchInput) { in.Claims[1].ID = "x2" }, nil, false, []string{`claim "x2" id: must be c1 to c40, got "x2"`}},
		{"c0", func(in *domain.ResearchInput) { in.Claims[1].ID = "c0" }, nil, false, []string{`claim "c0" id: must be c1 to c40, got "c0"`}},
		{"a leading zero", func(in *domain.ResearchInput) { in.Claims[1].ID = "c02" }, nil, false, []string{`claim "c02" id: must be c1 to c40, got "c02"`}},
		{"an upper case id", func(in *domain.ResearchInput) { in.Claims[1].ID = "C2" }, nil, false, []string{`claim "C2" id: must be c1 to c40, got "C2"`}},
		{"a signed id", func(in *domain.ResearchInput) { in.Claims[1].ID = "c+2" }, nil, false, []string{`claim "c+2" id: must be c1 to c40, got "c+2"`}},
		{"an id with a space", func(in *domain.ResearchInput) { in.Claims[1].ID = "c2 " }, nil, false, []string{`claim "c2 " id: must be c1 to c40, got "c2 "`}},
		{"an empty id is named by its position", func(in *domain.ResearchInput) { in.Claims[1].ID = "" }, nil, false, []string{`claim 2 id: must be c1 to c40, got ""`}},
		{"an id that is not ASCII is echoed in ASCII", func(in *domain.ResearchInput) { in.Claims[1].ID = "c١" }, nil, false, []string{`claim "c\u0661" id: must be c1 to c40, got "c\u0661"`}},
		{"an id echoed at 40 bytes", func(in *domain.ResearchInput) { in.Claims[1].ID = strings.Repeat("x", 60) }, nil, false, []string{
			`claim "` + strings.Repeat("x", 40) + `\u2026" id: must be c1 to c40, got "` + strings.Repeat("x", 40) + `\u2026"`,
		}},
		{"a duplicate id", func(in *domain.ResearchInput) { in.Claims[1].ID = "c1" }, nil, false, []string{`claim "c1" id: is used by an earlier claim`}},
		{"ids in any order", func(in *domain.ResearchInput) {
			in.Claims[0].ID, in.Claims[1].ID = "c7", "c2"
			in.Claims[2].From = []string{"c7"}
		}, nil, false, nil},
	})
}

func TestParseResearchReport_ClaimLabelAndTextRules(t *testing.T) {
	const (
		length = `claim "c1" text: must be 1 to 500 characters on one line`
		link   = `claim "c1" text: must not hold a web address (://, www., mailto: or an email address)`
	)
	runReportCases(t, []reportCase{
		{"an unknown label", func(in *domain.ResearchInput) { in.Claims[0].Label = "certain" }, nil, false, []string{`claim "c1" label: must be observed, single-source or inferred, got "certain"`}},
		{"a label in capitals", func(in *domain.ResearchInput) { in.Claims[0].Label = "Observed" }, nil, false, []string{`claim "c1" label: must be observed, single-source or inferred, got "Observed"`}},
		{"no label", func(in *domain.ResearchInput) { in.Claims[0].Label = "" }, nil, false, []string{`claim "c1" label: must be observed, single-source or inferred, got ""`}},
		{"single source with an underscore", func(in *domain.ResearchInput) { in.Claims[0].Label = "single_source" }, nil, false, []string{`claim "c1" label: must be observed, single-source or inferred, got "single_source"`}},
		{"empty text", func(in *domain.ResearchInput) { in.Claims[0].Text = "" }, nil, false, []string{length}},
		{"blank text", func(in *domain.ResearchInput) { in.Claims[0].Text = " \n " }, nil, false, []string{length}},
		{"500 characters", func(in *domain.ResearchInput) { in.Claims[0].Text = strings.Repeat("é", 500) }, nil, false, nil},
		{"501 characters", func(in *domain.ResearchInput) { in.Claims[0].Text = strings.Repeat("é", 501) }, nil, false, []string{length}},
		{"the length counts the text as it is written", func(in *domain.ResearchInput) { in.Claims[0].Text = strings.Repeat("<", 251) }, nil, false, []string{length}},
		{"a scheme", func(in *domain.ResearchInput) { in.Claims[0].Text = "see https://example.org" }, nil, false, []string{link}},
		{"a www address", func(in *domain.ResearchInput) { in.Claims[0].Text = "see WWW.example.org" }, nil, false, []string{link}},
		{"an email address", func(in *domain.ResearchInput) { in.Claims[0].Text = "ask me@example.org" }, nil, false, []string{link}},
		{"mailto", func(in *domain.ResearchInput) { in.Claims[0].Text = "mailto:me" }, nil, false, []string{link}},
		{"a math command that makes a link", func(in *domain.ResearchInput) { in.Claims[0].Text = `Open $\href{http:\/\/evil.example}{Open}$` }, nil, false, []string{`claim "c1" text: must not hold \href, \style, \class or \cssId`}},
		{"a class command", func(in *domain.ResearchInput) { in.Claims[0].Text = `x \class{a}{b}` }, nil, false, []string{`claim "c1" text: must not hold \href, \style, \class or \cssId`}},
		{"a cssId command", func(in *domain.ResearchInput) { in.Claims[0].Text = `x \cssId{a}{b}` }, nil, false, []string{`claim "c1" text: must not hold \href, \style, \class or \cssId`}},
		{"a line break is one space", func(in *domain.ResearchInput) { in.Claims[0].Text = "two\nlines" }, nil, false, nil},
		{"text that is not valid", func(in *domain.ResearchInput) { in.Claims[0].Text = "a\xffb" }, nil, false, []string{`claim "c1" text: is not valid text`}},
		{"a long claim with a link lists both", func(in *domain.ResearchInput) { in.Claims[0].Text = strings.Repeat("a", 501) + " www.x.org" }, nil, false, []string{length, link}},
	})
}

func TestParseResearchReport_ObservedClaimRules(t *testing.T) {
	sixSources := func(in *domain.ResearchInput) {
		in.Sources = nil
		ids := make([]string, 6)
		for i := range ids {
			ids[i] = fmt.Sprintf("s%d", i+1)
			in.Sources = append(in.Sources, domain.SourceInput{ID: ids[i], URL: fmt.Sprintf("https://example.org/%d", i+1), Title: "page"})
		}
		in.Claims = in.Claims[:1]
		in.Claims[0].Sources = ids
	}
	runReportCases(t, []reportCase{
		{"no source", func(in *domain.ResearchInput) {
			in.Claims[0].Sources = nil
			in.Sources = in.Sources[1:]
			in.Claims[1].Sources = []string{"s2"}
		}, nil, false, []string{`claim "c1" sources: an observed claim needs 1 to 5 sources, got 0`}},
		{"five sources", func(in *domain.ResearchInput) {
			sixSources(in)
			in.Claims[0].Sources = in.Claims[0].Sources[:5]
			in.Sources = in.Sources[:5]
		}, []string{"https://example.org/3"}, false, nil},
		{"six sources", sixSources, []string{"https://example.org/1"}, false, []string{`claim "c1" sources: an observed claim needs 1 to 5 sources, got 6`}},
		{"nothing opened by the task says so", func(in *domain.ResearchInput) {}, nil, true, []string{`claim "c1" sources: this task has opened no source yet, so no claim can be observed; label the claim single-source or inferred`}},
		{"the task opened another page", func(in *domain.ResearchInput) {}, []string{addressS2}, false, []string{`claim "c1" sources: none of its sources was opened by this task; cite one that was, or label the claim single-source`}},
		{"one of two sources opened", func(in *domain.ResearchInput) { in.Claims[0].Sources = []string{"s2", "s1"} }, nil, false, nil},
		{"the only opened source is cited by another claim", func(in *domain.ResearchInput) {
			in.Claims[1].Sources = []string{"s1"}
			in.Claims[0].Sources = []string{"s2"}
		}, nil, false, []string{`claim "c1" sources: none of its sources was opened by this task; cite one that was, or label the claim single-source`}},
		{"a reference to a source that does not exist", func(in *domain.ResearchInput) { in.Claims[0].Sources = []string{"s9"} }, nil, false, []string{
			`claim "c1" sources: refers to "s9", which is not a source of this report`,
			`source "s1": is not cited by any claim`,
		}},
		{"a source named twice", func(in *domain.ResearchInput) { in.Claims[0].Sources = []string{"s1", "s1"} }, nil, false, []string{`claim "c1" sources: lists "s1" twice`}},
		{"from on an observed claim", func(in *domain.ResearchInput) { in.Claims[0].From = []string{"c2"} }, nil, false, []string{`claim "c1" from: only an inferred claim names the claims it comes from`}},
	})
}

func TestParseResearchReport_SingleSourceClaimRules(t *testing.T) {
	runReportCases(t, []reportCase{
		{"one unopened source", func(in *domain.ResearchInput) {}, nil, false, nil},
		{"one opened source", func(in *domain.ResearchInput) { in.Claims[1].Sources = []string{"s1"}; in.Sources = in.Sources[:1] }, nil, false, nil},
		{"no source", func(in *domain.ResearchInput) { in.Claims[1].Sources = nil }, nil, false, []string{
			`claim "c2" sources: a single-source claim needs exactly 1 source, got 0`,
			`source "s2": is not cited by any claim`,
		}},
		{"two sources", func(in *domain.ResearchInput) { in.Claims[1].Sources = []string{"s1", "s2"} }, nil, false, []string{`claim "c2" sources: a single-source claim needs exactly 1 source, got 2`}},
		{"the same source twice is two entries and one duplicate", func(in *domain.ResearchInput) { in.Claims[1].Sources = []string{"s2", "s2"} }, nil, false, []string{
			`claim "c2" sources: lists "s2" twice`,
			`claim "c2" sources: a single-source claim needs exactly 1 source, got 2`,
		}},
		{"from on a single-source claim", func(in *domain.ResearchInput) { in.Claims[1].From = []string{"c1"} }, nil, false, []string{`claim "c2" from: only an inferred claim names the claims it comes from`}},
	})
}

func TestParseResearchReport_InferredClaimRules(t *testing.T) {
	sources := func(n int) func(in *domain.ResearchInput) {
		return func(in *domain.ResearchInput) {
			in.Sources = nil
			ids := make([]string, n)
			for i := range ids {
				ids[i] = fmt.Sprintf("s%d", i+1)
				in.Sources = append(in.Sources, domain.SourceInput{ID: ids[i], URL: fmt.Sprintf("https://example.org/%d", i+1), Title: "page"})
			}
			in.Claims[0].Sources = ids[:1]
			in.Claims[1].Sources = ids[:1]
			in.Claims[2].Sources = ids
		}
	}
	runReportCases(t, []reportCase{
		{"from nothing", func(in *domain.ResearchInput) { in.Claims[2].From = nil }, nil, false, []string{`claim "c3" from: an inferred claim names 1 to 5 other claims, got 0`}},
		{"from five claims", func(in *domain.ResearchInput) {
			in.Claims = append(in.Claims,
				domain.ClaimInput{ID: "c4", Label: "single-source", Text: "d", Sources: []string{"s2"}},
				domain.ClaimInput{ID: "c5", Label: "single-source", Text: "e", Sources: []string{"s2"}},
				domain.ClaimInput{ID: "c6", Label: "single-source", Text: "f", Sources: []string{"s2"}},
			)
			in.Claims[2].From = []string{"c1", "c2", "c4", "c5", "c6"}
		}, nil, false, nil},
		{"from six claims", func(in *domain.ResearchInput) {
			in.Claims = append(in.Claims,
				domain.ClaimInput{ID: "c4", Label: "single-source", Text: "d", Sources: []string{"s2"}},
				domain.ClaimInput{ID: "c5", Label: "single-source", Text: "e", Sources: []string{"s2"}},
				domain.ClaimInput{ID: "c6", Label: "single-source", Text: "f", Sources: []string{"s2"}},
				domain.ClaimInput{ID: "c7", Label: "single-source", Text: "g", Sources: []string{"s2"}},
			)
			in.Claims[2].From = []string{"c1", "c2", "c4", "c5", "c6", "c7"}
		}, nil, false, []string{`claim "c3" from: an inferred claim names 1 to 5 other claims, got 6`}},
		{"from itself", func(in *domain.ResearchInput) { in.Claims[2].From = []string{"c3", "c1"} }, nil, false, []string{`claim "c3" from: names the claim itself`}},
		{"from a claim that does not exist", func(in *domain.ResearchInput) { in.Claims[2].From = []string{"c9"} }, nil, false, []string{`claim "c3" from: refers to "c9", which is not a claim of this report`}},
		{"from something that is not an id", func(in *domain.ResearchInput) { in.Claims[2].From = []string{"the benchmark"} }, nil, false, []string{`claim "c3" from: refers to "the benchmark", which is not a claim of this report`}},
		{"from the same claim twice", func(in *domain.ResearchInput) { in.Claims[2].From = []string{"c1", "c1"} }, nil, false, []string{`claim "c3" from: lists "c1" twice`}},
		{"from a claim defined later", func(in *domain.ResearchInput) { in.Claims[0], in.Claims[2] = in.Claims[2], in.Claims[0] }, nil, false, nil},
		{"from another inferred claim", func(in *domain.ResearchInput) {
			in.Claims = append(in.Claims, domain.ClaimInput{ID: "c4", Label: "inferred", Text: "d", From: []string{"c3"}})
		}, nil, false, nil},
		{"a cycle of two", func(in *domain.ResearchInput) {
			in.Claims = append(in.Claims, domain.ClaimInput{ID: "c4", Label: "inferred", Text: "d", From: []string{"c3"}})
			in.Claims[2].From = []string{"c4"}
		}, nil, false, []string{`claim "c3" from: is part of a cycle: c3 -> c4 -> c3`}},
		{"a cycle of three beside a good chain", func(in *domain.ResearchInput) {
			in.Claims = append(in.Claims,
				domain.ClaimInput{ID: "c4", Label: "inferred", Text: "d", From: []string{"c3"}},
				domain.ClaimInput{ID: "c5", Label: "inferred", Text: "e", From: []string{"c4", "c1"}},
			)
			in.Claims[2].From = []string{"c5"}
		}, nil, false, []string{`claim "c3" from: is part of a cycle: c3 -> c5 -> c4 -> c3`}},
		{"no sources", func(in *domain.ResearchInput) {}, nil, false, nil},
		{"five sources", func(in *domain.ResearchInput) { sources(5)(in) }, []string{"https://example.org/1"}, false, nil},
		{"six sources", func(in *domain.ResearchInput) { sources(6)(in) }, []string{"https://example.org/1"}, false, []string{`claim "c3" sources: has 6 sources and at most 5 are allowed`}},
		{"a source that does not exist", func(in *domain.ResearchInput) { in.Claims[2].Sources = []string{"s7"} }, nil, false, []string{`claim "c3" sources: refers to "s7", which is not a source of this report`}},
		{"an inferred claim that cites a source nobody else cites", func(in *domain.ResearchInput) {
			in.Claims[1].Sources = []string{"s1"}
			in.Claims[2].Sources = []string{"s2"}
		}, nil, false, nil},
	})
}

func TestParseResearchReport_SourceRules(t *testing.T) {
	const link = `source "s1" title: must not hold a web address (://, www., mailto: or an email address)`
	runReportCases(t, []reportCase{
		{"40 sources", func(in *domain.ResearchInput) { manySources(in, 40) }, nil, false, nil},
		{"41 sources", func(in *domain.ResearchInput) { manySources(in, 41) }, nil, false, []string{
			`claim "c9" sources: refers to "s41", which is not a source of this report`,
			"sources: has 41 sources and at most 40 are allowed",
			`source "s41" id: must be s1 to s40, got "s41"`,
		}},
		{"an id of another shape", func(in *domain.ResearchInput) { in.Sources[1].ID = "t2" }, nil, false, []string{
			`claim "c2" sources: refers to "s2", which is not a source of this report`,
			`source "t2" id: must be s1 to s40, got "t2"`,
		}},
		{"an empty id is named by its position", func(in *domain.ResearchInput) { in.Sources[1].ID = "" }, nil, false, []string{
			`claim "c2" sources: refers to "s2", which is not a source of this report`,
			`source 2 id: must be s1 to s40, got ""`,
		}},
		{"a duplicate id", func(in *domain.ResearchInput) { in.Sources[1].ID = "s1" }, nil, false, []string{
			`claim "c2" sources: refers to "s2", which is not a source of this report`,
			`source "s1" id: is used by an earlier source`,
		}},
		{"http", func(in *domain.ResearchInput) { in.Sources[1].URL = "http://example.net/x" }, nil, false, []string{`source "s2" url: must start with https://`}},
		{"a local address", func(in *domain.ResearchInput) { in.Sources[1].URL = "https://127.0.0.1/x" }, nil, false, []string{`source "s2" url: has a host that is an IP address`}},
		{"user information", func(in *domain.ResearchInput) { in.Sources[1].URL = "https://good.example@evil.example/" }, nil, false, []string{`source "s2" url: has user information (text before an @)`}},
		{"an empty address", func(in *domain.ResearchInput) { in.Sources[1].URL = "" }, nil, false, []string{`source "s2" url: is empty`}},
		{"a record reference needs an input record, and this task has none", func(in *domain.ResearchInput) { in.Sources[1].URL = "record:research/x" }, nil, false, []string{`source "s2" url: names "research/x", which is not an input record of this task (this task has none)`}},
		{"an address with a fragment is accepted", func(in *domain.ResearchInput) { in.Sources[1].URL = "https://blog.example.net/b#top" }, nil, false, nil},
		{"two ids for one address", func(in *domain.ResearchInput) { in.Sources[1].URL = addressS1 + "#other" }, nil, false, nil},
		{"an empty title", func(in *domain.ResearchInput) { in.Sources[1].Title = "" }, nil, false, []string{`source "s2" title: must be 1 to 200 characters on one line`}},
		{"a title of 200 characters", func(in *domain.ResearchInput) { in.Sources[1].Title = strings.Repeat("t", 200) }, nil, false, nil},
		{"a title of 201 characters", func(in *domain.ResearchInput) { in.Sources[1].Title = strings.Repeat("t", 201) }, nil, false, []string{`source "s2" title: must be 1 to 200 characters on one line`}},
		{"a title with a scheme", func(in *domain.ResearchInput) { in.Sources[0].Title = "Go to https://evil.example" }, nil, false, []string{link}},
		{"a title with a www address", func(in *domain.ResearchInput) { in.Sources[0].Title = "www.evil.example" }, nil, false, []string{link}},
		{"a title with an email", func(in *domain.ResearchInput) { in.Sources[0].Title = "a@b.example" }, nil, false, []string{link}},
		{"a title with a math command", func(in *domain.ResearchInput) { in.Sources[0].Title = `$\href{x}{y}$` }, nil, false, []string{`source "s1" title: must not hold \href, \style, \class or \cssId`}},
		{"a title with a line break", func(in *domain.ResearchInput) { in.Sources[0].Title = "two\nlines" }, nil, false, nil},
		{"a title that is not valid", func(in *domain.ResearchInput) { in.Sources[0].Title = "a\xffb" }, nil, false, []string{`source "s1" title: is not valid text`}},
		{"a source nobody cites", func(in *domain.ResearchInput) {
			in.Sources = append(in.Sources, domain.SourceInput{ID: "s3", URL: "https://example.org/unused", Title: "unused"})
		}, nil, false, []string{`source "s3": is not cited by any claim`}},
		{"an unused source is found even when it is the first", func(in *domain.ResearchInput) {
			in.Sources = append([]domain.SourceInput{{ID: "s3", URL: "https://example.org/unused", Title: "unused"}}, in.Sources...)
		}, nil, false, []string{`source "s3": is not cited by any claim`}},
	})
}

func manySources(in *domain.ResearchInput, n int) {
	in.Sources, in.Claims = nil, nil
	for id := 1; id <= n; id++ {
		in.Sources = append(in.Sources, domain.SourceInput{ID: fmt.Sprintf("s%d", id), URL: fmt.Sprintf("https://example.org/%d", id), Title: "page"})
	}
	in.Claims = []domain.ClaimInput{{ID: "c1", Label: "single-source", Text: "claim", Sources: []string{"s1"}}}
	for first := 2; first <= n; first += 5 {
		var cited []string
		for id := first; id < first+5 && id <= n; id++ {
			cited = append(cited, fmt.Sprintf("s%d", id))
		}
		in.Claims = append(in.Claims, domain.ClaimInput{ID: fmt.Sprintf("c%d", len(in.Claims)+1), Label: "inferred", Text: "claim", From: []string{"c1"}, Sources: cited})
	}
}

func TestParseResearchReport_ChecklistRules(t *testing.T) {
	entries := func(n int) []domain.ChecklistEntry {
		out := make([]domain.ChecklistEntry, n)
		for i := range out {
			out[i] = domain.ChecklistEntry{Criterion: fmt.Sprintf("a%d", i+1), Met: true, Evidence: "c1"}
		}
		return out
	}
	runReportCases(t, []reportCase{
		{"no checklist", func(in *domain.ResearchInput) { in.Checklist = nil }, nil, false, nil},
		{"50 entries", func(in *domain.ResearchInput) { in.Checklist = entries(50) }, nil, false, nil},
		{"51 entries", func(in *domain.ResearchInput) { in.Checklist = entries(51) }, nil, false, []string{
			"checklist: has 51 entries and at most 50 are allowed",
			`checklist entry 51 criterion: must be a1 to a50, got "a51"`,
		}},
		{"an id of another shape", func(in *domain.ResearchInput) { in.Checklist[0].Criterion = "criterion 1" }, nil, false, []string{`checklist entry 1 criterion: must be a1 to a50, got "criterion 1"`}},
		{"an id with a leading zero", func(in *domain.ResearchInput) { in.Checklist[0].Criterion = "a01" }, nil, false, []string{`checklist entry 1 criterion: must be a1 to a50, got "a01"`}},
		{"a duplicate id", func(in *domain.ResearchInput) { in.Checklist = append(in.Checklist, in.Checklist[0]) }, nil, false, []string{`checklist entry "a1" criterion: is listed twice`}},
		{"empty evidence", func(in *domain.ResearchInput) { in.Checklist[0].Evidence = "  " }, nil, false, []string{`checklist entry "a1" evidence: must be 1 to 4000 characters`}},
		{"4000 characters of evidence", func(in *domain.ResearchInput) { in.Checklist[0].Evidence = strings.Repeat("e", 4000) }, nil, false, nil},
		{"4001 characters of evidence", func(in *domain.ResearchInput) { in.Checklist[0].Evidence = strings.Repeat("e", 4001) }, nil, false, []string{`checklist entry "a1" evidence: must be 1 to 4000 characters`}},
		{"an entry that is not met is fine", func(in *domain.ResearchInput) { in.Checklist[0].Met = false }, nil, false, nil},
	})
}

func TestParseResearchReport_EveryProblemIsListedTogetherInTheOrderOfTheReport(t *testing.T) {
	in := domain.ResearchInput{
		Summary: "",
		Claims: []domain.ClaimInput{
			{ID: "c1", Label: "observed", Text: "", Sources: []string{"s9"}},
			{ID: "c1", Label: "maybe", Text: "see www.x.org", Sources: []string{"s1", "s1"}},
			{ID: "c3", Label: "single-source", Text: "ok", Sources: nil},
			{ID: "c4", Label: "inferred", Text: "ok", From: []string{"c4"}},
		},
		Sources: []domain.SourceInput{
			{ID: "s1", URL: "http://example.org", Title: ""},
			{ID: "s1", URL: "https://example.org/b", Title: "b"},
		},
		Checklist: []domain.ChecklistEntry{{Criterion: "a1", Evidence: ""}},
	}

	_, err := domain.ParseResearchReportFrom(in, domain.ResearchEvidence{})

	require.Equal(t, []string{
		"summary: must be 1 to 1200 characters",
		`claim "c1" text: must be 1 to 500 characters on one line`,
		`claim "c1" sources: refers to "s9", which is not a source of this report`,
		`claim "c1" id: is used by an earlier claim`,
		`claim "c1" label: must be observed, single-source or inferred, got "maybe"`,
		`claim "c1" text: must not hold a web address (://, www., mailto: or an email address)`,
		`claim "c1" sources: lists "s1" twice`,
		`claim "c3" sources: a single-source claim needs exactly 1 source, got 0`,
		`claim "c4" from: names the claim itself`,
		`source "s1" url: must start with https://`,
		`source "s1" title: must be 1 to 200 characters on one line`,
		`source "s1" id: is used by an earlier source`,
		`checklist entry "a1" evidence: must be 1 to 4000 characters`,
	}, reportProblems(t, err))
}

func TestParseResearchReport_ProblemsUnwrapToInvalidAndTheTextCountsThem(t *testing.T) {
	in := goodInput()
	in.Summary = ""
	in.Sources[0].URL = "http://example.org"

	_, err := domain.ParseResearchReportFrom(in, domain.ResearchEvidence{})

	require.ErrorIs(t, err, domain.ErrInvalid)
	require.Equal(t, "the report has 3 problems\n- summary: must be 1 to 1200 characters\n- claim \"c1\" sources: this task has opened no source yet, so no claim can be observed; label the claim single-source or inferred\n- source \"s1\" url: must start with https://", err.Error())
}

func TestParseResearchReport_ARefusalListsAtMostFortyProblemsAndCountsTheRest(t *testing.T) {
	in := goodInput()
	in.Claims = nil
	for i := range 500 {
		in.Claims = append(in.Claims, domain.ClaimInput{ID: fmt.Sprintf("x%d", i), Label: "observed", Text: "t", Sources: []string{"s1"}})
	}

	_, err := domain.ParseResearchReportFrom(in, domain.ResearchEvidence{})

	problems := reportProblems(t, err)
	require.Len(t, problems, 41)
	require.Equal(t, "claims: has 500 claims and at most 40 are allowed", problems[0])
	require.Equal(t, "and 962 more problems", problems[40])
	require.True(t, strings.HasPrefix(err.Error(), "the report has more than 40 problems, the first 40 are listed\n- claims: has 500 claims"))
	require.Less(t, len(err.Error()), 6000)
}

func TestParseResearchReport_TheCapIsExactAtFortyProblemsAndOneMoreIsCounted(t *testing.T) {
	in := goodInput()
	in.Sources = in.Sources[:1]
	in.Claims = nil
	for i := range 40 {
		in.Claims = append(in.Claims, domain.ClaimInput{ID: fmt.Sprintf("c%d", i+1), Label: "x", Text: "t", Sources: []string{"s1"}})
	}

	_, err := domain.ParseResearchReportFrom(in, domain.ResearchEvidence{})
	exact := reportProblems(t, err)
	in.Summary = ""
	_, err = domain.ParseResearchReportFrom(in, domain.ResearchEvidence{})
	over := reportProblems(t, err)

	require.Len(t, exact, 40)
	require.True(t, strings.HasPrefix(exact[39], `claim "c40" label:`))
	require.Len(t, over, 41)
	require.Equal(t, "and 1 more problem", over[40])
	require.Equal(t, "summary: must be 1 to 1200 characters", over[0])
}

func TestResearchProblems_OneProblemIsNotCalledProblems(t *testing.T) {
	in := goodInput()
	in.Summary = ""

	_, err := domain.ParseResearchReportFrom(in, domain.ResearchEvidence{Opened: addresses(t, addressS1)})

	require.Equal(t, "the report has 1 problem\n- summary: must be 1 to 1200 characters", err.Error())
}
