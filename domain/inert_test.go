package domain_test

import (
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestInertLine_BreaksEveryConstructThatCanMakeALinkAnImageACommentOrATag(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"a wiki link", "see [[note]] now", "see [ [note]] now"},
		{"three brackets", "[[[x]]]", "[ [ [x]]]"},
		{"an embed", "![alt](x.png)", "! [alt] (x.png)"},
		{"a markdown link", "[a](http-less)", "[a] (http-less)"},
		{"a comment marker", "a %% hidden %% b", "a % % hidden % % b"},
		{"a long run of comment markers", "%%%%%", "% % % % %"},
		{"a tag", "<img src=x>", "< img src=x>"},
		{"a tag at the end", "a<", "a< "},
		{"a break that forms again after one pass", "[![[(", "[! [ [("},
		{"a nested embed", "![[x]]", "! [ [x]]"},
		{"math that opens", "$x$", "$ x$"},
		{"display math", "$$x$$", "$ $ x$ $"},
		{"math with a link command", `$\href{http:\/\/evil.example}{Open}$`, `$ \href{http:\/\/evil.example}{Open}$`},
		{"a dollar before a space is not an opener", "costs $ 5", "costs $ 5"},
		{"a dollar at the end", "paid in $", "paid in $"},
		{"a dollar before a tag", "$<b>", "$ < b>"},
		{"plain text is untouched", "Library A: limits (v2).", "Library A: limits (v2)."},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			require.Equal(t, c.want, domain.InertLine(c.in))
		})
	}
}

func TestInertLine_PutsEveryLineBreakControlAndBidirectionalCharacterOnOneLineAsASpace(t *testing.T) {
	cases := map[string]string{
		"a\nb":             "a b",
		"a\r\nb":           "a b",
		"a\rb":             "a b",
		"a\u2028b":         "a b",
		"a\u2029b":         "a b",
		"a\u00a0b":         "a b",
		"a\u0085b":         "a b",
		"a\x00b":           "a b",
		"a\x1bb":           "a b",
		"a\tb":             "a b",
		"a\u202eb":         "a b",
		"a\u2066b\u2069":   "a b",
		"a\u200fb":         "a b",
		"a\u061cb":         "a b",
		"  padded   text ": "padded text",
	}
	for in, want := range cases {
		require.Equal(t, want, domain.InertLine(in), "%q", in)
	}
}

func TestInertLine_KeepsZeroWidthJoinersSoEmojiAndScriptsSurvive(t *testing.T) {
	family := "\U0001F468\u200d\U0001F469\u200d\U0001F467"
	require.Equal(t, family, domain.InertLine(family))
	require.Equal(t, "\u0645\u0631\u062d\u0628\u0627 \u0628\u0627\u0644\u0639\u0627\u0644\u0645", domain.InertLine("\u0645\u0631\u062d\u0628\u0627 \u0628\u0627\u0644\u0639\u0627\u0644\u0645"))
}

func TestFlatLine_OnlyFlattensAndNeverTouchesMarkup(t *testing.T) {
	require.Equal(t, "[[a]] <b> ![c](d) %%", domain.FlatLine("[[a]]\n<b>\t![c](d)\u202e%%"))
}

func TestInertLine_PutsInvisibleFormatCharactersAndTagCharactersAsSpacesButKeepsJoiners(t *testing.T) {
	cases := map[string]string{
		"a\U000E0041\U000E0042b": "a b",
		"a\U000E0001\U000E007Fb": "a b",
		"Fine.\U000E0049\U000E0067\U000E006E\U000E006F\U000E0072\U000E0065": "Fine.",
		"a\u200bb":           "a b",
		"a\u2060b":           "a b",
		"a\u2064b":           "a b",
		"a\u206fb":           "a b",
		"a\ufeffb":           "a b",
		"a\u00adb":           "a b",
		"a\u180eb":           "a b",
		"a\ufe0fb":           "a b",
		"a\ufe00b":           "a b",
		"a\U000E0100b":       "a b",
		"a\U000E01EFb":       "a b",
		"a\u034fb":           "a b",
		"a\u115fb":           "a b",
		"a\u1160b":           "a b",
		"a\u3164b":           "a b",
		"a\uffa0b":           "a b",
		"a\u200cb":           "a\u200cb",
		"a\u200db":           "a\u200db",
		"\u0e01\u0e32\u0e23": "\u0e01\u0e32\u0e23",
	}
	for in, want := range cases {
		require.Equal(t, want, domain.InertLine(in), "%q", in)
		require.Equal(t, want, domain.FlatLine(in), "%q", in)
	}
}

func TestInertLine_AlwaysWritesInertTextWhateverItIsGiven(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 11))
	pieces := []string{"[", "]", "[[", "![", "](", "%", "%%", "<", ">", "(", ")", " ", "\n", "\r", "\t", "\u202e", "\u2028", "\u00a0", "\x00", "$", "$$", "\U000E0041", "\u200b", "a", "\u00e9", "\U0001F468\u200d\U0001F469", "\xff", "#", "-", "`"}
	for range 3000 {
		var b strings.Builder
		for range r.IntN(20) {
			b.WriteString(pieces[r.IntN(len(pieces))])
		}
		out := strings.TrimRight(domain.InertLine(b.String()), " ")
		require.NotRegexp(t, `\$\S`, out)
		require.NotRegexp(t, `<[^ ]`, out)
		require.NotContains(t, out, "[[")
		require.NotContains(t, out, "![")
		require.NotContains(t, out, "](")
		require.NotContains(t, out, "%%")
	}
}

func TestLooksLikeLink_IsTheTestParseLedeUses(t *testing.T) {
	yes := []string{"see https://x.org", "ftp://a", "www.example.org", "WWW.example.org", "mailto:a", "MAILTO:a", "me@example.org", "a@b.c"}
	for _, s := range yes {
		require.True(t, domain.LooksLikeLink(s), s)
	}
	no := []string{"plain words", "version 1.2.3", "a @ b", "user@host", "e.g. this", "a@ b.c"}
	for _, s := range no {
		require.False(t, domain.LooksLikeLink(s), s)
	}
}
