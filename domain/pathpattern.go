package domain

import (
	"path"
	"strings"
	"unicode"
)

const maxPatternLength = 200

type PathPattern struct{ text string }

func ParsePathPattern(s string) (PathPattern, error) {
	switch {
	case s == "" || len(s) > maxPatternLength:
		return PathPattern{}, invalid("path", "must be 1 to 200 characters")
	case strings.ContainsFunc(s, unicode.IsControl) || strings.Contains(s, `\`):
		return PathPattern{}, invalid("path", "contains control characters or a backslash")
	case strings.HasPrefix(s, "/") || strings.HasSuffix(s, "/") || strings.Contains(s, "//"):
		return PathPattern{}, invalid("path", "must be relative to the repository, without empty segments")
	}
	for segment := range strings.SplitSeq(s, "/") {
		if segment == "." || segment == ".." {
			return PathPattern{}, invalid("path", "must not contain . or .. segments")
		}
		if _, err := path.Match(segment, ""); err != nil {
			return PathPattern{}, invalid("path", "has a malformed glob")
		}
	}
	return PathPattern{text: s}, nil
}

func (p PathPattern) String() string { return p.text }

func (p PathPattern) Matches(file string) bool {
	m := segmentMatch{pattern: strings.Split(p.text, "/"), file: strings.Split(file, "/")}
	m.settled = make([][]bool, len(m.pattern)+1)
	m.result = make([][]bool, len(m.pattern)+1)
	for i := range m.settled {
		m.settled[i] = make([]bool, len(m.file)+1)
		m.result[i] = make([]bool, len(m.file)+1)
	}
	return m.from(0, 0)
}

type segmentMatch struct {
	pattern, file   []string
	settled, result [][]bool
}

func (m *segmentMatch) from(p, f int) bool {
	if m.settled[p][f] {
		return m.result[p][f]
	}
	matched := m.compute(p, f)
	m.settled[p][f], m.result[p][f] = true, matched
	return matched
}

func (m *segmentMatch) compute(p, f int) bool {
	if p == len(m.pattern) {
		return f == len(m.file)
	}
	if m.pattern[p] == "**" {
		for skip := f; skip <= len(m.file); skip++ {
			if m.from(p+1, skip) {
				return true
			}
		}
		return false
	}
	if f == len(m.file) {
		return false
	}
	ok, _ := path.Match(m.pattern[p], m.file[f])
	return ok && m.from(p+1, f+1)
}

func matchesAny(patterns []PathPattern, file string) bool {
	for _, p := range patterns {
		if p.Matches(file) {
			return true
		}
	}
	return false
}
