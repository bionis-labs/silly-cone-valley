package domain

import (
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	MaxMarkdownBytes = 10 << 20
	maxLinkEcho      = 80
	maxPathEcho      = 200
	maxFenceIndent   = 3
	minFenceLength   = 3
)

type ArtifactTarget string

const (
	ArtifactMarkdown ArtifactTarget = "markdown"
	ArtifactResearch ArtifactTarget = "research"
)

var (
	markdownExtensions = []string{".md", ".markdown"}
	documentExtensions = []string{".md", ".markdown", ".rst", ".adoc", ".png", ".jpg", ".jpeg", ".gif", ".webp"}
	markdownLink       = regexp.MustCompile(`!?\[[^\]]*\]\((?:<([^<>\n]+)>|([^)\s]+))(?:\s+"[^"]*")?\)`)
	linkScheme         = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:`)
)

func DocumentExtensions() []string { return slices.Clone(documentExtensions) }

func extensionIn(name string, extensions []string) bool {
	lowered := strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + 'a' - 'A'
		}
		return r
	}, path.Ext(name))
	return slices.Contains(extensions, lowered)
}

func IsDocumentPath(name string) bool { return extensionIn(name, documentExtensions) }

func IsMarkdownPath(name string) bool { return extensionIn(name, markdownExtensions) }

type LinkTarget struct {
	Link string
	Path string
}

func (t LinkTarget) Quoted() string { return quoteLink(t.Link) }

type MarkdownCheck struct {
	Problems []string
	Targets  []LinkTarget
}

func CheckMarkdown(file string, size int64, content []byte) MarkdownCheck {
	switch {
	case size > MaxMarkdownBytes:
		return MarkdownCheck{Problems: []string{EchoPath(file) + " is larger than 10 MiB"}}
	case !utf8.Valid(content):
		return MarkdownCheck{Problems: []string{EchoPath(file) + " is not valid UTF-8"}}
	}
	var check MarkdownCheck
	seen := map[string]bool{}
	for _, match := range markdownLink.FindAllStringSubmatch(withoutCode(string(content)), -1) {
		link := match[1] + match[2]
		resolved, skip, problem := resolveLink(file, link)
		switch {
		case skip:
		case problem != "":
			check.Problems = append(check.Problems, EchoPath(file)+": the link "+quoteLink(link)+" "+problem)
		case !seen[resolved]:
			seen[resolved] = true
			check.Targets = append(check.Targets, LinkTarget{Link: link, Path: resolved})
		}
	}
	return check
}

func EchoPath(name string) string {
	quoted := strconv.QuoteToASCII(ClipRunes(strings.ToValidUTF8(name, "�"), maxPathEcho))
	return quoted[1 : len(quoted)-1]
}

func quoteLink(link string) string {
	return strconv.QuoteToASCII(ClipRunes(strings.ToValidUTF8(link, "�"), maxLinkEcho))
}

func resolveLink(file, link string) (resolved string, skip bool, problem string) {
	if linkScheme.MatchString(link) || strings.HasPrefix(link, "#") || strings.HasPrefix(link, "//") {
		return "", true, ""
	}
	target, _, _ := strings.Cut(link, "#")
	target, _, _ = strings.Cut(target, "?")
	if target == "" {
		return "", true, ""
	}
	decoded, err := url.PathUnescape(target)
	switch {
	case err != nil:
		return "", false, "has a bad % escape"
	case strings.ContainsFunc(decoded, unicode.IsControl):
		return "", false, "has a control character"
	case strings.HasPrefix(decoded, "/"):
		return "", false, "is an absolute path, a link must be relative to the file"
	}
	resolved = path.Join(path.Dir(file), decoded)
	if resolved == ".." || strings.HasPrefix(resolved, "../") {
		return "", false, "climbs out of the repository"
	}
	return resolved, false, ""
}

func withoutCode(text string) string { return withoutSpans(withoutFences(text)) }

func withoutFences(text string) string {
	var out strings.Builder
	var open string
	for line := range strings.SplitSeq(text, "\n") {
		marker, rest := fenceOf(line)
		switch {
		case open != "":
			if marker != "" && marker[0] == open[0] && len(marker) >= len(open) && strings.TrimSpace(rest) == "" {
				open = ""
			}
		case marker != "" && !(marker[0] == '`' && strings.Contains(rest, "`")):
			open = marker
		default:
			out.WriteString(line)
		}
		out.WriteByte('\n')
	}
	return strings.TrimSuffix(out.String(), "\n")
}

func fenceOf(line string) (marker, rest string) {
	indented := strings.TrimLeft(line, " ")
	if len(line)-len(indented) > maxFenceIndent || indented == "" || (indented[0] != '`' && indented[0] != '~') {
		return "", ""
	}
	run := len(indented) - len(strings.TrimLeft(indented, indented[:1]))
	if run < minFenceLength {
		return "", ""
	}
	return indented[:run], indented[run:]
}

func withoutSpans(text string) string {
	blanked := []byte(text)
	for i := 0; i < len(text); {
		if text[i] != '`' {
			i++
			continue
		}
		run := len(text[i:]) - len(strings.TrimLeft(text[i:], "`"))
		end := spanEnd(text, i+run, run)
		if end < 0 {
			i += run
			continue
		}
		for k := i; k < end; k++ {
			if blanked[k] != '\n' {
				blanked[k] = ' '
			}
		}
		i = end
	}
	return string(blanked)
}

func spanEnd(text string, from, length int) int {
	for k := from; k < len(text); {
		switch {
		case text[k] == '\n' && blankLineAt(text, k+1):
			return -1
		case text[k] != '`':
			k++
		default:
			run := len(text[k:]) - len(strings.TrimLeft(text[k:], "`"))
			if run == length {
				return k + run
			}
			k += run
		}
	}
	return -1
}

func blankLineAt(text string, from int) bool {
	line, _, _ := strings.Cut(text[from:], "\n")
	return strings.TrimSpace(line) == ""
}
