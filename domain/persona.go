package domain

import (
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	maxPersonaIDLength = 32
	maxNameLength      = 40
)

type PersonaID string

func ParsePersonaID(s string) (PersonaID, error) {
	if s == "" {
		return "", invalid("persona_id", "is empty")
	}
	if len(s) > maxPersonaIDLength {
		return "", invalid("persona_id", "is too long")
	}
	for _, r := range s {
		if !isIDRune(r) {
			return "", invalid("persona_id", "may only contain lowercase letters, digits and hyphens")
		}
	}
	return PersonaID(s), nil
}

func isIDRune(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-'
}

func (id PersonaID) String() string { return string(id) }

type Name struct{ value string }

func ParseName(s string) (Name, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return Name{}, invalid("name", "is empty")
	}
	if utf8.RuneCountInString(s) > maxNameLength {
		return Name{}, invalid("name", "is too long")
	}
	if strings.ContainsFunc(s, unicode.IsControl) {
		return Name{}, invalid("name", "contains control characters")
	}
	return Name{value: s}, nil
}

func (n Name) String() string { return n.value }

type Role string

const (
	RoleHost       Role = "host"
	RoleArchitect  Role = "architect"
	RolePM         Role = "pm"
	RoleBuilder    Role = "builder"
	RoleQA         Role = "qa"
	RoleReviewer   Role = "reviewer"
	RoleResearcher Role = "researcher"
	RoleLegal      Role = "legal"
	RoleGrowth     Role = "growth"
	RoleDevops     Role = "devops"
	RoleUX         Role = "ux"
)

var roles = []Role{RoleHost, RoleArchitect, RolePM, RoleBuilder, RoleQA, RoleReviewer, RoleResearcher, RoleLegal, RoleGrowth, RoleDevops, RoleUX}

func Roles() []Role { return slices.Clone(roles) }

func ParseRole(s string) (Role, error) {
	for _, r := range roles {
		if string(r) == s {
			return r, nil
		}
	}
	return "", invalid("role", "is not a known role")
}

func (r Role) String() string { return string(r) }

var indefinite = map[Role]string{
	RoleArchitect: "an architect",
	RolePM:        "a PM",
	RoleQA:        "a QA engineer",
	RoleLegal:     "a lawyer",
	RoleGrowth:    "a growth lead",
	RoleDevops:    "a devops engineer",
	RoleUX:        "a UX designer",
}

func (r Role) Indefinite() string {
	if phrase, ok := indefinite[r]; ok {
		return phrase
	}
	return "a " + string(r)
}

type Persona struct {
	id           PersonaID
	name         Name
	role         Role
	brief        PersonaBrief
	look         Look
	title        JobTitle
	deskProps    DeskProps
	conversation SessionID
	queue        []QueuedMessage
	suggestions  []GoalSuggestion
	dismissedAt  time.Time
	desk         DeskID
	modelTier    ModelTier
	modelName    Model
	notesOff     bool
	notesAsk     bool
	ownSetup     bool
	chrome       ChromeChoice
	runtime      RuntimeKind
	goingHome    bool
	hostSwap     Role
	roleChange   Role
}

type MessageID string

func ParseMessageID(s string) (MessageID, error) {
	id, err := parseUUID("message_id", s)
	return MessageID(id), err
}

func (id MessageID) String() string { return string(id) }

type QueuedMessage struct {
	ID   MessageID
	Text Prompt
	At   time.Time
}

func NewPersona(id PersonaID, name Name, role Role) Persona {
	return Persona{id: id, name: name, role: role}
}

func (p Persona) ID() PersonaID { return p.id }

func (p Persona) Name() Name { return p.name }

func (p Persona) Role() Role { return p.role }

func (p Persona) Brief() PersonaBrief { return p.brief }

func (p Persona) Look() Look { return p.look }

func (p Persona) JobTitle() JobTitle { return p.title }

func (p Persona) DeskProps() DeskProps { return p.deskProps }

func (p Persona) ModelTier() ModelTier { return p.modelTier }

func (p Persona) ModelName() Model { return p.modelName }

func (p Persona) NotesEnabled() bool { return !p.notesOff }

func (p Persona) NotesProposed() bool { return p.notesAsk }

func (p Persona) NotesMode() NotesMode {
	switch {
	case p.notesOff:
		return NotesOff
	case p.notesAsk:
		return NotesProposed
	}
	return NotesAtOnce
}

func (p Persona) OwnSetup() bool { return p.ownSetup }

func (p Persona) Runtime() RuntimeKind {
	if p.runtime == "" {
		return RuntimeClaude
	}
	return p.runtime
}

