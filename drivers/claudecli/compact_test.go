package claudecli

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

func TestCompactResultOf_ReadsTheBoundaryTheCLIReports(t *testing.T) {
	out := []byte(`{"type":"system","subtype":"status","status":"compacting"}` + "\n" +
		`{"type":"system","subtype":"compact_boundary","compact_metadata":{"trigger":"manual","pre_tokens":42161,"post_tokens":3727}}` + "\n")

	result, err := compactResultOf(out)

	require.NoError(t, err)
	require.Equal(t, run.CompactResult{Before: 42161, After: 3727}, result)
	_, err = compactResultOf([]byte(`{"type":"system","subtype":"status","status":"compacting"}`))
	require.ErrorContains(t, err, "no compaction")
}

func TestCompactArgs_ResumeTheSessionWithNoToolsAndNoSettings(t *testing.T) {
	args := compactArgs(run.CompactSpec{Session: "s-1", Dir: "/w", Model: "sonnet"})

	require.Equal(t, "s-1", args[slices.Index(args, "--resume")+1])
	require.Equal(t, "", args[slices.Index(args, "--tools")+1])
	require.Equal(t, "/compact", args[slices.Index(args, "-p")+1])
	require.NotContains(t, args, "--disable-slash-commands", "the compact command is a slash command")
}
