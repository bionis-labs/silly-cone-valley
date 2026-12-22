package domain

import "time"

type Event interface {
	EventName() string
	OccurredAt() time.Time
}

type PersonaCreated struct {
	PersonaID PersonaID
	Name      Name
	Role      Role
	Brief     PersonaBrief
	At        time.Time
}

func (PersonaCreated) EventName() string { return "persona.created" }

func (e PersonaCreated) OccurredAt() time.Time { return e.At }

type PersonaDismissed struct {
	PersonaID PersonaID
	At        time.Time
}

func (PersonaDismissed) EventName() string { return "persona.dismissed" }

func (e PersonaDismissed) OccurredAt() time.Time { return e.At }

type PersonaRehired struct {
	PersonaID PersonaID
	Name      Name
	Role      Role
	At        time.Time
}

func (PersonaRehired) EventName() string { return "persona.rehired" }

func (e PersonaRehired) OccurredAt() time.Time { return e.At }

type PersonaRoleChanged struct {
	PersonaID PersonaID
	From      Role
	To        Role
	At        time.Time
}

func (PersonaRoleChanged) EventName() string { return "persona.role_changed" }

func (e PersonaRoleChanged) OccurredAt() time.Time { return e.At }

type PersonaBriefSet struct {
	PersonaID PersonaID
	Brief     PersonaBrief
	At        time.Time
}

func (PersonaBriefSet) EventName() string { return "persona.brief_set" }

func (e PersonaBriefSet) OccurredAt() time.Time { return e.At }

type PersonaLookSet struct {
	PersonaID PersonaID
	Look      Look
	At        time.Time
}

func (PersonaLookSet) EventName() string { return "persona.look_set" }

func (e PersonaLookSet) OccurredAt() time.Time { return e.At }

type PersonaTitleSet struct {
	PersonaID PersonaID
	JobTitle  JobTitle
	At        time.Time
}

func (PersonaTitleSet) EventName() string { return "persona.title_set" }

func (e PersonaTitleSet) OccurredAt() time.Time { return e.At }

type PersonaPropsSet struct {
	PersonaID PersonaID
	DeskProps DeskProps
	At        time.Time
}

func (PersonaPropsSet) EventName() string { return "persona.props_set" }

func (e PersonaPropsSet) OccurredAt() time.Time { return e.At }

type PersonaDeskSet struct {
	PersonaID PersonaID
	From      DeskID
	To        DeskID
	At        time.Time
}

func (PersonaDeskSet) EventName() string { return "persona.desk_set" }

func (e PersonaDeskSet) OccurredAt() time.Time { return e.At }

type PersonaModelSet struct {
	PersonaID PersonaID
	From      ModelTier
	To        ModelTier
	FromName  Model
	Name      Model
	At        time.Time
}

func (PersonaModelSet) EventName() string { return "persona.model_set" }

func (e PersonaModelSet) OccurredAt() time.Time { return e.At }

type PersonaMemorySet struct {
	PersonaID    PersonaID
	NotesEnabled bool
	Proposals    bool
	At           time.Time
}

func (PersonaMemorySet) EventName() string { return "persona.memory_set" }

func (e PersonaMemorySet) OccurredAt() time.Time { return e.At }

type PersonaSetupSet struct {
	PersonaID PersonaID
	OwnSetup  bool
	At        time.Time
}

func (PersonaSetupSet) EventName() string { return "persona.setup_set" }

func (e PersonaSetupSet) OccurredAt() time.Time { return e.At }

type PersonaChromeSet struct {
	PersonaID PersonaID
	Chrome    ChromeChoice
	At        time.Time
}

func (PersonaChromeSet) EventName() string { return "persona.chrome_set" }

func (e PersonaChromeSet) OccurredAt() time.Time { return e.At }

type PersonaRuntimeSet struct {
	PersonaID PersonaID
	Runtime   RuntimeKind
	At        time.Time
}

func (PersonaRuntimeSet) EventName() string { return "persona.runtime_set" }

func (e PersonaRuntimeSet) OccurredAt() time.Time { return e.At }

type PersonaUpdated struct {
	PersonaID PersonaID
	From      Name
	To        Name
	At        time.Time
}

func (PersonaUpdated) EventName() string { return "persona.updated" }

func (e PersonaUpdated) OccurredAt() time.Time { return e.At }

type ConversationStarted struct {
	PersonaID PersonaID
	Session   SessionID
	At        time.Time
}

func (ConversationStarted) EventName() string { return "persona.conversation_started" }

func (e ConversationStarted) OccurredAt() time.Time { return e.At }

type ConversationEnded struct {
	PersonaID PersonaID
	Session   SessionID
	At        time.Time
}

func (ConversationEnded) EventName() string { return "persona.conversation_ended" }

func (e ConversationEnded) OccurredAt() time.Time { return e.At }

type MessageQueued struct {
	PersonaID PersonaID
	MessageID MessageID
	Text      string
	At        time.Time
}

func (MessageQueued) EventName() string { return "persona.message_queued" }

func (e MessageQueued) OccurredAt() time.Time { return e.At }

type MessageDelivered struct {
	PersonaID PersonaID
	MessageID MessageID
	RunID     RunID
	At        time.Time
}

func (MessageDelivered) EventName() string { return "persona.message_delivered" }

func (e MessageDelivered) OccurredAt() time.Time { return e.At }

type GoalSuggested struct {
	PersonaID    PersonaID
	SuggestionID SuggestionID
	Brief        string
	From         PersonaID
	ProjectID    ProjectID
	At           time.Time
}

func (GoalSuggested) EventName() string { return "persona.goal_suggested" }

func (e GoalSuggested) OccurredAt() time.Time { return e.At }

type SuggestionResolved struct {
	PersonaID    PersonaID
	SuggestionID SuggestionID
	Outcome      SuggestionOutcome
	GoalID       GoalID
	At           time.Time
}

func (SuggestionResolved) EventName() string { return "persona.suggestion_resolved" }

func (e SuggestionResolved) OccurredAt() time.Time { return e.At }
