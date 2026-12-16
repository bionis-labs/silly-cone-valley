package domain

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

type markdownReader struct {
	lines []string
	at    int
}

func (r *markdownReader) expect(want string) error {
	if r.at >= len(r.lines) {
		return errors.New("it ends before line " + strconv.Itoa(r.at+1) + ", which should be " + echoLine(want))
	}
	if got := r.lines[r.at]; got != want {
		return errors.New("line " + strconv.Itoa(r.at+1) + " should be " + echoLine(want) + ", got " + echoLine(got))
	}
	r.at++
	return nil
}

func (r *markdownReader) expectAll(wants ...string) error {
	for _, want := range wants {
		if err := r.expect(want); err != nil {
			return err
		}
	}
	return nil
}

func (r *markdownReader) block() []string {
	start := r.at
	for r.at < len(r.lines) && r.lines[r.at] != "" {
		r.at++
	}
	return r.lines[start:r.at]
}

func (r *markdownReader) quoted() ([]string, error) {
	first := r.at
	lines := slices.Clone(r.block())
	for i, line := range lines {
		switch {
		case line == ">":
			lines[i] = ""
		case strings.HasPrefix(line, "> "):
			lines[i] = unescapeLineStart(line[2:])
		default:
			return nil, errors.New("line " + strconv.Itoa(first+i+1) + " should be a quoted line, got " + echoLine(line))
		}
	}
	if len(lines) == 0 {
		return nil, errors.New("line " + strconv.Itoa(first+1) + " should be a quoted line")
	}
	return lines, nil
}

func (r *markdownReader) document() (ResearchDocument, error) {
	first, err := r.notice()
	if err != nil {
		return ResearchDocument{}, err
	}
	var doc ResearchDocument
	doc.author = first
	if err = r.expectAll("", "## Question", ""); err != nil {
		return ResearchDocument{}, err
	}
	if doc.question, err = r.quoted(); err != nil {
		return ResearchDocument{}, err
	}
	if err = r.expectAll("", "## Summary", ""); err != nil {
		return ResearchDocument{}, err
	}
	summary, err := r.quoted()
	if err != nil {
		return ResearchDocument{}, err
	}
	if err = r.expectAll("", "## Claims", ""); err != nil {
		return ResearchDocument{}, err
	}
	claimsAt := r.at
	claims := r.block()
	if err = r.expectAll("", "## Sources", ""); err != nil {
		return ResearchDocument{}, err
	}
	sourcesAt := r.at
	sources := r.block()
	if r.at != len(r.lines) {
		return ResearchDocument{}, errors.New("line " + strconv.Itoa(r.at+1) + " should not be there, the report ends with its last source")
	}
	if err = checkStoredQuestion(doc.author, doc.question); err != nil {
		return ResearchDocument{}, err
	}
	doc.report, err = reportFromLines(summary, claims, claimsAt, sources, sourcesAt)
	return doc, err
}

func (r *markdownReader) notice() (string, error) {
	line := r.lines[0]
	author, ok := strings.CutPrefix(line, "> ")
	if ok {
		author, ok = cutNotice(author)
	}
	if !ok {
		return "", errors.New("line 1 should be the notice the engine writes, got " + echoLine(line))
	}
	r.at = 1
	return unescapeLineStart(author), nil
}

func cutNotice(line string) (string, bool) {
	for _, notice := range []string{noticeOpened, noticeRecordsOpened, noticeNothingOpened} {
		if author, found := strings.CutSuffix(line, notice); found {
			return author, true
		}
	}
	return "", false
}

func checkStoredQuestion(author string, question []string) error {
	if !storedLine(author) || author == "" || utf8.RuneCountInString(author) > maxAuthorRunes {
		return errors.New("line 1 names an author the engine does not write, got " + echoLine(author))
	}
	runes := 0
	for _, line := range question {
		runes += utf8.RuneCountInString(line)
		if !storedLine(line) {
			return errors.New("the question holds text the engine does not write, got " + echoLine(line))
		}
	}
	if runes > maxQuestionRunes {
		return errors.New("the question is longer than " + strconv.Itoa(maxQuestionRunes) + " characters")
	}
	return nil
}