func (p Persona) SetRuntime(kind RuntimeKind, at time.Time) (Persona, []Event, error) {
	if p.Runtime() == kind {
		return p, nil, nil
	}
	p.runtime = kind
	return p, []Event{PersonaRuntimeSet{PersonaID: p.id, Runtime: kind, At: at}}, nil
}

func (p Persona) Custom() bool { return !IsPack(p.id) }

func (p Persona) Dismissed() bool { return !p.dismissedAt.IsZero() }

func (p Persona) DismissedAt() time.Time { return p.dismissedAt }

func (p Persona) GoHome(at time.Time) (Persona, []Event) {
	if p.Dismissed() {
		return p, nil
	}
	p, dropped := p.DropHostSwap(DropSentHome, "", at)
	p, kept := p.DropRoleChange(DropSentHome, at)
	p.goingHome = false
	p.dismissedAt = at.UTC()
	p.desk = ""
	return p, append(append(dropped, kept...), PersonaDismissed{PersonaID: p.id, At: at})
}

func (p Persona) Rehire(at time.Time) (Persona, []Event) {
	if !p.Dismissed() {
		return p, nil
	}
	p.dismissedAt = time.Time{}
	return p, []Event{PersonaRehired{PersonaID: p.id, Name: p.name, Role: p.role, At: at}}
}

func (p Persona) Created(at time.Time) PersonaCreated {
	return PersonaCreated{PersonaID: p.id, Name: p.name, Role: p.role, Brief: p.brief, At: at}
}

func (p Persona) ChangeRole(to Role, at time.Time) (Persona, []Event) {
	if p.role == to {
		return p, nil
	}
	from := p.role
	p.role = to
	p.roleChange = ""
	if to == RoleHost {
		p.hostSwap = ""
	}
	return p, []Event{PersonaRoleChanged{PersonaID: p.id, From: from, To: to, At: at}}
}

func (p Persona) SetBrief(brief PersonaBrief, at time.Time) (Persona, []Event, error) {
	if p.brief == brief {
		return p, nil, nil
	}
	p.brief = brief
	return p, []Event{PersonaBriefSet{PersonaID: p.id, Brief: brief, At: at}}, nil
}

func (p Persona) SetLook(look Look, at time.Time) (Persona, []Event, error) {
	if p.look.Equal(look) {
		return p, nil, nil
	}
	p.look = look
	return p, []Event{PersonaLookSet{PersonaID: p.id, Look: look, At: at}}, nil
}

func (p Persona) SetJobTitle(title JobTitle, at time.Time) (Persona, []Event, error) {
	if p.title == title {
		return p, nil, nil
	}
	p.title = title
	return p, []Event{PersonaTitleSet{PersonaID: p.id, JobTitle: title, At: at}}, nil
}

func (p Persona) SetDeskProps(props DeskProps, at time.Time) (Persona, []Event, error) {
	if p.deskProps.Equal(props) {
		return p, nil, nil
	}
	p.deskProps = props
	return p, []Event{PersonaPropsSet{PersonaID: p.id, DeskProps: props, At: at}}, nil
}

func (p Persona) SetModel(tier ModelTier, name Model, at time.Time) (Persona, []Event, error) {
	if tier.Set() && name.Set() {
		return p, nil, invalid("model", "a persona has a tier or a named model, not both")
	}
	if p.modelTier == tier && p.modelName == name {
		return p, nil, nil
	}
	changed := PersonaModelSet{PersonaID: p.id, From: p.modelTier, To: tier, FromName: p.modelName, Name: name, At: at}
	p.modelTier, p.modelName = tier, name
	return p, []Event{changed}, nil
}

func (p Persona) SetNotesEnabled(enabled bool, at time.Time) (Persona, []Event, error) {
	return p.SetNotes(enabled, p.notesAsk, at)
}

func (p Persona) SetNotes(enabled, proposals bool, at time.Time) (Persona, []Event, error) {
	if p.NotesEnabled() == enabled && p.notesAsk == proposals {
		return p, nil, nil
	}
	p.notesOff, p.notesAsk = !enabled, proposals
	return p, []Event{PersonaMemorySet{PersonaID: p.id, NotesEnabled: enabled, Proposals: proposals, At: at}}, nil
}

func (p Persona) SetOwnSetup(on bool, at time.Time) (Persona, []Event, error) {
	if p.ownSetup == on {
		return p, nil, nil
	}
	p.ownSetup = on
	return p, []Event{PersonaSetupSet{PersonaID: p.id, OwnSetup: on, At: at}}, nil
}

