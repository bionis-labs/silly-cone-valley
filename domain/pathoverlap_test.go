package domain_test

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestPathPatternOverlaps(t *testing.T) {
	cases := []struct {
		name, a, b string
		overlap    bool
	}{
		{"the same file", "main.go", "main.go", true},
		{"two different files", "main.go", "util.go", false},
		{"a star and a file it matches", "*.go", "main.go", true},
		{"a star and a file it does not match", "*.go", "main.ts", false},
		{"two stars on different extensions", "*.go", "*.ts", false},
		{"two stars that share a file", "*.go", "m*", true},
		{"a star and a test suffix", "*.go", "*_test.go", true},
		{"a star each end", "a*", "*b", true},
		{"two prefixes that differ", "a*", "b*", false},
		{"a star matches the empty rest", "a*", "a", true},
		{"a question mark and a letter", "?", "a", true},
		{"two question marks and a letter", "??", "a", false},
		{"a question mark inside", "a?c", "abc", true},
		{"question marks that disagree", "a?c", "a?d", false},
		{"a class and a member", "[ab]", "a", true},
		{"a class and a stranger", "[ab]", "c", false},
		{"two ranges that touch", "[a-c]", "[c-e]", true},
		{"two ranges that do not touch", "[a-c]", "[d-e]", false},
		{"a negated class and its member", "[^a]", "a", false},
		{"a negated class and another letter", "[^a]", "b", true},
		{"two negated classes", "[^a]", "[^b]", true},
		{"a negated range and the range", "[^a-z]", "[a-z]", false},
		{"a range and a negation that leaves one letter", "[a-c]", "[^a-b]", true},
		{"a range and a negation that covers it", "[a-c]", "[^a-c]", false},
		{"a range and a negation of two ranges that cover it", "[a-c]", "[^a-bc]", false},
		{"a range and a negation of ranges given out of order", "[a-d]", "[^c-da-b]", false},
		{"a directory and its files", "internal/**", "internal/api/x.go", true},
		{"two directories", "internal/**", "cmd/**", false},
		{"a directory and a nested directory", "internal/**", "internal/api/**", true},
		{"everything and a file", "**", "go.mod", true},
		{"everything and everything", "**", "**", true},
		{"a deep extension and a file", "**/*.go", "internal/x.go", true},
		{"two deep extensions", "**/*.go", "**/*.ts", false},
		{"a deep extension and a root extension", "**/*.go", "*.go", true},
		{"a deep gap and its zero case", "a/**/b", "a/b", true},
		{"a deep gap and a far file", "a/**/b", "a/x/y/b", true},
		{"a deep gap and another end", "a/**/b", "a/c", false},
		{"one level and two levels", "internal/*", "internal/a/b", false},
		{"a directory name and the directory's contents", "internal", "internal/**", true},
		{"a directory name and a file below it", "internal", "internal/x", false},
		{"a deep gap and a deep gap", "internal/**/x", "internal/**", true},
		{"a middle star", "a/*/c", "a/b/c", true},
		{"a middle star and another end", "a/*/c", "a/b/d", false},
		{"two deep middles", "**/a/**", "**/b/**", true},
		{"documents under a directory", "docs/**", "**/*.md", true},
		{"a directory's markdown and go files", "docs/*.md", "**/*.go", false},
		{"deeper than the other", "a/b", "a/b/c", false},
		{"two extensions in one tree", "src/**/*.ts", "src/app/*.js", false},
		{"a deep tail and a root file", "**/go.mod", "go.mod", true},
		{"a deep head and a directory", "**/internal", "cmd/internal", true},
		{"case matters", "README.md", "readme.md", false},
		{"non ASCII names", "docs/héllo.md", "docs/h?llo.md", true},
		{"a segment of only stars", "a/***", "a/b", true},
		{"stars inside a name against a literal that fits", "*a*b*", "xaxbx", true},
		{"stars inside a name against a literal that does not fit", "*a*b*", "xbxax", false},
		{"a file after the directory pattern that holds it", "src/x.go", "src/**", true},
		{"a file before the directory pattern that holds it", "src/**", "src/x.go", true},
		{"a double star glued to a suffix is one ordinary segment", "**.go", "a/b.go", false},
		{"a double star glued to a suffix against a root file", "**.go", "b.go", true},
		{"a class given out of order", "[xa-c]", "b", true},
		{"a class given out of order against another", "[zx-ya]", "[b-ay]", true},
		{"a class with overlapping ranges against a letter outside", "[a-cb-d]", "e", false},
		{"a class of touching ranges against a negation", "[a-bc-d]", "[^a-d]", false},
		{"a plus in a name", "a+b", "a+b", true},
		{"a plus against a minus", "a+b", "a-b", false},
		{"pluses in a directory name", "c++/**", "c++/x.cc", true},
		{"a class that holds a punctuation mark", "[+,]x", "+x", true},
		{"a reversed range matches nothing", "a[z-a]", "ab", false},
		{"a reversed range against a star", "a[z-a]", "a*", false},
		{"a negated reversed range matches anything", "a[^z-a]", "ab", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a, b := pattern(t, c.a), pattern(t, c.b)
			require.Equal(t, c.overlap, a.Overlaps(b), "%s against %s", c.a, c.b)
			require.Equal(t, c.overlap, b.Overlaps(a), "%s against %s", c.b, c.a)
		})
	}
}

