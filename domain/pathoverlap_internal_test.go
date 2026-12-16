package domain

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPathPatternOverlaps_AWordTheParserWouldRefuseIsTreatedAsOverlappingAnyWordInItsPlace(t *testing.T) {
	for _, broken := range []string{"[a", "[]a]", "[a-]", "[^", "src/[a", "[a/b"} {
		bad := PathPattern{text: broken}
		for _, other := range []string{"a", "src/a", "src/**", "[ab]", "**", "*/b"} {
			good := PathPattern{text: other}
			require.Equal(t, bad.Overlaps(good), good.Overlaps(bad))
		}
	}
	require.True(t, PathPattern{text: "[a"}.Overlaps(PathPattern{text: "z"}))
	require.True(t, PathPattern{text: "src/[a"}.Overlaps(PathPattern{text: "src/z"}))
	require.False(t, PathPattern{text: "src/[a"}.Overlaps(PathPattern{text: "lib/z"}))
	require.False(t, PathPattern{text: "src/[a"}.Overlaps(PathPattern{text: "src"}))
}
