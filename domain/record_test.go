package domain_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	runUUID     = "7d0b1a52-6c1f-4f5e-9d0e-3b1c2a4f8e61"
	projectUUID = "0f3b2f2e-0a4d-4b7e-8d1a-5c9e7b6a1d22"
	decidedGoal = "5a1c3e7b-2d4f-4a60-9b8c-1e2f3a4b5c6d"
)

func TestParseRecordID_RefusesWhatCouldClimbOutOrNameANonRecordFolder(t *testing.T) {
	accepted := []string{
		"personas/dinesh/notes/20261127-093000-cache-keys",
		"personas/dinesh/notes/20261127-093000-cache-keys-2",
		"decisions/2026-11-27-add-a-rate-limit-to-the-public-api",
		"standups/2026-11-27",
		"standups",
	}
	refused := map[string]string{
		"empty":                    "",
		"parent folder":            "personas/../vault",
		"leading parent":           "../personas/dinesh",
		"current folder":           "personas/./dinesh",
		"absolute":                 "/etc/passwd",
		"empty segment":            "personas//dinesh",
		"trailing slash":           "personas/dinesh/",
		"a slash too many":         "personas/dinesh/notes/2026/extra",
		"a capital letter":         "personas/Dinesh/notes/x",
		"a capital in the folder":  "Personas/dinesh/notes/x",
		"a backslash":              `personas\dinesh`,
		"a dot":                    "personas/dinesh/notes/x.md",
		"an underscore":            "personas/dinesh/notes/a_b",
		"a space":                  "personas/dinesh/notes/a b",
		"a leading hyphen":         "personas/-dinesh/notes/x",
		"a NUL":                    "personas/dinesh\x00/notes/x",
		"a non-ASCII letter":       "personas/dinesh/notes/café",
		"another top folder":       "secrets/x",
		"a hidden top folder":      ".git/config",
		"longer than 200 bytes":    "decisions/" + strings.Repeat("a", 200),
		"a percent-encoded escape": "personas/%2e%2e/x",
	}
	for _, id := range accepted {
		parsed, err := domain.ParseRecordID(id)
		require.NoError(t, err, id)
		require.Equal(t, id, parsed.String())
		require.Equal(t, id+".md", parsed.Path())
	}
	for name, id := range refused {
		_, err := domain.ParseRecordID(id)
		require.ErrorIs(t, err, domain.ErrInvalid, name)
	}
}

func noteInput() domain.RecordInput {
	return domain.RecordInput{
		ID: "personas/dinesh/notes/20261127-093000-cache-keys", Type: "note", Title: "Cache keys", Status: "accepted", Author: "dinesh",
		Item: "none", Run: runUUID, Created: "2026-11-27T09:30:00Z", Updated: "2026-11-27T09:30:00Z", Body: "\n  Keep one key per line.  \n",
	}
}

func TestParseRecord_ABodyAndHeaderComeBackAsTypedValues(t *testing.T) {
	in := noteInput()
	in.Created = "2026-11-27T06:30:00-03:00"
	in.Project = projectUUID
	in.Since = "2026-11-26T09:00:00Z"
	in.DecidedBy = "none"

	record, err := domain.ParseRecord(in)

	require.NoError(t, err)
	front := record.Front()
	require.Equal(t, domain.RecordID("personas/dinesh/notes/20261127-093000-cache-keys"), record.ID())
	require.Equal(t, domain.RecordNote, front.Type)
	require.Equal(t, domain.RecordAccepted, front.Status)
	require.Equal(t, domain.RecordAuthor("dinesh"), front.Author)
	require.Equal(t, "", front.Item, "none reads as no item")
	require.Equal(t, domain.RecordAuthor(""), front.DecidedBy, "none reads as nobody")
	require.Equal(t, domain.RunID(runUUID), front.Run)
	require.Equal(t, domain.ProjectID(projectUUID), front.Project)
	require.Equal(t, time.Date(2026, 11, 27, 9, 30, 0, 0, time.UTC), front.Created)
	require.Equal(t, time.UTC, front.Created.Location())
	require.Equal(t, time.Date(2026, 11, 26, 9, 0, 0, 0, time.UTC), front.Since)
	require.Equal(t, "Keep one key per line.", record.Body())
}

