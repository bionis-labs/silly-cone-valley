package domain_test

import (
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/stretchr/testify/require"
	"golang.org/x/text/unicode/bidi"
	"golang.org/x/text/unicode/norm"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestParseJobTitle_KeepsAPlainTitleAndTrimsTheEnds(t *testing.T) {
	for in, want := range map[string]string{
		"Chief of Vibes":           "Chief of Vibes",
		"  Chief of Vibes \t":      "Chief of Vibes",
		"VP, Growth & Pizza (EU)":  "VP, Growth & Pizza (EU)",
		"Dev/Ops #1 + Co-pilot?!":  "Dev/Ops #1 + Co-pilot?!",
		"O'Brien: Año Señor Çelik": "O'Brien: Año Señor Çelik",
		"Ngôn ngữ Việt":            "Ngôn ngữ Việt",
		"42":                       "42",
		"Chief 🎉":                  "Chief 🎉",
		"Πρόεδρος":                 "Πρόεδρος",
		"Шеф <b>& \"co\"":          "Шеф <b>& \"co\"",
		"产品总监":                     "产品总监",
		"مدير Product מנהל":        "مدير Product מנהל",
		"Chief ǀ Vibes":            "Chief ǀ Vibes",
	} {
		title, err := domain.ParseJobTitle(in)
		require.NoError(t, err, in)
		require.Equal(t, want, title.String())
		require.False(t, title.IsZero())
	}
}

func TestParseJobTitle_ABlankTitleIsNoTitle(t *testing.T) {
	for _, in := range []string{"", " ", "\t\n  ", "\u00a0", "\u2003"} {
		title, err := domain.ParseJobTitle(in)
		require.NoError(t, err, "%q", in)
		require.True(t, title.IsZero(), "%q", in)
	}
}

func TestParseJobTitle_TheLengthIsCountedInCodePointsNotBytes(t *testing.T) {
	ok := strings.Repeat("é", domain.MaxTitleRunes)
	title, err := domain.ParseJobTitle(ok)
	require.NoError(t, err)
	require.Equal(t, ok, title.String())
	require.Greater(t, len(ok), domain.MaxTitleRunes, "the bytes are over 40, the characters are not")

	for _, long := range []string{strings.Repeat("a", domain.MaxTitleRunes+1), strings.Repeat("é", domain.MaxTitleRunes+1)} {
		_, err := domain.ParseJobTitle(long)
		require.ErrorIs(t, err, domain.ErrInvalid)
		require.ErrorContains(t, err, "at most 40 characters")
	}
	require.Equal(t, 40, domain.MaxTitleRunes)
}

func TestParseJobTitle_RefusesWithASentenceThatSaysWhy(t *testing.T) {
	for name, tc := range map[string]struct{ in, why string }{
		"a control character":         {"Chief\x07 of Vibes", "control, hidden"},
		"a new line":                  {"Chief\nof Vibes", "control, hidden"},
		"a tab inside":                {"Chief\tof Vibes", "control, hidden"},
		"a zero width space":          {"Chief\u200bof", "control, hidden"},
		"a zero width joiner":         {"Chief\u200dof", "control, hidden"},
		"a joiner after a space":      {"\U0001F469 \u200d\U0001F4BB Dev", "control, hidden"},
		"a joiner at the end":         {"Dev \U0001F469\u200d", "control, hidden"},
		"two joiners in a row":        {"\U0001F469\u200d\u200d\U0001F4BB Dev", "control, hidden"},
		"two selectors in a row":      {"\u2764\ufe0f\ufe0f Support", "control, hidden"},
		"a selector first":            {"\ufe0fChief", "control, hidden"},
		"a right to left override":    {"Chief \u202eVibes", "control, hidden"},
		"a right to left isolate":     {"\u2067\u0645\u062f\u064a\u0631\u2069", "control, hidden"},
		"an Arabic letter mark":       {"\u061c\u0645\u062f\u064a\u0631", "control, hidden"},
		"a left to right isolate":     {"Chief \u2066Vibes", "control, hidden"},
		"a left to right mark":        {"Chief\u200e Vibes", "control, hidden"},
		"a no break space inside":     {"Chief\u00a0of Vibes", "control, hidden"},
		"an em space inside":          {"Chief\u2003of Vibes", "control, hidden"},
		"an ideographic space inside": {"Chief\u3000of Vibes", "control, hidden"},
		"a line separator":            {"Chief\u2028of Vibes", "control, hidden"},
		"a paragraph separator":       {"Chief\u2029of Vibes", "control, hidden"},
		"a soft hyphen":               {"Chief\u00adof", "control, hidden"},
		"a byte order mark":           {"\ufeffChief", "control, hidden"},
		"a variation selector":        {"Chief\ufe0f", "control, hidden"},
		"a tag character":             {"\U0001F3F4\U000e0067 Chief", "control, hidden"},
		"a private use character":     {"Chief\ue000", "control, hidden"},
		"a plane 15 private use":      {"Chief\U000f0000", "control, hidden"},
		"an unassigned character":     {"Chief\u0378", "unassigned"},
		"an unassigned plane 5 one":   {"Chief\U00050000", "unassigned"},
		"a noncharacter":              {"Chief\ufdd0", "control, hidden"},
		"a blank looking braille":     {"Chief\u2800", "control, hidden"},
		"invalid UTF-8":               {"Chief\xffVibes", "plain text"},
		"two spaces in a row":         {"Chief  of Vibes", "two spaces"},
		"two spaces in other scripts": {"\u0428\u0435\u0444  \u0428\u0435\u0444", "two spaces"},
		"only punctuation":            {"...", "at least one letter or digit"},
		"punctuation and spaces only": {"- & -", "at least one letter or digit"},
		"only an emoji":               {"\U0001F389", "at least one letter or digit"},
		"only a multiplication sign":  {"\u00d7", "at least one letter or digit"},
		"41 Cyrillic letters":         {strings.Repeat("\u0416", 41), "at most 40"},
		"41 emoji":                    {strings.Repeat("\U0001F389", 41), "at most 40"},
	} {
		title, err := domain.ParseJobTitle(tc.in)
		require.ErrorIs(t, err, domain.ErrInvalid, name)
		require.ErrorContains(t, err, tc.why, name)
		require.True(t, title.IsZero(), name)
		ve, ok := err.(*domain.ValidationError)
		require.True(t, ok, name)
		require.Equal(t, "title", ve.Field)
	}
}

func TestParseJobTitle_AcceptsExactlyThePrintableCharactersAndOnlyTheAsciiSpace(t *testing.T) {
	accepted := 0
	for r := rune(0); r <= 0x2FFFF; r++ {
		if r >= 0xD800 && r <= 0xDFFF {
			continue
		}
		in := "a" + string(r) + "b"
		title, err := domain.ParseJobTitle(in)
		if err != nil {
			continue
		}
		accepted++
		require.Equal(t, in, title.String(), "U+%04X", r)
		require.True(t, unicode.IsGraphic(r), "U+%04X", r)
		require.False(t, unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Co, unicode.Cs, unicode.Zl, unicode.Zp), "U+%04X", r)
		require.False(t, unicode.Is(unicode.Zs, r) && r != ' ', "U+%04X is a space other than the ASCII one", r)
		props, _ := bidi.LookupRune(r)
		require.NotContains(t, []bidi.Class{bidi.RLE, bidi.RLO, bidi.RLI, bidi.LRE, bidi.LRO, bidi.LRI, bidi.PDF, bidi.PDI, bidi.FSI}, props.Class(), "U+%04X", r)
	}
	require.Greater(t, accepted, 100000, "every script, every emoji and the symbols")
	for _, kept := range []rune{'a', 'Ж', 'م', 'מ', '主', 'ǀ', '🎉', '<', '"', '_', '@'} {
		_, err := domain.ParseJobTitle("a" + string(kept) + "b")
		require.NoError(t, err, "%q", kept)
	}
}

