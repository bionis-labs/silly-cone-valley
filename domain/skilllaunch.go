package domain

import (
	"slices"
	"strings"
)

type SkillLaunch struct {
	Copy   []SkillID
	Global []SkillID
	Hidden []string
}

func LaunchSkills(enabled, library []SkillID, owned []string) SkillLaunch {
	var out SkillLaunch
	for _, id := range enabled {
		switch {
		case slices.Contains(owned, id.String()):
			out.Global = append(out.Global, id)
		case slices.Contains(library, id):
			out.Copy = append(out.Copy, id)
		}
	}
	for _, name := range owned {
		if !slices.ContainsFunc(enabled, func(id SkillID) bool { return id.String() == name }) {
			out.Hidden = append(out.Hidden, name)
		}
	}
	slices.Sort(out.Hidden)
	out.Hidden = slices.Compact(out.Hidden)
	return out
}

type SkillOfferMode int

const SkillsByPath SkillOfferMode = 1

type RecommendedSkill struct {
	ID   SkillID
	Path string
}

func (r RecommendedSkill) line() string {
	if r.Path == "" {
		return "- " + r.ID.String()
	}
	return "- " + r.ID.String() + ": " + r.Path
}

func SkillsSection(run RunID, recommended []RecommendedSkill) string {
	if len(recommended) == 0 {
		return ""
	}
	lines := make([]string, len(recommended))
	for i, r := range recommended {
		lines[i] = r.line()
	}
	return "===== SKILLS " + run.String() + " BEGIN =====\nSkills recommended for you:\n" + strings.Join(lines, "\n") +
		"\nA skill listed with a path is read by that path and followed; a skill without a path is called with the Skill tool. Use the one that matches your task. Open your first reply with \"Loaded: ...\" naming the skills you loaded, or \"Loaded: none.\"\n===== SKILLS " + run.String() + " END ====="
}
