package sqlite

import (
	"encoding/json/v2"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type personaCreatedPayload struct {
	PersonaID string `json:"persona_id"`
	Name      string `json:"name"`
	Role      string `json:"role"`
	Brief     string `json:"brief,omitempty"`
}

type personaDismissedPayload struct {
	PersonaID string `json:"persona_id"`
}

type personaRehiredPayload struct {
	PersonaID string `json:"persona_id"`
	Name      string `json:"name"`
	Role      string `json:"role"`
}

type personaRoleChangedPayload struct {
	PersonaID string `json:"persona_id"`
	From      string `json:"from"`
	To        string `json:"to"`
}

type personaBriefSetPayload struct {
	PersonaID string `json:"persona_id"`
	Brief     string `json:"brief"`
}

type personaLookSetPayload struct {
	PersonaID string       `json:"persona_id"`
	Look      *lookPayload `json:"look"`
}

type personaTitleSetPayload struct {
	PersonaID string `json:"persona_id"`
	Title     string `json:"title"`
}

type personaPropsSetPayload struct {
	PersonaID string   `json:"persona_id"`
	Props     []string `json:"props"`
}

type personaDeskSetPayload struct {
	PersonaID string `json:"persona_id"`
	From      string `json:"from"`
	To        string `json:"to"`
}

type personaChromeSetPayload struct {
	PersonaID string `json:"persona_id"`
	Chrome    string `json:"chrome"`
}

type personaModelSetPayload struct {
	PersonaID string `json:"persona_id"`
	From      string `json:"from"`
	To        string `json:"to"`
	FromModel string `json:"from_model,omitempty"`
	Model     string `json:"model,omitempty"`
}

type personaSendHomePendingPayload struct {
	PersonaID string `json:"persona_id"`
}

type personaSendHomeDroppedPayload struct {
	PersonaID string `json:"persona_id"`
	Reason    string `json:"reason"`
}

type personaRolePendingPayload struct {
	PersonaID string `json:"persona_id"`
	Role      string `json:"role"`
}

type personaRoleDroppedPayload struct {
	PersonaID string `json:"persona_id"`
	Reason    string `json:"reason"`
}

type personaHostSwapPendingPayload struct {
	PersonaID   string `json:"persona_id"`
	OldHostRole string `json:"old_host_role"`
}

type personaHostSwapDroppedPayload struct {
	PersonaID string `json:"persona_id"`
	Reason    string `json:"reason"`
	Note      string `json:"note,omitempty"`
}

type personaSetupSetPayload struct {
	PersonaID string `json:"persona_id"`
	OwnSetup  bool   `json:"own_setup"`
}

type personaRuntimeSetPayload struct {
	PersonaID string `json:"persona_id"`
	Runtime   string `json:"runtime"`
}

type personaMemorySetPayload struct {
	PersonaID    string `json:"persona_id"`
	NotesEnabled bool   `json:"notes_enabled"`
	Proposals    bool   `json:"proposals,omitempty"`
}

type personaUpdatedPayload struct {
	PersonaID string `json:"persona_id"`
	From      string `json:"from"`
	To        string `json:"to"`
}

type conversationPayload struct {
	PersonaID string `json:"persona_id"`
	Session   string `json:"session"`
}

type messageQueuedPayload struct {
	PersonaID string `json:"persona_id"`
	MessageID string `json:"message_id"`
	Text      string `json:"text"`
}

type messageDeliveredPayload struct {
	PersonaID string `json:"persona_id"`
	MessageID string `json:"message_id"`
	RunID     string `json:"run_id"`
}

type goalSuggestedPayload struct {
	PersonaID    string `json:"persona_id"`
	SuggestionID string `json:"suggestion_id"`
	Brief        string `json:"brief"`
	From         string `json:"from,omitempty"`
	ProjectID    string `json:"project_id,omitempty"`
}

type suggestionResolvedPayload struct {
	PersonaID    string `json:"persona_id"`
	SuggestionID string `json:"suggestion_id"`
	Outcome      string `json:"outcome"`
	GoalID       string `json:"goal_id"`
}

func encodePersonaEvent(e domain.Event) (any, bool) {
	switch e := e.(type) {
	case domain.PersonaCreated:
		return personaCreatedPayload{PersonaID: e.PersonaID.String(), Name: e.Name.String(), Role: e.Role.String(), Brief: e.Brief.String()}, true
	case domain.PersonaDismissed:
		return personaDismissedPayload{PersonaID: e.PersonaID.String()}, true
	case domain.PersonaRehired:
		return personaRehiredPayload{PersonaID: e.PersonaID.String(), Name: e.Name.String(), Role: e.Role.String()}, true
	case domain.PersonaRoleChanged:
		return personaRoleChangedPayload{PersonaID: e.PersonaID.String(), From: e.From.String(), To: e.To.String()}, true
	case domain.PersonaBriefSet:
		return personaBriefSetPayload{PersonaID: e.PersonaID.String(), Brief: e.Brief.String()}, true
	case domain.PersonaLookSet:
		return personaLookSetPayload{PersonaID: e.PersonaID.String(), Look: lookPayloadOf(e.Look)}, true
	case domain.PersonaTitleSet:
		return personaTitleSetPayload{PersonaID: e.PersonaID.String(), Title: e.JobTitle.String()}, true
	case domain.PersonaPropsSet:
		return personaPropsSetPayload{PersonaID: e.PersonaID.String(), Props: e.DeskProps.IDs()}, true
	case domain.PersonaDeskSet:
		return personaDeskSetPayload{PersonaID: e.PersonaID.String(), From: e.From.String(), To: e.To.String()}, true
	case domain.PersonaModelSet:
		return personaModelSetPayload{PersonaID: e.PersonaID.String(), From: e.From.String(), To: e.To.String(), FromModel: e.FromName.String(), Model: e.Name.String()}, true
	case domain.PersonaMemorySet:
		return personaMemorySetPayload{PersonaID: e.PersonaID.String(), NotesEnabled: e.NotesEnabled, Proposals: e.Proposals}, true
	case domain.PersonaRuntimeSet:
		return personaRuntimeSetPayload{PersonaID: e.PersonaID.String(), Runtime: string(e.Runtime)}, true
	case domain.PersonaChromeSet:
		return personaChromeSetPayload{PersonaID: e.PersonaID.String(), Chrome: string(e.Chrome)}, true
	case domain.PersonaSetupSet:
		return personaSetupSetPayload{PersonaID: e.PersonaID.String(), OwnSetup: e.OwnSetup}, true
	case domain.PersonaSendHomePending:
		return personaSendHomePendingPayload{PersonaID: e.PersonaID.String()}, true
	case domain.PersonaSendHomeDropped:
		return personaSendHomeDroppedPayload{PersonaID: e.PersonaID.String(), Reason: e.Reason.String()}, true
	case domain.PersonaRolePending:
		return personaRolePendingPayload{PersonaID: e.PersonaID.String(), Role: e.Role.String()}, true
	case domain.PersonaRoleDropped:
		return personaRoleDroppedPayload{PersonaID: e.PersonaID.String(), Reason: e.Reason.String()}, true
	case domain.PersonaHostSwapPending:
		return personaHostSwapPendingPayload{PersonaID: e.PersonaID.String(), OldHostRole: e.OldHostRole.String()}, true
	case domain.PersonaHostSwapDropped:
		return personaHostSwapDroppedPayload{PersonaID: e.PersonaID.String(), Reason: e.Reason.String(), Note: e.Note}, true
	case domain.PersonaUpdated:
		return personaUpdatedPayload{PersonaID: e.PersonaID.String(), From: e.From.String(), To: e.To.String()}, true
	case domain.ConversationStarted:
		return conversationPayload{PersonaID: e.PersonaID.String(), Session: e.Session.String()}, true
	case domain.ConversationEnded:
		return conversationPayload{PersonaID: e.PersonaID.String(), Session: e.Session.String()}, true
	case domain.MessageQueued:
		return messageQueuedPayload{PersonaID: e.PersonaID.String(), MessageID: e.MessageID.String(), Text: e.Text}, true
	case domain.GoalSuggested:
		return goalSuggestedPayload{PersonaID: e.PersonaID.String(), SuggestionID: e.SuggestionID.String(), Brief: e.Brief, From: e.From.String(), ProjectID: string(e.ProjectID)}, true
	case domain.SuggestionResolved:
		return suggestionResolvedPayload{PersonaID: e.PersonaID.String(), SuggestionID: e.SuggestionID.String(), Outcome: string(e.Outcome), GoalID: string(e.GoalID)}, true
	case domain.MessageDelivered:
		return messageDeliveredPayload{PersonaID: e.PersonaID.String(), MessageID: e.MessageID.String(), RunID: e.RunID.String()}, true
	}
	return nil, false
}

var personaDecoders = map[string]decoder{
	"persona.created":           decodeCreated,
	"persona.updated":           decodeUpdated,
	"persona.dismissed":         decodeDismissed,
	"persona.rehired":           decodeRehired,
	"persona.role_changed":      decodeRoleChanged,
	"persona.brief_set":         decodeBriefSet,
	"persona.look_set":          decodeLookSet,
	"persona.title_set":         decodeTitleSet,
	"persona.props_set":         decodePropsSet,
	"persona.desk_set":          decodeDeskSet,
	"persona.model_set":         decodeModelSet,
	"persona.memory_set":        decodeMemorySet,
	"persona.setup_set":         decodeSetupSet,
	"persona.chrome_set":        decodeChromeSet,
	"persona.runtime_set":       decodeRuntimeSet,
	"persona.send_home_pending": decodeSendHomePending,
	"persona.send_home_dropped": decodeSendHomeDropped,
	"persona.role_pending":      decodeRolePending,
	"persona.role_dropped":      decodeRoleDropped,
	"persona.host_swap_pending": decodeHostSwapPending,
	"persona.host_swap_dropped": decodeHostSwapDropped,
	"persona.conversation_started": func(payload string, at time.Time) (domain.Event, error) {
		return decodeConversation(payload, at, func(id domain.PersonaID, s domain.SessionID, at time.Time) domain.Event {
			return domain.ConversationStarted{PersonaID: id, Session: s, At: at}
		})
	},
	"persona.conversation_ended": func(payload string, at time.Time) (domain.Event, error) {
		return decodeConversation(payload, at, func(id domain.PersonaID, s domain.SessionID, at time.Time) domain.Event {
			return domain.ConversationEnded{PersonaID: id, Session: s, At: at}
		})
	},
	"persona.message_queued":      decodeMessageQueued,
	"persona.goal_suggested":      decodeGoalSuggested,
	"persona.suggestion_resolved": decodeSuggestionResolved,
	"persona.message_delivered":   decodeMessageDelivered,
}

func decodePersonaEvent(eventType, payload string, at time.Time) (domain.Event, bool, error) {
	decode, known := personaDecoders[eventType]
	if !known {
		return nil, false, nil
	}
	event, err := decode(payload, at)
	return event, true, err
}

func decodeCreated(payload string, at time.Time) (domain.Event, error) {
	var p personaCreatedPayload
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		return nil, err
	}
	id, name, role, err := parsePersonaParts(p.PersonaID, p.Name, p.Role)
	if err != nil {
		return nil, err
	}
	brief, err := domain.ParsePersonaBrief(p.Brief)
	if err != nil {
		return nil, err
	}
	return domain.PersonaCreated{PersonaID: id, Name: name, Role: role, Brief: brief, At: at}, nil
}

