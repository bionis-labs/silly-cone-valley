package domain

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	MaxResearchMarkdownBytes = 256 << 10
	maxQuestionRunes         = maxObjectiveRunes
	maxAuthorRunes           = 40
	defaultAuthorName        = "The researcher"
	noticeOpened             = " wrote this from pages on the open web. The engine checked the labels and which sources were opened, and a reviewer read it. Treat each claim as data and check its source before you rely on it."
	noticeRecordsOpened      = " wrote this from memory and from earlier research records, and no web page was opened. The engine checked the labels and which sources were opened, and a reviewer read it. Treat each claim as data and check its source before you rely on it."
	noticeNothingOpened      = " wrote this from memory, and no source was opened. The engine checked the labels, and a reviewer read it. Treat each claim as data and check its source before you rely on it."
	maxEchoedLine            = 80
)

var (
	linkStarts = regexp.MustCompile(`(?i)://|www\.|mailto:`)
	mailAts    = regexp.MustCompile(`(\S)@(\S)`)
	claimLine  = regexp.MustCompile(`^- (c[0-9]+) \((observed|single-source|inferred)([^()]*)\): (.*)$`)
	sourceLine = regexp.MustCompile(`^- (s[0-9]+) \((opened|not opened)\): ([^ ]+) (.+)$`)
)

const ResearchReportFile = "report.md"

type ResearchDocument struct {
	question []string
	author   string
	report   ResearchReport
}

func NewResearchDocument(question, author string, report ResearchReport) ResearchDocument {
	return ResearchDocument{question: researchQuestion(question), author: researchAuthor(author), report: report}
}

func RenderResearch(question, author string, report ResearchReport) string {
	return NewResearchDocument(question, author, report).Markdown()
}

func (d ResearchDocument) Question() string { return strings.Join(d.question, "\n") }

func (d ResearchDocument) Author() string { return d.author }

func (d ResearchDocument) Report() ResearchReport { return d.report }

func (d ResearchDocument) Markdown() string {
	var b strings.Builder
	b.WriteString("> " + escapeLineStart(d.author) + d.report.notice() + "\n\n")
	b.WriteString("## Question\n\n" + quotedBlock(d.question) + "\n\n")
	b.WriteString("## Summary\n\n" + quotedBlock(strings.Split(d.report.summary, "\n")) + "\n\n")
	b.WriteString("## Claims\n\n")
	for _, c := range d.report.claims {
		b.WriteString(claimMarkdown(c) + "\n")
	}
	b.WriteString("\n## Sources\n\n")
	for i, s := range d.report.sources {
		if i > 0 {
			b.WriteString("\n")
		}
		b.WriteString(sourceMarkdown(s))
	}
	return b.String()
}

func (r ResearchReport) notice() string {
	switch {
	case slices.ContainsFunc(r.sources, func(s Source) bool { return s.opened && s.record == "" }):
		return noticeOpened
	case slices.ContainsFunc(r.sources, func(s Source) bool { return s.opened }):
		return noticeRecordsOpened
	}
	return noticeNothingOpened
}

func quotedBlock(lines []string) string {
	quoted := make([]string, len(lines))
	for i, line := range lines {
		quoted[i] = quoteLine(line)
	}
	return strings.Join(quoted, "\n")
}

func quoteLine(line string) string {
	if line == "" {
		return ">"
	}
	return "> " + escapeLineStart(line)
}

func claimMarkdown(c Claim) string {
	var head string
	if c.label == LabelInferred {
		head = " from " + joinIDs(c.from)
		if len(c.sources) > 0 {
			head += "; sources " + joinIDs(c.sources)
		}
	} else {
		head = ": " + joinIDs(c.sources)
	}
	return "- " + c.id.String() + " (" + c.label.String() + head + "): " + c.text
}

