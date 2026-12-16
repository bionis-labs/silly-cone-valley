package domain

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	markupBreaks = strings.NewReplacer("[[", "[ [", "![", "! [", "](", "] (", "%%", "% %")
	linkLike     = regexp.MustCompile(`(?i)://|www\.|mailto:|\S@\S+\.\S`)
	mathOpens    = regexp.MustCompile(`\$(\S)`)
	mathCommands = regexp.MustCompile(`(?i)\\(?:href|style|class|cssid)\b`)
)

func FlatLine(s string) string {
	spaced := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || isBidiControl(r) || isInvisibleFormat(r) {
			return ' '
		}
		return r
	}, s)
	return OneLine(spaced)
}

func isInvisibleFormat(r rune) bool {
	switch {
	case r >= 0xE0000 && r <= 0xE007F, r >= 0x2060 && r <= 0x206F:
		return true
	}
	switch r {
	case 0xFEFF, 0x00AD, 0x180E, 0x200B:
		return true
	}
	return unicode.Is(unicode.Variation_Selector, r) || unicode.Is(unicode.Other_Default_Ignorable_Code_Point, r)
}

func InertLine(s string) string {
	s = FlatLine(s)
	for {
		next := mathOpens.ReplaceAllString(markupBreaks.Replace(s), "$$ ${1}")
		if next == s {
			return strings.ReplaceAll(s, "<", "< ")
		}
		s = next
	}
}

func LooksLikeLink(s string) bool { return linkLike.MatchString(s) }

func hasMathCommand(s string) bool { return mathCommands.MatchString(s) }

func isInert(s string) bool {
	if !utf8.ValidString(s) || strings.HasPrefix(s, " ") || strings.HasSuffix(s, " ") || markupBreaks.Replace(s) != s ||
		mathOpens.MatchString(s) || strings.Contains(strings.ReplaceAll(s, "<  ", "< "), "  ") {
		return false
	}
	for i, r := range s {
		switch {
		case r == ' ':
		case unicode.IsControl(r) || isBidiControl(r) || isInvisibleFormat(r) || unicode.IsSpace(r):
			return false
		case r == '<' && i+1 < len(s) && s[i+1] != ' ':
			return false
		}
	}
	return true
}

func inertField(raw string) string { return strings.TrimRight(InertLine(raw), " ") }
