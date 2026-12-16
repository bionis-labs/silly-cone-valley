package domain

import (
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	maxCategoryRunes  = 24
	maxFindings       = 30
	maxCitations      = 40
	maxQuoteRunes     = 300
	maxPathRunes      = 500
	maxFindingRunes   = 1000
	maxReasoningRunes = 3000
	reviewGateName    = "review"
)

func validCategoryName(name string) bool {
	return name != "" && utf8.RuneCountInString(name) <= maxCategoryRunes && !strings.ContainsFunc(name, func(r rune) bool { return r < 'a' || r > 'z' })
}

type ReviewVerdict string

const (
	ReviewApproved         ReviewVerdict = "approved"
	ReviewChangesRequested ReviewVerdict = "changes_requested"
)

type CategoryResult string

const (
	CategoryPass CategoryResult = "pass"
	CategoryFail CategoryResult = "fail"
)

type Severity string

const (
	SeverityBlocker Severity = "blocker"
	SeverityMajor   Severity = "major"
	SeverityMinor   Severity = "minor"
)

type CitationInput struct {
	Path  string
	Line  int
	Quote string
}

type CategoryInput struct {
	Category string
	Result   string
	Evidence []CitationInput
}

type FindingInput struct {
	Severity string
	Category string
	Path     string
	Line     int
	Text     string
	Fix      string
}

type VerdictInput struct {
	Verdict    string
	Reasoning  string
	Categories []CategoryInput
	Findings   []FindingInput
}

type Citation struct {
	Path  string
	Line  int
	Quote string
}

type CategoryReview struct {
	Category string
	Result   CategoryResult
	Evidence []Citation
}

type Finding struct {
	Severity Severity
	Category string
	Path     string
	Line     int
	Text     string
	Fix      string
}

type Review struct {
	verdict   ReviewVerdict
	results   []CategoryReview
	findings  []Finding
	dropped   int
	reasoning string
	reviewer  PersonaID
}

func ParseVerdict(in VerdictInput, categories []string) (Review, error) {
	verdict := ReviewVerdict(in.Verdict)
	if verdict != ReviewApproved && verdict != ReviewChangesRequested {
		return Review{}, invalid("verdict", "must be approved or changes_requested")
	}
	if len(in.Findings) > maxFindings {
		return Review{}, invalid("findings", "has more than 30 entries")
	}
	results, err := parseCategoryResults(in.Categories, categories)
	if err != nil {
		return Review{}, err
	}
	reasoning := strings.TrimSpace(in.Reasoning)
	if utf8.RuneCountInString(reasoning) > maxReasoningRunes || strings.ContainsRune(reasoning, 0) {
		return Review{}, invalid("reasoning", "must be at most 3000 characters")
	}
	r := Review{verdict: verdict, results: results, reasoning: reasoning}
	if verdict == ReviewApproved {
		for _, name := range categories {
			i := slices.IndexFunc(results, func(c CategoryReview) bool { return c.Category == name })
			switch {
			case i < 0:
				return Review{}, invalid("categories", "an approval needs a result for "+name)
			case len(results[i].Evidence) == 0:
				return Review{}, invalid("categories", "an approval needs evidence for "+name)
			case results[i].Result != CategoryPass:
				return Review{}, invalid("categories", "an approval cannot have a failing result for "+name)
			}
		}
	}
	for _, raw := range in.Findings {
		if strings.TrimSpace(raw.Path) == "" || raw.Line < 1 {
			r.dropped++
			continue
		}
		finding, err := parseFinding(raw, categories)
		if err != nil {
			return Review{}, err
		}
		r.findings = append(r.findings, finding)
	}
	if verdict == ReviewChangesRequested && len(r.findings) == 0 {
		return Review{}, invalid("findings", "a verdict of changes requested needs at least one finding with a path and a line")
	}
	return r, nil
}

func parseCategoryResults(inputs []CategoryInput, categories []string) ([]CategoryReview, error) {
	byName := map[string]CategoryReview{}
	total := 0
	for _, raw := range inputs {
		if !slices.Contains(categories, raw.Category) {
			return nil, invalid("categories", raw.Category+" is not a category of this review")
		}
		if _, twice := byName[raw.Category]; twice {
			return nil, invalid("categories", "has "+raw.Category+" twice")
		}
		result := CategoryResult(raw.Result)
		if result != CategoryPass && result != CategoryFail {
			return nil, invalid("categories", "the result for "+raw.Category+" must be pass or fail")
		}
		total += len(raw.Evidence)
		if total > maxCitations {
			return nil, invalid("evidence", "has more than 40 entries")
		}
		review := CategoryReview{Category: raw.Category, Result: result}
		for _, c := range raw.Evidence {
			citation, err := parseCitation(c)
			if err != nil {
				return nil, err
			}
			review.Evidence = append(review.Evidence, citation)
		}
		byName[raw.Category] = review
	}
	var ordered []CategoryReview
	for _, name := range categories {
		if review, ok := byName[name]; ok {
			ordered = append(ordered, review)
		}
	}
	return ordered, nil
}

func parseCitation(c CitationInput) (Citation, error) {
	path, err := parseReviewPath(c.Path)
	if err != nil {
		return Citation{}, err
	}
	quote := strings.TrimSpace(c.Quote)
	switch {
	case c.Line < 1:
		return Citation{}, invalid("evidence", "needs a line of 1 or more")
	case quote == "" || utf8.RuneCountInString(quote) > maxQuoteRunes || strings.ContainsRune(quote, 0):
		return Citation{}, invalid("evidence", "needs a quote of 1 to 300 characters")
	}
	return Citation{Path: path, Line: c.Line, Quote: quote}, nil
}

