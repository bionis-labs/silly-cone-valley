package domain

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	maxConsultAskRunes = 4000
	consultGatePrefix  = "consult-"
	consultCategory    = "question"
)

var neverConsulted = []Role{RoleHost, RoleReviewer}

type ConsultInput struct {
	Role string
	Ask  string
}

type ConsultRecord struct {
	Role Role
	Ask  string
}

type Consult struct {
	role Role
	ask  string
}

func ConsultRoles() []Role {
	return slices.DeleteFunc(Roles(), func(r Role) bool { return slices.Contains(neverConsulted, r) })
}

func (c Consult) Role() Role { return c.role }

func (c Consult) Ask() string { return c.ask }

func (c Consult) Gate() GateID { return GateID{text: consultGatePrefix + c.role.String()} }

func (c Consult) gate() Gate {
	return Gate{id: c.Gate(), kind: GateReview, role: c.role, ask: c.ask, light: true, categories: []string{consultCategory}}
}

func ConsultedRole(gate GateID) (Role, bool) {
	role, ok := strings.CutPrefix(gate.String(), consultGatePrefix)
	if !ok {
		return "", false
	}
	return Role(role), true
}

func (c Consult) input() ConsultInput { return ConsultInput{Role: c.role.String(), Ask: c.ask} }

func ParseConsults(in []ConsultInput, kind TaskKind, own Role) ([]Consult, error) {
	if len(in) == 0 {
		return nil, nil
	}
	if cmp.Or(kind, KindCode) == KindResearch {
		return nil, invalid("consults", "run on code and document tasks only; a role that judges a research answer takes it as an input to its own task")
	}
	out := make([]Consult, 0, len(in))
	for _, raw := range in {
		c, err := parseConsult(raw, own)
		if err != nil {
			return nil, err
		}
		if slices.ContainsFunc(out, func(o Consult) bool { return o.role == c.role }) {
			return nil, invalid("consults", "asks "+c.role.Indefinite()+" twice; one consult per role")
		}
		out = append(out, c)
	}
	return out, nil
}

func parseConsult(raw ConsultInput, own Role) (Consult, error) {
	role, err := ParseRole(strings.TrimSpace(raw.Role))
	switch {
	case err != nil:
		return Consult{}, invalid("consults", strconv.QuoteToASCII(clip(raw.Role, maxKeyEcho))+" is not a role")
	case role == own:
		return Consult{}, invalid("consults", "cannot ask the task's own role, "+role.String()+"; the author never reviews its own work")
	case slices.Contains(neverConsulted, role):
		return Consult{}, invalid("consults", "cannot ask the "+role.String()+": the reviewer already reviews and the host plans")
	}
	ask, err := consultAsk(raw.Ask)
	if err != nil {
		return Consult{}, err
	}
	return Consult{role: role, ask: ask}, nil
}

func consultAsk(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" || utf8.RuneCountInString(s) > maxConsultAskRunes || strings.ContainsFunc(s, unicode.IsControl) {
		return "", invalid("consults", "each consult needs one question of 1 to 4000 characters on one line")
	}
	return s, nil
}

func restoreConsults(records []ConsultRecord) ([]Consult, error) {
	var out []Consult
	for _, r := range records {
		ask, err := consultAsk(r.Ask)
		if err != nil || ask != r.Ask || !slices.Contains(roles, r.Role) || slices.Contains(neverConsulted, r.Role) || slices.ContainsFunc(out, func(o Consult) bool { return o.role == r.Role }) {
			return nil, invalid("review", "has a consult that no choice could have")
		}
		out = append(out, Consult{role: r.Role, ask: r.Ask})
	}
	return out, nil
}

func consultRecords(consults []Consult) []ConsultRecord {
	var out []ConsultRecord
	for _, c := range consults {
		out = append(out, ConsultRecord{Role: c.role, Ask: c.ask})
	}
	return out
}

func consultInputs(consults []Consult) []ConsultInput {
	var out []ConsultInput
	for _, c := range consults {
		out = append(out, c.input())
	}
	return out
}

func (t Task) AskForConsult(in ConsultInput, at time.Time) (Task, []Event, error) {
	if err := t.require("have a consult asked for", reviewChangeable...); err != nil {
		return t, nil, err
	}
	asked, err := ParseConsults([]ConsultInput{in}, t.Kind(), t.Role())
	if err != nil {
		return t, nil, err
	}
	if slices.ContainsFunc(t.review.consults, func(c Consult) bool { return c.role == asked[0].role }) {
		return t, nil, nil
	}
	t.review.consults = append(slices.Clone(t.review.consults), asked[0])
	level := t.review.Level()
	return t, []Event{TaskReviewSet{TaskScope: TaskScope{TaskID: t.id}, From: level, To: level, By: ChosenByBuilder, Consults: consultRecords(t.review.consults), At: at}}, nil
}
