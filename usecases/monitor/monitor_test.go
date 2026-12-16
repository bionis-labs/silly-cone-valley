package monitor_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/monitor"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

const sample = `diff --git a/src/a.go b/src/a.go
index 1..2 100644
--- a/src/a.go
+++ b/src/a.go
@@ -1,3 +1,3 @@ func main
 keep
-old
+new
diff --git a/logo.png b/logo.png
index 1..2 100644
Binary files a/logo.png and b/logo.png differ
diff --git a/.env b/.env
--- a/.env
+++ b/.env
@@ -1 +1 @@
-A=1
+A=2
diff --git a/gone.txt b/gone.txt
deleted file mode 100644
--- a/gone.txt
+++ /dev/null
@@ -1 +0,0 @@
-bye
diff --git a/b.txt b/b.txt
--- a/b.txt
+++ b/b.txt
@@ -1 +1 @@
--- dashes
+++ plus
`

func TestParse_KeepsTextFilesAndDropsBinaryAndSecretLookingOnes(t *testing.T) {
	files, more := monitor.Parse(sample, monitor.MaxLines)

	require.False(t, more)
	require.Len(t, files, 3)
	require.Equal(t, "src/a.go", files[0].Path)
	require.Equal(t, []monitor.Line{{Kind: monitor.Hunk, Text: "func main"}, {Kind: monitor.Context, Text: "keep"}, {Kind: monitor.Removed, Text: "old"}, {Kind: monitor.Added, Text: "new"}}, files[0].Lines)
	require.Equal(t, "gone.txt", files[1].Path, "a deleted file is named by its old path")
	require.Equal(t, []monitor.Line{{Kind: monitor.Hunk, Text: ""}, {Kind: monitor.Removed, Text: "-- dashes"}, {Kind: monitor.Added, Text: "++ plus"}}, files[2].Lines[:3], "content that looks like a header is content")
}

func TestParse_CapsFilesAndLinesAndSaysThereIsMore(t *testing.T) {
	var raw strings.Builder
	for i := range 6 {
		raw.WriteString("diff --git a/f" + string(rune('a'+i)) + " b/f" + string(rune('a'+i)) + "\n--- a/f\n+++ b/f" + string(rune('a'+i)) + "\n@@ -0,0 +1,50 @@\n" + strings.Repeat("+line\n", 50))
	}

	files, more := monitor.Parse(raw.String(), 120)

	require.True(t, more)
	require.Len(t, files, monitor.MaxFiles)
	total := 0
	for _, f := range files {
		total += len(f.Lines)
	}
	require.Equal(t, 120, total)
}

func TestParse_CutsALongLineAndKeepsOnlyValidText(t *testing.T) {
	raw := "diff --git a/x b/x\n--- a/x\n+++ b/x\n@@ -0,0 +1 @@\n+" + strings.Repeat("é", 400) + "\xff\n"
	files, _ := monitor.Parse(raw, monitor.MaxLines)
	require.Len(t, []rune(files[0].Lines[1].Text), monitor.MaxLine)
}

func TestSecretLooking_SharesTheRuleOfTheTagLine(t *testing.T) {
	for path, want := range map[string]bool{
		".env": true, "a/.env.local": true, "id_rsa": true, "cert.pem": true, "config/.ssh/x": true, "src/token_store.go": true, "service-account-1.json": true, "Password.md": true,
		"src/main.go": false, "README.md": false, "docs/design.html": false, "src/env.go": false,
	} {
		require.Equal(t, want, monitor.SecretLooking(path), path)
	}
}

type board struct{ snapshot task.Snapshot }

func (b board) Board(context.Context) (task.Snapshot, error) { return b.snapshot, nil }

type diffs struct{ asked map[string]domain.GitHash }

func (d diffs) WorkingDiff(_ context.Context, folder string, base domain.GitHash) (string, error) {
	d.asked[folder] = base
	return "diff --git a/a.go b/a.go\n--- a/a.go\n+++ b/a.go\n@@ -1 +1 @@\n-x\n+y\n", nil
}

func working(t *testing.T) (task.Snapshot, domain.TaskID, domain.GitHash) {
	t.Helper()
	at := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	repo, err := domain.ParseRepository("/work/repo")
	require.NoError(t, err)
	other, err := domain.ParseRepository("/work/other")
	require.NoError(t, err)
	folder, err := domain.ParseRepository("/work/notes")
	require.NoError(t, err)
	name, err := domain.ParseName("App")
	require.NoError(t, err)
	branch, err := domain.ParseBranch("main")
	require.NoError(t, err)
	project, _ := domain.AddProject("p1", name, domain.NewRepositoryRoot("r1", repo, branch), at)
	project, _, err = project.AddRoot(domain.NewRepositoryRoot("r2", other, branch), at)
	require.NoError(t, err)
	project, _, err = project.AddRoot(domain.NewFolderRoot("r3", folder), at)
	require.NoError(t, err)
	id, err := domain.ParseTaskID("0194e8a0-0000-7000-8000-000000000001")
	require.NoError(t, err)
	base, err := domain.ParseGitHash(strings.Repeat("a", 40))
	require.NoError(t, err)
	contract, err := domain.ParseContract(domain.ContractInput{Title: "Add it", Objective: "Do it", Criteria: []string{"It works."}})
	require.NoError(t, err)
	created, _ := domain.CreateTask(id, "p1", contract, at)
	ready, _, err := created.MakeReady(at)
	require.NoError(t, err)
	active, _, err := ready.Start("dinesh", "run-1", domain.NewPin([]domain.RootCommit{{Root: "r1", Commit: base}, {Root: "r2", Commit: base}, {Root: "r3", Commit: base}}), at)
	require.NoError(t, err)
	return task.Snapshot{Projects: []domain.Project{project}, Tasks: []domain.Task{active}}, id, base
}

func TestRead_ReadsTheWorkingFolderOfEachRepositoryRootOfTheTaskTheyAreWorkingOn(t *testing.T) {
	snapshot, id, base := working(t)
	asked := map[string]domain.GitHash{}

	view, err := monitor.New(board{snapshot}, diffs{asked}).Read(t.Context(), "dinesh")

	require.NoError(t, err)
	require.Equal(t, id, view.Task)
	require.Equal(t, map[string]domain.GitHash{"/work/repo/.scv/worktrees/" + id.String(): base, "/work/other/.scv/worktrees/" + id.String(): base}, asked, "a folder root has no worktree to read")
	require.Len(t, view.Roots, 2)
	require.Equal(t, "a.go", view.Roots[0].Files[0].Path)
}

func TestRead_SomeoneWithNoTaskInProgressHasNothingToShow(t *testing.T) {
	snapshot, _, _ := working(t)
	asked := map[string]domain.GitHash{}

	view, err := monitor.New(board{snapshot}, diffs{asked}).Read(t.Context(), "jared")

	require.NoError(t, err)
	require.Equal(t, monitor.View{}, view)
	require.Empty(t, asked)
}
