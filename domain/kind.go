package domain

import (
	"cmp"
	"maps"
	"slices"
	"strings"
)

type TaskKind string

const (
	KindCode     TaskKind = "code"
	KindDocument TaskKind = "document"
	KindResearch TaskKind = "research"
)

var kindRoles = map[TaskKind][]Role{
	KindCode:     {RoleBuilder, RoleQA, RoleDevops, RoleUX},
	KindDocument: {RoleArchitect, RoleBuilder, RolePM, RoleQA, RoleLegal, RoleGrowth, RoleDevops, RoleUX},
	KindResearch: {RoleResearcher, RolePM, RoleGrowth, RoleLegal, RoleUX},
}

func ParseTaskKind(s string) (TaskKind, error) {
	kind := TaskKind(cmp.Or(s, string(KindCode)))
	if _, known := kindRoles[kind]; !known {
		return "", invalid("kind", "must be code, document or research")
	}
	return kind, nil
}

func TaskKinds() []TaskKind { return slices.Sorted(maps.Keys(kindRoles)) }

func WorkingRoles() []Role {
	var roles []Role
	for _, kind := range TaskKinds() {
		for _, role := range kindRoles[kind] {
			if !slices.Contains(roles, role) {
				roles = append(roles, role)
			}
		}
	}
	return roles
}

func (k TaskKind) String() string { return string(k) }

func (k TaskKind) Roles() []Role { return slices.Clone(kindRoles[k]) }

func (k TaskKind) InRepository() bool { return k == KindCode || k == KindDocument }

func (k TaskKind) roleRule() string {
	switch k {
	case KindDocument:
		return "a document task is written by " + k.RolesPhrase()
	case KindResearch:
		return "a research task is done by " + k.RolesPhrase()
	}
	return "a code task is built by " + k.RolesPhrase()
}

func (k TaskKind) RolesPhrase() string {
	names := make([]string, len(kindRoles[k]))
	for i, role := range kindRoles[k] {
		names[i] = role.Indefinite()
	}
	return joinOr(names)
}

func joinOr(items []string) string {
	if len(items) < 2 {
		return strings.Join(items, "")
	}
	return strings.Join(items[:len(items)-1], ", ") + " or " + items[len(items)-1]
}

func RolesByKindSentence() string {
	var parts []string
	for _, kind := range TaskKinds() {
		parts = append(parts, kind.String()+": "+strings.Join(roleNames(kindRoles[kind]), ", "))
	}
	return "Who can take which kind of task: " + strings.Join(parts, "; ") + "."
}

func roleNames(roles []Role) []string {
	names := make([]string, len(roles))
	for i, r := range roles {
		names[i] = r.String()
	}
	return names
}

func (k TaskKind) unlessCode() TaskKind {
	if k == KindCode {
		return ""
	}
	return k
}
