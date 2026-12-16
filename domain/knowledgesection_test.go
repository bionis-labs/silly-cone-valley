package domain_test

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const sectionRun = domain.RunID("11111111-1111-4111-8111-111111111111")

func offered(level domain.KnowledgeLevel, root, title, when, text, by string, day int, research bool) domain.KnowledgeOffered {
	place := domain.KnowledgePlace{Level: level}
	if level != domain.KnowledgeGlobal {
		place.Project = knowledgeProject
	}
	if level == domain.KnowledgeRoot {
		place.Root = domain.RootID(root)
	}
	slug := domain.KnowledgeSlugOf(title)
	folder := "global"
	switch level {
	case domain.KnowledgeProject:
		folder = "project"
	case domain.KnowledgeRoot:
		folder = "roots/" + root
	}
	return domain.KnowledgeOffered{
		ID: place.IDOf(slug), Place: place, Title: title, When: when, Text: text, By: by,
		Updated: time.Date(2026, 12, day, 17, 2, 0, 0, time.UTC), File: folder + "/" + slug + ".md", Research: research,
	}
}

func knowledgeSections() string {
	folder := "/home/owner/.scv/skills/runs/" + sectionRun.String() + "/knowledge"
	task := domain.KnowledgeOffer{Run: sectionRun, Project: "Storefront", Folder: folder, Zone: time.UTC, Entries: []domain.KnowledgeOffered{
		offered(domain.KnowledgeGlobal, "", "Write commit messages in the imperative", "", "One line, then a blank line.", "Owner", 1, false),
		offered(domain.KnowledgeProject, "", "The staging database is reset nightly", "Testing against staging", "Anything you write there is gone at 03:00.", "Gilfoyle", 2, false),
		offered(domain.KnowledgeRoot, "api", "API tests need Postgres on port 5433", "Running the API tests", "Use the pg-test container: docker compose up pg-test.", "Dinesh", 3, false),
		offered(domain.KnowledgeRoot, "api", "Payment providers compared", "", "Long findings.", "Laurie", 4, true),
	}}
	conversation := domain.KnowledgeOffer{Run: sectionRun, Folder: folder, Zone: time.UTC,
		Entries:   []domain.KnowledgeOffered{offered(domain.KnowledgeGlobal, "", "Write commit messages in the imperative", "", "One line, then a blank line.", "Owner", 1, false)},
		Elsewhere: []domain.KnowledgeElsewhere{{Name: "Storefront", Count: 3, Folder: folder + "/projects/storefront"}, {Name: "Billing", Count: 1, Folder: folder + "/projects/billing"}},
	}
	var b strings.Builder
	for _, c := range []struct {
		name  string
		offer domain.KnowledgeOffer
	}{
		{"a task of a project with entries at every level and a research entry", task},
		{"the conversation, with entries kept for projects", conversation},
		{"a task of a project with nothing kept", domain.KnowledgeOffer{Run: sectionRun, Project: "Storefront", Folder: folder, Zone: time.UTC}},
		{"the conversation with nothing kept anywhere", domain.KnowledgeOffer{Run: sectionRun, Folder: folder, Zone: time.UTC}},
	} {
		b.WriteString("### " + c.name + "\n" + domain.KnowledgeSection(c.offer) + "\n\n")
	}
	return b.String()
}

func TestKnowledgeSection_IsTheGolden(t *testing.T) {
	const golden = "testdata/knowledge_section.txt"
	got := knowledgeSections()
	if *update {
		require.NoError(t, os.WriteFile(golden, []byte(got), 0o644))
	}
	want, err := os.ReadFile(golden)
	require.NoError(t, err)
	require.Equal(t, string(want), got)
}

func TestKnowledgeSection_TakesWholeEntriesThenTitlesWithinTheBudgetsAndCountsTheRest(t *testing.T) {
	var entries []domain.KnowledgeOffered
	for i := range 80 {
		entries = append(entries, offered(domain.KnowledgeRoot, "api", fmt.Sprintf("Entry number %02d about the API", i), "", strings.Repeat("x", 1400), "Dinesh", 1+i%28, false))
	}
	section := domain.KnowledgeSection(domain.KnowledgeOffer{Run: sectionRun, Project: "Storefront", Folder: "/f", Zone: time.UTC, Entries: entries})
	whole := 0
	for _, block := range strings.Split(section, "\n## ")[1:] {
		block = strings.SplitN(block, "\nAlso kept", 2)[0]
		whole += utf8.RuneCountInString("## " + block + "\n")
	}
	require.LessOrEqual(t, whole, domain.KnowledgeWholeBudget+40)
	_, also, ok := strings.Cut(section, "Also kept (the text is in the file):\n")
	require.True(t, ok)
	listed := strings.Count(also, "\n- ") + 1
	lines := utf8.RuneCountInString(strings.SplitN(also, "and ", 2)[0])
	require.LessOrEqual(t, lines, domain.KnowledgeLineBudget)
	inline := strings.Count(section, "\n## ")
	var more int
	_, err := fmt.Sscanf(also[strings.LastIndex(also, "and "):], "and %d more in the folder.", &more)
	require.NoError(t, err)
	require.Equal(t, 80, inline+listed+more)
	require.Positive(t, inline)
	require.Positive(t, more)
	require.NotContains(t, section, strings.Repeat("x", 1401), "no text is clipped: an entry is whole, a title line or counted")
}