func TestParseJobTitle_AnEmojisOwnJoinersAreKeptInsideTheEmojiAndNowhereElse(t *testing.T) {
	for _, in := range []string{"\u2764\ufe0f Support", "Support \u2764\ufe0f", "\u2699\ufe0f Ops", "\U0001F6E0\ufe0f Builder", "\U0001F469\u200d\U0001F4BB Dev", "\U0001F9D1\u200d\U0001F527 Fixer", "\U0001F469\U0001F3FD\u200d\U0001F4BB Dev", "\U0001F3F3\ufe0f\u200d\U0001F308 Ally"} {
		title, err := domain.ParseJobTitle(in)
		require.NoError(t, err, "%q", in)
		require.Equal(t, in, title.String())
	}
	for _, in := range []string{"Chief\u200dVibes", "Chief\ufe0f", "Chief\ufe0f\u200d\U0001F4BB", "\U0001F469\u200dChief", "\u2764 \ufe0f Support", "\U0001F469\u200c\U0001F4BB Dev"} {
		_, err := domain.ParseJobTitle(in)
		require.ErrorContains(t, err, "other than the joiners inside an emoji", "%q", in)
	}
}

func TestParseJobTitle_ACombiningSequenceInNFCIsKeptAsTyped(t *testing.T) {
	composed := norm.NFC.String("Cafe\u0301")
	require.Equal(t, "Caf\u00e9", composed)
	title, err := domain.ParseJobTitle(composed)
	require.NoError(t, err)
	require.Equal(t, "Caf\u00e9", title.String())
	title, err = domain.ParseJobTitle("\u0915\u094d\u0937 lead")
	require.NoError(t, err)
	require.Equal(t, "\u0915\u094d\u0937 lead", title.String(), "marks that have no composed form stay")
}

