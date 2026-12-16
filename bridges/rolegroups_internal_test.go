package bridges

import (
	"flag"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/domain"
)

var updateRoleGroups = flag.Bool("update-role-groups", false, "rewrite testdata/role_groups.txt")

func switchesAffecting(role domain.Role) []string {
	base := config.Defaults("", "")
	base.BuilderMemory, base.BuilderCompact, base.ReviewerMemory, base.ResearchMemory = true, true, true, true
	var keys []string
	flips := []struct {
		key    string
		change func(*config.Config)
	}{
		{"memory_builder", func(c *config.Config) { c.BuilderMemory = false }},
		{"compact_builder", func(c *config.Config) { c.BuilderCompact = false }},
		{"memory_reviewer", func(c *config.Config) { c.ReviewerMemory = false }},
	}
	for _, flip := range flips {
		changed := base
		flip.change(&changed)
		if freshTasks(changed)(role) != freshTasks(base)(role) || compactTasks(changed)(role) != compactTasks(base)(role) {
			keys = append(keys, flip.key)
		}
	}
	if slices.Contains(domain.KindResearch.Roles(), role) {
		keys = append(keys, "memory_research")
	}
	return keys
}

func roleGroupLines(t *testing.T) string {
	t.Helper()
	models := config.Models{Host: "host-model", Builder: "builder-model", Reviewer: "reviewer-model"}
	windows := config.Windows{Host: 1, Builder: 2, Reviewer: 3}
	groupOf := map[string]string{"host-model": "host", "builder-model": "builder", "reviewer-model": "reviewer"}
	windowGroupOf := map[int]string{1: "host", 2: "builder", 3: "reviewer"}
	var lines []string
	for _, role := range domain.Roles() {
		group := groupOf[modelOfRole(models)(role)]
		require.Equal(t, group, windowGroupOf[windowOfRole(windows)(role)], "%s: the model and the window come from the same group", role)
		keys := strings.Join(switchesAffecting(role), ",")
		if keys == "" {
			keys = "-"
		}
		lines = append(lines, fmt.Sprintf("%s\t%s\t%s", role, group, keys))
	}
	return strings.Join(lines, "\n") + "\n"
}

func TestRoleGroups_AreTheOnesTheProfilePageStates(t *testing.T) {
	got := roleGroupLines(t)
	if *updateRoleGroups {
		require.NoError(t, os.WriteFile("testdata/role_groups.txt", []byte(got), 0o644))
	}
	want, err := os.ReadFile("testdata/role_groups.txt")
	require.NoError(t, err, "run: go test ./bridges -run RoleGroups -update-role-groups")
	require.Equal(t, string(want), got)
}

func TestRoleGroups_NameEveryRoleTheTeamHas(t *testing.T) {
	team, err := os.ReadFile("../domain/testdata/default_team.txt")
	require.NoError(t, err)
	var roles []string
	for _, role := range domain.Roles() {
		roles = append(roles, role.String())
	}
	for line := range strings.SplitSeq(strings.TrimSpace(string(team)), "\n") {
		fields := strings.Split(line, "\t")
		require.Contains(t, roles, fields[2], line)
	}
}
