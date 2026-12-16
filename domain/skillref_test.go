package domain_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const goodCommit = "9af7bfd0bc47fdad43c2eaa7a43cd13918e7aaef"

func TestParseSkillRef_AcceptsAGithubFolderAtAFullCommitAndRefusesTheRest(t *testing.T) {
	ref, err := domain.ParseSkillRef("ab-test-analysis", "phuryn/pm-skills", "pm-data-analytics/skills/ab-test-analysis", goodCommit)
	require.NoError(t, err)
	require.Equal(t, domain.SkillID("ab-test-analysis"), ref.Name())
	require.Equal(t, "phuryn/pm-skills", ref.Source())
	require.Equal(t, "pm-data-analytics/skills/ab-test-analysis", ref.Path())
	require.Equal(t, goodCommit, ref.Commit())

	_, err = domain.ParseSkillRef("humanizer", "blader/humanizer", ".", goodCommit)
	require.NoError(t, err, "a skill at the top of its repository has the path .")

	cases := map[string][4]string{
		"a bad name":          {"Not A Slug", "a/b", "p", goodCommit},
		"no owner":            {"x", "repo", "p", goodCommit},
		"a url":               {"x", "https://github.com/a/b", "p", goodCommit},
		"a deep source":       {"x", "a/b/c", "p", goodCommit},
		"a dotted owner":      {"x", "../b", "p", goodCommit},
		"an empty path":       {"x", "a/b", "", goodCommit},
		"a leading slash":     {"x", "a/b", "/p", goodCommit},
		"a parent step":       {"x", "a/b", "p/../q", goodCommit},
		"a backslash":         {"x", "a/b", `p\q`, goodCommit},
		"an empty segment":    {"x", "a/b", "p//q", goodCommit},
		"a short commit":      {"x", "a/b", "p", goodCommit[:39]},
		"an upper-case hash":  {"x", "a/b", "p", strings.ToUpper(goodCommit)},
		"a branch name":       {"x", "a/b", "p", "main"},
		"a control character": {"x", "a/b", "p\nq", goodCommit},
	}
	for name, c := range cases {
		_, err := domain.ParseSkillRef(c[0], c[1], c[2], c[3])
		require.Error(t, err, name)
	}
}

func TestNewCatalogueSkill_TheDescriptionIsOneToThreeHundredCharacters(t *testing.T) {
	ref, err := domain.ParseSkillRef("x", "a/b", "p", goodCommit)
	require.NoError(t, err)
	_, err = domain.NewCatalogueSkill(ref, false, strings.Repeat("é", domain.MaxCatalogueDescription))
	require.NoError(t, err)
	_, err = domain.NewCatalogueSkill(ref, false, strings.Repeat("é", domain.MaxCatalogueDescription+1))
	require.Error(t, err)
	_, err = domain.NewCatalogueSkill(ref, false, "")
	require.Error(t, err)
}