func TestParseRecord_NamesTheFirstBadFieldAndEnforcesTheRulesOfEachType(t *testing.T) {
	decision := domain.RecordInput{
		ID: "decisions/2026-11-27-add-a-rate-limit", Type: "decision", Title: "Plan approved: Add a rate limit", Status: "accepted", Author: "erlich",
		DecidedBy: "owner", Item: decidedGoal, Run: "none", Created: "2026-11-27T12:04:31Z", Updated: "2026-11-27T12:04:31Z", Body: "x",
	}
	standup := domain.RecordInput{
		ID: "standups/2026-11-27", Type: "standup", Title: "Standup 2026-11-27", Status: "accepted", Author: "engine",
		Item: "none", Run: "none", Created: "2026-11-27T12:04:31Z", Updated: "2026-11-27T12:04:31Z",
	}
	for _, in := range []domain.RecordInput{decision, standup} {
		_, err := domain.ParseRecord(in)
		require.NoError(t, err, in.Type)
	}
	withLede := standup
	withLede.LedeBy = "erlich"
	parsed, err := domain.ParseRecord(withLede)
	require.NoError(t, err)
	require.Equal(t, domain.PersonaID("erlich"), parsed.Front().LedeBy)
	cases := map[string]struct {
		base   domain.RecordInput
		mutate func(*domain.RecordInput)
		field  string
	}{
		"a bad id":                               {noteInput(), func(in *domain.RecordInput) { in.ID = "personas/../x" }, "id"},
		"an unknown type":                        {noteInput(), func(in *domain.RecordInput) { in.Type = "memo" }, "type"},
		"no title":                               {noteInput(), func(in *domain.RecordInput) { in.Title = " " }, "title"},
		"a title with a line break":              {noteInput(), func(in *domain.RecordInput) { in.Title = "a\nb" }, "title"},
		"a long title":                           {noteInput(), func(in *domain.RecordInput) { in.Title = strings.Repeat("t", 201) }, "title"},
		"a title with a line separator":          {noteInput(), func(in *domain.RecordInput) { in.Title = "a\u2028b" }, "title"},
		"a title with a paragraph separator":     {noteInput(), func(in *domain.RecordInput) { in.Title = "a\u2029b" }, "title"},
		"a title with a right-to-left override":  {noteInput(), func(in *domain.RecordInput) { in.Title = "a\u202Eb" }, "title"},
		"a title with a left-to-right embedding": {noteInput(), func(in *domain.RecordInput) { in.Title = "a\u202Ab" }, "title"},
		"a title with a pop directional format":  {noteInput(), func(in *domain.RecordInput) { in.Title = "a\u202Cb" }, "title"},
		"a title with an isolate":                {noteInput(), func(in *domain.RecordInput) { in.Title = "a\u2066b" }, "title"},
		"a title with a pop directional isolate": {noteInput(), func(in *domain.RecordInput) { in.Title = "a\u2069b" }, "title"},
		"a title with a left-to-right mark":      {noteInput(), func(in *domain.RecordInput) { in.Title = "a\u200Eb" }, "title"},
		"a title with a right-to-left mark":      {noteInput(), func(in *domain.RecordInput) { in.Title = "a\u200Fb" }, "title"},
		"a title with an arabic letter mark":     {noteInput(), func(in *domain.RecordInput) { in.Title = "a\u061Cb" }, "title"},
		"a title that is not UTF-8":              {noteInput(), func(in *domain.RecordInput) { in.Title = "a\xffb" }, "title"},
		"an author called none":                  {noteInput(), func(in *domain.RecordInput) { in.Author = "none" }, "author"},
		"an unknown status":                      {noteInput(), func(in *domain.RecordInput) { in.Status = "final" }, "status"},
		"a capital in the author":                {noteInput(), func(in *domain.RecordInput) { in.Author = "Dinesh" }, "author"},
		"an author that climbs out":              {noteInput(), func(in *domain.RecordInput) { in.Author = "../x" }, "author"},
		"an item with a line break":              {noteInput(), func(in *domain.RecordInput) { in.Item = "a\nSilly-Cone-Valley-Run: x" }, "item"},
		"a run that is not a run id":             {noteInput(), func(in *domain.RecordInput) { in.Run = "run-1" }, "run"},
		"a project that is not a project":        {noteInput(), func(in *domain.RecordInput) { in.Project = "p" }, "project"},
		"a created time that is not a time":      {noteInput(), func(in *domain.RecordInput) { in.Created = "yesterday" }, "created"},
		"a created time of year one":             {noteInput(), func(in *domain.RecordInput) { in.Created = "0001-01-01T00:00:00Z" }, "created"},
		"no updated time":                        {noteInput(), func(in *domain.RecordInput) { in.Updated = "" }, "updated"},
		"a body with a NUL":                      {noteInput(), func(in *domain.RecordInput) { in.Body = "a\x00b" }, "body"},
		"a huge body":                            {noteInput(), func(in *domain.RecordInput) { in.Body = strings.Repeat("x", domain.MaxRecordBodyBytes+1) }, "body"},
		"a note by the owner":                    {noteInput(), func(in *domain.RecordInput) { in.Author = "owner" }, "author"},
		"a note by the engine":                   {noteInput(), func(in *domain.RecordInput) { in.Author = "engine" }, "author"},
		"a decision with no item":                {decision, func(in *domain.RecordInput) { in.Item = "none" }, "item"},
		"a decision decided by none":             {decision, func(in *domain.RecordInput) { in.DecidedBy = "none" }, "decided_by"},
		"a decision with nobody deciding":        {decision, func(in *domain.RecordInput) { in.DecidedBy = "" }, "decided_by"},
		"a standup by a persona":                 {standup, func(in *domain.RecordInput) { in.Author = "erlich" }, "author"},
		"a lede by the owner":                    {standup, func(in *domain.RecordInput) { in.LedeBy = "Owner" }, "lede_by"},
		"a lede by a line break":                 {standup, func(in *domain.RecordInput) { in.LedeBy = "erlich\nauthor: owner" }, "lede_by"},
		"a lede on a decision":                   {decision, func(in *domain.RecordInput) { in.LedeBy = "erlich" }, "lede_by"},
		"a lede on a note":                       {noteInput(), func(in *domain.RecordInput) { in.LedeBy = "dinesh" }, "lede_by"},
	}
	for name, c := range cases {
		in := c.base
		c.mutate(&in)

		_, err := domain.ParseRecord(in)

		require.ErrorIs(t, err, domain.ErrInvalid, name)
		var bad *domain.ValidationError
		require.ErrorAs(t, err, &bad, name)
		require.Equal(t, c.field, bad.Field, name)
	}
}