func decodeDismissed(payload string, at time.Time) (domain.Event, error) {
	var p personaDismissedPayload
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		return nil, err
	}
	id, err := domain.ParsePersonaID(p.PersonaID)
	if err != nil {
		return nil, err
	}
	return domain.PersonaDismissed{PersonaID: id, At: at}, nil
}

func decodeRehired(payload string, at time.Time) (domain.Event, error) {
	var p personaRehiredPayload
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		return nil, err
	}
	id, name, role, err := parsePersonaParts(p.PersonaID, p.Name, p.Role)
	if err != nil {
		return nil, err
	}
	return domain.PersonaRehired{PersonaID: id, Name: name, Role: role, At: at}, nil
}

func decodeRoleChanged(payload string, at time.Time) (domain.Event, error) {
	var p personaRoleChangedPayload
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		return nil, err
	}
	id, err := domain.ParsePersonaID(p.PersonaID)
	if err != nil {
		return nil, err
	}
	from, err := domain.ParseRole(p.From)
	if err != nil {
		return nil, err
	}
	to, err := domain.ParseRole(p.To)
	if err != nil {
		return nil, err
	}
	return domain.PersonaRoleChanged{PersonaID: id, From: from, To: to, At: at}, nil
}

func decodeBriefSet(payload string, at time.Time) (domain.Event, error) {
	var p personaBriefSetPayload
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		return nil, err
	}
	id, err := domain.ParsePersonaID(p.PersonaID)
	if err != nil {
		return nil, err
	}
	brief, err := domain.ParsePersonaBrief(p.Brief)
	if err != nil {
		return nil, err
	}
	return domain.PersonaBriefSet{PersonaID: id, Brief: brief, At: at}, nil
}

