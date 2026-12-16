package desktop

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAppleScriptText_EscapesQuotesBackslashesAndNewlines(t *testing.T) {
	require.Equal(t, `"say \"hi\" \\ there\nnext"`, appleScriptText("say \"hi\" \\ there\nnext"))
}
