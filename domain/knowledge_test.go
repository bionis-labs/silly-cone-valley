package domain_test

import (
	"encoding/json"
	"errors"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	knowledgeProject = "0b6f2c1e-4a7d-4c55-9a1e-2f8d5e7c9a10"
	knowledgePad     = "é"
)

type knowledgeCase struct {
	Name     string                `json:"name"`
	Title    string                `json:"title"`
	When     string                `json:"when"`
	Text     string                `json:"text"`
	PadTitle int                   `json:"pad_title"`
	PadWhen  int                   `json:"pad_when"`
	PadText  int                   `json:"pad_text"`
	Field    string                `json:"field"`
	Refused  string                `json:"refused"`
	Stored   *domain.KnowledgeText `json:"stored"`
	Runes    map[string]int        `json:"stored_runes"`
}

func TestParseKnowledgeText_AgreesWithTheGoldenThePageChecksItsCountsAgainst(t *testing.T) {
	raw, err := os.ReadFile("testdata/knowledge_cases.json")
	require.NoError(t, err)
	var cases []knowledgeCase
	require.NoError(t, json.Unmarshal(raw, &cases))
	require.GreaterOrEqual(t, len(cases), 15)
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			text, err := domain.ParseKnowledgeText(c.Title+strings.Repeat(knowledgePad, c.PadTitle), c.When+strings.Repeat(knowledgePad, c.PadWhen), c.Text+strings.Repeat(knowledgePad, c.PadText))
			if c.Refused != "" {
				ve, ok := errors.AsType[*domain.ValidationError](err)
				require.True(t, ok, "should be refused: %v", err)
				require.Equal(t, c.Field, ve.Field)
				require.Equal(t, c.Refused, ve.Reason)
				return
			}
			require.NoError(t, err)
			if c.Stored != nil {
				require.Equal(t, *c.Stored, text)
			}
			counts := map[string]int{"title": utf8.RuneCountInString(text.Title), "when": utf8.RuneCountInString(text.When), "text": utf8.RuneCountInString(text.Text)}
			for field, want := range c.Runes {
				require.Equal(t, want, counts[field], field)
			}
		})
	}
}

func TestKnowledgePlace_NamesItsFolderAndIsReadBackFromAnID(t *testing.T) {
	project := domain.ProjectID(knowledgeProject)
	for _, c := range []struct {
		level   domain.KnowledgeLevel
		project domain.ProjectID
		root    domain.RootID
		id      string
	}{
		{domain.KnowledgeGlobal, "", "", "knowledge/global/keep-it-short"},
		{domain.KnowledgeProject, project, "", "knowledge/" + knowledgeProject + "/keep-it-short"},
		{domain.KnowledgeRoot, project, "api", "knowledge/" + knowledgeProject + "/api/keep-it-short"},
	} {
		place, err := domain.NewKnowledgePlace(c.level, c.project, c.root)
		require.NoError(t, err)
		id := place.IDOf(domain.KnowledgeSlugOf("Keep it short!"))
		require.Equal(t, c.id, id.String())
		_, err = domain.ParseRecordID(id.String())
		require.NoError(t, err)
		back, ok := domain.KnowledgePlaceOf(id)
		require.True(t, ok)
		require.Equal(t, place, back)
		require.Equal(t, "keep-it-short", id.Slug())
		require.Equal(t, domain.RecordKnowledge, id.Type())
	}
	for _, bad := range []string{"knowledge/keep", "knowledge/global/a/b", "knowledge/not-a-project/slug", "knowledge/" + knowledgeProject + "/-bad-/slug", "decisions/global/x"} {
		_, ok := domain.KnowledgePlaceOf(domain.RecordID(bad))
		require.False(t, ok, bad)
	}
}

func TestNewKnowledgePlace_RefusesALevelThatDoesNotMatchWhatItNames(t *testing.T) {
	project := domain.ProjectID(knowledgeProject)
	for _, c := range []struct {
		level   domain.KnowledgeLevel
		project domain.ProjectID
		root    domain.RootID
	}{
		{domain.KnowledgeGlobal, project, ""},
		{domain.KnowledgeProject, "", ""},
		{domain.KnowledgeProject, project, "api"},
		{domain.KnowledgeRoot, project, ""},
		{"folder", project, ""},
	} {
		_, err := domain.NewKnowledgePlace(c.level, c.project, c.root)
		require.ErrorIs(t, err, domain.ErrInvalid, "%+v", c)
	}
}

