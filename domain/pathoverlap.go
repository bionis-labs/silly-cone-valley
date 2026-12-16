package domain

import (
	"slices"
	"strings"
)

type globKind int

const (
	globStar globKind = iota
	globChar
)

type globToken struct {
	kind    globKind
	negated bool
	ranges  [][2]rune
}

func parseGlobSegment(segment string) ([]globToken, bool) {
	runes := []rune(segment)
	var tokens []globToken
	for i := 0; i < len(runes); i++ {
		switch runes[i] {
		case '*':
			if len(tokens) == 0 || tokens[len(tokens)-1].kind != globStar {
				tokens = append(tokens, globToken{kind: globStar})
			}
		case '?':
			tokens = append(tokens, globToken{kind: globChar, negated: true})
		case '[':
			token, next, ok := parseGlobClass(runes, i+1)
			if !ok {
				return nil, false
			}
			tokens, i = append(tokens, token), next
		default:
			tokens = append(tokens, globToken{kind: globChar, ranges: [][2]rune{{runes[i], runes[i]}}})
		}
	}
	return tokens, true
}

func parseGlobClass(runes []rune, at int) (globToken, int, bool) {
	token := globToken{kind: globChar}
	if at < len(runes) && runes[at] == '^' {
		token.negated = true
		at++
	}
	for count := 0; at < len(runes); count++ {
		if runes[at] == ']' && count > 0 {
			token.ranges = normalRanges(token.ranges)
			return token, at, true
		}
		if runes[at] == ']' || runes[at] == '-' {
			return globToken{}, 0, false
		}
		low := runes[at]
		high := low
		at++
		if at < len(runes) && runes[at] == '-' {
			if at+1 >= len(runes) || runes[at+1] == ']' {
				return globToken{}, 0, false
			}
			high = runes[at+1]
			at += 2
		}
		if low <= high {
			token.ranges = append(token.ranges, [2]rune{low, high})
		}
	}
	return globToken{}, 0, false
}

func (t globToken) matchesSomething() bool { return t.negated || len(t.ranges) > 0 }

func (t globToken) cost() int { return len(t.ranges) + 1 }

func normalRanges(ranges [][2]rune) [][2]rune {
	slices.SortFunc(ranges, func(a, b [2]rune) int { return int(a[0]) - int(b[0]) })
	merged := ranges[:0]
	for _, r := range ranges {
		if last := len(merged) - 1; last >= 0 && r[0] <= merged[last][1]+1 {
			merged[last][1] = max(merged[last][1], r[1])
			continue
		}
		merged = append(merged, r)
	}
	return merged
}

func (t globToken) sharesACharacterWith(u globToken) bool {
	switch {
	case t.negated && u.negated:
		return true
	case t.negated:
		return hasCharacterOutside(u.ranges, t.ranges)
	case u.negated:
		return hasCharacterOutside(t.ranges, u.ranges)
	}
	for i, j := 0, 0; i < len(t.ranges) && j < len(u.ranges); {
		if t.ranges[i][0] <= u.ranges[j][1] && u.ranges[j][0] <= t.ranges[i][1] {
			return true
		}
		if t.ranges[i][1] < u.ranges[j][1] {
			i++
		} else {
			j++
		}
	}
	return false
}

func hasCharacterOutside(own, excluded [][2]rune) bool {
	j := 0
	for _, r := range own {
		for j < len(excluded) && excluded[j][1] < r[0] {
			j++
		}
		if j == len(excluded) || excluded[j][0] > r[0] || excluded[j][1] < r[1] {
			return true
		}
	}
	return false
}

type budget struct {
	left    int
	spent   bool
	stopped bool
	ticks   int
	stop    func() bool
}

const stopCheckEvery = 256

func (b *budget) take(units int) bool {
	if b == nil {
		return true
	}
	if b.spent {
		return false
	}
	b.left -= units
	if b.left < 0 {
		b.spent = true
		return false
	}
	if b.stop != nil {
		b.ticks++
		if b.ticks%stopCheckEvery == 0 && b.stop() {
			b.spent, b.stopped = true, true
			return false
		}
	}
	return true
}