func decodeLookSet(payload string, at time.Time) (domain.Event, error) {
	var p personaLookSetPayload
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		return nil, err
	}
	id, err := domain.ParsePersonaID(p.PersonaID)
	if err != nil {
		return nil, err
	}
	look, err := p.Look.look()
	if err != nil {
		return nil, err
	}
	return domain.PersonaLookSet{PersonaID: id, Look: look, At: at}, nil
}

func decodeTitleSet(payload string, at time.Time) (domain.Event, error) {
	var p personaTitleSetPayload
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		return nil, err
	}
	id, err := domain.ParsePersonaID(p.PersonaID)
	if err != nil {
		return nil, err
	}
	return domain.PersonaTitleSet{PersonaID: id, JobTitle: domain.RestoreJobTitle(p.Title), At: at}, nil
}

func decodePropsSet(payload string, at time.Time) (domain.Event, error) {
	var p personaPropsSetPayload
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		return nil, err
	}
	id, err := domain.ParsePersonaID(p.PersonaID)
	if err != nil {
		return nil, err
	}
	return domain.PersonaPropsSet{PersonaID: id, DeskProps: domain.RestoreDeskProps(p.Props), At: at}, nil
}

func decodeDeskSet(payload string, at time.Time) (domain.Event, error) {
	var p personaDeskSetPayload
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		return nil, err
	}
	id, err := domain.ParsePersonaID(p.PersonaID)
	if err != nil {
		return nil, err
	}
	from, err := domain.RestoreDesk(p.From)
	if err != nil {
		return nil, err
	}
	to, err := domain.RestoreDesk(p.To)
	if err != nil {
		return nil, err
	}
	return domain.PersonaDeskSet{PersonaID: id, From: from, To: to, At: at}, nil
}

