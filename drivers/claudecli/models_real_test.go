package claudecli_test

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/drivers/claudecli"
)

func TestReal_TheInstalledClaudeKnowsItsAliasesAndRefusesAMadeUpModel(t *testing.T) {
	if os.Getenv("SCV_REAL_CLAUDE") != "1" {
		t.Skip("set SCV_REAL_CLAUDE=1 to run against the installed claude")
	}
	cli := claudecli.New(claudecli.Options{Binary: "claude", Env: os.Environ(), Login: os.Environ()})
	for _, alias := range []string{"opus", "sonnet", "haiku"} {
		ok, err := cli.ModelAvailable(t.Context(), alias)
		require.NoError(t, err, alias)
		t.Log(alias, ok)
	}
	ok, err := cli.ModelAvailable(t.Context(), "not-a-real-model")
	require.NoError(t, err)
	require.False(t, ok)
}
