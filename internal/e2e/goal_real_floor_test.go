package e2e_test

import (
	"fmt"
	"go/ast"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/bridges"
	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

const (
	floorGoalBrief = `Add three shapes to this package, each in its own file with its own test: circle.go with CircleArea(radius float64) float64, square.go with SquareArea(side float64) float64 and triangle.go with TriangleArea(base, height float64) float64. Each shape also adds its lowercase name ("circle", "square", "triangle") as a new line in the list in registry.go. Then add describe.go with Describe() string that returns the registered names joined by ", ", with a test, and document all of it in the README.`

	floorGoalModule = "module example.com/shapes\n\ngo 1.24\n"

	floorGoalRegistry = "package shapes\n\nfunc Registry() []string {\n\treturn []string{\n\t}\n}\n"

	floorGoalRegistryTest = `package shapes

import "testing"

func TestRegistryNamesAreUnique(t *testing.T) {
	t.Parallel()
	seen := map[string]bool{}
	for _, name := range Registry() {
		if seen[name] {
			t.Fatalf("%s is registered twice", name)
		}
		seen[name] = true
	}
}
`

	floorGoalReadme = "# Shapes\n\nA small Go package that keeps a registry of shape names.\n"

	floorModelHostEnv     = "SCV_E2E_MODEL_HOST"
	floorModelBuilderEnv  = "SCV_E2E_MODEL_BUILDER"
	floorModelReviewerEnv = "SCV_E2E_MODEL_REVIEWER"
)

func modelFromEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func funcNames(dir string) (map[string]bool, error) {
	files, names, err := parsedGoFiles(dir)
	if err != nil {
		return nil, err
	}
	found := map[string]bool{}
	for i, file := range files {
		if strings.HasSuffix(names[i], "_test.go") {
			continue
		}
		for _, decl := range file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil {
				found[fn.Name.Name] = true
			}
		}
	}
	return found, nil
}

func registeredNames(dir string) ([]string, error) {
	files, names, err := parsedGoFiles(dir)
	if err != nil {
		return nil, err
	}
	var out []string
	for i, file := range files {
		if names[i] != "registry.go" {
			continue
		}
		ast.Inspect(file, func(n ast.Node) bool {
			if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING {
				if name, err := strconv.Unquote(lit.Value); err == nil {
					out = append(out, name)
				}
			}
			return true
		})
	}
	slices.Sort(out)
	return out, nil
}

func harmlessInWorktree(tool, input string) bool {
	if tool != "Bash" {
		return false
	}
	call, err := domain.ParseToolCall(tool, []byte(input))
	if err != nil {
		return false
	}
	removes := false
	for _, piece := range strings.FieldsFunc(call.Command(), func(r rune) bool { return r == ';' || r == '&' || r == '|' || r == '\n' }) {
		words := strings.Fields(piece)
		if len(words) == 0 {
			continue
		}
		switch words[0] {
		case "rm":
			for _, target := range words[1:] {
				if strings.HasPrefix(target, "-") {
					removes = removes || strings.ContainsAny(target, "rR")
					continue
				}
				if strings.HasPrefix(target, "/") || strings.HasPrefix(target, "~") || strings.HasPrefix(target, "$") || strings.Contains(target, "..") {
					return false
				}
			}
		case "git":
			if len(words) < 2 || (words[1] != "status" && words[1] != "diff" && words[1] != "log") {
				return false
			}
		case "mkdir", "go", "tail", "ls", "cat", "echo":
		default:
			return false
		}
	}
	return removes
}

func answerApprovals(t *testing.T, b *bridges.Bridges) {
	t.Helper()
	var wg sync.WaitGroup
	t.Cleanup(wg.Wait)
	wg.Go(func() {
		asked := map[string]bool{}
		for t.Context().Err() == nil {
			if desk, err := everyRun(t, b.Run); err == nil {
				for _, r := range desk.Runs {
					for _, a := range r.Approvals {
						if asked[a.ID] {
							continue
						}
						asked[a.ID] = true
						decision := "deny"
						if harmlessInWorktree(a.Tool, a.Input) {
							decision = "allow"
						}
						t.Logf("APPROVAL asked by %s (%s, tier %s): %s -> the test answered %s", r.PersonaID, a.Tool, a.Tier, a.Input, decision)
						_ = b.Run.Decide(t.Context(), a.ID, run.DecideInput{Decision: decision, Note: "answered by the proof test in place of the owner"})
					}
				}
			}
			time.Sleep(500 * time.Millisecond)
		}
	})
}

