package schedule

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type Task struct {
	ID       domain.TaskID
	Title    string
	Goal     domain.GoalID
	State    domain.TaskState
	Deps     []domain.TaskID
	Role     domain.Role
	Priority int
	Persona  domain.PersonaID
	Blocker  string
	Attempts int
	Position int
	Held     Reason
	Room     domain.RoomHold

	Unmerged   bool
	RunStopped bool
	Resumes    int
}

type Goal struct {
	ID    domain.GoalID
	State domain.GoalState
	Tasks []domain.TaskID
}

type Persona struct {
	ID   domain.PersonaID
	Name string
	Role domain.Role
	Busy bool
}

type Snapshot struct {
	Tasks          []Task
	Goals          []Goal
	Personas       []Persona
	Candidates     []Persona
	Gone           []Persona
	OfficeFull     bool
	LiveRuns       int
	WaitingReviews int
	WaitingHosts   int
	WaitingRooms   int
	LaneOpen       bool
	Unusable       string
}

const StoppedRunNeedsYou = "needs you: its run stopped, resume or stop it"

type HireAsk struct {
	Role    domain.Role
	Persona domain.PersonaID
}

func (a HireAsk) IsZero() bool { return a == HireAsk{} }

type Reason struct {
	Text     string
	NeedsYou bool
	Hire     HireAsk
}

func (r Reason) IsZero() bool { return r == Reason{} }

func because(text string) Reason { return Reason{Text: text} }

func ownerMust(text string) Reason { return Reason{Text: text, NeedsYou: true} }

func unstaffed(role domain.Role) Reason {
	return Reason{Text: "no " + role.String() + " on the floor yet", Hire: HireAsk{Role: role}}
}

func sentHome(p Persona) Reason {
	return Reason{Text: p.Name + " was sent home", Hire: HireAsk{Role: p.Role, Persona: p.ID}}
}

var workingRoles = domain.WorkingRoles()

type Limits struct{ Cap, MaxAttempts, MaxResumes int }

type Start struct {
	Task    domain.TaskID
	Persona domain.PersonaID
	Resume  bool
}

func Decide(s Snapshot, l Limits) []Start {
	starts, _ := plan(s, l)
	return starts
}

func Reasons(s Snapshot, l Limits) map[domain.TaskID]Reason {
	_, waiting := plan(s, l)
	return waiting
}

func builderSlots(s Snapshot, l Limits) int {
	if l.Cap == 0 {
		return math.MaxInt
	}
	return max(0, l.Cap-s.LiveRuns-s.WaitingReviews-s.WaitingHosts-s.WaitingRooms)
}

func plan(s Snapshot, l Limits) ([]Start, map[domain.TaskID]Reason) {
	index := make(map[domain.TaskID]Task, len(s.Tasks))
	for _, t := range s.Tasks {
		index[t.ID] = t
	}
	waiting := map[domain.TaskID]Reason{}
	slots := builderSlots(s, l)
	var starts []Start
	for _, t := range s.Tasks {
		if t.Goal == "" || t.State != domain.TaskStateActive || !t.RunStopped {
			continue
		}
		if hasPersona(s.Gone, t.Persona) {
			waiting[t.ID] = sentHome(s.Gone[personaIndex(s.Gone, t.Persona)])
			continue
		}
		switch reason := resumeBlocked(t, s, l); {
		case !reason.IsZero():
			waiting[t.ID] = reason
		case s.Unusable != "":
			waiting[t.ID] = because(s.Unusable)
		case !s.LaneOpen:
			waiting[t.ID] = because("the usage lane is paused")
		case slots == 0:
			waiting[t.ID] = because(fmt.Sprintf("all %d slots are busy", l.Cap))
		default:
			starts = append(starts, Start{Task: t.ID, Persona: t.Persona, Resume: true})
			slots--
		}
	}
	var candidates []Task
	for _, t := range s.Tasks {
		if t.Goal == "" || (t.State != domain.TaskStateReady && t.State != domain.TaskStateChangesRequested) {
			continue
		}
		if reason := blocked(t, s.Goals, index, l); !reason.IsZero() {
			waiting[t.ID] = reason
			continue
		}
		candidates = append(candidates, t)
	}
	slices.SortFunc(candidates, func(a, b Task) int {
		return cmp.Or(cmp.Compare(a.Priority, b.Priority), cmp.Compare(a.Position, b.Position), cmp.Compare(a.ID, b.ID))
	})
	idle := newIdlePool(s)
	for _, t := range candidates {
		switch reason, short := idle.unstaffed(t); {
		case short:
			waiting[t.ID] = reason
		case s.Unusable != "":
			waiting[t.ID] = because(s.Unusable)
		case !s.LaneOpen:
			waiting[t.ID] = because("the usage lane is paused")
		case slots == 0:
			waiting[t.ID] = because(fmt.Sprintf("all %d slots are busy", l.Cap))
		default:
			persona, ok := idle.take(t, index)
			if !ok {
				waiting[t.ID] = because(idle.unavailable(t))
				continue
			}
			starts = append(starts, Start{Task: t.ID, Persona: persona})
			slots--
		}
	}
	return starts, waiting
}