func TestNewRecordID_BuildsAPathShapedIDFromTheTypeTheAuthorTheTimeAndAName(t *testing.T) {
	santiago := time.FixedZone("CLST", -3*3600)
	late := time.Date(2026, 11, 27, 23, 30, 5, 0, santiago)
	cases := map[string]struct {
		t      domain.RecordType
		author domain.RecordAuthor
		at     time.Time
		name   string
		want   string
	}{
		"a note stamps UTC":               {domain.RecordNote, "dinesh", late, "Cache keys!", "personas/dinesh/notes/20261128-023005-cache-keys"},
		"a note with no letters":          {domain.RecordNote, "dinesh", late, "日本語", "personas/dinesh/notes/20261128-023005-note"},
		"a decision uses the local date":  {domain.RecordDecision, "erlich", late, "Add a rate limit to the public API", "decisions/2026-11-27-add-a-rate-limit-to-the-public-api"},
		"a decision with no name":         {domain.RecordDecision, "erlich", late, "", "decisions/2026-11-27-decision"},
		"a standup is named for the date": {domain.RecordStandup, "engine", late, "ignored", "standups/2026-11-27"},
		"a long name is cut and clean":    {domain.RecordNote, "dinesh", late, strings.Repeat("abc ", 20), "personas/dinesh/notes/20261128-023005-abc-abc-abc-abc-abc-abc-abc-abc-abc-abc"},
	}
	for name, c := range cases {
		id := domain.NewRecordID(c.t, c.author, c.at, c.name)

		require.Equal(t, c.want, id.String(), name)
		_, err := domain.ParseRecordID(id.String())
		require.NoError(t, err, name)
	}
}