func decodeModelSet(payload string, at time.Time) (domain.Event, error) {
	var p personaModelSetPayload
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		return nil, err
	}
	id, err := domain.ParsePersonaID(p.PersonaID)
	if err != nil {
		return nil, err
	}
	from, err := domain.RestoreModelTier(p.From)
	if err != nil {
		return nil, err
	}
	to, err := domain.RestoreModelTier(p.To)
	if err != nil {
		return nil, err
	}
	return domain.PersonaModelSet{PersonaID: id, From: from, To: to, FromName: domain.RestoreModelName(p.FromModel), Name: domain.RestoreModelName(p.Model), At: at}, nil
}

func decodeChromeSet(payload string, at time.Time) (domain.Event, error) {
	var p personaChromeSetPayload
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		return nil, err
	}
	id, err := domain.ParsePersonaID(p.PersonaID)
	if err != nil {
		return nil, err
	}
	choice := domain.ChromeDefault
	if p.Chrome != "" {
		if choice, err = domain.ParseChromeChoice(p.Chrome); err != nil {
			return nil, err
		}
	}
	return domain.PersonaChromeSet{PersonaID: id, Chrome: choice, At: at}, nil
}

func decodeMemorySet(payload string, at time.Time) (domain.Event, error) {
	var p personaMemorySetPayload
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		return nil, err
	}
	id, err := domain.ParsePersonaID(p.PersonaID)
	if err != nil {
		return nil, err
	}
	return domain.PersonaMemorySet{PersonaID: id, NotesEnabled: p.NotesEnabled, Proposals: p.Proposals, At: at}, nil
}

