package e2e_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/bridges"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

const usersService = `package main

import (
	"net/http"
	"os"
)

func main() {
	store := newStore()
	http.HandleFunc("/users", store.list)
	http.HandleFunc("/admin/users", requireAdmin(store.list))
	http.ListenAndServe(":8080", nil)
}

func requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+os.Getenv("ADMIN_TOKEN") {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		next(w, r)
	}
}
`

const usersStore = `package main

import (
	"encoding/json"
	"net/http"
	"sync"
)

type user struct {
	ID    string
	Email string
}

type store struct {
	mu       sync.Mutex
	users    map[string]user
	sessions map[string]string
}

func newStore() *store {
	return &store{users: map[string]user{}, sessions: map[string]string{}}
}

func (s *store) list(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	json.NewEncoder(w).Encode(s.users)
}
`

func TestRealClaude_TheHostChoosesReviewLevelsByRiskForARiskyGoalAndATypoGoal(t *testing.T) {
	requireRealCLI(t, "to run two real planning runs against the real claude CLI and your login")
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
	writeFile(t, source, "README.md", "# Users\n\nA small HTTP service that keeps users and their sessions in memory.\nThe service will recieve requests on port 8080.\n")
	writeFile(t, source, "go.mod", "module users\n\ngo 1.24\n")
	writeFile(t, source, "main.go", usersService)
	writeFile(t, source, "store.go", usersStore)
	shell(t, source, "git", "add", ".")
	shell(t, source, "git", "commit", "--quiet", "-m", "base")

	root := filepath.Join(base, "scv-e2e-real-planlevels")
	t.Cleanup(func() { removeCliFolders(t, realHome, base) })
	env := []string{"HOME=" + realHome, "PATH=" + os.Getenv("PATH"), "USER=" + os.Getenv("USER"), "LOGNAME=" + os.Getenv("LOGNAME")}
	b, err := bridges.New(t.Context(), realConfig(root, realHome, env), testLogger(), bridges.WithStore(memory.NewStore()))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	project, err := b.Task.AddProject(t.Context(), task.AddProjectInput{Name: "Users", Repository: source, BaseBranch: "main"})
	require.NoError(t, err)
	_, err = b.Goal.SetAutoApproval(t.Context(), goal.SetAutoApprovalInput{ProjectID: project.ID, Settings: domain.AutoApprovalSettingsInput{MaxItems: 12, MaxSize: "L", Kinds: []string{"code", "document"}}})
	require.NoError(t, err)

	seen := map[string]bool{}
	plan := func(name, brief string) goal.GoalView {
		started := time.Now()
		submitted, err := b.Goal.Submit(t.Context(), project.ID, brief)
		require.NoError(t, err)
		var view goal.GoalView
		eventually.Until(t, func() bool {
			view, err = b.Goal.Get(t.Context(), submitted.ID)
			return err == nil && (view.State == "proposed" || view.Problem != "" || view.Answered)
		}, 10*time.Minute, time.Second)
		t.Logf("%s: planning took %s, state %s, problem %q", name, time.Since(started).Round(time.Second), view.State, view.Problem)

		desk, err := everyRun(t, b.Run)
		require.NoError(t, err)
		for _, r := range desk.Runs {
			if seen[r.ID] {
				continue
			}
			seen[r.ID] = true
			t.Cleanup(func() { removeCliFolders(t, realHome, r.Workspace) })
			detail, err := b.Run.Detail(t.Context(), r.ID, 0, 1000)
			require.NoError(t, err)
			calls := map[string]string{}
			proposes := 0
			for _, e := range detail.Events {
				switch ev := e.Event.(type) {
				case domain.ToolRequested:
					calls[ev.ToolUseID] = ev.Tool
					if ev.Tool == "mcp__scv__plan_propose" {
						proposes++
					}
					t.Logf("%s: the host called %s", name, ev.Tool)
				case domain.ToolCompleted:
					if ev.IsError {
						t.Logf("%s: %s ended in an error (a refusal, or the stop that follows a hand-in)", name, calls[ev.ToolUseID])
					}
				case domain.RunMessage:
					if ev.Role == domain.RoleAssistant {
						t.Logf("%s: host said: %s", name, strings.TrimSpace(ev.Text))
					}
				}
			}
			t.Logf("%s: run %s on %s: %d plan_propose calls; each but the one taken was refused", name, r.ID, r.Model, proposes)
		}
		require.Equal(t, "proposed", view.State, "%s: the host did not propose a plan: %s", name, view.Problem)
		t.Logf("%s: rationale: %s", name, view.Plan.Rationale)
		for _, item := range view.Plan.Items {
			t.Logf("%s: item %s [%s %s %s] %s: review %s (%s) %q, consults %v", name, item.Key, item.Role, item.Kind, item.Size, item.Title, item.Review.Level, item.Review.By, item.Review.Reason, item.Review.Consults)
			require.Equal(t, "host", item.Review.By, item.Key)
			require.NotEmpty(t, item.Review.Reason, item.Key)
		}
		return view
	}

	risky := plan("risky", "Add DELETE /admin/users/{id}: it deletes the user and every session of that user. Only a caller with the admin token may call it; anyone else gets 403.")
	typo := plan("typo", "Fix the typo in README.md: \"recieve\" should be \"receive\".")

	require.True(t, slices.ContainsFunc(risky.Plan.Items, func(item goal.PlanItemView) bool { return item.Review.Level == "full" }),
		"a goal that deletes data behind an admin check has at least one task at the full review")
	require.False(t, slices.ContainsFunc(typo.Plan.Items, func(item goal.PlanItemView) bool { return item.Review.Level == "full" }),
		"a README typo gets no full review")
}
