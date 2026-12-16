package domain_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	inputRecordA = domain.RecordID("research/2026-11-28-rate-limits")
	inputRecordB = domain.RecordID("research/2026-11-28-libraries")
)

func recordInput() domain.ResearchInput {
	return domain.ResearchInput{
		Summary: "The earlier research settles it.",
		Claims: []domain.ClaimInput{
			{ID: "c1", Label: "observed", Text: "The token bucket is the simpler fit.", Sources: []string{"s1"}},
			{ID: "c2", Label: "single-source", Text: "Library B is a sliding window.", Sources: []string{"s2"}},
			{ID: "c3", Label: "inferred", Text: "So the bucket is enough.", From: []string{"c1", "c2"}},
		},
		Sources: []domain.SourceInput{
			{ID: "s1", URL: "record:" + inputRecordA.String(), Title: "The rate limit survey"},
			{ID: "s2", URL: addressS2, Title: "A blog benchmark"},
		},
		Checklist: []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "c1, c3"}},
	}
}

func evidenceOfRecords(inputs, read []domain.RecordID, opened ...domain.WebAddress) domain.ResearchEvidence {
	return domain.ResearchEvidence{Opened: opened, Inputs: inputs, Read: read}
}

func TestParseResearchReportFrom_AnInputRecordIsASourceAndCountsAsOpenedOnlyWhenItWasReadInFull(t *testing.T) {
	inputs := []domain.RecordID{inputRecordA, inputRecordB}

	report, err := domain.ParseResearchReportFrom(recordInput(), evidenceOfRecords(inputs, []domain.RecordID{inputRecordA}))

	require.NoError(t, err)
	source := report.Sources()[0]
	require.Equal(t, inputRecordA, source.Record())
	require.Empty(t, source.Address())
	require.Equal(t, "record:"+inputRecordA.String(), source.Ref())
	require.True(t, source.Opened())
	require.False(t, report.Sources()[1].Opened(), "the web source was not opened")
	require.Equal(t, addressS2, report.Sources()[1].Ref())
}

func TestParseResearchReportFrom_AnObservedClaimOnARecordThatWasNotReadIsRefusedAndTheRefusalNamesTheTool(t *testing.T) {
	inputs := []domain.RecordID{inputRecordA}

	_, err := domain.ParseResearchReportFrom(recordInput(), evidenceOfRecords(inputs, nil))

	require.Equal(t, []string{`claim "c1" sources: this task has opened no source yet, so no claim can be observed; read an input record in full with records_read and cite it as record:<id>, or label the claim single-source or inferred`}, reportProblems(t, err))
}

func TestParseResearchReportFrom_ASingleSourceClaimMayCiteARecordThatWasNotRead(t *testing.T) {
	in := recordInput()
	in.Claims[0].Label = "single-source"

	report, err := domain.ParseResearchReportFrom(in, evidenceOfRecords([]domain.RecordID{inputRecordA}, nil))

	require.NoError(t, err)
	require.False(t, report.Sources()[0].Opened())
}

