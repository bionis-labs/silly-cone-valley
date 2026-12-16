package domain_test

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPathPatternOverlaps_KnownLimitNonASCIINames(t *testing.T) {
	a, b := pattern(t, "docs/?.md"), pattern(t, "docs/*??.md")

	require.True(t, a.Matches("docs/€.md"))
	require.True(t, b.Matches("docs/€.md"))
	require.False(t, a.Overlaps(b), "known limit: a star can skip single bytes of a multi-byte name, which the overlap rule does not model")
	require.True(t, pattern(t, "docs/?.md").Overlaps(pattern(t, "docs/*.md")))
}
