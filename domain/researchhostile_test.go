package domain_test

import (
	"fmt"
	"math/rand/v2"
	"regexp"
	"strings"
	"testing"
	"unicode"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

var hostilePieces = []string{
	"[[x]]", "[[[x]]]", "![[x]]", "![a](b)", "[a](b)", "[a][b]", "[b]: c", "<img src=x>", "<script>", "</b>", "<!-- c -->", "<", ">", "%%", "%%c%%",
	"---", "===", "***", "___", "# h", "## h", "> q", "- i", "* i", "+ i", "1. i", "1) i", "12\\. i", "```", "~~~", "`code`", "|a|b|", "|---|", ":::", "$$",
	"\\", "\\\\", "\\n", "&lt;b&gt;", "&#60;b&#62;", "&amp;", "\u202e", "\u2066", "\u200b", "\u200d", "\u2060", "\ufeff", "\u00a0", "\u2028", "\u2029",
	"\n", "\r", "\r\n", "\t", "\x00", "\x1b", "\u0085", "e\u0301", "\u00e9", "\U0001F468\u200d\U0001F469\u200d\U0001F467", "\U0001F600",
	"\u0645\u0631\u062d\u0628\u0627", "\u05e9\u05dc\u05d5\u05dd", "\u0661\u0662", "ab", "word", "x", "$x$", "$5", "\U000e0041\U000e0042", "\u00ad", "\u2060", "\ufeff", "\ufe0f", "\u3164", "\U000e0100", " ", "  ", "(", ")", "[", "]", "{{t}}", "==h==", "^id", "#tag", "[ ] t", "[x] t",
}

func hostileText(r *rand.Rand, most int) string {
	var b strings.Builder
	b.WriteString("w")
	for range 1 + r.IntN(most) {
		b.WriteString(hostilePieces[r.IntN(len(hostilePieces))])
	}
	return b.String()
}

var inlinePieces = func() []string {
	var out []string
	for _, piece := range hostilePieces {
		if !strings.ContainsAny(piece, "\r\n") {
			out = append(out, piece)
		}
	}
	return out
}()

var leadPieces = func() []string {
	var out []string
	for _, piece := range inlinePieces {
		if domain.InertLine(piece) != "" {
			out = append(out, piece)
		}
	}
	return out
}()

func hostileLines(r *rand.Rand, lines int) string {
	parts := make([]string, 1+r.IntN(lines))
	for i := range parts {
		var b strings.Builder
		b.WriteString(leadPieces[r.IntN(len(leadPieces))])
		for range r.IntN(5) {
			b.WriteString(inlinePieces[r.IntN(len(inlinePieces))])
		}
		parts[i] = b.String()
	}
	return strings.Join(parts, "\n")
}

func randomReport(r *rand.Rand) (domain.ResearchInput, []string) {
	n := 1 + r.IntN(40)
	in := domain.ResearchInput{Summary: hostileLines(r, 8)}
	var opened []string
	for i := 1; i <= n; i++ {
		host := fmt.Sprintf("host%d.example.org", i)
		if r.IntN(3) == 0 {
			host = strings.ToUpper(host)
		}
		url := fmt.Sprintf("https://%s/p%d/%s", host, i, strings.Repeat("a", r.IntN(150)))
		in.Sources = append(in.Sources, domain.SourceInput{ID: fmt.Sprintf("s%d", i), URL: url, Title: hostileText(r, 8)})
	}
	for first := 1; first <= n && len(in.Claims) < 20; {
		size := min(1+r.IntN(5), n-first+1)
		cited := make([]string, size)
		for i := range cited {
			cited[i] = fmt.Sprintf("s%d", first+i)
		}
		label := "observed"
		if size == 1 && r.IntN(2) == 0 {
			label = "single-source"
		}
		if label == "observed" || r.IntN(2) == 0 {
			opened = append(opened, in.Sources[first-1].URL)
		}
		in.Claims = append(in.Claims, domain.ClaimInput{ID: fmt.Sprintf("c%d", len(in.Claims)+1), Label: label, Text: hostileText(r, 12), Sources: cited})
		first += size
	}
	if covered := coveredSources(in.Claims); covered < n {
		in.Sources = in.Sources[:covered]
	}
	for len(in.Claims) < 40 && r.IntN(5) != 0 {
		in.Claims = append(in.Claims, inferredClaim(r, len(in.Claims), len(in.Sources)))
	}
	return in, opened
}

func coveredSources(claims []domain.ClaimInput) int {
	covered := 0
	for _, c := range claims {
		covered += len(c.Sources)
	}
	return covered
}

func inferredClaim(r *rand.Rand, existing, sources int) domain.ClaimInput {
	claim := domain.ClaimInput{ID: fmt.Sprintf("c%d", existing+1), Label: "inferred", Text: hostileText(r, 12)}
	for _, i := range r.Perm(existing)[:min(existing, 1+r.IntN(5))] {
		claim.From = append(claim.From, fmt.Sprintf("c%d", i+1))
	}
	for _, i := range r.Perm(sources)[:min(sources, r.IntN(6))] {
		claim.Sources = append(claim.Sources, fmt.Sprintf("s%d", i+1))
	}
	return claim
}

var (
	claimShape  = regexp.MustCompile(`^- c[1-9][0-9]* \((observed: s[1-9][0-9]*(, s[1-9][0-9]*)*|single-source: s[1-9][0-9]*|inferred from c[1-9][0-9]*(, c[1-9][0-9]*)*(; sources s[1-9][0-9]*(, s[1-9][0-9]*)*)?)\): .+$`)
	sourceShape = regexp.MustCompile(`^- s[1-9][0-9]* \((opened|not opened)\): https://[A-Za-z0-9._~:/?@!$&'()*+,;=%-]+ .+$`)
)

func safeAfterQuote(rest string) bool {
	first := rest[0]
	switch {
	case first == '\\':
		return len(rest) > 1
	case first == ' ' || first == '\t':
		return false
	case strings.IndexByte("!\"#$%&'()*+,-./:;<=>?@[]^_`{|}~", first) >= 0:
		return false
	case '0' <= first && first <= '9':
		after := strings.TrimLeft(rest, "0123456789")
		return after == "" || (after[0] != '.' && after[0] != ')') || (len(after) > 1 && after[1] != ' ')
	}
	return true
}

func requireShape(t *testing.T, markdown string, claims, sources int) {
	t.Helper()
	require.NotContains(t, markdown, "\r")
	for _, r := range markdown {
		require.False(t, unicode.IsControl(r) && r != '\n', "control character %U", r)
		require.False(t, unicode.Is(unicode.Bidi_Control, r), "bidirectional character %U", r)
		require.False(t, r >= 0xE0000 && r <= 0xE007F || r >= 0x2060 && r <= 0x206F || r == 0xFEFF || r == 0xAD || r == 0x180E || r == 0x200B, "invisible character %U", r)
	}
	require.False(t, strings.HasSuffix(markdown, "\n"))
	for _, markup := range []string{"[[", "![", "](", "%%"} {
		require.NotContains(t, markdown, markup)
	}
	require.NotRegexp(t, `\$\S`, markdown)
	for i := range len(markdown) {
		if markdown[i] == '<' {
			require.True(t, i+1 == len(markdown) || markdown[i+1] == ' ' || markdown[i+1] == '\n', "a < that is not followed by a space or the end of its line at %d", i)
		}
	}
	lines := strings.Split(markdown, "\n")
	require.True(t, strings.HasPrefix(lines[0], "> ") && safeAfterQuote(lines[0][2:]), "unsafe notice %q", lines[0])
	at := 1
	expectLine := func(want string) {
		t.Helper()
		require.Less(t, at, len(lines))
		require.Equal(t, want, lines[at])
		at++
	}
	quoted := func() {
		t.Helper()
		start := at
		for at < len(lines) && lines[at] != "" {
			line := lines[at]
			require.True(t, line == ">" || strings.HasPrefix(line, "> ") && line[2:] != "" && safeAfterQuote(line[2:]), "unsafe quoted line %q", line)
			at++
		}
		require.Greater(t, at, start)
	}
	items := func(shape *regexp.Regexp, count int) {
		t.Helper()
		start := at
		for at < len(lines) && lines[at] != "" {
			require.Regexp(t, shape, lines[at])
			at++
		}
		require.Equal(t, count, at-start)
	}
	expectLine("")
	expectLine("## Question")
	expectLine("")
	quoted()
	expectLine("")
	expectLine("## Summary")
	expectLine("")
	quoted()
	expectLine("")
	expectLine("## Claims")
	expectLine("")
	items(claimShape, claims)
	expectLine("")
	expectLine("## Sources")
	expectLine("")
	items(sourceShape, sources)
	require.Equal(t, len(lines), at, "nothing follows the last source")
}

func recordLinks(t *testing.T, body string) []string {
	t.Helper()
	record, err := domain.ParseRecord(domain.RecordInput{
		ID: "personas/laurie/notes/20261127-120000-report", Type: "note", Title: "report", Status: "accepted", Author: "laurie",
		Created: "2026-11-27T12:00:00Z", Updated: "2026-11-27T12:00:00Z", Body: body,
	})
	require.NoError(t, err)
	require.Equal(t, body, record.Body())
	return record.Links()
}

func TestRecordLinks_ReadsAWikiLinkOutOfARawBodySoTheEmptyAnswersBelowMeanSomething(t *testing.T) {
	require.Equal(t, []string{"x"}, recordLinks(t, "a [[x]] b"))
	require.Equal(t, []string{"x"}, recordLinks(t, "- c1 (observed: s1): a [[x]] b"))
	require.Equal(t, []string{"x"}, recordLinks(t, "> [[x|label]]"))
}

func TestRenderResearch_EveryFieldIsInertWhateverTheModelWritesInIt(t *testing.T) {
	r := rand.New(rand.NewPCG(2026, 11))
	for i := range 400 {
		in, opened := randomReport(r)
		report, err := domain.ParseResearchReportFrom(in, domain.ResearchEvidence{Opened: addresses(t, opened...)})
		require.NoError(t, err, "case %d", i)
		markdown := domain.RenderResearch(hostileLines(r, 10)+" https://x.example/a me@x.example www.x.example mailto:a", hostileText(r, 10), report)

		requireShape(t, markdown, len(report.Claims()), len(report.Sources()))
		require.Empty(t, recordLinks(t, markdown), "case %d", i)
		require.NotContains(t, markdown, "://x.example")
		require.NotContains(t, markdown, "@x.example")
		require.NotContains(t, markdown, "www.x")
		require.NotContains(t, markdown, "mailto:a")
	}
}

func TestRenderResearch_ARenderThatIsParsedAndRenderedAgainIsTheSameBytesForGeneratedReports(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 99))
	for i := range 600 {
		in, opened := randomReport(r)
		report, err := domain.ParseResearchReportFrom(in, domain.ResearchEvidence{Opened: addresses(t, opened...)})
		require.NoError(t, err, "case %d: %+v", i, in)
		doc := domain.NewResearchDocument(hostileLines(r, 12), hostileText(r, 6), report)
		markdown := doc.Markdown()

		parsed, err := domain.ParseResearchMarkdown(markdown)

		require.NoError(t, err, "case %d\n%s", i, markdown)
		require.Equal(t, doc, parsed, "case %d", i)
		require.Equal(t, markdown, parsed.Markdown(), "case %d", i)
	}
}
