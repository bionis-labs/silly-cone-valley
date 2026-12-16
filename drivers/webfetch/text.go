package webfetch

import (
	"html"
	"mime"
	"slices"
	"strings"
	"unicode"
)

type contentKind int

const (
	plainText contentKind = iota
	htmlText
)

var (
	droppedElements = []string{"script", "style", "noscript", "template", "textarea"}
	blockElements   = map[string]bool{
		"address": true, "article": true, "aside": true, "blockquote": true, "br": true, "dd": true, "div": true, "dl": true, "dt": true,
		"figcaption": true, "figure": true, "footer": true, "form": true, "h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true,
		"header": true, "hr": true, "li": true, "main": true, "nav": true, "ol": true, "p": true, "pre": true, "section": true, "table": true,
		"title": true, "tr": true, "ul": true,
	}
)

func kindOf(contentType string) (contentKind, bool) {
	media, _, err := mime.ParseMediaType(contentType)
	switch {
	case err != nil:
		return 0, false
	case media == "text/html" || media == "application/xhtml+xml":
		return htmlText, true
	case strings.HasPrefix(media, "text/"), media == "application/json", media == "application/xml", strings.HasSuffix(media, "+json"), strings.HasSuffix(media, "+xml"):
		return plainText, true
	}
	return 0, false
}

func textOf(kind contentKind, body []byte) string {
	text := strings.ToValidUTF8(string(body), "\uFFFD")
	if kind == htmlText {
		return tidyLines(inert(html.UnescapeString(stripTags(text))))
	}
	return inert(text)
}

func stripTags(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		lt := strings.IndexByte(s[i:], '<')
		if lt < 0 {
			writeText(&b, s[i:])
			break
		}
		writeText(&b, s[i:i+lt])
		i += lt
		switch {
		case strings.HasPrefix(s[i:], "<!--"):
			end := commentEnd(s, i+len("<!--"))
			if end < 0 {
				return b.String()
			}
			i = end
		case startsTag(s, i):
			name, closing, end := tagAt(s, i)
			if end < 0 {
				return b.String()
			}
			i = end
			if !closing && slices.Contains(droppedElements, name) {
				i = pastClosingTag(s, i, name)
			}
			if blockElements[name] {
				b.WriteByte('\n')
			}
		default:
			b.WriteByte('<')
			i++
		}
	}
	return b.String()
}

func writeText(b *strings.Builder, text string) {
	b.WriteString(strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		return r
	}, text))
}

func startsTag(s string, i int) bool {
	if i+1 >= len(s) {
		return false
	}
	c := s[i+1]
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || c == '/' || c == '!' || c == '?'
}

func tagAt(s string, i int) (name string, closing bool, end int) {
	j := i + 1
	if s[j] == '/' {
		closing = true
		j++
	}
	start := j
	for j < len(s) && isNameByte(s[j]) {
		j++
	}
	name = strings.ToLower(s[start:j])
	var quote byte
	afterEquals := false
	for ; j < len(s); j++ {
		switch c := s[j]; {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case afterEquals && (c == '"' || c == '\''):
			quote, afterEquals = c, false
		case c == '>':
			return name, closing, j + 1
		case c == '=':
			afterEquals = true
		case c != ' ' && c != '\t' && c != '\n' && c != '\r' && c != '\f':
			afterEquals = false
		}
	}
	return name, closing, -1
}

func commentEnd(s string, from int) int {
	rest := s[from:]
	switch {
	case strings.HasPrefix(rest, ">"):
		return from + len(">")
	case strings.HasPrefix(rest, "->"):
		return from + len("->")
	}
	for at := from; ; {
		dashes := strings.Index(s[at:], "--")
		if dashes < 0 {
			return -1
		}
		at += dashes
		switch {
		case strings.HasPrefix(s[at:], "-->"):
			return at + len("-->")
		case strings.HasPrefix(s[at:], "--!>"):
			return at + len("--!>")
		}
		at++
	}
}

func isNameByte(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9'
}

func pastClosingTag(s string, from int, name string) int {
	for i := from; ; {
		at := strings.Index(s[i:], "</")
		if at < 0 {
			return len(s)
		}
		at += i
		if end := at + len("</") + len(name); end <= len(s) && strings.EqualFold(s[at+len("</"):end], name) {
			if _, _, past := tagAt(s, at); past >= 0 {
				return past
			}
			return len(s)
		}
		i = at + len("</")
	}
}

func tidyLines(text string) string {
	var kept []string
	for line := range strings.SplitSeq(text, "\n") {
		if line = strings.Join(strings.Fields(line), " "); line != "" {
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, "\n")
}

func inert(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\t':
			return r
		case r == '\r':
			return '\n'
		case unicode.IsControl(r):
			return ' '
		case unicode.Is(unicode.Cf, r) || isTagCharacter(r):
			return -1
		}
		return r
	}, text)
}

func isTagCharacter(r rune) bool { return r >= 0xE0000 && r <= 0xE007F }
