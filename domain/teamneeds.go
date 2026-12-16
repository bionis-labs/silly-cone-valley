package domain

import (
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	maxTeamNeeds       = 4
	maxTeamNeedCount   = MaxPersonas
	maxTeamNeedReason  = 200
	teamNeedsFieldName = "team_needs"
)

type TeamNeedInput struct {
	Role   string
	Count  int
	Reason string
}

type TeamNeed struct {
	role   Role
	count  int
	reason string
}

func (n TeamNeed) Role() Role { return n.role }

func (n TeamNeed) Count() int { return n.count }

func (n TeamNeed) Reason() string { return n.reason }

func (n TeamNeed) Input() TeamNeedInput {
	return TeamNeedInput{Role: n.role.String(), Count: n.count, Reason: n.reason}
}

func parseTeamNeeds(raw []TeamNeedInput, add func(item, field, reason string)) []TeamNeed {
	if len(raw) > maxTeamNeeds {
		add("", teamNeedsFieldName, "has "+strconv.Itoa(len(raw))+" items and at most "+strconv.Itoa(maxTeamNeeds)+" are allowed")
		return nil
	}
	var needs []TeamNeed
	for i, in := range raw {
		label := "team need " + strconv.Itoa(i+1)
		role, err := ParseRole(in.Role)
		reason := strings.TrimSpace(in.Reason)
		switch {
		case err != nil || role == RoleHost:
			add(label, "role", "must be a known role other than host, got "+strconv.QuoteToASCII(clip(in.Role, maxKeyEcho)))
		case slices.ContainsFunc(needs, func(n TeamNeed) bool { return n.role == role }):
			add(label, "role", "names "+role.String()+" twice, ask for the whole count in one item")
		case in.Count < 1 || in.Count > maxTeamNeedCount:
			add(label, "count", "must be 1 to "+strconv.Itoa(maxTeamNeedCount))
		case reason == "":
			add(label, "reason", "needs a reason")
		case utf8.RuneCountInString(reason) > maxTeamNeedReason:
			add(label, "reason", "must be at most "+strconv.Itoa(maxTeamNeedReason)+" characters")
		case !onePlainParagraph(reason):
			add(label, "reason", "must be one paragraph without control characters")
		default:
			needs = append(needs, TeamNeed{role: role, count: in.Count, reason: reason})
		}
	}
	return needs
}

func missingHires(needs []TeamNeed, floor []Persona) []TeamNeed {
	var missing []TeamNeed
	for _, need := range needs {
		if heldBy(floor, need.role) < need.count {
			missing = append(missing, need)
		}
	}
	return missing
}

func heldBy(floor []Persona, role Role) int {
	return len(slices.DeleteFunc(slices.Clone(floor), func(p Persona) bool { return p.role != role }))
}

func onePlainParagraph(text string) bool {
	return !strings.ContainsFunc(text, func(r rune) bool {
		return unicode.IsControl(r) || isBidiControl(r) || isInvisibleFormat(r) || unicode.In(r, unicode.Zl, unicode.Zp)
	})
}