func TestNewRecordID_AnAuthorThatClimbsOutMakesAnIDThatIsRefused(t *testing.T) {
	id := domain.NewRecordID(domain.RecordNote, "../../x", time.Now(), "t")

	_, err := domain.ParseRecordID(id.String())

	require.ErrorIs(t, err, domain.ErrInvalid)
}

func uniqueLinksBody(pairs int) string {
	var body strings.Builder
	for i := range pairs {
		fmt.Fprintf(&body, "[[x%d]][[x0]]", i)
	}
	return body.String()
}

func recordWithBody(t *testing.T, body string) domain.Record {
	t.Helper()
	in := noteInput()
	in.Body = body
	record, err := domain.ParseRecord(in)
	require.NoError(t, err)
	return record
}

func TestRecordLinks_ABodyFullOfUniqueLinksKeepsFirstSeenOrder(t *testing.T) {
	pairs := 0
	for len(uniqueLinksBody(pairs)) < domain.MaxRecordBodyBytes-20 {
		pairs += 1000
	}
	pairs -= 1000

	links := recordWithBody(t, uniqueLinksBody(pairs)).Links()

	require.Len(t, links, pairs)
	require.Equal(t, []string{"x0", "x1", "x2"}, links[:3])
}

func TestRecordLinks_ABodyFullOfUniqueLinksIsReadInLinearTime(t *testing.T) {
	requireLinearTime(t, func(k int) func() {
		record := recordWithBody(t, uniqueLinksBody(k))
		return func() { record.Links() }
	}, 8000, 32000)
}

func TestRecordID_TypeIsTheTypeOfTheFolderTheIDLivesIn(t *testing.T) {
	require.Equal(t, domain.RecordNote, domain.RecordID("personas/dinesh/notes/20261127-093000-cache-keys").Type())
	require.Equal(t, domain.RecordNote, domain.RecordID("personas/dinesh/stray").Type())
	require.Equal(t, domain.RecordDecision, domain.RecordID("decisions/2026-11-27-add-a-rate-limit").Type())
	require.Equal(t, domain.RecordStandup, domain.RecordID("standups/2026-11-27").Type())
}

func TestRecordFolder_IsWhereAnIDsFileLives(t *testing.T) {
	require.Equal(t, "personas/dinesh/notes", domain.RecordFolder(domain.RecordNote, "dinesh"))
	require.Equal(t, "decisions", domain.RecordFolder(domain.RecordDecision, "erlich"))
	require.Equal(t, "standups", domain.RecordFolder(domain.RecordStandup, "engine"))
}

func TestRecordLinks_ListsTargetsInOrderWithoutDuplicatesAndDropsLabels(t *testing.T) {
	cases := map[string]struct {
		body string
		want []string
	}{
		"none":                 {"no links here", nil},
		"a plain link":         {"see [[decisions/2026-11-27-x]] now", []string{"decisions/2026-11-27-x"}},
		"a label":              {"[[standups/2026-11-27|yesterday]]", []string{"standups/2026-11-27"}},
		"duplicates":           {"[[a]] [[b]] [[a|again]]", []string{"a", "b"}},
		"an empty link":        {"[[]] [[ |x]] [[a]]", []string{"a"}},
		"unclosed":             {"[[a]] and [[b", []string{"a"}},
		"a link across lines":  {"[[a\nb]] [[c]]", []string{"c"}},
		"a bracket inside one": {"[[a [[b]]", []string{"b"}},
		"single brackets":      {"[a](b) [x]", nil},
	}
	for name, c := range cases {
		in := noteInput()
		in.Body = c.body
		record, err := domain.ParseRecord(in)
		require.NoError(t, err, name)

		require.Equal(t, c.want, record.Links(), name)
	}
}

