package task_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

func TestDiffInRoot_PrefixesTheNamesGitQuotes(t *testing.T) {
	quoted := `diff --git "a/caf\303\251.txt" "b/caf\303\251.txt"
--- "a/caf\303\251.txt"
+++ "b/caf\303\251.txt"
@@ -1 +1 @@`

	require.Equal(t, `diff --git "a/web/caf\303\251.txt" "b/web/caf\303\251.txt"
--- "a/web/caf\303\251.txt"
+++ "b/web/caf\303\251.txt"
@@ -1 +1 @@`, task.DiffInRoot(quoted, "web"))
}
