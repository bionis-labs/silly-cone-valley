package domain

import "maps"

type SkillChoices struct {
	by map[PersonaID]map[SkillID]bool
}

func NewSkillChoices(raw map[string]map[string]bool) (SkillChoices, error) {
	c := SkillChoices{}
	for persona, skills := range raw {
		pid, err := ParsePersonaID(persona)
		if err != nil {
			return SkillChoices{}, err
		}
		for skill, on := range skills {
			sid, err := ParseSkillID(skill)
			if err != nil {
				return SkillChoices{}, err
			}
			c = c.With(pid, sid, on)
		}
	}
	return c, nil
}

func (c SkillChoices) Raw() map[string]map[string]bool {
	raw := map[string]map[string]bool{}
	for persona, skills := range c.by {
		inner := map[string]bool{}
		for skill, on := range skills {
			inner[skill.String()] = on
		}
		raw[persona.String()] = inner
	}
	return raw
}

func (c SkillChoices) Choice(persona PersonaID, skill SkillID) (on, chosen bool) {
	on, chosen = c.by[persona][skill]
	return on, chosen
}

func (c SkillChoices) With(persona PersonaID, skill SkillID, on bool) SkillChoices {
	next := SkillChoices{by: maps.Clone(c.by)}
	if next.by == nil {
		next.by = map[PersonaID]map[SkillID]bool{}
	}
	inner := maps.Clone(next.by[persona])
	if inner == nil {
		inner = map[SkillID]bool{}
	}
	inner[skill] = on
	next.by[persona] = inner
	return next
}

func (c SkillChoices) Without(skill SkillID) SkillChoices {
	next := SkillChoices{by: map[PersonaID]map[SkillID]bool{}}
	for persona, skills := range c.by {
		inner := maps.Clone(skills)
		delete(inner, skill)
		if len(inner) > 0 {
			next.by[persona] = inner
		}
	}
	return next
}

type SkillCandidate struct {
	ID      SkillID
	Shipped bool
}

func (c SkillChoices) Enabled(persona PersonaID, role Role, usable []SkillCandidate) []SkillID {
	var on []SkillID
	for _, candidate := range usable {
		chosen, set := c.Choice(persona, candidate.ID)
		if (set && chosen) || (!set && SkillOnByDefault(candidate.ID, role, candidate.Shipped)) {
			on = append(on, candidate.ID)
		}
	}
	return on
}