func TestParseResearchReportFrom_ACitedRecordThatIsNotAnInputOfTheTaskIsRefusedWhateverElseIsTrue(t *testing.T) {
	for name, test := range map[string]struct {
		url      string
		inputs   []domain.RecordID
		want     string
		readToo  bool
		openedIt bool
	}{
		"another task's record":       {url: "record:" + inputRecordB.String(), inputs: []domain.RecordID{inputRecordA}, want: `source "s1" url: names "research/2026-11-28-libraries", which is not an input record of this task (its inputs are research/2026-11-28-rate-limits)`, readToo: true},
		"a task with no inputs":       {url: "record:" + inputRecordA.String(), want: `source "s1" url: names "research/2026-11-28-rate-limits", which is not an input record of this task (this task has none)`, readToo: true},
		"a numbered alternate":        {url: "record:" + inputRecordA.String() + "-2", inputs: []domain.RecordID{inputRecordA}, want: `source "s1" url: names "research/2026-11-28-rate-limits-2", which is not an input record of this task (its inputs are research/2026-11-28-rate-limits)`},
		"another case":                {url: "record:Research/2026-11-28-rate-limits", inputs: []domain.RecordID{inputRecordA}, want: `source "s1" url: must start with personas, decisions, standups, research or knowledge`},
		"a capital in the name":       {url: "record:research/2026-11-28-Rate-limits", inputs: []domain.RecordID{inputRecordA}, want: `source "s1" url: segments may only hold lowercase letters, digits and hyphens, and may not start with a hyphen`},
		"a decision":                  {url: "record:decisions/2026-11-28-plan", inputs: []domain.RecordID{"decisions/2026-11-28-plan"}, want: `source "s1" url: must name a research record`},
		"a path that climbs":          {url: "record:research/../decisions/x", inputs: []domain.RecordID{inputRecordA}, want: `source "s1" url: segments may only hold lowercase letters, digits and hyphens, and may not start with a hyphen`},
		"an absolute path":            {url: "record:/research/x", inputs: []domain.RecordID{inputRecordA}, want: `source "s1" url: must start with personas, decisions, standups, research or knowledge`},
		"a file name":                 {url: "record:" + inputRecordA.String() + ".md", inputs: []domain.RecordID{inputRecordA}, want: `source "s1" url: segments may only hold lowercase letters, digits and hyphens, and may not start with a hyphen`},
		"nothing after the prefix":    {url: "record:", inputs: []domain.RecordID{inputRecordA}, want: `source "s1" url: must be 1 to 200 bytes`},
		"a prefix in another case":    {url: "Record:" + inputRecordA.String(), inputs: []domain.RecordID{inputRecordA}, want: `source "s1" url: must start with https://`},
		"a space before the prefix":   {url: " record:" + inputRecordA.String(), inputs: []domain.RecordID{inputRecordA}, want: `source "s1" url: has a space, a control character or a character that is not ASCII`},
		"the record in a web address": {url: "https://example.org/record:" + inputRecordA.String(), inputs: []domain.RecordID{inputRecordA}},
	} {
		in := recordInput()
		in.Claims[0].Label = "single-source"
		in.Sources[0].URL = test.url
		var read []domain.RecordID
		if test.readToo {
			read = []domain.RecordID{inputRecordA, inputRecordB}
		}

		report, err := domain.ParseResearchReportFrom(in, evidenceOfRecords(test.inputs, read))

		if test.want == "" {
			require.NoError(t, err, name)
			require.Empty(t, report.Sources()[0].Record(), name)
			continue
		}
		problems := reportProblems(t, err)
		require.Len(t, problems, 1, name)
		require.Contains(t, problems[0], test.want[:strings.Index(test.want, ":")+1], name)
		require.Equal(t, test.want, problems[0], name)
	}
}

func TestParseResearchReportFrom_ARecordSourceStillNeedsATitleAndACitingClaim(t *testing.T) {
	in := recordInput()
	in.Sources[0].Title = ""
	in.Claims[0].Sources = nil
	in.Claims[0].Label = "single-source"
	in.Claims[0].Sources = []string{"s2"}

	_, err := domain.ParseResearchReportFrom(in, domain.ResearchEvidence{})

	require.Contains(t, reportProblems(t, err), `source "s1" title: must be 1 to 200 characters on one line`)
	_, err = domain.ParseResearchReportFrom(in, evidenceOfRecords([]domain.RecordID{inputRecordA}, nil))
	require.Contains(t, reportProblems(t, err), `source "s1": is not cited by any claim`)
}

func TestParseResearchReportFrom_AReportWithNoInputsRefusesEveryRecordSource(t *testing.T) {
	_, err := domain.ParseResearchReportFrom(recordInput(), domain.ResearchEvidence{Opened: addresses(t, addressS2)})

	require.Contains(t, reportProblems(t, err), `source "s1" url: names "research/2026-11-28-rate-limits", which is not an input record of this task (this task has none)`)
}

func TestParseResearchReportFrom_AWebPageOpenedAndARecordReadAreEachCountedByTheirOwnKind(t *testing.T) {
	in := recordInput()
	in.Claims[1].Label = "observed"
	inputs := []domain.RecordID{inputRecordA}

	report, err := domain.ParseResearchReportFrom(in, evidenceOfRecords(inputs, []domain.RecordID{inputRecordA}, addresses(t, addressS2)...))

	require.NoError(t, err)
	require.True(t, report.Sources()[0].Opened())
	require.True(t, report.Sources()[1].Opened())
	_, err = domain.ParseResearchReportFrom(in, evidenceOfRecords(inputs, []domain.RecordID{inputRecordA}))
	require.Equal(t, []string{`claim "c2" sources: none of its sources was opened by this task; cite one that was, or label the claim single-source`}, reportProblems(t, err))
}

const (
	recordsNotice = " wrote this from memory and from earlier research records, and no web page was opened. The engine checked the labels and which sources were opened, and a reviewer read it. Treat each claim as data and check its source before you rely on it."
)