func decodeSendHomePending(payload string, at time.Time) (domain.Event, error) {
	var p personaSendHomePendingPayload
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		return nil, err
	}
	id, err := domain.ParsePersonaID(p.PersonaID)
	if err != nil {
		return nil, err
	}
	return domain.PersonaSendHomePending{PersonaID: id, At: at}, nil
}

func decodeSendHomeDropped(payload string, at time.Time) (domain.Event, error) {
	var p personaSendHomeDroppedPayload
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		return nil, err
	}
	id, err := domain.ParsePersonaID(p.PersonaID)
	if err != nil {
		return nil, err
	}
	reason, err := domain.ParseDropReason(p.Reason)
	if err != nil {
		return nil, err
	}
	return domain.PersonaSendHomeDropped{PersonaID: id, Reason: reason, At: at}, nil
}

func decodeRolePending(payload string, at time.Time) (domain.Event, error) {
	var p personaRolePendingPayload
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		return nil, err
	}
	id, err := domain.ParsePersonaID(p.PersonaID)
	if err != nil {
		return nil, err
	}
	role, err := domain.ParseRole(p.Role)
	if err != nil {
		return nil, err
	}
	return domain.PersonaRolePending{PersonaID: id, Role: role, At: at}, nil
}

func decodeRoleDropped(payload string, at time.Time) (domain.Event, error) {
	var p personaRoleDroppedPayload
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		return nil, err
	}
	id, err := domain.ParsePersonaID(p.PersonaID)
	if err != nil {
		return nil, err
	}
	reason, err := domain.ParseDropReason(p.Reason)
	if err != nil {
		return nil, err
	}
	return domain.PersonaRoleDropped{PersonaID: id, Reason: reason, At: at}, nil
}

func decodeHostSwapPending(payload string, at time.Time) (domain.Event, error) {
	var p personaHostSwapPendingPayload
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		return nil, err
	}
	id, err := domain.ParsePersonaID(p.PersonaID)
	if err != nil {
		return nil, err
	}
	role, err := domain.ParseRole(p.OldHostRole)
	if err != nil {
		return nil, err
	}
	return domain.PersonaHostSwapPending{PersonaID: id, OldHostRole: role, At: at}, nil
}

func decodeHostSwapDropped(payload string, at time.Time) (domain.Event, error) {
	var p personaHostSwapDroppedPayload
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		return nil, err
	}
	id, err := domain.ParsePersonaID(p.PersonaID)
	if err != nil {
		return nil, err
	}
	reason, err := domain.ParseDropReason(p.Reason)
	if err != nil {
		return nil, err
	}
	return domain.PersonaHostSwapDropped{PersonaID: id, Reason: reason, Note: p.Note, At: at}, nil
}

func decodeSetupSet(payload string, at time.Time) (domain.Event, error) {
	var p personaSetupSetPayload
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		return nil, err
	}
	id, err := domain.ParsePersonaID(p.PersonaID)
	if err != nil {
		return nil, err
	}
	return domain.PersonaSetupSet{PersonaID: id, OwnSetup: p.OwnSetup, At: at}, nil
}

