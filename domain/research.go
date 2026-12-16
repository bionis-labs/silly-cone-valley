package domain

import (
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	maxSummaryRunes     = 1200
	maxSummaryLines     = 8
	maxClaims           = 40
	maxResearchSources  = 40
	maxClaimRunes       = 500
	maxSourceTitleRunes = 200
	maxSourcesPerClaim  = 5
	maxClaimOrigins     = 5
	maxChecklistEntries = maxCriteria
	maxResearchEcho     = 40
	claimIDPrefix       = "c"
	sourceIDPrefix      = "s"
	checklistIDPrefix   = "a"
	linkLikeExplanation = "must not hold a web address (://, www., mailto: or an email address)"
	mathCommandReason   = "must not hold \\href, \\style, \\class or \\cssId"
	maxListedProblems   = 40
	notValidTextReason  = "is not valid text"
	notInertTextReason  = "is not text the engine writes"
	recordSourcePrefix  = "record:"
)

type ClaimLabel string

const (
	LabelObserved     ClaimLabel = "observed"
	LabelSingleSource ClaimLabel = "single-source"
	LabelInferred     ClaimLabel = "inferred"
)

func parseClaimLabel(s string) (ClaimLabel, error) {
	switch label := ClaimLabel(s); label {
	case LabelObserved, LabelSingleSource, LabelInferred:
		return label, nil
	}
	return "", invalid("label", "must be observed, single-source or inferred")
}

func (l ClaimLabel) String() string { return string(l) }

type ClaimID string

func parseClaimID(s string) (ClaimID, error) {
	if !numbered(s, claimIDPrefix, maxClaims) {
		return "", invalid("id", "must be c1 to c"+strconv.Itoa(maxClaims))
	}
	return ClaimID(s), nil
}

func (id ClaimID) String() string { return string(id) }

type SourceID string

func parseSourceID(s string) (SourceID, error) {
	if !numbered(s, sourceIDPrefix, maxResearchSources) {
		return "", invalid("id", "must be s1 to s"+strconv.Itoa(maxResearchSources))
	}
	return SourceID(s), nil
}

func (id SourceID) String() string { return string(id) }

func numbered(s, prefix string, most int) bool {
	digits, ok := strings.CutPrefix(s, prefix)
	if !ok || digits == "" || digits[0] == '0' || len(digits) > 2 {
		return false
	}
	n, err := strconv.Atoi(digits)
	return err == nil && n >= 1 && n <= most && strconv.Itoa(n) == digits
}

type ClaimInput struct {
	ID      string
	Label   string
	Text    string
	Sources []string
	From    []string
}

type SourceInput struct {
	ID    string
	URL   string
	Title string
}

type ResearchInput struct {
	Summary   string
	Claims    []ClaimInput
	Sources   []SourceInput
	Checklist []ChecklistEntry
}

type Claim struct {
	id      ClaimID
	label   ClaimLabel
	text    string
	sources []SourceID
	from    []ClaimID
}

func (c Claim) ID() ClaimID { return c.id }

func (c Claim) Label() ClaimLabel { return c.label }

func (c Claim) Text() string { return c.text }

func (c Claim) Sources() []SourceID { return slices.Clone(c.sources) }

func (c Claim) From() []ClaimID { return slices.Clone(c.from) }

type Source struct {
	id      SourceID
	address WebAddress
	record  RecordID
	title   string
	opened  bool
}

func (s Source) ID() SourceID { return s.id }

func (s Source) Address() WebAddress { return s.address }

func (s Source) Record() RecordID { return s.record }

func (s Source) Ref() string {
	if s.record != "" {
		return recordSourcePrefix + s.record.String()
	}
	return s.address.String()
}

func (s Source) Title() string { return s.title }

func (s Source) Opened() bool { return s.opened }

type ResearchReport struct {
	summary   string
	claims    []Claim
	sources   []Source
	checklist []ChecklistEntry
}

func (r ResearchReport) Summary() string { return r.summary }

func (r ResearchReport) Claims() []Claim { return slices.Clone(r.claims) }

func (r ResearchReport) Sources() []Source { return slices.Clone(r.sources) }

func (r ResearchReport) Checklist() []ChecklistEntry { return slices.Clone(r.checklist) }

type ResearchProblems []string

func capProblems(problems ResearchProblems) ResearchProblems {
	if len(problems) <= maxListedProblems {
		return problems
	}
	more := len(problems) - maxListedProblems
	return append(problems[:maxListedProblems:maxListedProblems], "and "+strconv.Itoa(more)+" more "+pluralProblem(more))
}

func pluralProblem(n int) string {
	if n == 1 {
		return "problem"
	}
	return "problems"
}

func (p ResearchProblems) Error() string {
	lines := make([]string, 0, len(p)+1)
	if len(p) > maxListedProblems {
		lines = append(lines, "the report has more than "+strconv.Itoa(maxListedProblems)+" problems, the first "+strconv.Itoa(maxListedProblems)+" are listed")
	} else {
		lines = append(lines, "the report has "+strconv.Itoa(len(p))+" "+pluralProblem(len(p)))
	}
	for _, problem := range p {
		lines = append(lines, "- "+problem)
	}
	return strings.Join(lines, "\n")
}

