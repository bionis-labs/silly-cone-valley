package domain_test

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestParseTaskKind_NamesTheThreeKindsAndAnEmptyKindIsCode(t *testing.T) {
	for text, want := range map[string]domain.TaskKind{
		"": domain.KindCode, "code": domain.KindCode, "document": domain.KindDocument, "research": domain.KindResearch,
	} {
		kind, err := domain.ParseTaskKind(text)

		require.NoError(t, err, text)
		require.Equal(t, want, kind, text)
	}
}

func TestParseTaskKind_RefusesAnythingElseWithTheFieldNamed(t *testing.T) {
	for _, text := range []string{"Code", " code", "docs", "analysis", "code ", "\x00"} {
		_, err := domain.ParseTaskKind(text)

		require.ErrorIs(t, err, domain.ErrInvalid, text)
		require.Contains(t, err.Error(), "kind", text)
	}
}

func TestTaskKind_StringIsTheWireName(t *testing.T) {
	require.Equal(t, "code", domain.KindCode.String())
	require.Equal(t, "document", domain.KindDocument.String())
	require.Equal(t, "research", domain.KindResearch.String())
}

func TestWorkingRoles_AreEveryRoleSomeKindIsDoneBy(t *testing.T) {
	require.Equal(t, []domain.Role{domain.RoleBuilder, domain.RoleQA, domain.RoleDevops, domain.RoleUX, domain.RoleArchitect, domain.RolePM, domain.RoleLegal, domain.RoleGrowth, domain.RoleResearcher}, domain.WorkingRoles())
	for _, kind := range []domain.TaskKind{domain.KindCode, domain.KindDocument, domain.KindResearch} {
		for _, role := range kind.Roles() {
			require.Contains(t, domain.WorkingRoles(), role, kind)
		}
	}
}

func TestTaskKind_RolesAreWhoDoesTheKind(t *testing.T) {
	require.Equal(t, []domain.Role{domain.RoleBuilder, domain.RoleQA, domain.RoleDevops, domain.RoleUX}, domain.KindCode.Roles())
	require.Equal(t, []domain.Role{domain.RoleArchitect, domain.RoleBuilder, domain.RolePM, domain.RoleQA, domain.RoleLegal, domain.RoleGrowth, domain.RoleDevops, domain.RoleUX}, domain.KindDocument.Roles())
	require.Equal(t, []domain.Role{domain.RoleResearcher, domain.RolePM, domain.RoleGrowth, domain.RoleLegal, domain.RoleUX}, domain.KindResearch.Roles())
}

func TestKindRoles_MatchTheGoldenTheFrontendReads(t *testing.T) {
	var lines []string
	for _, kind := range []domain.TaskKind{domain.KindCode, domain.KindDocument, domain.KindResearch} {
		names := make([]string, 0)
		for _, role := range kind.Roles() {
			names = append(names, role.String())
		}
		lines = append(lines, kind.String()+": "+strings.Join(names, " "))
	}
	golden, err := os.ReadFile("testdata/kind_roles.txt")

	require.NoError(t, err)
	require.Equal(t, strings.Join(lines, "\n")+"\n", string(golden))
}

func TestKindRoles_EveryRoleIsKnownEveryWorkingRoleTakesAKindAndTheFitIsExactlyTheTable(t *testing.T) {
	for _, role := range domain.WorkingRoles() {
		_, err := domain.ParseRole(role.String())
		require.NoError(t, err, role)
	}
	for _, role := range domain.Roles() {
		takes := 0
		for _, kind := range []domain.TaskKind{domain.KindCode, domain.KindDocument, domain.KindResearch} {
			if slices.Contains(kind.Roles(), role) {
				takes++
			}
		}
		require.Equal(t, slices.Contains(domain.WorkingRoles(), role), takes > 0, role)
	}
	for _, role := range []domain.Role{domain.RoleHost, domain.RoleReviewer} {
		require.NotContains(t, domain.WorkingRoles(), role)
	}
}

func TestRolesByKindSentence_ListsTheTable(t *testing.T) {
	require.Equal(t, "Who can take which kind of task: code: builder, qa, devops, ux; document: architect, builder, pm, qa, legal, growth, devops, ux; research: researcher, pm, growth, legal, ux.", domain.RolesByKindSentence())
}

func TestRoleIndefinite_ReadsAsAPersonWouldSayIt(t *testing.T) {
	for role, want := range map[domain.Role]string{
		domain.RoleArchitect: "an architect", domain.RolePM: "a PM", domain.RoleQA: "a QA engineer", domain.RoleBuilder: "a builder",
		domain.RoleLegal: "a lawyer", domain.RoleGrowth: "a growth lead", domain.RoleDevops: "a devops engineer", domain.RoleUX: "a UX designer",
		domain.RoleResearcher: "a researcher", domain.RoleReviewer: "a reviewer",
	} {
		require.Equal(t, want, role.Indefinite())
	}
}

func TestTaskKind_RolesCannotBeChangedThroughTheAnswer(t *testing.T) {
	roles := domain.KindDocument.Roles()
	roles[0] = domain.RoleHost

	require.Equal(t, domain.RoleArchitect, domain.KindDocument.Roles()[0])
}

func TestTaskKind_OnlyCodeAndDocumentsLiveInTheRepository(t *testing.T) {
	require.True(t, domain.KindCode.InRepository())
	require.True(t, domain.KindDocument.InRepository())
	require.False(t, domain.KindResearch.InRepository())
}

func TestTaskKind_AnUnknownKindHasNoRolesAndNoRepository(t *testing.T) {
	require.Empty(t, domain.TaskKind("poetry").Roles())
	require.False(t, domain.TaskKind("poetry").InRepository())
}
