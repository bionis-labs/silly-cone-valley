package linecomments

import (
	"testing"

	"github.com/stretchr/testify/require"
)

const gitDiff = `diff --git "a/caf\303\251.txt" "b/caf\303\251.txt"
new file mode 100644
index 0000000..572eb43
--- /dev/null
+++ "b/caf\303\251.txt"
@@ -0,0 +1 @@
+café
diff --git a/my file.txt b/my file.txt
index 19856a1..28745e3 100644
--- a/my file.txt` + "\t" + `
+++ b/my file.txt` + "\t" + `
@@ -1,3 +1,3 @@
 one
--- two
-three
+++ dos
+three
\ No newline at end of file
diff --git "a/say \"hi\".txt" "b/say \"hi\".txt"
deleted file mode 100644
index 286c5f5..0000000
--- "a/say \"hi\".txt"` + "\t" + `
+++ /dev/null
@@ -1 +0,0 @@
-gone
`

func TestLinesOf_NamesEveryLineOfBothSidesUnderTheFileNameGitMeans(t *testing.T) {
	require.Equal(t, map[lineRef]string{
		{"café.txt", "new", 1}:     "café",
		{"my file.txt", "old", 1}:  "one",
		{"my file.txt", "new", 1}:  "one",
		{"my file.txt", "old", 2}:  "-- two",
		{"my file.txt", "old", 3}:  "three",
		{"my file.txt", "new", 2}:  "++ dos",
		{"my file.txt", "new", 3}:  "three",
		{`say "hi".txt`, "old", 1}: "gone",
	}, linesOf(gitDiff))
}