func TestRestoreJobTitle_ReadsBackWhatTodaysRulesWouldRefuseAndNeverFails(t *testing.T) {
	for in, want := range map[string]string{
		"Chief of Vibes":                 "Chief of Vibes",
		"":                               "",
		"\u03a9mega lead":                "\u03a9mega lead",
		"\u062a\u0627\u062c":             "\u062a\u0627\u062c",
		"Chief 🎉":                        "Chief 🎉",
		"  padded  ":                     "padded",
		"Chief\u202eVibes":               "ChiefVibes",
		"\U0001F469\u200d\U0001F4BB Dev": "\U0001F469\u200d\U0001F4BB Dev",
		"\u2764\ufe0f Support":           "\u2764\ufe0f Support",
		"Chief\u200dVibes\ufe0f":         "ChiefVibes",
		"a\ufe0f\u200d\U0001F4BB":        "a\U0001F4BB",
		"a\u200bb\u0007c\nd":             "abcd",
		"Chief\xffVibes":                 "ChiefVibes",
		"Chief  Vibes":                   "Chief  Vibes",
		strings.Repeat("a", 200):         strings.Repeat("a", 80),
		strings.Repeat("\u03a9", 90):     strings.Repeat("\u03a9", 80),
	} {
		got := domain.RestoreJobTitle(in)
		require.Equal(t, want, got.String(), "%q", in)
		require.Equal(t, got, domain.RestoreJobTitle(got.String()), "reading it again changes nothing")
	}
	_, err := domain.ParseJobTitle("Chief  Vibes")
	require.ErrorIs(t, err, domain.ErrInvalid, "the rules still refuse it for a new title")
}

func TestDeskPropList_IsTheClosedSevenInThePickersOrder(t *testing.T) {
	require.Equal(t, []domain.DeskProp{"plant", "mug", "lamp", "figurine", "frame", "stickers", "books"}, domain.DeskPropList())
	list := domain.DeskPropList()
	list[0] = "x"
	require.Equal(t, domain.DeskProp("plant"), domain.DeskPropList()[0], "a caller cannot change the list")
	require.Equal(t, 4, domain.MaxDeskProps)
}

func TestParseDeskProps_KeepsAChoiceInThePickersOrderSoTheOrderTheyWereTickedInIsNotAChange(t *testing.T) {
	props, err := domain.ParseDeskProps([]string{"books", "plant", "lamp"})
	require.NoError(t, err)
	require.Equal(t, []string{"plant", "lamp", "books"}, props.IDs())
	again, err := domain.ParseDeskProps([]string{"lamp", "books", "plant"})
	require.NoError(t, err)
	require.True(t, props.Equal(again))
	require.Equal(t, 3, props.Len())
}