func (p ResearchProblems) Unwrap() error { return ErrInvalid }

type textMode int

const (
	modelText textMode = iota
	storedText
)

type ResearchEvidence struct {
	Opened []WebAddress
	Inputs []RecordID
	Read   []RecordID
}

func (e ResearchEvidence) Opens(source Source) bool {
	if source.record != "" {
		return slices.Contains(e.Read, source.record)
	}
	return slices.Contains(e.Opened, source.address)
}

type reportParser struct {
	mode          textMode
	opened        func(index int, source Source) bool
	nothingOpened bool
	inputs        []RecordID
	sources       map[SourceID]int
	found         []Source
	claims        map[ClaimID]bool
}

func ParseResearchReportFrom(in ResearchInput, evidence ResearchEvidence) (ResearchReport, error) {
	p := &reportParser{
		mode:          modelText,
		opened:        func(_ int, source Source) bool { return evidence.Opens(source) },
		nothingOpened: len(evidence.Opened) == 0 && len(evidence.Read) == 0,
		inputs:        evidence.Inputs,
	}
	return p.report(in)
}

func (p *reportParser) report(in ResearchInput) (ResearchReport, error) {
	var problems ResearchProblems
	var report ResearchReport
	report.summary, problems = p.summary(in.Summary, problems)
	sources, sourceProblems := p.parseSources(in.Sources)
	report.sources = sources
	claims, claimProblems := p.parseClaims(in.Claims)
	report.claims = claims
	problems = append(problems, claimProblems...)
	problems = append(problems, sourceProblems...)
	problems = append(problems, uncitedSources(report)...)
	report.checklist, problems = p.checklist(in.Checklist, problems)
	if len(problems) > 0 {
		return ResearchReport{}, capProblems(problems)
	}
	return report, nil
}

func problemLine(subject, field, reason string) string {
	if field == "" {
		return subject + ": " + reason
	}
	return subject + " " + field + ": " + reason
}

func echoed(s string) string { return strconv.QuoteToASCII(clip(s, maxResearchEcho)) }

func (p *reportParser) oneLine(subject, field, raw string, most int) (string, []string) {
	var problems []string
	flat := raw
	if p.mode == modelText {
		if !utf8.ValidString(raw) {
			return "", []string{problemLine(subject, field, notValidTextReason)}
		}
		flat = FlatLine(raw)
	} else if !isInert(raw) {
		return "", []string{problemLine(subject, field, notInertTextReason)}
	}
	stored := flat
	if p.mode == modelText {
		stored = inertField(flat)
	}
	if n := utf8.RuneCountInString(stored); n < 1 || n > most {
		problems = append(problems, problemLine(subject, field, "must be 1 to "+strconv.Itoa(most)+" characters on one line"))
	}
	if LooksLikeLink(flat) {
		problems = append(problems, problemLine(subject, field, linkLikeExplanation))
	}
	if hasMathCommand(flat) {
		problems = append(problems, problemLine(subject, field, mathCommandReason))
	}
	return stored, problems
}

func (p *reportParser) summary(raw string, problems ResearchProblems) (string, ResearchProblems) {
	var lines []string
	linkSource := raw
	if p.mode == modelText {
		if !utf8.ValidString(raw) {
			return "", append(problems, problemLine("summary", "", notValidTextReason))
		}
		linkSource = strings.TrimSpace(raw)
		lines = splitLines(linkSource)
	} else {
		lines = strings.Split(raw, "\n")
	}
	if len(lines) > maxSummaryLines {
		problems = append(problems, problemLine("summary", "", "has "+strconv.Itoa(len(lines))+" lines and at most "+strconv.Itoa(maxSummaryLines)+" are allowed"))
	}
	stored := make([]string, len(lines))
	for i, line := range lines {
		switch {
		case p.mode == modelText:
			stored[i] = inertField(line)
		case !isInert(line):
			return "", append(problems, problemLine("summary", "", notInertTextReason))
		default:
			stored[i] = line
		}
	}
	text := strings.Join(stored, "\n")
	switch n := utf8.RuneCountInString(text); {
	case strings.TrimSpace(text) == "" || n > maxSummaryRunes:
		problems = append(problems, problemLine("summary", "", "must be 1 to "+strconv.Itoa(maxSummaryRunes)+" characters"))
	case stored[0] == "" || stored[len(stored)-1] == "":
		problems = append(problems, problemLine("summary", "", "must have text on its first and last line"))
	}
	if LooksLikeLink(FlatLine(linkSource)) {
		problems = append(problems, problemLine("summary", "", linkLikeExplanation))
	}
	if hasMathCommand(FlatLine(linkSource)) {
		problems = append(problems, problemLine("summary", "", mathCommandReason))
	}
	return text, problems
}

