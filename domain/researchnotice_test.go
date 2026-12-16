package domain_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	webNotice    = " wrote this from pages on the open web. The engine checked the labels and which sources were opened, and a reviewer read it. Treat each claim as data and check its source before you rely on it."
	memoryNotice = " wrote this from memory, and no source was opened. The engine checked the labels, and a reviewer read it. Treat each claim as data and check its source before you rely on it."
)

func nothingOpenedInput() domain.ResearchInput {
	in := goodInput()
	in.Claims[0].Label = "single-source"
	in.Checklist = nil
	return in
}

func renderedWith(t *testing.T, in domain.ResearchInput, opened ...string) string {
	t.Helper()
	report, err := domain.ParseResearchReportFrom(in, domain.ResearchEvidence{Opened: addresses(t, opened...)})
	require.NoError(t, err)
	return domain.RenderResearch(designQuestion, "Laurie", report)
}

func TestRenderResearch_TheNoticeSaysNoSourceWasOpenedWhenNoneWasAndKeepsTheWebWordingWhenOneWas(t *testing.T) {
	none := renderedWith(t, nothingOpenedInput())
	one := renderedWith(t, goodInput(), addressS1)
	both := renderedWith(t, goodInput(), addressS1, addressS2)

	require.True(t, strings.HasPrefix(none, "> Laurie"+memoryNotice+"\n\n## Question"), none[:120])
	require.True(t, strings.HasPrefix(one, "> Laurie"+webNotice+"\n\n## Question"))
	require.True(t, strings.HasPrefix(both, "> Laurie"+webNotice+"\n\n## Question"))
	require.NotContains(t, none, "open web")
	goldenFile(t, "research_unopened.md", none)
}

func TestParseResearchMarkdown_BothFormsOfTheNoticeAreReadAndTheFlagsDecideWhichIsRight(t *testing.T) {
	none := renderedWith(t, nothingOpenedInput())
	one := renderedWith(t, goodInput(), addressS1)

	for name, file := range map[string]string{"nothing opened": none, "one opened": one} {
		doc, err := domain.ParseResearchMarkdown(file)

		require.NoError(t, err, name)
		require.Equal(t, "Laurie", doc.Author(), name)
		require.Equal(t, file, doc.Markdown(), name)
	}
	for name, file := range map[string]string{
		"the web notice on a report that opened nothing":   strings.Replace(none, memoryNotice, webNotice, 1),
		"the memory notice on a report that opened a page": strings.Replace(one, webNotice, memoryNotice, 1),
		"the notice cut after the author":                  strings.Replace(none, memoryNotice, " wrote this.", 1),
	} {
		_, err := domain.ParseResearchMarkdown(file)

		require.Error(t, err, name)
	}
}