func newEntry(t *testing.T, place domain.KnowledgePlace, title string) domain.Record {
	t.Helper()
	text, err := domain.ParseKnowledgeText(title, "Running the API tests", "Use port 5433.")
	require.NoError(t, err)
	at := time.Date(2026, 12, 3, 17, 2, 11, 0, time.UTC)
	entry, err := domain.NewKnowledgeEntry(place, text, domain.KnowledgeBy{Author: "dinesh", Run: "11111111-1111-4111-8111-111111111111", Item: "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"}, at)
	require.NoError(t, err)
	return entry
}

func TestNewKnowledgeEntry_IsARecordOfTypeKnowledgeAtItsPlace(t *testing.T) {
	place := domain.KnowledgePlace{Level: domain.KnowledgeRoot, Project: knowledgeProject, Root: "api"}
	entry := newEntry(t, place, "API tests need Postgres on port 5433")
	f := entry.Front()
	require.Equal(t, "knowledge/"+knowledgeProject+"/api/api-tests-need-postgres-on-port-5433", f.ID.String())
	require.Equal(t, domain.RecordKnowledge, f.Type)
	require.Equal(t, domain.RecordAccepted, f.Status)
	require.Equal(t, domain.RecordAuthor("dinesh"), f.Author)
	require.Equal(t, domain.RecordAuthor("dinesh"), f.UpdatedBy)
	require.Equal(t, domain.ProjectID(knowledgeProject), f.Project)
	require.Equal(t, domain.RootID("api"), f.Root)
	require.Equal(t, "Running the API tests", f.When)
	require.Equal(t, "Use port 5433.", entry.Body())
}

func TestKnowledgeEntry_ChangesMoveRetireAndRestoreKeepTheSlugAndTheAuthor(t *testing.T) {
	root := domain.KnowledgePlace{Level: domain.KnowledgeRoot, Project: knowledgeProject, Root: "api"}
	entry := newEntry(t, root, "API tests need Postgres")
	later := time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)
	text, err := domain.ParseKnowledgeText("Every test needs Postgres", "", "Port 5433, always.")
	require.NoError(t, err)
	moved, err := entry.KnowledgeChanged(domain.KnowledgePlace{Level: domain.KnowledgeProject, Project: knowledgeProject}, text, domain.KnowledgeBy{Author: "gilfoyle"}, later)
	require.NoError(t, err)
	f := moved.Front()
	require.Equal(t, "knowledge/"+knowledgeProject+"/api-tests-need-postgres", f.ID.String())
	require.Equal(t, "Every test needs Postgres", f.Title)
	require.Equal(t, domain.RecordAuthor("dinesh"), f.Author)
	require.Equal(t, domain.RecordAuthor("gilfoyle"), f.UpdatedBy)
	require.Empty(t, f.Root)
	require.Empty(t, f.Item)
	require.Equal(t, later, f.Updated)
	require.Equal(t, entry.Front().Created, f.Created)

	retired, err := moved.KnowledgeRetired(domain.RecordAuthorOwner, "Moved to the docs", later.Add(time.Hour))
	require.NoError(t, err)
	require.Equal(t, domain.RecordRetired, retired.Front().Status)
	require.Equal(t, domain.RecordAuthorOwner, retired.Front().RetiredBy)
	require.Equal(t, "Moved to the docs", retired.Front().RetiredReason)

	restored, err := retired.KnowledgeRestored(domain.RecordAuthorOwner, later.Add(2*time.Hour))
	require.NoError(t, err)
	require.Equal(t, domain.RecordAccepted, restored.Front().Status)
	require.Empty(t, restored.Front().RetiredBy)
	require.Empty(t, restored.Front().RetiredReason)

	saved, err := retired.KnowledgeChanged(root, text, domain.KnowledgeBy{Author: "dinesh"}, later)
	require.NoError(t, err)
	require.Equal(t, domain.RecordAccepted, saved.Front().Status, "saving a retired entry again brings it back")
}