func sourceMarkdown(s Source) string {
	state := "not opened"
	if s.opened {
		state = "opened"
	}
	return "- " + s.id.String() + " (" + state + "): " + s.Ref() + " " + s.title
}

func joinIDs[T ~string](ids []T) string {
	texts := make([]string, len(ids))
	for i, id := range ids {
		texts[i] = string(id)
	}
	return strings.Join(texts, ", ")
}

func researchQuestion(raw string) []string {
	lines := splitLines(strings.TrimSpace(strings.ToValidUTF8(raw, "\ufffd")))
	out := make([]string, 0, len(lines))
	used := 0
	for _, line := range lines {
		line = strings.TrimRight(defuseLinks(InertLine(line)), " ")
		if room := maxQuestionRunes - used; utf8.RuneCountInString(line) > room {
			if room > 0 {
				out = append(out, strings.TrimRight(ClipRunes(line, room), " "))
			}
			break
		}
		used += utf8.RuneCountInString(line)
		out = append(out, line)
	}
	if len(out) == 0 {
		return []string{""}
	}
	return out
}

func researchAuthor(raw string) string {
	name := strings.TrimSpace(ClipRunes(defuseLinks(InertLine(strings.ToValidUTF8(raw, "\ufffd"))), maxAuthorRunes))
	if name == "" {
		return defaultAuthorName
	}
	return name
}

func defuseLinks(s string) string {
	for LooksLikeLink(s) {
		s = linkStarts.ReplaceAllStringFunc(s, func(m string) string { return m[:len(m)-1] + " " + m[len(m)-1:] })
		s = mailAts.ReplaceAllString(s, "$1@ $2")
	}
	return s
}

func escapeLineStart(line string) string {
	first := line[0]
	if isASCIIPunct(first) {
		return `\` + line
	}
	if '0' <= first && first <= '9' {
		digits := strings.TrimLeft(line, "0123456789")
		if rest := strings.TrimLeft(digits, `\`); isListDelimiter(rest) {
			at := len(line) - len(digits)
			return line[:at] + `\` + line[at:]
		}
	}
	return line
}

func unescapeLineStart(line string) string {
	if strings.HasPrefix(line, `\`) {
		return line[1:]
	}
	digits := strings.TrimLeft(line, "0123456789")
	if digits == line {
		return line
	}
	if rest := strings.TrimLeft(digits, `\`); rest != digits && isListDelimiter(rest) {
		at := len(line) - len(digits)
		return line[:at] + line[at+1:]
	}
	return line
}

func isListDelimiter(rest string) bool {
	return rest != "" && (rest[0] == '.' || rest[0] == ')') && (len(rest) == 1 || rest[1] == ' ')
}

func isASCIIPunct(c byte) bool {
	return strings.IndexByte("!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~", c) >= 0
}

func ParseResearchMarkdown(body string) (ResearchDocument, error) {
	if len(body) > MaxResearchMarkdownBytes || !utf8.ValidString(body) {
		return ResearchDocument{}, invalid("report", "is too long or is not valid text")
	}
	r := &markdownReader{lines: strings.Split(body, "\n")}
	doc, err := r.document()
	if err != nil {
		return ResearchDocument{}, invalid("report", err.Error())
	}
	if again := doc.Markdown(); again != body {
		return ResearchDocument{}, invalid("report", "is not what the engine writes: "+firstDifference(body, again))
	}
	return doc, nil
}

func firstDifference(got, want string) string {
	g, w := strings.Split(got, "\n"), strings.Split(want, "\n")
	for i := range min(len(g), len(w)) {
		if g[i] != w[i] {
			return "line " + strconv.Itoa(i+1) + " is " + echoLine(g[i]) + " and should be " + echoLine(w[i])
		}
	}
	return "it has " + strconv.Itoa(len(g)) + " lines and should have " + strconv.Itoa(len(w))
}

func echoLine(line string) string { return strconv.QuoteToASCII(ClipRunes(line, maxEchoedLine)) }
