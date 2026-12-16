package room

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	factsQuotedLimit   = 2800
	contractFactsRunes = 650
	findingFactsRunes  = 800
	reasoningFactsRune = 350
	ellipsis           = "..."

	reasonFactsQuoted     = 700
	contractFactsQuoted   = 950
	identityFactsQuoted   = 600
	filesFactsQuoted      = 600
	reportFactsQuoted     = 700
	maxListedConflicts    = 8
	maxListedConflictRune = 120
	filesHeader           = "Conflicting files:"
	tipPrefix             = "Goal tip: "
	rootPrefix            = "Root: "
	otherFolder           = "other"
)

func pingPongFacts(t domain.Task, receipts []domain.Receipt, shared []string) string {
	reviews := domain.MainReviews(receipts)
	older, newer := reviews[len(reviews)-2], reviews[len(reviews)-1]
	var b strings.Builder
	fmt.Fprintf(&b, "Contract of the task. %s\n", domain.ClipRunes(contractOf(t.Contract()), contractFactsRunes))
	fmt.Fprintf(&b, "The reviewer asked for changes on two commits in a row and both reviews found something in: %s.\n", strings.Join(shared, ", "))
	fmt.Fprintf(&b, "The newer review, of commit %s:\n%s", short(newer.Subject().Commit().String()), findingsIn(newer.Review(), shared, findingFactsRunes))
	if reasoning := strings.TrimSpace(newer.Review().Reasoning()); reasoning != "" {
		fmt.Fprintf(&b, "The newer review's reasoning: %s\n", domain.ClipRunes(domain.OneLine(reasoning), reasoningFactsRune))
	}
	fmt.Fprintf(&b, "The older review, of commit %s:\n%s", short(older.Subject().Commit().String()), findingsIn(older.Review(), shared, findingFactsRunes))
	return b.String()
}

func blockFacts(blocked, named domain.Task, reason string) string {
	sections := []string{
		clipQuoted("Why the builder blocked: "+domain.OneLine(reason), reasonFactsQuoted),
		clipQuoted("Party A's task, the blocked one. "+contractOf(blocked.Contract()), contractFactsQuoted),
		clipQuoted("Party B's task, the one that was named. "+contractOf(named.Contract()), contractFactsQuoted),
	}
	return strings.Join(sections, "\n")
}

func conflictFacts(task, other domain.Task, root domain.RootID, tip domain.GitHash, conflicts []string, report string) string {
	sections := []string{
		clipQuoted("Party A's task, the one that cannot merge. "+titleAndObjective(task.Contract()), identityFactsQuoted),
		clipQuoted("Party B's task, merged earlier. "+titleAndObjective(other.Contract()), identityFactsQuoted),
		conflictFilesSection(conflicts),
		clipQuoted("What git said: "+domain.OneLine(report), reportFactsQuoted),
		tipPrefix + tip.String(),
	}
	if root != "" {
		sections = append(sections, rootPrefix+root.String())
	}
	return strings.Join(sections, "\n")
}

func titleAndObjective(c domain.Contract) string {
	return fmt.Sprintf("Title: %s. Objective: %s.", domain.OneLine(c.Title().String()), domain.OneLine(c.Objective()))
}

func conflictFilesSection(paths []string) string {
	var b strings.Builder
	b.WriteString(filesHeader + "\n")
	listed := 0
	for _, path := range paths {
		line := "- " + path + "\n"
		if !listable(path) || listed == maxListedConflicts || domain.QuotedRunes(b.String()+line) > filesFactsQuoted {
			continue
		}
		b.WriteString(line)
		listed++
	}
	if more := len(paths) - listed; more > 0 {
		fmt.Fprintf(&b, "- and %d more\n", more)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func listable(path string) bool {
	return path != "" && utf8.RuneCountInString(path) <= maxListedConflictRune && strings.TrimSpace(path) == path && printable(path, maxListedConflictRune) == path && !strings.HasPrefix(path, "and ")
}

func conflictSource(facts string) (tip domain.GitHash, root domain.RootID, paths []string) {
	inFiles := false
	for line := range strings.SplitSeq(facts, "\n") {
		switch {
		case line == filesHeader:
			inFiles = true
		case inFiles && strings.HasPrefix(line, "- and "):
			inFiles = false
		case inFiles && strings.HasPrefix(line, "- "):
			paths = append(paths, strings.TrimPrefix(line, "- "))
		case strings.HasPrefix(line, tipPrefix):
			tip, _ = domain.ParseGitHash(strings.TrimPrefix(line, tipPrefix))
			inFiles = false
		case strings.HasPrefix(line, rootPrefix):
			root, _ = domain.ParseRootID(strings.TrimPrefix(line, rootPrefix))
			inFiles = false
		default:
			inFiles = false
		}
	}
	return tip, root, paths
}

func contractOf(c domain.Contract) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Title: %s. Objective: %s.", c.Title(), domain.OneLine(c.Objective()))
	for _, criterion := range c.Criteria() {
		fmt.Fprintf(&b, " %s. %s.", criterion.ID, domain.OneLine(criterion.Text))
	}
	if scope := c.Scope(); len(scope) > 0 {
		patterns := make([]string, len(scope))
		for i, p := range scope {
			patterns[i] = p.String()
		}
		fmt.Fprintf(&b, " Scope: %s.", strings.Join(patterns, ", "))
	}
	return b.String()
}

func findingsIn(review domain.Review, categories []string, most int) string {
	var b strings.Builder
	for _, f := range review.Findings() {
		if !slices.Contains(categories, f.Category) {
			continue
		}
		fmt.Fprintf(&b, "- [%s] %s, %s:%d: %s", f.Severity, f.Category, f.Path, f.Line, domain.OneLine(f.Text))
		if f.Fix != "" {
			fmt.Fprintf(&b, " Fix: %s", domain.OneLine(f.Fix))
		}
		b.WriteString("\n")
	}
	if b.Len() == 0 {
		return "- (no finding in those categories)\n"
	}
	return clipLines(b.String(), most)
}

func clipLines(s string, most int) string {
	if utf8.RuneCountInString(s) <= most {
		return s
	}
	return domain.ClipRunes(s, most-len(ellipsis)) + ellipsis + "\n"
}

func short(hash string) string { return domain.ClipRunes(hash, 8) }

func printable(s string, most int) string {
	s = strings.Map(func(r rune) rune {
		if strconv.IsPrint(r) {
			return r
		}
		return ' '
	}, s)
	return domain.ClipRunes(domain.OneLine(s), most)
}

func clipQuoted(s string, limit int) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\x00", " "))
	if domain.QuotedRunes(s) <= limit {
		return s
	}
	runes := []rune(s)
	fit := sort.Search(len(runes), func(n int) bool { return domain.QuotedRunes(string(runes[:n+1])+ellipsis) > limit })
	return strings.TrimSpace(string(runes[:fit])) + ellipsis
}
