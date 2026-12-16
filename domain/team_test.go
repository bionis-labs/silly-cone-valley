package domain_test

import (
	"flag"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

var update = flag.Bool("update", false, "rewrite testdata/default_team.txt")

func defaultTeamLines() string {
	var b strings.Builder
	for _, persona := range domain.Cast() {
		b.WriteString(persona.ID().String() + "\t" + persona.Name().String() + "\t" + persona.Role().String() + "\n")
	}
	return b.String()
}

func TestCast_IsTheTeamInTheGoldenFile(t *testing.T) {
	const golden = "testdata/default_team.txt"
	if *update {
		require.NoError(t, os.MkdirAll("testdata", 0o755))
		require.NoError(t, os.WriteFile(golden, []byte(defaultTeamLines()), 0o644))
	}
	want, err := os.ReadFile(golden)
	require.NoError(t, err, "run: go test ./domain -run Cast -update")

	require.Equal(t, string(want), defaultTeamLines())
}