func membership(t Task, goals []Goal) Reason {
	var state domain.GoalState
	var members []domain.TaskID
	if i := slices.IndexFunc(goals, func(g Goal) bool { return g.ID == t.Goal }); i >= 0 {
		state, members = goals[i].State, goals[i].Tasks
	}
	conflict, ok := errors.AsType[*domain.ConflictError](domain.AdmitsTask(state, members, t.ID))
	if !ok {
		return Reason{}
	}
	return because(conflict.Reason)
}

func resumeBlocked(t Task, s Snapshot, l Limits) Reason {
	switch {
	case !membership(t, s.Goals).IsZero():
		return membership(t, s.Goals)
	case l.MaxResumes > 0 && t.Resumes >= l.MaxResumes:
		return ownerMust(StoppedRunNeedsYou)
	}
	return t.Held
}

func blocked(t Task, goals []Goal, index map[domain.TaskID]Task, l Limits) Reason {
	if reason := membership(t, goals); !reason.IsZero() {
		return reason
	}
	resumes := t.Room.Kind == domain.RoomHoldResume
	pastAttempts := (resumes || t.Room.Kind == domain.RoomHoldBound) && t.Room.PastAttempts
	switch {
	case domain.StoppedByEngine(t.Blocker):
		return ownerMust("needs you: " + t.Blocker)
	case t.Room.Kind == domain.RoomHoldWait:
		return because(t.Room.Reason)
	case t.Room.Kind == domain.RoomHoldNeed:
		return ownerMust(t.Room.Reason)
	case t.Blocker != "" && !resumes:
		return ownerMust("needs you: the " + t.Role.String() + " reported a block")
	case l.MaxAttempts > 0 && t.Attempts >= l.MaxAttempts && !t.Unmerged && !pastAttempts:
		return ownerMust(fmt.Sprintf("needs you: it has used its %d attempts", l.MaxAttempts))
	case !slices.Contains(workingRoles, t.Role):
		return because(fmt.Sprintf("the %s role takes no tasks yet", t.Role))
	}
	if reason := dependencyReason(t, index); !reason.IsZero() {
		return reason
	}
	return t.Held
}