func TestParseDeskProps_NoPropsIsAnEmptyDesk(t *testing.T) {
	for _, in := range [][]string{nil, {}} {
		props, err := domain.ParseDeskProps(in)
		require.NoError(t, err)
		require.Zero(t, props.Len())
		require.Empty(t, props.IDs())
		require.True(t, props.Equal(domain.DeskProps{}))
	}
}

func TestParseDeskProps_RefusesTooManyAnUnknownIdAndAPropTwice(t *testing.T) {
	all := []string{"plant", "mug", "lamp", "figurine"}
	ok, err := domain.ParseDeskProps(all)
	require.NoError(t, err, "four is the most")
	require.Equal(t, 4, ok.Len())

	for name, tc := range map[string]struct {
		in  []string
		why string
	}{
		"five":                  {append(slices.Clone(all), "frame"), "at most 4"},
		"seven":                 {[]string{"plant", "mug", "lamp", "figurine", "frame", "stickers", "books"}, "at most 4"},
		"an unknown id":         {[]string{"plant", "rocket"}, "not one of"},
		"an upper case id":      {[]string{"Plant"}, "not one of"},
		"a padded id":           {[]string{"plant "}, "not one of"},
		"an empty id":           {[]string{""}, "not one of"},
		"markup":                {[]string{"<b>"}, "not one of"},
		"a prop twice":          {[]string{"mug", "mug"}, "once"},
		"a prop twice among":    {[]string{"mug", "plant", "mug"}, "once"},
		"four with one unknown": {[]string{"plant", "mug", "lamp", "dragon"}, "not one of"},
	} {
		props, err := domain.ParseDeskProps(tc.in)
		require.ErrorIs(t, err, domain.ErrInvalid, name)
		require.ErrorContains(t, err, tc.why, name)
		require.Zero(t, props.Len(), name)
	}
}

func TestRestoreDeskProps_KeepsWhatALaterBuildStoredAndNeverFails(t *testing.T) {
	require.Equal(t, []string{"plant", "telescope"}, domain.RestoreDeskProps([]string{"plant", "telescope"}).IDs(), "an id a later build added")
	require.Equal(t, []string{"a", "b", "c", "d", "e", "f"}, domain.RestoreDeskProps([]string{"a", "b", "c", "d", "e", "f"}).IDs(), "more than today's four, in case the cap was raised")
	require.Equal(t, []string{"mug"}, domain.RestoreDeskProps([]string{"mug", "mug", "Mug!", "", strings.Repeat("a", 21)}).IDs(), "a repeat and what is not an id are left out")
	require.Zero(t, domain.RestoreDeskProps(nil).Len())
	many := make([]string, 40)
	for i := range many {
		many[i] = "p" + string(rune('a'+i%26)) + string(rune('a'+i/26))
	}
	require.Equal(t, 16, domain.RestoreDeskProps(many).Len(), "bounded")
}

func TestDeskProps_IDsAreACopy(t *testing.T) {
	props, err := domain.ParseDeskProps([]string{"mug"})
	require.NoError(t, err)
	ids := props.IDs()
	ids[0] = "plant"
	require.Equal(t, []string{"mug"}, props.IDs())
}

func mustTitle(t *testing.T, s string) domain.JobTitle {
	t.Helper()
	title, err := domain.ParseJobTitle(s)
	require.NoError(t, err)
	return title
}

func mustProps(t *testing.T, ids ...string) domain.DeskProps {
	t.Helper()
	props, err := domain.ParseDeskProps(ids)
	require.NoError(t, err)
	return props
}

func TestPersona_SetJobTitleWritesOneEventTheSameTitleNoneAndTheBlankTitleClears(t *testing.T) {
	_, celeste := withCeleste(t)
	require.True(t, celeste.JobTitle().IsZero())

	titled, events, err := celeste.SetJobTitle(mustTitle(t, "Chief of Vibes"), teamAt)
	require.NoError(t, err)
	require.Equal(t, "Chief of Vibes", titled.JobTitle().String())
	require.Equal(t, []domain.Event{domain.PersonaTitleSet{PersonaID: "celeste", JobTitle: mustTitle(t, "Chief of Vibes"), At: teamAt}}, events)
	require.True(t, celeste.JobTitle().IsZero(), "the original is not changed")

	_, again, err := titled.SetJobTitle(mustTitle(t, "  Chief of Vibes  "), teamAt)
	require.NoError(t, err)
	require.Empty(t, again)

	cleared, events, err := titled.SetJobTitle(domain.JobTitle{}, teamAt)
	require.NoError(t, err)
	require.True(t, cleared.JobTitle().IsZero())
	require.Equal(t, []domain.Event{domain.PersonaTitleSet{PersonaID: "celeste", At: teamAt}}, events)

	_, none, err := celeste.SetJobTitle(domain.JobTitle{}, teamAt)
	require.NoError(t, err)
	require.Empty(t, none)
}

