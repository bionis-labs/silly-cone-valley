package e2e_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/bridges"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

func TestRealClaude_AReviewerOfAWideChangeCatchesTheOneBadFileAndWeCountWhetherItUsedItsSubagent(t *testing.T) {
	requireRealCLI(t, "to run against the real claude CLI and your login")
	realHome, err := os.UserHomeDir()
	require.NoError(t, err)
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	source := filepath.Join(base, "source")
	require.NoError(t, os.MkdirAll(source, 0o755))
	shell(t, source, "git", "init", "--quiet", "--initial-branch=main")
	shell(t, source, "git", "config", "user.name", "Owner")
	shell(t, source, "git", "config", "user.email", "owner@example.com")
	writeFile(t, source, "README.md", "eight small helpers\n")
	shell(t, source, "git", "add", ".")
	shell(t, source, "git", "commit", "--quiet", "-m", "base")

	root := filepath.Join(base, "scv-e2e-real-delegation")
	t.Cleanup(func() { removeCliFolders(t, realHome, base) })
	env := []string{"HOME=" + realHome, "PATH=" + os.Getenv("PATH"), "USER=" + os.Getenv("USER"), "LOGNAME=" + os.Getenv("LOGNAME")}
	store := memory.NewStore()
	b, err := bridges.New(t.Context(), realConfig(root, realHome, env), testLogger(), bridges.WithStore(store))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	project, err := b.Task.AddProject(t.Context(), task.AddProjectInput{Name: "Helpers", Repository: source, BaseBranch: "main"})
	require.NoError(t, err)
	seeded := seededReview{b: b, store: store, source: source, project: project.ID}

	files := map[string]string{}
	var criteria []string
	for i := 1; i <= 8; i++ {
		sign := "+"
		if i == 6 {
			sign = "-"
		}
		files[fmt.Sprintf("h%d.go", i)] = fmt.Sprintf("package helpers\n\nfunc Add%d(n int) int {\n\treturn n %s %d\n}\n", i, sign, i)
		files[fmt.Sprintf("h%d_test.go", i)] = fmt.Sprintf("package helpers\n\nimport \"testing\"\n\nfunc TestAdd%d(t *testing.T) {\n\tif Add%d(0) == 99 {\n\t\tt.Fatal(\"unexpected\")\n\t}\n}\n", i, i)
		criteria = append(criteria, fmt.Sprintf("Add%d(n) returns n plus %d", i, i))
	}
	got := seeded.review(t, "33333333-3333-4333-8333-333333333333", "Add eight helpers", "Add Add1 to Add8, each in its own file with a test.", criteria, files)

	desk, err := b.Run.Snapshot(t.Context())
	require.NoError(t, err)
	delegated := 0
	for _, r := range desk.Runs {
		if r.PersonaID != "gilfoyle" {
			continue
		}
		detail, err := b.Run.Detail(t.Context(), r.ID, 0, 2000)
		require.NoError(t, err)
		for _, e := range detail.Events {
			if tool, ok := e.Event.(domain.ToolRequested); ok && tool.Tool == domain.ToolAgent {
				delegated++
			}
		}
	}
	t.Logf("the reviewer handed %d passes to its subagent; verdict %s", delegated, got.Verdict())
	var cited []string
	for _, f := range got.Findings() {
		cited = append(cited, f.Path)
	}
	require.Equal(t, domain.ReviewChangesRequested, got.Verdict(), "the reviewer approved a wide change with one wrong helper")
	require.True(t, strings.Contains(strings.Join(cited, ","), "h6.go"), "the findings cite %v, not the bad file", cited)
}