func storedLine(line string) bool { return isInert(line) && !LooksLikeLink(line) }

func reportFromLines(summary, claimLines []string, claimsAt int, sourceLines []string, sourcesAt int) (ResearchReport, error) {
	in := ResearchInput{Summary: strings.Join(summary, "\n")}
	for i, line := range claimLines {
		claim, err := claimFromLine(line)
		if err != nil {
			return ResearchReport{}, errors.New("line " + strconv.Itoa(claimsAt+i+1) + ": " + err.Error())
		}
		in.Claims = append(in.Claims, claim)
	}
	var flags []bool
	for i, line := range sourceLines {
		source, opened, err := sourceFromLine(line)
		if err != nil {
			return ResearchReport{}, errors.New("line " + strconv.Itoa(sourcesAt+i+1) + ": " + err.Error())
		}
		in.Sources = append(in.Sources, source)
		flags = append(flags, opened)
	}
	p := &reportParser{
		mode:          storedText,
		opened:        func(index int, _ Source) bool { return flags[index] },
		nothingOpened: !slices.Contains(flags, true),
	}
	report, err := p.report(in)
	if problems, ok := errors.AsType[ResearchProblems](err); ok {
		return ResearchReport{}, errors.New(strings.Join(problems, "; "))
	}
	return report, err
}

func claimFromLine(line string) (ClaimInput, error) {
	m := claimLine.FindStringSubmatch(line)
	if m == nil {
		return ClaimInput{}, errors.New("should be a claim line, got " + echoLine(line))
	}
	claim := ClaimInput{ID: m[1], Label: m[2], Text: m[4]}
	var ok bool
	if claim.Label == LabelInferred.String() {
		claim.From, claim.Sources, ok = inferredHead(m[3])
	} else {
		claim.Sources, ok = citedHead(m[3])
	}
	if !ok {
		return ClaimInput{}, errors.New("should have the sources or origins the engine writes, got " + echoLine(line))
	}
	return claim, nil
}

func citedHead(rest string) ([]string, bool) {
	list, ok := strings.CutPrefix(rest, ": ")
	if !ok || list == "" {
		return nil, false
	}
	return strings.Split(list, ", "), true
}

func inferredHead(rest string) (from, sources []string, ok bool) {
	body, ok := strings.CutPrefix(rest, " from ")
	if !ok {
		return nil, nil, false
	}
	origins, cited, hasSources := strings.Cut(body, "; sources ")
	if origins == "" || hasSources && cited == "" {
		return nil, nil, false
	}
	from = strings.Split(origins, ", ")
	if hasSources {
		sources = strings.Split(cited, ", ")
	}
	return from, sources, true
}

func ResearchSourcesOf(body string) []Source {
	if len(body) > MaxResearchMarkdownBytes || !utf8.ValidString(body) {
		return nil
	}
	lines := strings.Split(body, "\n")
	heading := len(lines) - 1
	for heading >= 0 && lines[heading] != "## Sources" {
		heading--
	}
	if heading < 0 || heading+1 >= len(lines) || lines[heading+1] != "" {
		return nil
	}
	r := &markdownReader{lines: lines, at: heading + 2}
	block := r.block()
	if r.at != len(lines) || len(block) == 0 {
		return nil
	}
	in := make([]SourceInput, len(block))
	flags := make([]bool, len(block))
	for i, line := range block {
		var err error
		if in[i], flags[i], err = sourceFromLine(line); err != nil {
			return nil
		}
	}
	p := &reportParser{mode: storedText, opened: func(index int, _ Source) bool { return flags[index] }}
	sources, problems := p.parseSources(in)
	if len(problems) > 0 {
		return nil
	}
	for i, source := range sources {
		if sourceMarkdown(source) != block[i] {
			return nil
		}
	}
	return sources
}

func sourceFromLine(line string) (SourceInput, bool, error) {
	m := sourceLine.FindStringSubmatch(line)
	if m == nil {
		return SourceInput{}, false, errors.New("should be a source line, got " + echoLine(line))
	}
	return SourceInput{ID: m[1], URL: m[3], Title: m[4]}, m[2] == "opened", nil
}
