package domain

import (
	"fmt"
	"slices"
	"strings"
)

const WorkRequestTool = "work_request"

var roleGuides = map[Role]string{
	RoleHost:       "routes work to the team, knows who is busy, suggests goals to the owner and asks for hires",
	RoleArchitect:  "structure and boundaries, specs and decision records, diagrams of how a system fits together",
	RolePM:         "what to build and why: requirements, priorities, user stories, trade-offs between options",
	RoleBuilder:    "writes and changes code, knows how the code works and what a change would cost",
	RoleQA:         "tests, edge cases and what could break; checks that work does what it claims",
	RoleReviewer:   "reads finished work and gives the verdict: approved, or what must change",
	RoleResearcher: "finds and cites sources, answers what is true, compares options with evidence",
	RoleLegal:      "contracts, licences and compliance questions; reads terms and says what they allow",
	RoleGrowth:     "positioning, copy, channels and metrics: who it is for and how they hear about it",
	RoleDevops:     "builds, pipelines, deploys and infrastructure; why something runs or fails outside the code",
	RoleUX:         "interfaces and user flows, design critique, interface copy and diagrams that explain a thing",
}

func (r Role) Guide() string { return roleGuides[r] }

func (r Role) Kinds() []TaskKind {
	return slices.DeleteFunc(TaskKinds(), func(kind TaskKind) bool { return !slices.Contains(kindRoles[kind], r) })
}

func TeamGuidance(gateway []string, counts map[Role]int, own Role) string {
	if !slices.Contains(gateway, GatewayToolPrefix+ColleagueAskTool) {
		return ""
	}
	var b strings.Builder
	b.WriteString("Who else works in this office, by role. The engine writes this list when your session starts.\n")
	for _, role := range Roles() {
		b.WriteString("- " + role.String() + roleStaffing(role, counts, own) + ": " + role.Guide() + roleTakes(role) + "\n")
	}
	b.WriteString("Ask a role with " + GatewayToolPrefix + ColleagueAskTool + " when its line fits your problem and you are stuck, or when the answer changes what you build. Put every question for one role in one ask.")
	if slices.Contains(gateway, GatewayToolPrefix+"work_submit") {
		b.WriteString(" For a review of your own finished work, name the role in consult on " + GatewayToolPrefix + "work_submit.")
	}
	if own != RoleHost && slices.Contains(gateway, GatewayToolPrefix+WorkRequestTool) {
		b.WriteString(" To get work done by another role, ask the host with " + GatewayToolPrefix + WorkRequestTool + ".")
	}
	return b.String()
}

func roleStaffing(role Role, counts map[Role]int, own Role) string {
	var parts []string
	if counts != nil {
		if counts[role] == 0 {
			parts = append(parts, "nobody yet, asking waits for a hire")
		} else {
			parts = append(parts, fmt.Sprintf("%d on the floor", counts[role]))
		}
	}
	if role == own {
		parts = append(parts, "you")
	}
	if len(parts) == 0 {
		return ""
	}
	return " (" + strings.Join(parts, ", ") + ")"
}

func roleTakes(role Role) string {
	kinds := role.Kinds()
	if len(kinds) == 0 {
		return ""
	}
	names := make([]string, len(kinds))
	for i, kind := range kinds {
		names[i] = kind.String()
	}
	if len(names) == 1 {
		return "; takes " + names[0] + " tasks"
	}
	return "; takes " + strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1] + " tasks"
}