func (p Persona) Rename(to Name, at time.Time) (Persona, []Event) {
	renamed := p
	renamed.name = to
	return renamed, []Event{PersonaUpdated{PersonaID: p.id, From: p.name, To: to, At: at}}
}

func (p Persona) Conversation() SessionID { return p.conversation }

func (p Persona) StartConversation(session SessionID, at time.Time) (Persona, []Event, error) {
	if p.conversation != "" {
		return p, nil, conflict("persona " + p.id.String() + " already has a conversation")
	}
	p.conversation = session
	return p, []Event{ConversationStarted{PersonaID: p.id, Session: session, At: at}}, nil
}

func (p Persona) EndConversation(at time.Time) (Persona, []Event) {
	if p.conversation == "" {
		return p, nil
	}
	ended := ConversationEnded{PersonaID: p.id, Session: p.conversation, At: at}
	p.conversation = ""
	return p, []Event{ended}
}

func (p Persona) Queued() []QueuedMessage { return slices.Clone(p.queue) }

func (p Persona) Enqueue(id MessageID, text Prompt, at time.Time) (Persona, []Event) {
	p.queue = append(slices.Clone(p.queue), QueuedMessage{ID: id, Text: text, At: at})
	return p, []Event{MessageQueued{PersonaID: p.id, MessageID: id, Text: text.String(), At: at}}
}

func (p Persona) Deliver(id MessageID, run RunID, at time.Time) (Persona, []Event, error) {
	i := slices.IndexFunc(p.queue, func(m QueuedMessage) bool { return m.ID == id })
	if i < 0 {
		return p, nil, NotFound("queued message", id)
	}
	p.queue = withoutIndex(p.queue, i)
	return p, []Event{MessageDelivered{PersonaID: p.id, MessageID: id, RunID: run, At: at}}, nil
}

func withoutIndex[T any](items []T, i int) []T {
	rest := slices.Delete(slices.Clone(items), i, i+1)
	if len(rest) == 0 {
		return nil
	}
	return rest
}

const maxPendingSuggestions = 30

type SuggestionID string

func ParseSuggestionID(s string) (SuggestionID, error) {
	id, err := parseUUID("suggestion_id", s)
	return SuggestionID(id), err
}

func (id SuggestionID) String() string { return string(id) }

type GoalSuggestion struct {
	ID      SuggestionID
	Brief   Brief
	At      time.Time
	From    PersonaID
	Project ProjectID
}

type SuggestionOutcome string

const (
	SuggestionAccepted  SuggestionOutcome = "accepted"
	SuggestionDismissed SuggestionOutcome = "dismissed"
	SuggestionMoved     SuggestionOutcome = "moved"
)

func (p Persona) Suggestions() []GoalSuggestion { return slices.Clone(p.suggestions) }

func (p Persona) SuggestGoal(id SuggestionID, brief Brief, project ProjectID, at time.Time) (Persona, []Event, error) {
	if p.role != RoleHost {
		return p, nil, conflict("only the host suggests goals")
	}
	if len(p.suggestions) >= maxPendingSuggestions {
		return p, nil, conflict("there are already " + strconv.Itoa(maxPendingSuggestions) + " goal suggestions waiting for the owner")
	}
	p.suggestions = append(slices.Clone(p.suggestions), GoalSuggestion{ID: id, Brief: brief, At: at, Project: project})
	return p, []Event{GoalSuggested{PersonaID: p.id, SuggestionID: id, Brief: brief.String(), ProjectID: project, At: at}}, nil
}

func (p Persona) AcceptSuggestion(id SuggestionID, goal GoalID, at time.Time) (Persona, []Event, error) {
	if goal == "" {
		return p, nil, invalid("goal_id", "an accepted suggestion starts a goal")
	}
	return p.resolveSuggestion(id, SuggestionAccepted, goal, at)
}

func (p Persona) DismissSuggestion(id SuggestionID, at time.Time) (Persona, []Event, error) {
	return p.resolveSuggestion(id, SuggestionDismissed, "", at)
}

func (p Persona) resolveSuggestion(id SuggestionID, outcome SuggestionOutcome, goal GoalID, at time.Time) (Persona, []Event, error) {
	i := slices.IndexFunc(p.suggestions, func(g GoalSuggestion) bool { return g.ID == id })
	if i < 0 {
		return p, nil, NotFound("goal suggestion", id)
	}
	p.suggestions = withoutIndex(p.suggestions, i)
	return p, []Event{SuggestionResolved{PersonaID: p.id, SuggestionID: id, Outcome: outcome, GoalID: goal, At: at}}, nil
}
