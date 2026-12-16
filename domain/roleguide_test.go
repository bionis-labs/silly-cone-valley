package domain_test

import (
	"flag"
	"os"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

var updateTeamGuidance = flag.Bool("update-team-guidance", false, "rewrite testdata/team_guidance.txt")

var colleagueGateway = []string{"mcp__scv__owner_ask", "mcp__scv__colleague_ask", "mcp__scv__colleague_answer", "mcp__scv__work_submit", "mcp__scv__work_request"}

func TestRoleGuides_EveryRoleHasOneLineUnderTheLimit(t *testing.T) {
	for _, role := range domain.Roles() {
		guide := role.Guide()
		require.NotEmpty(t, guide, role)
		require.NotContains(t, guide, "\n", role)
		require.LessOrEqual(t, utf8.RuneCountInString(guide), 110, role)
	}
}

func TestRoleKinds_FollowTheKindTable(t *testing.T) {
	require.Equal(t, []domain.TaskKind{domain.KindCode, domain.KindDocument, domain.KindResearch}, domain.RoleUX.Kinds())
	require.Equal(t, []domain.TaskKind{domain.KindDocument, domain.KindResearch}, domain.RoleLegal.Kinds())
	require.Empty(t, domain.RoleHost.Kinds())
	require.Empty(t, domain.RoleReviewer.Kinds())
}

func TestTeamGuidance_IsEmptyWithoutTheColleagueTool(t *testing.T) {
	require.Empty(t, domain.TeamGuidance([]string{"mcp__scv__owner_ask"}, nil, domain.RoleBuilder))
	require.Empty(t, domain.TeamGuidance(nil, map[domain.Role]int{domain.RoleUX: 1}, domain.RoleBuilder))
}

func TestTeamGuidance_MatchesTheGolden(t *testing.T) {
	got := domain.TeamGuidance(colleagueGateway, map[domain.Role]int{domain.RoleBuilder: 2, domain.RoleUX: 1, domain.RoleHost: 1}, domain.RoleBuilder) + "\n"
	if *updateTeamGuidance {
		require.NoError(t, os.WriteFile("testdata/team_guidance.txt", []byte(got), 0o644))
	}
	want, err := os.ReadFile("testdata/team_guidance.txt")
	require.NoError(t, err, "run: go test ./domain -run TeamGuidance -update-team-guidance")
	require.Equal(t, string(want), got)
}

func TestTeamGuidance_StaysUnderTheLimitWhetherEveryRoleOrNoneIsStaffed(t *testing.T) {
	full := map[domain.Role]int{}
	for _, role := range domain.Roles() {
		full[role] = 16
	}
	for _, counts := range []map[domain.Role]int{full, {}} {
		require.LessOrEqual(t, utf8.RuneCountInString(domain.TeamGuidance(colleagueGateway, counts, domain.RoleBuilder)), 2200)
	}
}

func TestTeamGuidance_MarksTheOwnRoleAndSaysNobodyYet(t *testing.T) {
	text := domain.TeamGuidance(colleagueGateway, map[domain.Role]int{domain.RoleBuilder: 1}, domain.RoleBuilder)
	require.Contains(t, text, "- builder (1 on the floor, you): ")
	require.Contains(t, text, "- legal (nobody yet, asking waits for a hire): ")
	require.NotContains(t, domain.TeamGuidance(colleagueGateway, nil, domain.RoleBuilder), "on the floor")
}

func TestTeamGuidance_NamesTheOtherToolsOnlyWhenTheRunHoldsThem(t *testing.T) {
	bare := domain.TeamGuidance([]string{"mcp__scv__colleague_ask"}, nil, domain.RoleBuilder)
	require.NotContains(t, bare, "consult")
	require.NotContains(t, bare, "work_request")
	full := domain.TeamGuidance(colleagueGateway, nil, domain.RoleBuilder)
	require.Contains(t, full, "consult on mcp__scv__work_submit")
	require.Contains(t, full, "mcp__scv__work_request")
	require.False(t, strings.HasSuffix(full, "\n"))
}

func TestTeamGuidance_TheHostIsNotToldToAskTheHostForWork(t *testing.T) {
	gateway := []string{"mcp__scv__colleague_ask", "mcp__scv__work_request"}

	require.Contains(t, domain.TeamGuidance(gateway, nil, domain.RoleBuilder), "work_request")
	require.NotContains(t, domain.TeamGuidance(gateway, nil, domain.RoleHost), "work_request")
}
