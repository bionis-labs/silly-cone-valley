package domain

import (
	"slices"
	"time"
)

type PersonaSnapshot struct {
	ID           PersonaID
	Name         Name
	Role         Role
	Brief        PersonaBrief
	Look         Look
	JobTitle     JobTitle
	DeskProps    DeskProps
	Conversation SessionID
	Queue        []QueuedMessage
	Suggestions  []GoalSuggestion
	DismissedAt  time.Time
	Desk         DeskID
	ModelTier    ModelTier
	ModelName    Model
	NotesOff     bool
	NotesAsk     bool
	OwnSetup     bool
	Chrome       ChromeChoice
	Runtime      RuntimeKind
	GoingHome    bool
	HostSwap     Role
	RoleChange   Role
}

func (p Persona) Snapshot() PersonaSnapshot {
	return PersonaSnapshot{ID: p.id, Name: p.name, Role: p.role, Brief: p.brief, Look: p.look, JobTitle: p.title, DeskProps: p.deskProps, Conversation: p.conversation, Queue: p.Queued(), Suggestions: p.Suggestions(), DismissedAt: p.dismissedAt, Desk: p.desk, ModelTier: p.modelTier, ModelName: p.modelName, NotesOff: p.notesOff, NotesAsk: p.notesAsk, OwnSetup: p.ownSetup, Chrome: p.chrome, Runtime: p.Runtime(), GoingHome: p.goingHome, HostSwap: p.hostSwap, RoleChange: p.roleChange}
}

func RestorePersona(s PersonaSnapshot) (Persona, error) {
	if _, err := ParsePersonaID(s.ID.String()); err != nil {
		return Persona{}, err
	}
	if s.Name == (Name{}) {
		return Persona{}, invalid("name", "is empty")
	}
	if !slices.Contains(roles, s.Role) {
		return Persona{}, invalid("role", "is not a known role")
	}
	desk, err := RestoreDesk(s.Desk.String())
	if err != nil {
		return Persona{}, err
	}
	goingHome, hostSwap, roleChange := s.GoingHome, s.HostSwap, s.RoleChange
	if !s.DismissedAt.IsZero() {
		desk, goingHome, hostSwap, roleChange = "", false, "", ""
	}
	if s.Role == RoleHost || hostSwap == RoleHost || !slices.Contains(roles, hostSwap) {
		hostSwap = ""
	}
	if s.Role == RoleHost || roleChange == RoleHost || !slices.Contains(roles, roleChange) {
		roleChange = ""
	}
	if err := checkQueue(s.Queue); err != nil {
		return Persona{}, err
	}
	if err := checkSuggestions(s.Role, s.Suggestions); err != nil {
		return Persona{}, err
	}
	return Persona{id: s.ID, name: s.Name, role: s.Role, brief: s.Brief, look: s.Look, title: s.JobTitle, deskProps: s.DeskProps, conversation: s.Conversation, queue: nilIfEmpty(s.Queue), suggestions: nilIfEmpty(s.Suggestions), dismissedAt: s.DismissedAt, desk: desk, modelTier: s.ModelTier, modelName: s.ModelName, notesOff: s.NotesOff, notesAsk: s.NotesAsk, ownSetup: s.OwnSetup, chrome: s.Chrome, runtime: restoredRuntime(s.Runtime), goingHome: goingHome, hostSwap: hostSwap, roleChange: roleChange}, nil
}

func checkQueue(queue []QueuedMessage) error {
	ids := make([]MessageID, 0, len(queue))
	for _, m := range queue {
		if m.ID == "" || m.Text == (Prompt{}) {
			return invalid("queue", "has a message without an id or a text")
		}
		ids = append(ids, m.ID)
	}
	if hasDuplicates(ids) {
		return invalid("queue", "has a message twice")
	}
	return nil
}

func checkSuggestions(role Role, suggestions []GoalSuggestion) error {
	switch {
	case len(suggestions) > 0 && role != RoleHost:
		return invalid("suggestions", "only the host suggests goals")
	case len(suggestions) > maxPendingSuggestions:
		return invalid("suggestions", "has more than the most that can wait for the owner")
	}
	ids := make([]SuggestionID, 0, len(suggestions))
	for _, g := range suggestions {
		if g.ID == "" || g.Brief == (Brief{}) {
			return invalid("suggestions", "has a suggestion without an id or a brief")
		}
		ids = append(ids, g.ID)
	}
	if hasDuplicates(ids) {
		return invalid("suggestions", "has a suggestion twice")
	}
	return nil
}

func nilIfEmpty[T any](items []T) []T {
	if len(items) == 0 {
		return nil
	}
	return slices.Clone(items)
}

func restoredRuntime(kind RuntimeKind) RuntimeKind {
	if kind != RuntimeClaude && slices.Contains(RuntimeKinds, kind) {
		return kind
	}
	return ""
}
