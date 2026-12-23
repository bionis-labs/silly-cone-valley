package httpapi

import (
	"encoding/json/jsontext"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCapabilities_EveryListedCommandReachesAHandlerThroughTheWholeDispatchChain(t *testing.T) {
	server := New(Options{}, 1)

	for _, name := range capabilityNames() {
		if strings.HasPrefix(name, "snapshot.") || name == "live.run" {
			continue
		}
		_, err := server.commandFor(commandRequest{Type: name, Payload: jsontext.Value("{}")})

		if err != nil {
			require.NotContains(t, err.Error(), "unknown command type", name)
		}
	}
}

func TestCapabilities_ATypeNobodyListedIsUnknownToTheDispatchChain(t *testing.T) {
	_, err := New(Options{}, 1).commandFor(commandRequest{Type: "persona.explode", Payload: jsontext.Value("{}")})

	require.ErrorContains(t, err, "unknown command type")
}

func TestCapabilities_AreTheKeysOfTheCommandTablesThenTheSnapshotNames(t *testing.T) {
	commands := slices.Sorted(maps.Keys(allCommands()))

	listed := capabilityNames()

	require.Equal(t, slices.Concat(commands, snapshotCapabilities), listed)
	require.Len(t, commands, 110)
	total := 0
	for _, table := range commandTables {
		total += len(table)
	}
	require.Equal(t, total, len(commands), "no command is in two tables")
	require.Len(t, slices.Compact(slices.Sorted(slices.Values(listed))), len(listed), "no capability is listed twice")
}

func servedSnapshotNames(t *testing.T) []string {
	t.Helper()
	source, err := os.ReadFile("server.go")
	require.NoError(t, err)
	var served []string
	for _, route := range regexp.MustCompile(`"GET /api/v1/((?:snapshot|live)/[^"]*)"`).FindAllStringSubmatch(string(source), -1) {
		segments := strings.Split(route[1], "/")
		var kept []string
		for _, segment := range segments[1:] {
			if !strings.HasPrefix(segment, "{") {
				kept = append(kept, strings.ReplaceAll(segment, "-", "_"))
			}
		}
		if segments[0] == "live" {
			served = append(served, "live.run")
			continue
		}
		served = append(served, "snapshot."+strings.Join(kept, "_"))
	}
	require.NotEmpty(t, served)
	slices.Sort(served)
	return slices.Compact(served)
}

func TestCapabilities_TheSnapshotNamesAreExactlyTheRoutesTheServerServes(t *testing.T) {
	served := servedSnapshotNames(t)

	listed := slices.Sorted(slices.Values(snapshotCapabilities))

	require.Equal(t, served, listed, "a snapshot route is listed, and a listed snapshot has a route")
}