func dependencyReason(t Task, index map[domain.TaskID]Task) Reason {
	var unmet []string
	for _, id := range t.Deps {
		dep, known := index[id]
		switch {
		case !known:
			return ownerMust(fmt.Sprintf("needs you: waiting on task %s, which is not on the board. Cancel this task or the goal.", id))
		case dep.State == domain.TaskStateCancelled:
			return ownerMust(fmt.Sprintf("needs you: waiting on %s, which was cancelled. Cancel this task too to finish the goal without it, or cancel the goal.", dep.Title))
		case dep.State == domain.TaskStateFrozen:
			return because(fmt.Sprintf("waiting on %s, which is frozen", dep.Title))
		case dep.State != domain.TaskStateDone:
			unmet = append(unmet, dep.Title)
		}
	}
	switch len(unmet) {
	case 0:
		return Reason{}
	case 1:
		return because("waiting for " + unmet[0])
	}
	return because(fmt.Sprintf("waiting for %s and %d more", unmet[0], len(unmet)-1))
}

func personaIndex(people []Persona, id domain.PersonaID) int {
	return slices.IndexFunc(people, func(p Persona) bool { return p.ID == id })
}

func hasPersona(people []Persona, id domain.PersonaID) bool {
	return id != "" && personaIndex(people, id) >= 0
}

type idlePool struct {
	idle     []Persona
	everyone []Persona
	gone     []Persona
	loads    map[domain.PersonaID]int
}

func newIdlePool(s Snapshot) *idlePool {
	pool := &idlePool{loads: map[domain.PersonaID]int{}, everyone: s.Personas, gone: s.Gone}
	for _, p := range s.Personas {
		if !p.Busy {
			pool.idle = append(pool.idle, p)
		}
	}
	for _, t := range s.Tasks {
		switch t.State {
		case domain.TaskStateActive, domain.TaskStateVerifying, domain.TaskStateVerified, domain.TaskStateChangesRequested:
			pool.loads[t.Persona]++
		}
	}
	return pool
}

func (t Task) boundTo() domain.PersonaID {
	if t.Room.Kind == domain.RoomHoldResume || t.Room.Kind == domain.RoomHoldBound {
		return t.Room.Persona
	}
	return ""
}

func (p *idlePool) unstaffed(t Task) (Reason, bool) {
	if bound := t.boundTo(); bound != "" {
		if i := personaIndex(p.gone, bound); i >= 0 && !hasPersona(p.everyone, bound) {
			return sentHome(p.gone[i]), true
		}
		return Reason{}, false
	}
	if slices.ContainsFunc(p.everyone, func(c Persona) bool { return c.Role == t.Role }) {
		return Reason{}, false
	}
	return unstaffed(t.Role), true
}

func (p *idlePool) unavailable(t Task) string {
	bound := t.boundTo()
	if bound == "" {
		return "no idle " + t.Role.String()
	}
	for _, c := range p.everyone {
		if c.ID == bound && c.Name != "" {
			return "waiting for " + c.Name + ", who was in the war room"
		}
	}
	return "waiting for " + bound.String() + ", who was in the war room"
}

func (p *idlePool) take(t Task, index map[domain.TaskID]Task) (domain.PersonaID, bool) {
	fits := func(id domain.PersonaID) int {
		return slices.IndexFunc(p.idle, func(c Persona) bool { return c.ID == id && c.Role == t.Role })
	}
	if bound := t.boundTo(); bound != "" {
		return p.claim(fits(bound))
	}
	chosen := -1
	if t.Persona != "" {
		chosen = fits(t.Persona)
	}
	for _, id := range slices.Backward(t.Deps) {
		if chosen >= 0 || t.State == domain.TaskStateChangesRequested {
			break
		}
		if dep, known := index[id]; known && dep.Persona != "" {
			chosen = fits(dep.Persona)
		}
	}
	if chosen < 0 {
		for i, c := range p.idle {
			if c.Role == t.Role && (chosen < 0 || p.loads[c.ID] < p.loads[p.idle[chosen].ID]) {
				chosen = i
			}
		}
	}
	return p.claim(chosen)
}

func (p *idlePool) claim(chosen int) (domain.PersonaID, bool) {
	if chosen < 0 {
		return "", false
	}
	persona := p.idle[chosen]
	p.idle = slices.Delete(p.idle, chosen, chosen+1)
	p.loads[persona.ID]++
	return persona.ID, true
}
