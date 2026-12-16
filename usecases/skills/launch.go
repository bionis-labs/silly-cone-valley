package skills

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const userRunKey = "disable-model-invocation"

type OwnerSkills interface {
	Dir() string
	Names(ctx context.Context) ([]string, error)
}

func (s *Service) WithOwnerSkills(owner OwnerSkills) *Service {
	s.owner = owner
	return s
}

func (s *Service) ownerNames(ctx context.Context) []string {
	if s.owner == nil {
		return nil
	}
	names, err := s.owner.Names(ctx)
	if err != nil {
		s.log.WarnContext(ctx, "skills: the owner's skills could not be listed, none is hidden", "error", err)
		return nil
	}
	return names
}

func (s *Service) launchOf(ctx context.Context, persona domain.PersonaID, role domain.Role) (domain.SkillLaunch, []Entry, error) {
	entries, err := s.library.Entries(ctx)
	if err != nil {
		return domain.SkillLaunch{}, nil, fmt.Errorf("skills: read the library: %w", err)
	}
	choices, err := s.loadChoices(ctx)
	if err != nil {
		return domain.SkillLaunch{}, nil, err
	}
	owned := s.ownerNames(ctx)
	candidates := candidatesOf(entries)
	library := make([]domain.SkillID, len(candidates))
	for i, c := range candidates {
		library[i] = c.ID
	}
	for _, name := range owned {
		id, err := domain.ParseSkillID(name)
		if err == nil && !slices.Contains(library, id) {
			candidates = append(candidates, domain.SkillCandidate{ID: id})
		}
	}
	return domain.LaunchSkills(choices.Enabled(persona, role, candidates), library, owned), entries, nil
}

func (s *Service) HiddenSkills(ctx context.Context, persona domain.PersonaID, role domain.Role) ([]string, error) {
	launch, _, err := s.launchOf(ctx, persona, role)
	return launch.Hidden, err
}

func (s *Service) userRun(id domain.SkillID, entries []Entry) bool {
	for _, c := range s.catalog {
		if c.Ref.Name() == id && c.UserRun {
			return true
		}
	}
	return slices.ContainsFunc(entries, func(e Entry) bool {
		return e.usable() && e.ID() == id && slices.Contains(e.Skill.Ignored(), userRunKey)
	})
}

func (s *Service) recommendedIn(launch domain.SkillLaunch, entries []Entry, copies string, allByPath bool) []domain.RecommendedSkill {
	out := make([]domain.RecommendedSkill, 0, len(launch.Global)+len(launch.Copy))
	for _, id := range launch.Global {
		r := domain.RecommendedSkill{ID: id}
		if allByPath || s.userRun(id, entries) {
			r.Path = filepath.Join(s.owner.Dir(), id.String(), "SKILL.md")
		}
		out = append(out, r)
	}
	for _, id := range launch.Copy {
		r := domain.RecommendedSkill{ID: id}
		if allByPath || s.userRun(id, entries) {
			r.Path = filepath.Join(copies, domain.RunSkillsFolderName, id.String(), "SKILL.md")
		}
		out = append(out, r)
	}
	return out
}