func TestParseRecord_HoldsAKnowledgeEntryToItsFolderAndItsStatus(t *testing.T) {
	base := domain.RecordInput{
		ID: "knowledge/" + knowledgeProject + "/api/x", Type: "knowledge", Title: "x", Status: "accepted", Author: "dinesh", Project: knowledgeProject, Root: "api",
		Created: "2026-12-03T14:02:11Z", Updated: "2026-12-03T14:02:11Z", Body: "x",
	}
	_, err := domain.ParseRecord(base)
	require.NoError(t, err)
	for name, change := range map[string]func(*domain.RecordInput){
		"another project":        func(in *domain.RecordInput) { in.Project = "5b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b" },
		"no root":                func(in *domain.RecordInput) { in.Root = "" },
		"written by the engine":  func(in *domain.RecordInput) { in.Author = "engine" },
		"retired with nobody":    func(in *domain.RecordInput) { in.Status = "retired" },
		"accepted yet retired":   func(in *domain.RecordInput) { in.RetiredBy = "owner" },
		"a draft":                func(in *domain.RecordInput) { in.Status = "draft" },
		"a when on two lines":    func(in *domain.RecordInput) { in.When = "a\nb" },
		"outside the folder":     func(in *domain.RecordInput) { in.ID = "knowledge/x" },
		"a root that is invalid": func(in *domain.RecordInput) { in.Root = "-x" },
	} {
		in := base
		change(&in)
		_, err := domain.ParseRecord(in)
		require.ErrorIs(t, err, domain.ErrInvalid, name)
	}
	note := domain.RecordInput{ID: "personas/dinesh/notes/x", Type: "note", Title: "x", Status: "accepted", Author: "dinesh", Created: base.Created, Updated: base.Updated, Body: "x"}
	for name, change := range map[string]func(*domain.RecordInput){
		"when":    func(in *domain.RecordInput) { in.When = "now" },
		"root":    func(in *domain.RecordInput) { in.Root = "api" },
		"retired": func(in *domain.RecordInput) { in.Status = "retired" },
	} {
		in := note
		change(&in)
		_, err := domain.ParseRecord(in)
		require.ErrorIs(t, err, domain.ErrInvalid, "a note with "+name)
	}
}

func TestParseKnowledgeReason_IsOneLineAndRequiredOnlyWhenAsked(t *testing.T) {
	reason, err := domain.ParseKnowledgeReason("  Wrong port  ", true)
	require.NoError(t, err)
	require.Equal(t, "Wrong port", reason)
	_, err = domain.ParseKnowledgeReason("", true)
	require.ErrorIs(t, err, domain.ErrInvalid)
	none, err := domain.ParseKnowledgeReason("", false)
	require.NoError(t, err)
	require.Empty(t, none)
	_, err = domain.ParseKnowledgeReason("a\nb", false)
	require.ErrorIs(t, err, domain.ErrInvalid)
	_, err = domain.ParseKnowledgeReason(strings.Repeat("x", 1001), false)
	require.EqualError(t, err, "reason: The reason is 1,001 characters; it may have at most 1,000.")
}

func TestThousands_GroupsDigitsInThrees(t *testing.T) {
	for n, want := range map[int]string{0: "0", 999: "999", 1000: "1,000", 1500: "1,500", 12000: "12,000", 1234567: "1,234,567"} {
		require.Equal(t, want, domain.Thousands(n))
	}
}

func TestKnowledgeToolDescriptions_AreTheGoldenAndNameNoKindOfEntry(t *testing.T) {
	raw, err := os.ReadFile("testdata/knowledge_tools.txt")
	require.NoError(t, err)
	want := "knowledge_save: " + domain.KnowledgeSaveDescription + "\n\nknowledge_retire: " + domain.KnowledgeRetireDescription + "\n"
	require.Equal(t, string(raw), want)
	banned := regexp.MustCompile(`(?i)\b(lessons?|shortcuts?|rules?|tools?|debug\w*|ideas?|tips?|tricks?|gotchas?|pitfalls?|workarounds?|conventions?|patterns?|examples?|such as|e\.g\.|kinds?|types?|category|categories|tags?|templates?)\b`)
	for _, description := range []string{domain.KnowledgeSaveDescription, domain.KnowledgeRetireDescription} {
		require.Empty(t, banned.FindAllString(description, -1), description)
	}
}