func TestPersona_SetDeskPropsWritesOneEventTheSameChoiceInAnotherOrderNoneAndTheEmptyChoiceClears(t *testing.T) {
	_, celeste := withCeleste(t)

	set, events, err := celeste.SetDeskProps(mustProps(t, "mug", "plant"), teamAt)
	require.NoError(t, err)
	require.Equal(t, []string{"plant", "mug"}, set.DeskProps().IDs())
	require.Equal(t, []domain.Event{domain.PersonaPropsSet{PersonaID: "celeste", DeskProps: mustProps(t, "plant", "mug"), At: teamAt}}, events)
	require.Zero(t, celeste.DeskProps().Len(), "the original is not changed")

	_, again, err := set.SetDeskProps(mustProps(t, "plant", "mug"), teamAt)
	require.NoError(t, err)
	require.Empty(t, again)

	cleared, events, err := set.SetDeskProps(domain.DeskProps{}, teamAt)
	require.NoError(t, err)
	require.Zero(t, cleared.DeskProps().Len())
	require.Equal(t, []domain.Event{domain.PersonaPropsSet{PersonaID: "celeste", At: teamAt}}, events)

	_, none, err := celeste.SetDeskProps(domain.DeskProps{}, teamAt)
	require.NoError(t, err)
	require.Empty(t, none)
}

func TestPersona_EveryoneGetsATitleAndPropsTheCastTheHostACustomPersonaAndSomeoneSentHome(t *testing.T) {
	cast := domain.Cast()
	sentHome, _ := cast[1].GoHome(teamAt)
	_, custom := withCeleste(t)
	everyone := append(slices.Clone(cast), custom, sentHome)
	for _, p := range everyone {
		titled, events, err := p.SetJobTitle(mustTitle(t, "Head of Snacks"), teamAt)
		require.NoError(t, err, p.ID())
		require.Len(t, events, 1, p.ID())
		require.Equal(t, p.Dismissed(), titled.Dismissed(), "a title neither sends anyone home nor brings them back")
		dressed, events, err := titled.SetDeskProps(mustProps(t, "mug"), teamAt)
		require.NoError(t, err, p.ID())
		require.Len(t, events, 1, p.ID())
		require.Equal(t, "Head of Snacks", dressed.JobTitle().String())
		require.Equal(t, p.Name(), dressed.Name(), "a title never changes a name")
	}
}

func TestPersona_ATitleAndPropsSurviveSendingHomeHiringBackAndASnapshotRestore(t *testing.T) {
	titled, _, err := domain.Cast()[1].SetJobTitle(mustTitle(t, "Chief of Vibes"), teamAt)
	require.NoError(t, err)
	dressed, _, err := titled.SetDeskProps(mustProps(t, "lamp", "frame"), teamAt)
	require.NoError(t, err)

	home, _ := dressed.GoHome(teamAt)
	require.Equal(t, "Chief of Vibes", home.JobTitle().String())
	require.Equal(t, []string{"lamp", "frame"}, home.DeskProps().IDs())
	back, _ := home.Rehire(teamAt)
	require.Equal(t, "Chief of Vibes", back.JobTitle().String())
	require.Equal(t, []string{"lamp", "frame"}, back.DeskProps().IDs())

	restored, err := domain.RestorePersona(back.Snapshot())
	require.NoError(t, err)
	require.Equal(t, "Chief of Vibes", restored.JobTitle().String())
	require.Equal(t, []string{"lamp", "frame"}, restored.DeskProps().IDs())
	require.Equal(t, back, restored)
}