func TestPathPatternOverlapsItself(t *testing.T) {
	for _, text := range []string{"a", "a/b", "*", "**", "a/**", "**/a", "a/*/c", "[ab]x", "[^a]", "a?c", "*.go", "internal/**/x_test.go"} {
		p := pattern(t, text)
		require.True(t, p.Overlaps(p), text)
	}
}

const (
	universeAlphabet   = "abc"
	universeMaxChars   = 2
	universeMaxDepth   = 4
	universeSegmentSet = "a b ab ? ?? * [ab] [^a] [^b] [z-a] a* *b ?b **"
)

func universeSegments() []string {
	segments := []string{}
	var extend func(prefix string)
	extend = func(prefix string) {
		for _, letter := range universeAlphabet {
			next := prefix + string(letter)
			segments = append(segments, next)
			if len(next) < universeMaxChars {
				extend(next)
			}
		}
	}
	extend("")
	return segments
}

func universePaths() []string {
	segments := universeSegments()
	paths := slices.Clone(segments)
	frontier := segments
	for depth := 2; depth <= universeMaxDepth; depth++ {
		var next []string
		for _, head := range frontier {
			for _, tail := range segments {
				next = append(next, head+"/"+tail)
			}
		}
		paths = append(paths, next...)
		frontier = next
	}
	return paths
}

func universePatterns() []string {
	pool := strings.Fields(universeSegmentSet)
	patterns := slices.Clone(pool)
	for _, head := range pool {
		for _, tail := range pool {
			patterns = append(patterns, head+"/"+tail)
		}
	}
	return patterns
}

func TestPathPatternOverlapsIsExactOnASmallUniverse(t *testing.T) {
	paths, patterns := universePaths(), universePatterns()
	words := (len(paths) + 63) / 64
	matched := make([][]uint64, len(patterns))
	parsed := make([]domain.PathPattern, len(patterns))
	for i, text := range patterns {
		parsed[i] = pattern(t, text)
		matched[i] = make([]uint64, words)
		for j, path := range paths {
			if parsed[i].Matches(path) {
				matched[i][j/64] |= 1 << (j % 64)
			}
		}
	}
	shareAPath := func(a, b []uint64) bool {
		for i := range a {
			if a[i]&b[i] != 0 {
				return true
			}
		}
		return false
	}
	for i := range patterns {
		for j := range patterns {
			want := shareAPath(matched[i], matched[j])
			require.Equal(t, want, parsed[i].Overlaps(parsed[j]), "%s against %s", patterns[i], patterns[j])
		}
	}
}

func TestPathPatternOverlapsIsSymmetricAndSound(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 11))
	segments := append(strings.Fields("src lib docs x a b c * ** *.go *.ts [ab] [^a] ? a*"), "main.go", "main_test.go", "go.mod")
	randomPattern := func() domain.PathPattern {
		parts := make([]string, 1+rng.IntN(4))
		for i := range parts {
			parts[i] = segments[rng.IntN(len(segments))]
		}
		return pattern(t, strings.Join(parts, "/"))
	}
	randomPath := func() string {
		parts := make([]string, 1+rng.IntN(5))
		for i := range parts {
			parts[i] = []string{"src", "lib", "docs", "x", "a", "b", "c", "main.go", "main_test.go", "go.mod", "x.ts", "ab"}[rng.IntN(12)]
		}
		return strings.Join(parts, "/")
	}
	for range 4000 {
		a, b := randomPattern(), randomPattern()
		require.Equal(t, a.Overlaps(b), b.Overlaps(a), "%s against %s", a, b)
		require.True(t, a.Overlaps(a), a.String())
		for range 20 {
			path := randomPath()
			if a.Matches(path) && b.Matches(path) {
				require.True(t, a.Overlaps(b), "%s and %s both match %s", a, b, path)
			}
		}
	}
}

func TestPathPatternsInDifferentDirectoriesNeverOverlap(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 5))
	tails := strings.Fields("** *.go a/** a/b ?/x [ab]/c *")
	for range 500 {
		left := pattern(t, "alpha/"+tails[rng.IntN(len(tails))])
		right := pattern(t, "beta/"+tails[rng.IntN(len(tails))])
		require.False(t, left.Overlaps(right), "%s against %s", left, right)
		require.False(t, right.Overlaps(left), "%s against %s", right, left)
	}
}