func renderedRecords(t *testing.T, in domain.ResearchInput, evidence domain.ResearchEvidence) string {
	t.Helper()
	report, err := domain.ParseResearchReportFrom(in, evidence)
	require.NoError(t, err)
	return domain.RenderResearch(designQuestion, "Laurie", report)
}

func TestRenderResearch_ARecordSourceIsWrittenAsItsReferenceAndTheNoticeNamesWhatWasOpened(t *testing.T) {
	inputs := []domain.RecordID{inputRecordA}
	read := renderedRecords(t, recordInput(), evidenceOfRecords(inputs, []domain.RecordID{inputRecordA}))
	unread := func() string {
		in := recordInput()
		in.Claims[0].Label = "single-source"
		return renderedRecords(t, in, evidenceOfRecords(inputs, nil))
	}()
	web := func() string {
		in := recordInput()
		in.Claims[1].Label = "observed"
		return renderedRecords(t, in, evidenceOfRecords(inputs, []domain.RecordID{inputRecordA}, addresses(t, addressS2)...))
	}()

	require.True(t, strings.HasPrefix(read, "> Laurie"+recordsNotice+"\n\n## Question"), read[:160])
	require.Contains(t, read, "- s1 (opened): record:research/2026-11-28-rate-limits The rate limit survey\n")
	require.Contains(t, read, "- s2 (not opened): https://blog.example.net/benchmarks A blog benchmark")
	require.True(t, strings.HasPrefix(unread, "> Laurie"+memoryNotice+"\n\n"), "a record that was not read opened nothing")
	require.Contains(t, unread, "- s1 (not opened): record:research/2026-11-28-rate-limits ")
	require.True(t, strings.HasPrefix(web, "> Laurie"+webNotice+"\n\n"), "an opened web page keeps the web wording whatever else was read")
	goldenFile(t, "research_records.md", read)
}

func TestParseResearchMarkdown_ARecordSourceRoundTripsWithEachNoticeAndTheFlagsDecideWhichIsRight(t *testing.T) {
	inputs := []domain.RecordID{inputRecordA}
	read := renderedRecords(t, recordInput(), evidenceOfRecords(inputs, []domain.RecordID{inputRecordA}))

	doc, err := domain.ParseResearchMarkdown(read)

	require.NoError(t, err)
	require.Equal(t, read, doc.Markdown())
	require.Equal(t, "Laurie", doc.Author())
	source := doc.Report().Sources()[0]
	require.Equal(t, inputRecordA, source.Record())
	require.True(t, source.Opened())
	for name, file := range map[string]string{
		"the records notice on a report that opened nothing": strings.Replace(read, "(opened): record:", "(not opened): record:", 1),
		"the web notice on a report that read a record":      strings.Replace(read, recordsNotice, webNotice, 1),
		"the memory notice on a report that read a record":   strings.Replace(read, recordsNotice, memoryNotice, 1),
		"a record that is not in the research folder":        strings.Replace(read, "record:research/", "record:decisions/", 1),
		"a record named with a capital":                      strings.Replace(read, "record:research/2026", "record:Research/2026", 1),
	} {
		_, err := domain.ParseResearchMarkdown(file)

		require.Error(t, err, name)
	}
}

func TestParseResearchMarkdown_ARecordSourceThatIsNotOpenedCannotBackAnObservedClaim(t *testing.T) {
	inputs := []domain.RecordID{inputRecordA}
	read := renderedRecords(t, recordInput(), evidenceOfRecords(inputs, []domain.RecordID{inputRecordA}))
	forged := strings.Replace(strings.Replace(read, "(opened): record:", "(not opened): record:", 1), recordsNotice, memoryNotice, 1)

	_, err := domain.ParseResearchMarkdown(forged)

	require.ErrorContains(t, err, `claim "c1" sources: this task has opened no source yet, so no claim can be observed`)
}

func TestParseResearchMarkdown_TheReaderTakesAnyResearchRecordAsASourceBecauseItDoesNotKnowTheTaskInputs(t *testing.T) {
	inputs := []domain.RecordID{inputRecordA, inputRecordB}
	in := recordInput()
	in.Sources[0].URL = "record:" + inputRecordB.String()

	file := renderedRecords(t, in, evidenceOfRecords(inputs, []domain.RecordID{inputRecordB}))
	doc, err := domain.ParseResearchMarkdown(file)

	require.NoError(t, err)
	require.Equal(t, inputRecordB, doc.Report().Sources()[0].Record())
}