func parseReviewPath(raw string) (string, error) {
	path := strings.TrimSpace(raw)
	if path == "" || utf8.RuneCountInString(path) > maxPathRunes || strings.ContainsFunc(path, unicode.IsControl) {
		return "", invalid("path", "must be 1 to 500 characters without control characters")
	}
	return path, nil
}

func parseFinding(raw FindingInput, categories []string) (Finding, error) {
	severity := Severity(raw.Severity)
	if severity != SeverityBlocker && severity != SeverityMajor && severity != SeverityMinor {
		return Finding{}, invalid("findings", "the severity must be blocker, major or minor")
	}
	if !slices.Contains(categories, raw.Category) {
		return Finding{}, invalid("findings", raw.Category+" is not a category of this review")
	}
	path, err := parseReviewPath(raw.Path)
	if err != nil {
		return Finding{}, err
	}
	text, err := boundedText("findings", raw.Text, maxFindingRunes)
	if err != nil {
		return Finding{}, err
	}
	fix := strings.TrimSpace(raw.Fix)
	if utf8.RuneCountInString(fix) > maxFindingRunes || strings.ContainsRune(fix, 0) {
		return Finding{}, invalid("findings", "a suggested fix must be at most 1000 characters")
	}
	return Finding{Severity: severity, Category: raw.Category, Path: path, Line: raw.Line, Text: text, Fix: fix}, nil
}

func (r Review) Verdict() ReviewVerdict { return r.verdict }

func (r Review) Results() []CategoryReview {
	out := slices.Clone(r.results)
	for i := range out {
		out[i].Evidence = slices.Clone(out[i].Evidence)
	}
	return out
}

func (r Review) Findings() []Finding { return slices.Clone(r.findings) }

func (r Review) Dropped() int { return r.dropped }

func (r Review) Reasoning() string { return r.reasoning }

func (r Review) By(reviewer PersonaID) Review {
	r.reviewer = reviewer
	return r
}

func (r Review) Reviewer() PersonaID { return r.reviewer }

func (r Review) Summary() string {
	var b strings.Builder
	b.WriteString("verdict: " + string(r.verdict) + "\n")
	if r.reasoning != "" {
		b.WriteString("reasoning: " + strconv.Quote(r.reasoning) + "\n")
	}
	for _, c := range r.results {
		b.WriteString(c.Category + ": " + string(c.Result) + "\n")
		for _, e := range c.Evidence {
			b.WriteString("  evidence " + e.Path + ":" + strconv.Itoa(e.Line) + " " + strconv.Quote(e.Quote) + "\n")
		}
	}
	for _, f := range r.findings {
		b.WriteString("finding " + string(f.Severity) + " " + f.Category + " " + f.Path + ":" + strconv.Itoa(f.Line) + " " + strconv.Quote(f.Text))
		if f.Fix != "" {
			b.WriteString(" fix " + strconv.Quote(f.Fix))
		}
		b.WriteString("\n")
	}
	if r.dropped > 0 {
		b.WriteString("dropped: " + strconv.Itoa(r.dropped) + "\n")
	}
	return b.String()
}

type ReviewSnapshot struct {
	Verdict   ReviewVerdict
	Results   []CategoryReview
	Findings  []Finding
	Dropped   int
	Reasoning string
	Reviewer  PersonaID
}

func (r Review) Snapshot() ReviewSnapshot {
	return ReviewSnapshot{Verdict: r.verdict, Results: r.Results(), Findings: r.Findings(), Dropped: r.dropped, Reasoning: r.reasoning, Reviewer: r.reviewer}
}

func RestoreReview(s ReviewSnapshot) (Review, error) {
	in := VerdictInput{Verdict: string(s.Verdict), Reasoning: s.Reasoning}
	var categories []string
	known := func(name string) {
		if !slices.Contains(categories, name) {
			categories = append(categories, name)
		}
	}
	for _, c := range s.Results {
		known(c.Category)
		input := CategoryInput{Category: c.Category, Result: string(c.Result)}
		for _, e := range c.Evidence {
			input.Evidence = append(input.Evidence, CitationInput(e))
		}
		in.Categories = append(in.Categories, input)
	}
	for _, f := range s.Findings {
		known(f.Category)
		in.Findings = append(in.Findings, FindingInput{Severity: string(f.Severity), Category: f.Category, Path: f.Path, Line: f.Line, Text: f.Text, Fix: f.Fix})
	}
	if s.Dropped < 0 || slices.ContainsFunc(categories, func(name string) bool { return !validCategoryName(name) }) {
		return Review{}, invalid("review", "has a category name or a dropped count that no verdict could have")
	}
	review, err := ParseVerdict(in, categories)
	switch {
	case err != nil:
		return Review{}, err
	case review.dropped != 0 || review.verdict == ReviewApproved && len(review.results) == 0:
		return Review{}, invalid("review", "has a finding without a path and a line, or an approval without results")
	}
	review.dropped = s.Dropped
	review.reviewer = s.Reviewer
	return review, nil
}

func (r Review) receiptVerdict() ReceiptVerdict {
	if r.verdict == ReviewApproved {
		return VerdictPass
	}
	return VerdictFail
}

func NewReviewReceipt(task TaskID, gate GateID, subject Subject, review Review, startedAt, endedAt time.Time) (Receipt, error) {
	if review.verdict == "" {
		return Receipt{}, invalid("review", "has no verdict")
	}
	r, err := NewReceipt(task, gate, subject, review.receiptVerdict(), nil, startedAt, endedAt)
	if err != nil {
		return Receipt{}, err
	}
	r.review = review
	return r, nil
}