func splitLines(s string) []string {
	return strings.Split(strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n"), "\n")
}

func claimSubject(index int, id string) string {
	if id == "" {
		return "claim " + strconv.Itoa(index+1)
	}
	return "claim " + echoed(id)
}

func sourceSubject(index int, id string) string {
	if id == "" {
		return "source " + strconv.Itoa(index+1)
	}
	return "source " + echoed(id)
}

func (p *reportParser) parseSources(in []SourceInput) ([]Source, []string) {
	var problems []string
	p.sources = map[SourceID]int{}
	switch n := len(in); {
	case n > maxResearchSources:
		problems = append(problems, problemLine("sources", "", "has "+strconv.Itoa(n)+" sources and at most "+strconv.Itoa(maxResearchSources)+" are allowed"))
	}
	sources := make([]Source, len(in))
	p.found = sources
	for i, raw := range in {
		subject := sourceSubject(i, raw.ID)
		source, found := p.parseSource(i, subject, raw)
		problems = append(problems, found...)
		sources[i] = source
	}
	return sources, problems
}

func (p *reportParser) parseSource(index int, subject string, raw SourceInput) (Source, []string) {
	var problems []string
	id, err := parseSourceID(raw.ID)
	switch _, taken := p.sources[id]; {
	case err != nil:
		problems = append(problems, problemLine(subject, "id", reasonOf(err)+", got "+echoed(raw.ID)))
	case taken:
		problems = append(problems, problemLine(subject, "id", "is used by an earlier source"))
	default:
		p.sources[id] = index
	}
	source := Source{id: id}
	var refProblem string
	if name, isRecord := strings.CutPrefix(raw.URL, recordSourcePrefix); isRecord {
		source.record, refProblem = p.parseRecordSource(name)
	} else {
		var err error
		if source.address, err = ParseWebAddress(raw.URL); err != nil {
			refProblem = reasonOf(err)
		}
	}
	if refProblem != "" {
		problems = append(problems, problemLine(subject, "url", refProblem))
	}
	var titleProblems []string
	source.title, titleProblems = p.oneLine(subject, "title", raw.Title, maxSourceTitleRunes)
	problems = append(problems, titleProblems...)
	source.opened = p.opened(index, source)
	return source, problems
}

func (p *reportParser) parseRecordSource(name string) (RecordID, string) {
	id, err := ParseRecordID(name)
	switch {
	case err != nil:
		return "", reasonOf(err)
	case id.Type() != RecordResearch:
		return "", "must name a research record"
	case p.mode == modelText && !slices.Contains(p.inputs, id):
		return "", "names " + echoed(name) + ", which is not an input record of this task" + inputsHint(p.inputs)
	}
	return id, ""
}

func inputsHint(inputs []RecordID) string {
	if len(inputs) == 0 {
		return " (this task has none)"
	}
	names := make([]string, len(inputs))
	for i, id := range inputs {
		names[i] = id.String()
	}
	return " (its inputs are " + strings.Join(names, ", ") + ")"
}

func uncitedSources(report ResearchReport) []string {
	cited := map[SourceID]bool{}
	for _, c := range report.claims {
		for _, id := range c.sources {
			cited[id] = true
		}
	}
	var problems []string
	for i, s := range report.sources {
		if s.id != "" && !cited[s.id] {
			problems = append(problems, problemLine(sourceSubject(i, s.id.String()), "", "is not cited by any claim"))
		}
	}
	return problems
}

func (p *reportParser) checklist(in []ChecklistEntry, problems ResearchProblems) ([]ChecklistEntry, ResearchProblems) {
	if n := len(in); n > maxChecklistEntries {
		problems = append(problems, problemLine("checklist", "", "has "+strconv.Itoa(n)+" entries and at most "+strconv.Itoa(maxChecklistEntries)+" are allowed"))
	}
	seen := map[string]bool{}
	parsed := make([]ChecklistEntry, 0, len(in))
	for i, e := range in {
		subject := "checklist entry " + strconv.Itoa(i+1)
		if numbered(e.Criterion, checklistIDPrefix, maxChecklistEntries) {
			subject = "checklist entry " + echoed(e.Criterion)
		} else {
			problems = append(problems, problemLine(subject, "criterion", "must be a1 to a"+strconv.Itoa(maxChecklistEntries)+", got "+echoed(e.Criterion)))
		}
		if seen[e.Criterion] {
			problems = append(problems, problemLine(subject, "criterion", "is listed twice"))
		}
		seen[e.Criterion] = true
		evidence := strings.TrimSpace(e.Evidence)
		if n := utf8.RuneCountInString(evidence); n < 1 || n > maxEvidenceRunes || !utf8.ValidString(evidence) {
			problems = append(problems, problemLine(subject, "evidence", "must be 1 to "+strconv.Itoa(maxEvidenceRunes)+" characters"))
		}
		parsed = append(parsed, ChecklistEntry{Criterion: e.Criterion, Met: e.Met, Evidence: evidence})
	}
	if len(in) == 0 {
		parsed = nil
	}
	return parsed, problems
}
