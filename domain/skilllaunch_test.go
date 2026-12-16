package domain_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestLaunchSkills_TheFourCases(t *testing.T) {
	enabled := []domain.SkillID{"hand-in-your-work", "ponytail", "create-prd"}
	library := []domain.SkillID{"hand-in-your-work", "create-prd"}
	owned := []string{"ponytail", "grilling", "Odd \"name\"\n"}

	got := domain.LaunchSkills(enabled, library, owned)

	require.Equal(t, []domain.SkillID{"hand-in-your-work", "create-prd"}, got.Copy, "a platform skill and a library-only recommendation are copied")
	require.Equal(t, []domain.SkillID{"ponytail"}, got.Global, "a recommended skill the owner has stays on and is not copied")
	require.Equal(t, []string{"Odd \"name\"\n", "grilling"}, got.Hidden, "a global skill off the list is hidden by its exact name")
}

func TestLaunchSkills_ARecommendedSkillProvidedNowhereIsNotNamed(t *testing.T) {
	got := domain.LaunchSkills([]domain.SkillID{"ghost"}, nil, nil)

	require.Empty(t, got.Copy)
	require.Empty(t, got.Global)
	require.Empty(t, got.Hidden)
}

func TestSkillsSection_NamesEachSkillWithAPathOnlyWhenUserRunBetweenMarkersOfTheRun(t *testing.T) {
	section := domain.SkillsSection("run-9", []domain.RecommendedSkill{{ID: "hand-in-your-work"}, {ID: "create-prd", Path: "/h/.claude/skills/create-prd/SKILL.md"}})

	require.Equal(t, "===== SKILLS run-9 BEGIN =====\nSkills recommended for you:\n- hand-in-your-work\n- create-prd: /h/.claude/skills/create-prd/SKILL.md\nA skill listed with a path is read by that path and followed; a skill without a path is called with the Skill tool. Use the one that matches your task. Open your first reply with \"Loaded: ...\" naming the skills you loaded, or \"Loaded: none.\"\n===== SKILLS run-9 END =====", section)
	require.Empty(t, domain.SkillsSection("run-9", nil))
}

func TestSkillsSection_ListsEveryRecommendedSkillWithNoCap(t *testing.T) {
	var recommended []domain.RecommendedSkill
	for i := range 30 {
		recommended = append(recommended, domain.RecommendedSkill{ID: domain.SkillID(fmt.Sprintf("skill-%d", i))})
	}

	require.Equal(t, 30, strings.Count(domain.SkillsSection("r", recommended), "\n- skill-"))
}