func TestRealClaude_AGoalOfFourTasksRunsInParallelWithADependencyAndAConflictAndEachRoleUsesItsOwnModelTier(t *testing.T) {
	requireRealCLI(t, "to run against the real claude CLI and your login; %s, %s and %s choose the models (default opus, sonnet, opus)", floorModelHostEnv, floorModelBuilderEnv, floorModelReviewerEnv)
	models := config.Models{
		Host:     modelFromEnv(floorModelHostEnv, "opus"),
		Builder:  modelFromEnv(floorModelBuilderEnv, "sonnet"),
		Reviewer: modelFromEnv(floorModelReviewerEnv, "opus"),
	}
	realHome, err := os.UserHomeDir()
	require.NoError(t, err)
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	ghDir := filepath.Join(base, "bin")
	writeFile(t, ghDir, "gh", "#!/bin/sh\nexit 1\n")
	require.NoError(t, os.Chmod(filepath.Join(ghDir, "gh"), 0o755))
	t.Setenv("PATH", ghDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	source := filepath.Join(base, "source")
	require.NoError(t, os.MkdirAll(source, 0o755))
	shell(t, source, "git", "init", "--quiet", "--initial-branch=main")
	shell(t, source, "git", "config", "user.name", "Owner")
	shell(t, source, "git", "config", "user.email", "owner@example.com")
	writeFile(t, source, "go.mod", floorGoalModule)
	writeFile(t, source, "registry.go", floorGoalRegistry)
	writeFile(t, source, "registry_test.go", floorGoalRegistryTest)
	writeFile(t, source, "README.md", floorGoalReadme)
	shell(t, source, "git", "add", ".")
	shell(t, source, "git", "commit", "--quiet", "-m", "base")
	ownerTree, ownerHead, ownerIndex := ownerState(t, source)
	ownerRefs := shell(t, source, "git", "for-each-ref")

	root := filepath.Join(base, "scv-e2e-real-floor")
	t.Cleanup(func() { removeCliFolders(t, realHome, base) })
	env := []string{"HOME=" + realHome, "PATH=" + os.Getenv("PATH"), "USER=" + os.Getenv("USER"), "LOGNAME=" + os.Getenv("LOGNAME")}
	cfg := realConfig(root, realHome, env)
	cfg.Models = models
	cfg.ReviewerMemory = os.Getenv("SCV_E2E_FRESH") != "1"
	cfg.BuilderMemory = os.Getenv("SCV_E2E_FRESH") != "1"
	cfg.BuilderCompact = os.Getenv("SCV_E2E_BUILDER_COMPACT") != "0"
	b, err := bridges.New(t.Context(), cfg, testLogger(), bridges.WithStore(memory.NewStore()))
	require.NoError(t, err)
	require.NoError(t, b.Recover(t.Context()))
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	t.Cleanup(func() { logRunsOfTheGoal(t, b) })
	answerApprovals(t, b)
	project, err := b.Task.AddProject(t.Context(), task.AddProjectInput{Name: "Shapes", Repository: source, BaseBranch: "main"})
	require.NoError(t, err)

	started := time.Now()
	submitted, err := b.Goal.Submit(t.Context(), project.ID, floorGoalBrief)
	require.NoError(t, err)
	var view goal.GoalView
	eventually.Until(t, func() bool {
		view, err = b.Goal.Get(t.Context(), submitted.ID)
		return err == nil && (view.State == "proposed" || view.Problem != "")
	}, 12*time.Minute, time.Second, "the host never answered; is claude logged in?")
	require.Equal(t, "proposed", view.State, "the host did not produce a plan: %s", view.Problem)
	t.Logf("the host (%s) planned in %s: %d tasks", models.Host, time.Since(started).Round(time.Second), len(view.Plan.Items))
	independent, dependent := 0, 0
	for _, item := range view.Plan.Items {
		t.Logf("plan item %s [%s] %s, after %v", item.Key, item.Size, item.Title, item.DependsOnKeys)
		if len(item.DependsOnKeys) == 0 {
			independent++
		} else {
			dependent++
		}
	}
	require.GreaterOrEqual(t, len(view.Plan.Items), 4, "the goal asks for at least four pieces of work")
	require.GreaterOrEqual(t, independent, 2, "at least two tasks can start together")
	require.GreaterOrEqual(t, dependent, 1, "at least one task waits for another")

	approved, err := b.Goal.Approve(t.Context(), submitted.ID)
	require.NoError(t, err)
	require.Equal(t, "running", approved.State)
	approvedAt := time.Now()

	var last string
	loggedReviews := map[string]bool{}
	mostActive, sentBackByMerge := 0, map[string]bool{}
	eventually.Until(t, func() bool {
		view, err = b.Goal.Get(t.Context(), submitted.ID)
		require.NoError(t, err)
		var states []string
		active := 0
		for _, p := range view.Tasks {
			tv, getErr := b.Task.Get(t.Context(), p.Task)
			require.NoError(t, getErr)
			states = append(states, fmt.Sprintf("%s=%s(a%d)", p.Key, tv.State, tv.Attempts))
			if tv.State == "active" {
				active++
			}
			if tv.Merge != "" {
				sentBackByMerge[p.Key] = true
			}
			logNewReviews(t, b, p.Task, p.Key, loggedReviews)
			require.Empty(t, tv.Blocker, "task %s reported a block: %s", p.Key, tv.Blocker)
			require.Empty(t, tv.Stalled, "a check of task %s stalled: %s", p.Key, tv.Stalled)
			require.NotEqual(t, "frozen", tv.State, "task %s froze", p.Key)
			require.LessOrEqual(t, tv.Attempts, 3, "task %s used more than its attempts", p.Key)
			require.False(t, tv.State == "changes_requested" && tv.Attempts >= 3, "task %s used its three attempts and the review still asks for changes", p.Key)
		}
		mostActive = max(mostActive, active)
		if now := strings.Join(states, " "); now != last {
			last = now
			t.Logf("%s after approval: %s", time.Since(approvedAt).Round(time.Second), now)
		}
		return view.State == "ready_to_ship"
	}, 40*time.Minute, time.Second, "the goal did not reach ready_to_ship; the logged states show where it stopped")
	t.Logf("ready to ship %s after approval, %s after the goal was typed; most tasks building at once: %d; sent back by a merge: %v", time.Since(approvedAt).Round(time.Second), time.Since(started).Round(time.Second), mostActive, slices.Sorted(maps.Keys(sentBackByMerge)))
	require.GreaterOrEqual(t, mostActive, 2, "two builders were never working at the same time")

	for _, p := range view.Tasks {
		require.Equal(t, "done", p.State, p.Key)
		receipts, err := b.Task.Receipts(t.Context(), p.Task)
		require.NoError(t, err)
		reviewed := false
		for _, r := range receipts {
			if r.Gate == "review" && r.Review != nil {
				t.Logf("task %s review: %s, %d findings", p.Key, r.Review.Verdict, len(r.Review.Findings))
				reviewed = reviewed || r.Verdict == "pass"
			}
		}
		require.True(t, reviewed, "task %s has an approving review receipt", p.Key)
	}
	goalRef := "refs/heads/scv/goal-" + submitted.ID
	awaitRefs(t, source, ownerRefs+"\n"+shell(t, source, "git", "rev-parse", goalRef)+" commit\t"+goalRef, "the owner's refs are untouched before the ship; the goal branch is the one ref added")
	tree, head, index := ownerState(t, source)
	require.Equal(t, ownerTree, tree, "the owner's working tree is byte for byte what it was")
	require.Equal(t, ownerHead, head)
	require.Equal(t, ownerIndex, index)

	desk, err := everyRun(t, b.Run)
	require.NoError(t, err)
	wantModel := func(persona string) string {
		switch persona {
		case "erlich":
			return models.Host
		case "gilfoyle":
			return models.Reviewer
		}
		return models.Builder
	}
	for _, r := range desk.Runs {
		require.Equal(t, wantModel(r.PersonaID), r.Model, "run of %s used the wrong model tier", r.PersonaID)
	}

	checkout := filepath.Join(base, "result")
	shell(t, base, "git", "clone", "--quiet", "--branch", "scv/goal-"+submitted.ID, source, checkout)
	functions, err := funcNames(checkout)
	require.NoError(t, err)
	for _, name := range []string{"CircleArea", "SquareArea", "TriangleArea", "Describe", "Registry"} {
		require.True(t, functions[name], "the goal branch has no function %s", name)
	}
	names, err := registeredNames(checkout)
	require.NoError(t, err)
	require.Equal(t, []string{"circle", "square", "triangle"}, names, "all three shapes are in the registry after the conflicts were resolved")
	shell(t, checkout, "go", "vet", "./...")
	shell(t, checkout, "go", "test", "./...")
	readme, err := os.ReadFile(filepath.Join(checkout, "README.md"))
	require.NoError(t, err)
	for _, word := range []string{"Circle", "Square", "Triangle", "Describe"} {
		require.Contains(t, string(readme), word, "the README documents %s", word)
	}
}

func TestHarmlessInWorktree_OnlyARecursiveRemoveOfAFolderInsideTheWorktreeIsHarmless(t *testing.T) {
	t.Parallel()
	bash := func(command string) string { return fmt.Sprintf("{%q: %q}", "command", command) }
	for command, want := range map[string]bool{
		"mkdir .tmpgo; go test ./... | tail -5; rm -rf .tmpgo; git status --short": true,
		"rm -rf build dist":    true,
		"rm -rf /":             false,
		"rm -rf ~/.cache":      false,
		"rm -rf ../other":      false,
		"rm -rf $HOME/x":       false,
		"rm -rf x; git push":   false,
		"find . -delete":       false,
		"echo hi | sh -c 'ls'": false,
	} {
		require.Equal(t, want, harmlessInWorktree("Bash", bash(command)), command)
	}
	require.False(t, harmlessInWorktree("Write", `{"file_path":"a"}`))
}

func logNewReviews(t *testing.T, b *bridges.Bridges, taskID, key string, logged map[string]bool) {
	t.Helper()
	receipts, err := b.Task.Receipts(t.Context(), taskID)
	if err != nil {
		return
	}
	for _, r := range receipts {
		if r.Gate != "review" || r.Review == nil || logged[r.ID] {
			continue
		}
		logged[r.ID] = true
		t.Logf("review of %s: %s. Reasoning: %s", key, r.Review.Verdict, r.Review.Reasoning)
		for _, f := range r.Review.Findings {
			t.Logf("  finding [%s] %s %s:%d %s | fix: %s", f.Severity, f.Category, f.Path, f.Line, f.Text, f.Fix)
		}
	}
}
