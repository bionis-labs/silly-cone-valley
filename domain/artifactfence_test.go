package domain_test

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCheckMarkdown_AFenceIsClosedByAMarkerAtLeastAsLongAndNeverByOneThatCarriesAnInfoString(t *testing.T) {
	for name, tt := range map[string]struct{ text, want string }{
		"a longer closing marker closes":               {"```\n[a](hidden.md)\n`````\n[c](visible.md)\n", "docs/visible.md"},
		"a shorter marker does not":                    {"````\n[a](hidden.md)\n```\n[b](hidden2.md)\n````\n[c](visible.md)\n", "docs/visible.md"},
		"a marker with an info string does not close":  {"```\n[a](hidden.md)\n```go\n[b](hidden2.md)\n```\n[c](visible.md)\n", "docs/visible.md"},
		"a marker of another character does not close": {"```\n[a](hidden.md)\n~~~\n[b](hidden2.md)\n```\n[c](visible.md)\n", "docs/visible.md"},
		"a closing marker may be followed by blanks":   {"```\n[a](hidden.md)\n```   \n[c](visible.md)\n", "docs/visible.md"},
		"a closing marker may be indented by three":    {"```\n[a](hidden.md)\n   ```\n[c](visible.md)\n", "docs/visible.md"},
	} {
		require.Equal(t, []string{tt.want}, targetPaths(checked(tt.text)), name)
	}
}

func TestCheckMarkdown_AFenceMayBeIndentedByThreeSpacesButFourSpacesIsNotAFence(t *testing.T) {
	require.Empty(t, targetPaths(checked("   ```\n[a](hidden.md)\n   ```\n")), "three spaces is a fence")
	require.Equal(t, []string{"docs/visible.md"}, targetPaths(checked("    ```\n[a](visible.md)\n")), "four spaces is an indented code line, so nothing opens a fence")
}

func TestCheckMarkdown_ASpanIsClosedOnlyByARunOfExactlyItsOwnLength(t *testing.T) {
	for name, tt := range map[string]struct {
		text string
		want []string
	}{
		"a longer run inside does not close":  {"`a ``[x](hidden.md)`` c` [y](visible.md)\n", []string{"docs/visible.md"}},
		"a shorter run inside does not close": {"``a ` [x](hidden.md) ` c`` [y](visible.md)\n", []string{"docs/visible.md"}},
		"an exact run closes":                 {"``a [x](hidden.md) c`` [y](visible.md)\n", []string{"docs/visible.md"}},
		"no exact run leaves the text open":   {"``a [x](visible.md) c`\n", []string{"docs/visible.md"}},
	} {
		require.Equal(t, tt.want, targetPaths(checked(tt.text)), name)
	}
}