const searchStartCost = 4

func search(limit *budget, step func(i, j int, from func(int, int) bool) bool) bool {
	if !limit.take(searchStartCost) {
		return false
	}
	memo := map[[2]int]bool{}
	var from func(i, j int) bool
	from = func(i, j int) bool {
		key := [2]int{i, j}
		if known, ok := memo[key]; ok {
			return known
		}
		if !limit.take(1) {
			return false
		}
		result := step(i, j, from)
		memo[key] = result
		return result
	}
	return from(0, 0)
}

func segmentsOverlap(a, b []globToken, limit *budget) bool {
	return search(limit, func(i, j int, from func(int, int) bool) bool { return segmentStep(a, b, i, j, from, limit) })
}

func segmentStep(a, b []globToken, i, j int, from func(int, int) bool, limit *budget) bool {
	aOpen, bOpen := i < len(a), j < len(b)
	switch {
	case !aOpen && !bOpen:
		return true
	case aOpen && a[i].kind == globStar && (from(i+1, j) || (bOpen && b[j].kind != globStar && b[j].matchesSomething() && from(i, j+1))):
		return true
	case bOpen && b[j].kind == globStar && (from(i, j+1) || (aOpen && a[i].kind != globStar && a[i].matchesSomething() && from(i+1, j))):
		return true
	case aOpen && bOpen && a[i].kind == globChar && b[j].kind == globChar:
		return limit.take(a[i].cost()+b[j].cost()) && a[i].sharesACharacterWith(b[j]) && from(i+1, j+1)
	}
	return false
}

type patternSegment struct {
	deep   bool
	tokens []globToken
	ok     bool
	never  bool
}

func patternSegments(p PathPattern) []patternSegment {
	parts := strings.Split(p.text, "/")
	segments := make([]patternSegment, len(parts))
	for i, part := range parts {
		if part == "**" {
			segments[i] = patternSegment{deep: true, ok: true}
			continue
		}
		tokens, ok := parseGlobSegment(part)
		segments[i] = patternSegment{tokens: tokens, ok: ok}
		segments[i].never = ok && slices.ContainsFunc(tokens, func(t globToken) bool { return t.kind == globChar && !t.matchesSomething() })
	}
	return segments
}

func (a patternSegment) overlaps(b patternSegment, limit *budget) bool {
	if !a.ok || !b.ok {
		return true
	}
	return segmentsOverlap(a.tokens, b.tokens, limit)
}

// shortcut: compares the pattern text and is exact for ASCII names only (Go's path.Match lets a star skip single bytes of a multi-byte character, so docs/?.md and docs/*??.md both match docs/€.md and are reported apart), and it can report an overlap that no file of the repository has; upgrade when a claim must be checked against the real tree or non-ASCII scopes matter.
func (p PathPattern) Overlaps(q PathPattern) bool {
	return p.overlapsWithin(q, nil)
}

func (p PathPattern) overlapsWithin(q PathPattern, limit *budget) bool {
	return segmentListsOverlap(patternSegments(p), patternSegments(q), limit)
}

func segmentListsOverlap(a, b []patternSegment, limit *budget) bool {
	return search(limit, func(i, j int, from func(int, int) bool) bool { return pathStep(a, b, i, j, from, limit) })
}

func pathStep(a, b []patternSegment, i, j int, from func(int, int) bool, limit *budget) bool {
	aOpen, bOpen := i < len(a), j < len(b)
	switch {
	case !aOpen && !bOpen:
		return true
	case aOpen && a[i].deep && (from(i+1, j) || (bOpen && !b[j].deep && !b[j].never && from(i, j+1))):
		return true
	case bOpen && b[j].deep && (from(i, j+1) || (aOpen && !a[i].deep && !a[i].never && from(i+1, j))):
		return true
	case aOpen && bOpen && !a[i].deep && !b[j].deep:
		return a[i].overlaps(b[j], limit) && from(i+1, j+1)
	}
	return false
}
