package domain

import (
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	maxRequestWhatRunes = 4000
	maxRequestWhyRunes  = 2000
	maxOpenRequests     = 10
)

type WorkRequest struct {
	what string
	why  string
	role Role
}

func ParseWorkRequest(what, why, role string) (WorkRequest, error) {
	text, err := boundedText("what", what, maxRequestWhatRunes)
	if err != nil {
		return WorkRequest{}, err
	}
	reason := strings.TrimSpace(why)
	if utf8.RuneCountInString(reason) > maxRequestWhyRunes || strings.ContainsRune(reason, 0) {
		return WorkRequest{}, invalid("why", "must be at most "+strconv.Itoa(maxRequestWhyRunes)+" characters without a NUL character")
	}
	request := WorkRequest{what: text, why: reason}
	if strings.TrimSpace(role) == "" {
		return request, nil
	}
	parsed, err := ParseRole(role)
	if err != nil {
		return WorkRequest{}, err
	}
	if parsed == RoleHost {
		return WorkRequest{}, invalid("role", "the host plans the work, name the role that should do it")
	}
	request.role = parsed
	return request, nil
}

func (r WorkRequest) Role() Role { return r.role }

func (r WorkRequest) Brief() (Brief, error) {
	var b strings.Builder
	b.WriteString(r.what)
	if r.role != "" {
		b.WriteString("\n\nWanted: " + r.role.String() + ".")
	}
	if r.why != "" {
		b.WriteString("\n\nWhy: " + r.why)
	}
	return ParseBrief(b.String())
}

func (p Persona) RequestGoal(id SuggestionID, from PersonaID, project ProjectID, brief Brief, at time.Time) (Persona, []Event, error) {
	if p.role != RoleHost {
		return p, nil, conflict("only the host takes requests for work")
	}
	open := 0
	for _, g := range p.suggestions {
		if g.From == from {
			open++
		}
	}
	if open >= maxOpenRequests {
		return p, nil, conflict("you already have " + strconv.Itoa(maxOpenRequests) + " requests waiting for the owner; wait for an answer")
	}
	if len(p.suggestions) >= maxPendingSuggestions {
		return p, nil, conflict("there are already " + strconv.Itoa(maxPendingSuggestions) + " goal suggestions waiting for the owner")
	}
	p.suggestions = append(slices.Clone(p.suggestions), GoalSuggestion{ID: id, Brief: brief, At: at, From: from, Project: project})
	return p, []Event{GoalSuggested{PersonaID: p.id, SuggestionID: id, Brief: brief.String(), From: from, ProjectID: project, At: at}}, nil
}

func (r WorkRequest) CheckAsker(asker Persona) error {
	if asker.role == RoleHost {
		return conflict("you are the host: plan the work yourself or put it to the owner with goal_suggest")
	}
	return nil
}
