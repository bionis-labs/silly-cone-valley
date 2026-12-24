package archtest

import (
	"go/ast"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDesign_OnlyTheOwnersAPINamesTheScheduleCommands(t *testing.T) {
	t.Parallel()
	var named []string
	for _, f := range production(loadSources(t)) {
		ast.Inspect(f.File, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if ok && (strings.Contains(lit.Value, `"schedule.switch"`) || strings.Contains(lit.Value, `"schedule.run"`) || strings.Contains(lit.Value, `"schedule.save"`) || strings.Contains(lit.Value, `"schedule.remove"`)) {
				named = append(named, f.Path)
			}
			return true
		})
	}
	for _, path := range named {
		require.Truef(t, strings.HasPrefix(path, "drivers/httpapi/"), "%s names a schedule command, which no run's tool may reach", path)
	}
	require.NotEmpty(t, named)
}