func decodeRuntimeSet(payload string, at time.Time) (domain.Event, error) {
	var p personaRuntimeSetPayload
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		return nil, err
	}
	id, err := domain.ParsePersonaID(p.PersonaID)
	if err != nil {
		return nil, err
	}
	kind, err := domain.ParseRuntimeKind(p.Runtime)
	if err != nil {
		return nil, err
	}
	return domain.PersonaRuntimeSet{PersonaID: id, Runtime: kind, At: at}, nil
}

func decodeUpdated(payload string, at time.Time) (domain.Event, error) {
	var p personaUpdatedPayload
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		return nil, err
	}
	id, err := domain.ParsePersonaID(p.PersonaID)
	if err != nil {
		return nil, err
	}
	from, err := domain.ParseName(p.From)
	if err != nil {
		return nil, err
	}
	to, err := domain.ParseName(p.To)
	if err != nil {
		return nil, err
	}
	return domain.PersonaUpdated{PersonaID: id, From: from, To: to, At: at}, nil
}

func decodeConversation(payload string, at time.Time, build func(domain.PersonaID, domain.SessionID, time.Time) domain.Event) (domain.Event, error) {
	var p conversationPayload
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		return nil, err
	}
	id, err := domain.ParsePersonaID(p.PersonaID)
	if err != nil {
		return nil, err
	}
	session, err := domain.ParseSessionID(p.Session)
	if err != nil {
		return nil, err
	}
	return build(id, session, at), nil
}

func decodeMessageQueued(payload string, at time.Time) (domain.Event, error) {
	var p messageQueuedPayload
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		return nil, err
	}
	persona, err := domain.ParsePersonaID(p.PersonaID)
	if err != nil {
		return nil, err
	}
	message, err := domain.ParseMessageID(p.MessageID)
	if err != nil {
		return nil, err
	}
	return domain.MessageQueued{PersonaID: persona, MessageID: message, Text: p.Text, At: at}, nil
}

func decodeGoalSuggested(payload string, at time.Time) (domain.Event, error) {
	var p goalSuggestedPayload
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		return nil, err
	}
	persona, err := domain.ParsePersonaID(p.PersonaID)
	if err != nil {
		return nil, err
	}
	id, err := domain.ParseSuggestionID(p.SuggestionID)
	if err != nil {
		return nil, err
	}
	return domain.GoalSuggested{PersonaID: persona, SuggestionID: id, Brief: p.Brief, From: domain.PersonaID(p.From), ProjectID: domain.ProjectID(p.ProjectID), At: at}, nil
}

func decodeSuggestionResolved(payload string, at time.Time) (domain.Event, error) {
	var p suggestionResolvedPayload
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		return nil, err
	}
	persona, err := domain.ParsePersonaID(p.PersonaID)
	if err != nil {
		return nil, err
	}
	id, err := domain.ParseSuggestionID(p.SuggestionID)
	if err != nil {
		return nil, err
	}
	var goal domain.GoalID
	if p.GoalID != "" {
		if goal, err = domain.ParseGoalID(p.GoalID); err != nil {
			return nil, err
		}
	}
	return domain.SuggestionResolved{PersonaID: persona, SuggestionID: id, Outcome: domain.SuggestionOutcome(p.Outcome), GoalID: goal, At: at}, nil
}

func decodeMessageDelivered(payload string, at time.Time) (domain.Event, error) {
	var p messageDeliveredPayload
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		return nil, err
	}
	persona, err := domain.ParsePersonaID(p.PersonaID)
	if err != nil {
		return nil, err
	}
	message, err := domain.ParseMessageID(p.MessageID)
	if err != nil {
		return nil, err
	}
	run, err := domain.ParseRunID(p.RunID)
	if err != nil {
		return nil, err
	}
	return domain.MessageDelivered{PersonaID: persona, MessageID: message, RunID: run, At: at}, nil
}
