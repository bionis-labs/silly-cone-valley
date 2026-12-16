package domain

import (
	"cmp"
	"crypto/sha256"
	"encoding/binary"
	"slices"
	"strings"
)

type PatternPair struct {
	First  PathPattern
	Second PathPattern
}

type Overlap struct {
	First  TaskID
	Second TaskID
	Pairs  []PatternPair
	More   int
}

type ClaimsReport struct {
	Overlaps []Overlap
	TooMany  bool
	Stopped  bool
}

const (
	ClaimsWorkLimit     = 2_000_000
	ClaimsPairVisitCost = 4
	ClaimsPairsPerTask  = 5
	ClaimsMaxTaskPairs  = 2000
)

func holdsClaim(t Task) bool {
	return t.State() != TaskStateDone && t.State() != TaskStateCancelled && t.Kind().InRepository() && len(t.contract.scope) > 0
}

type claimSource struct {
	id      TaskID
	project ProjectID
	scope   []PathPattern
}

func claimSourcesOf(tasks []Task) []claimSource {
	var sources []claimSource
	for _, t := range tasks {
		if holdsClaim(t) {
			sources = append(sources, claimSource{id: t.id, project: t.project, scope: t.contract.scope})
		}
	}
	slices.SortFunc(sources, func(a, b claimSource) int { return cmp.Compare(a.id, b.id) })
	return sources
}

type ClaimsKey [sha256.Size]byte

func ClaimsKeyOf(tasks []Task) ClaimsKey {
	var buf []byte
	text := func(s string) {
		buf = binary.BigEndian.AppendUint64(buf, uint64(len(s)))
		buf = append(buf, s...)
	}
	for _, source := range claimSourcesOf(tasks) {
		text(source.id.String())
		text(source.project.String())
		buf = binary.BigEndian.AppendUint64(buf, uint64(len(source.scope)))
		for _, p := range source.scope {
			text(p.text)
		}
	}
	return sha256.Sum256(buf)
}

type claimPatterns struct {
	ids      map[string]int
	segments [][]patternSegment
	literal  []bool
}

func (c *claimPatterns) intern(p PathPattern, limit *budget) (int, bool) {
	if id, seen := c.ids[p.text]; seen {
		return id, true
	}
	if !limit.take(len(p.text) + 1) {
		return 0, false
	}
	id := len(c.segments)
	c.ids[p.text] = id
	c.segments = append(c.segments, patternSegments(p))
	c.literal = append(c.literal, !strings.ContainsAny(p.text, "*?["))
	return id, true
}

type claimant struct {
	id       TaskID
	project  ProjectID
	patterns []PathPattern
	ids      []int
	all      []int
	globs    []int
	plainAt  map[int]int
}

func Claims(tasks []Task) ClaimsReport { return ClaimsUntil(tasks, nil) }

// shortcut: a claim is the scope text of a task that is not done or cancelled, so a draft claims like a task at work; the comparison is a fixed work budget (tuned so 60 tasks with a few patterns each are compared in full) and reports too many past it, and past 2 000 overlapping task pairs, and a stop request is reported as stopped, not as too many; upgrade when claims should wait for the first start or the limit must follow the board's size.
func ClaimsUntil(tasks []Task, stop func() bool) ClaimsReport {
	report, _ := claimsWithin(tasks, stop, ClaimsWorkLimit)
	return report
}

func claimsWithin(tasks []Task, stop func() bool, workLimit int) (ClaimsReport, int) {
	limit := &budget{left: workLimit, stop: stop}
	report := compare(claimSourcesOf(tasks), limit)
	return report, workLimit - limit.left
}

func compare(sources []claimSource, limit *budget) ClaimsReport {
	index := &claimPatterns{ids: map[string]int{}}
	claimants, ok := gather(sources, index, limit)
	if !ok {
		return cut(limit)
	}
	run := &comparison{index: index, limit: limit, known: map[[2]int]bool{}}
	byProject := map[ProjectID][]int{}
	for i, c := range claimants {
		byProject[c.project] = append(byProject[c.project], i)
	}
	var found []Overlap
	for i, first := range claimants {
		members := byProject[first.project]
		later, _ := slices.BinarySearch(members, i+1)
		for _, j := range members[later:] {
			second := claimants[j]
			shown, count, ok := run.pair(first, second)
			if !ok {
				return cut(limit)
			}
			if count == 0 {
				continue
			}
			if len(found) == ClaimsMaxTaskPairs {
				return ClaimsReport{TooMany: true}
			}
			found = append(found, Overlap{First: first.id, Second: second.id, Pairs: shown, More: count - len(shown)})
		}
	}
	return ClaimsReport{Overlaps: found}
}

func gather(sources []claimSource, index *claimPatterns, limit *budget) ([]claimant, bool) {
	claimants := make([]claimant, len(sources))
	for i, source := range sources {
		claimants[i].id = source.id
		claimants[i].project = source.project
		seen := map[int]bool{}
		for _, p := range source.scope {
			id, ok := index.intern(p, limit)
			if !ok {
				return nil, false
			}
			if !seen[id] {
				seen[id] = true
				claimants[i].patterns = append(claimants[i].patterns, p)
				claimants[i].ids = append(claimants[i].ids, id)
			}
		}
		claimants[i].plainAt = map[int]int{}
		for position, id := range claimants[i].ids {
			claimants[i].all = append(claimants[i].all, position)
			if index.literal[id] {
				claimants[i].plainAt[id] = position
			} else {
				claimants[i].globs = append(claimants[i].globs, position)
			}
		}
	}
	return claimants, true
}

type comparison struct {
	index *claimPatterns
	limit *budget
	known map[[2]int]bool
}

func (c *comparison) overlaps(a, b int) bool {
	key := [2]int{min(a, b), max(a, b)}
	if answer, seen := c.known[key]; seen {
		return answer
	}
	var answer bool
	if c.index.literal[a] && c.index.literal[b] {
		answer = a == b
	} else {
		answer = segmentListsOverlap(c.index.segments[a], c.index.segments[b], c.limit)
	}
	c.known[key] = answer
	return answer
}

func (c *comparison) pair(first, second claimant) ([]PatternPair, int, bool) {
	if !c.limit.take(1) {
		return nil, 0, false
	}
	var shown []PatternPair
	count := 0
	for x, a := range first.ids {
		plain := c.index.literal[a]
		if plain && !c.limit.take(1) {
			return nil, 0, false
		}
		for _, y := range second.partnersOf(a, plain) {
			if !c.limit.take(ClaimsPairVisitCost) {
				return nil, 0, false
			}
			if c.overlaps(a, second.ids[y]) {
				count++
				if len(shown) < ClaimsPairsPerTask {
					shown = append(shown, PatternPair{First: first.patterns[x], Second: second.patterns[y]})
				}
			}
			if c.limit.spent {
				return nil, 0, false
			}
		}
	}
	return shown, count, true
}

func (c claimant) partnersOf(id int, plain bool) []int {
	if !plain {
		return c.all
	}
	same, has := c.plainAt[id]
	if !has {
		return c.globs
	}
	at, _ := slices.BinarySearch(c.globs, same)
	return slices.Insert(slices.Clone(c.globs), at, same)
}

func cut(limit *budget) ClaimsReport {
	return ClaimsReport{TooMany: !limit.stopped, Stopped: limit.stopped}
}