func referenceLinks(body string) []string {
	var out []string
	seen := map[string]struct{}{}
	rest := body
	for {
		_, after, ok := strings.Cut(rest, "[[")
		if !ok {
			return out
		}
		inner, next, ok := strings.Cut(after, "]]")
		if !ok {
			return out
		}
		target, _, _ := strings.Cut(inner, "|")
		target = strings.TrimSpace(target)
		if target == "" || strings.ContainsAny(target, "\n[") {
			rest = after
			continue
		}
		rest = next
		if _, known := seen[target]; !known {
			seen[target] = struct{}{}
			out = append(out, target)
		}
	}
}

func TestRecordLinks_ReadsExactlyWhatTheFirstSimpleReaderRead(t *testing.T) {
	alphabet := []string{"[", "[[", "]", "]]", "|", " ", "\n", "\t", "a", "b", "é", "😀"}
	state := uint64(0x9e3779b97f4a7c15)
	next := func() int {
		state ^= state << 13
		state ^= state >> 7
		state ^= state << 17
		return int(state >> 33)
	}
	for range 20000 {
		var b strings.Builder
		for range next() % 14 {
			b.WriteString(alphabet[next()%len(alphabet)])
		}
		in := noteInput()
		in.Body = b.String()
		record, err := domain.ParseRecord(in)
		if err != nil {
			continue
		}

		require.Equal(t, referenceLinks(in.Body), record.Links(), "%q", in.Body)
	}
}

func TestRecordLinks_AdversarialBodiesAreReadInLinearTime(t *testing.T) {
	cases := map[string]func(k int) string{
		"openers then trailing spaces":   func(k int) string { return strings.Repeat("[[a", k) + strings.Repeat(" ", k) + "]]" },
		"openers then spaces and a pipe": func(k int) string { return strings.Repeat("[[a", k) + strings.Repeat(" ", k) + "|x]]" },
		"openers and one far close":      func(k int) string { return strings.Repeat("[[ ", k) + "[[last]]" },
		"empty targets with pipes":       func(k int) string { return strings.Repeat("[[|", k) + "]]" },
		"line breaks in a far target":    func(k int) string { return "[[" + strings.Repeat("\n", 3*k) + "]] [[ok]]" },
		"openers amid single closers":    func(k int) string { return strings.Repeat("[[ ]", k) + "]]" },
		"closers with no opener":         func(k int) string { return strings.Repeat("]]", 2*k) },
		"openers with a pipe far away":   func(k int) string { return strings.Repeat("[[", k) + strings.Repeat("x", k) + "|" },
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			requireLinearTime(t, func(k int) func() {
				record := recordWithBody(t, body(k))
				return func() { record.Links() }
			}, 25000, 100000)
		})
	}
}

func TestRecordWithID_ChangesOnlyTheIDAndRefusesABadOne(t *testing.T) {
	record, err := domain.ParseRecord(noteInput())
	require.NoError(t, err)

	renamed, err := record.WithID("personas/dinesh/notes/20261127-093000-cache-keys-2")
	require.NoError(t, err)
	_, bad := record.WithID("personas/../x")

	require.Equal(t, domain.RecordID("personas/dinesh/notes/20261127-093000-cache-keys-2"), renamed.ID())
	require.Equal(t, record.Body(), renamed.Body())
	require.Equal(t, domain.RecordID("personas/dinesh/notes/20261127-093000-cache-keys"), record.ID(), "the original is not changed")
	require.ErrorIs(t, bad, domain.ErrInvalid)
}
