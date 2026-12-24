package sqlite

import (
	"encoding/json/v2"
	"fmt"
	"strings"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const payloadVersion = 1

type record struct {
	eventType string
	version   int
	at        string
	payload   string
	runID     string
	taskID    string
	goalID    string
	roomID    string
}

type lookPayload struct {
	Skin       string            `json:"skin"`
	Hair       string            `json:"hair"`
	Hair2      string            `json:"hair2,omitempty"`
	Style      string            `json:"style"`
	Shirt      string            `json:"shirt"`
	Outfit     string            `json:"outfit,omitempty"`
	Pattern    string            `json:"pattern,omitempty"`
	Accent     string            `json:"accent,omitempty"`
	Under      string            `json:"under,omitempty"`
	Bottom     string            `json:"bottom,omitempty"`
	Pants      string            `json:"pants,omitempty"`
	Shoes      string            `json:"shoes,omitempty"`
	Frame      string            `json:"frame,omitempty"`
	Beard      string            `json:"beard,omitempty"`
	Beard2     string            `json:"beard2,omitempty"`
	HairSplit  string            `json:"hair_split,omitempty"`
	BeardSplit string            `json:"beard_split,omitempty"`
	Acc        []string          `json:"acc"`
	AccColours map[string]string `json:"acc_colours,omitempty"`
}

func lookPayloadOf(l domain.Look) *lookPayload {
	if l.IsZero() {
		return nil
	}
	p := l.Parts()
	return &lookPayload{Skin: p.Skin, Hair: p.Hair, Hair2: p.Hair2, Style: p.Style, Shirt: p.Shirt, Outfit: p.Outfit, Pattern: p.Pattern, Accent: p.Accent, Under: p.Under, Bottom: p.Bottom, Pants: p.Pants, Shoes: p.Shoes, Frame: p.Frame, Beard: p.Beard, Beard2: p.Beard2, HairSplit: p.HairSplit, BeardSplit: p.BeardSplit, Acc: p.Accessories, AccColours: p.AccessoryColours}
}

func (p *lookPayload) look() (domain.Look, error) {
	if p == nil {
		return domain.Look{}, nil
	}
	return domain.RestoreLook(domain.LookParts{Skin: p.Skin, Hair: p.Hair, Hair2: p.Hair2, Style: p.Style, Shirt: p.Shirt, Outfit: p.Outfit, Pattern: p.Pattern, Accent: p.Accent, Under: p.Under, Bottom: p.Bottom, Pants: p.Pants, Shoes: p.Shoes, Frame: p.Frame, Beard: p.Beard, Beard2: p.Beard2, HairSplit: p.HairSplit, BeardSplit: p.BeardSplit, Accessories: p.Acc, AccessoryColours: p.AccColours})
}

func encodeDeskProps(p domain.DeskProps) string { return strings.Join(p.IDs(), ",") }

func decodeDeskProps(raw string) domain.DeskProps {
	if raw == "" {
		return domain.DeskProps{}
	}
	return domain.RestoreDeskProps(strings.Split(raw, ","))
}

func encodeLook(l domain.Look) (string, error) {
	payload := lookPayloadOf(l)
	if payload == nil {
		return "", nil
	}
	body, err := json.Marshal(payload)
	return string(body), err
}

func decodeLook(raw string) (domain.Look, error) {
	if raw == "" {
		return domain.Look{}, nil
	}
	var payload lookPayload
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return domain.Look{}, err
	}
	return payload.look()
}

type queuedRow struct {
	ID   string `json:"id"`
	Text string `json:"text"`
	At   string `json:"at"`
}

func encodeQueue(queue []domain.QueuedMessage) (string, error) {
	if len(queue) == 0 {
		return "", nil
	}
	rows := make([]queuedRow, 0, len(queue))
	for _, m := range queue {
		rows = append(rows, queuedRow{ID: m.ID.String(), Text: m.Text.String(), At: m.At.UTC().Format(time.RFC3339Nano)})
	}
	body, err := json.Marshal(rows)
	return string(body), err
}

func decodeQueue(raw string) ([]domain.QueuedMessage, error) {
	if raw == "" {
		return nil, nil
	}
	var rows []queuedRow
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		return nil, err
	}
	queue := make([]domain.QueuedMessage, 0, len(rows))
	for _, row := range rows {
		id, err := domain.ParseMessageID(row.ID)
		if err != nil {
			return nil, err
		}
		text, err := domain.ParsePrompt(row.Text)
		if err != nil {
			return nil, err
		}
		at, err := time.Parse(time.RFC3339Nano, row.At)
		if err != nil {
			return nil, err
		}
		queue = append(queue, domain.QueuedMessage{ID: id, Text: text, At: at.UTC()})
	}
	return queue, nil
}

type suggestionRow struct {
	ID      string `json:"id"`
	Brief   string `json:"brief"`
	At      string `json:"at"`
	From    string `json:"from,omitempty"`
	Project string `json:"project,omitempty"`
}

func encodeSuggestions(suggestions []domain.GoalSuggestion) (string, error) {
	if len(suggestions) == 0 {
		return "", nil
	}
	rows := make([]suggestionRow, 0, len(suggestions))
	for _, g := range suggestions {
		rows = append(rows, suggestionRow{ID: g.ID.String(), Brief: g.Brief.String(), At: g.At.UTC().Format(time.RFC3339Nano), From: g.From.String(), Project: string(g.Project)})
	}
	body, err := json.Marshal(rows)
	return string(body), err
}

func decodeSuggestions(raw string) ([]domain.GoalSuggestion, error) {
	if raw == "" {
		return nil, nil
	}
	var rows []suggestionRow
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		return nil, err
	}
	suggestions := make([]domain.GoalSuggestion, 0, len(rows))
	for _, row := range rows {
		id, err := domain.ParseSuggestionID(row.ID)
		if err != nil {
			return nil, err
		}
		brief, err := domain.ParseBrief(row.Brief)
		if err != nil {
			return nil, err
		}
		at, err := time.Parse(time.RFC3339Nano, row.At)
		if err != nil {
			return nil, err
		}
		suggestions = append(suggestions, domain.GoalSuggestion{ID: id, Brief: brief, At: at.UTC(), From: domain.PersonaID(row.From), Project: domain.ProjectID(row.Project)})
	}
	return suggestions, nil
}

func encodeEvent(e domain.Event) (record, error) {
	payload, ok := encodeFamilyEvent(e)
	if !ok {
		return record{}, fmt.Errorf("sqlite: encode event: unknown event type %T", e)
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return record{}, fmt.Errorf("sqlite: encode %s: %w", e.EventName(), err)
	}
	runID, _ := domain.RunOf(e)
	taskID, _ := domain.TaskOf(e)
	goalID, _ := domain.GoalOf(e)
	roomID, _ := domain.RoomOf(e)
	return record{
		eventType: e.EventName(),
		version:   payloadVersion,
		at:        e.OccurredAt().UTC().Format(time.RFC3339Nano),
		payload:   string(body),
		runID:     runID.String(),
		taskID:    taskID.String(),
		goalID:    goalID.String(),
		roomID:    roomID.String(),
	}, nil
}

var familyEncoders = []func(domain.Event) (any, bool){encodePersonaEvent, encodeRunEvent, encodeWorkEvent, encodeGoalEvent, encodeRoomEvent, encodeProposalEvent, encodeAskEvent, encodeShareEvent, encodeProgressEvent, encodeConfirmationEvent, encodeSettingsEvent, encodeOwnerEvent, encodeSnoozeEvent, encodeScheduleEvent}

func encodeFamilyEvent(e domain.Event) (any, bool) {
	for _, encode := range familyEncoders {
		if payload, ok := encode(e); ok {
			return payload, true
		}
	}
	return nil, false
}

var familyDecoders = []func(eventType, payload string, at time.Time) (domain.Event, bool, error){
	decodePersonaEvent, decodeRunEvent, decodeWorkEvent, decodeGoalEvent, decodeRoomEvent, decodeProposalEvent, decodeAskEvent, decodeShareEvent, decodeProgressEvent, decodeConfirmationEvent, decodeSettingsEvent, decodeOwnerEvent, decodeSnoozeEvent, decodeScheduleEvent,
}

func decodeEvent(r record) (domain.Event, error) {
	if r.version != payloadVersion {
		return nil, fmt.Errorf("sqlite: decode %s: unsupported payload version %d", r.eventType, r.version)
	}
	at, err := time.Parse(time.RFC3339Nano, r.at)
	if err != nil {
		return nil, fmt.Errorf("sqlite: decode %s: parse time: %w", r.eventType, err)
	}
	var event domain.Event
	known := false
	for _, decode := range familyDecoders {
		if event, known, err = decode(r.eventType, r.payload, at.UTC()); known {
			break
		}
	}
	if !known {
		return nil, fmt.Errorf("sqlite: decode event: unknown event type %q", r.eventType)
	}
	if err != nil {
		return nil, fmt.Errorf("sqlite: decode %s: %w", r.eventType, err)
	}
	return event, nil
}

func parsePersonaParts(id, name, role string) (domain.PersonaID, domain.Name, domain.Role, error) {
	personaID, err := domain.ParsePersonaID(id)
	if err != nil {
		return "", domain.Name{}, "", err
	}
	parsedName, err := domain.ParseName(name)
	if err != nil {
		return "", domain.Name{}, "", err
	}
	parsedRole, err := domain.ParseRole(role)
	if err != nil {
		return "", domain.Name{}, "", err
	}
	return personaID, parsedName, parsedRole, nil
}

func decodePersona(id, name, role, brief, look, title, deskProps, conversation, queue, suggestions, dismissedAt, desk, modelTier, modelName string, notesOff, notesAsk, ownSetup, goingHome bool, hostSwap, runtime, chrome, roleChange string) (domain.Persona, error) {
	personaID, parsedName, parsedRole, err := parsePersonaParts(id, name, role)
	if err != nil {
		return domain.Persona{}, fmt.Errorf("sqlite: decode persona %q: %w", id, err)
	}
	parsedBrief, err := domain.ParsePersonaBrief(brief)
	if err != nil {
		return domain.Persona{}, fmt.Errorf("sqlite: decode persona %q: %w", id, err)
	}
	parsedLook, err := decodeLook(look)
	if err != nil {
		return domain.Persona{}, fmt.Errorf("sqlite: decode persona %q look: %w", id, err)
	}
	parsedTitle := domain.RestoreJobTitle(title)
	parsedProps := decodeDeskProps(deskProps)
	var session domain.SessionID
	if conversation != "" {
		if session, err = domain.ParseSessionID(conversation); err != nil {
			return domain.Persona{}, fmt.Errorf("sqlite: decode persona %q: %w", id, err)
		}
	}
	waiting, err := decodeQueue(queue)
	if err != nil {
		return domain.Persona{}, fmt.Errorf("sqlite: decode persona %q queue: %w", id, err)
	}
	suggested, err := decodeSuggestions(suggestions)
	if err != nil {
		return domain.Persona{}, fmt.Errorf("sqlite: decode persona %q suggestions: %w", id, err)
	}
	var dismissed time.Time
	if dismissedAt != "" {
		if dismissed, err = time.Parse(time.RFC3339Nano, dismissedAt); err != nil {
			return domain.Persona{}, fmt.Errorf("sqlite: decode persona %q dismissed_at: %w", id, err)
		}
	}
	parsedDesk, err := domain.RestoreDesk(desk)
	if err != nil {
		return domain.Persona{}, fmt.Errorf("sqlite: decode persona %q desk: %w", id, err)
	}
	parsedTier, err := domain.RestoreModelTier(modelTier)
	if err != nil {
		return domain.Persona{}, fmt.Errorf("sqlite: decode persona %q model tier: %w", id, err)
	}
	parsedModel := domain.RestoreModelName(modelName)
	persona, err := domain.RestorePersona(domain.PersonaSnapshot{ID: personaID, Name: parsedName, Role: parsedRole, Brief: parsedBrief, Look: parsedLook, JobTitle: parsedTitle, DeskProps: parsedProps, Conversation: session, Queue: waiting, Suggestions: suggested, DismissedAt: dismissed.UTC(), Desk: parsedDesk, ModelTier: parsedTier, ModelName: parsedModel, NotesOff: notesOff, NotesAsk: notesAsk, OwnSetup: ownSetup, Chrome: domain.ChromeChoice(chrome), Runtime: domain.RuntimeKind(runtime), GoingHome: goingHome, HostSwap: domain.Role(hostSwap), RoleChange: domain.Role(roleChange)})
	if err != nil {
		return domain.Persona{}, fmt.Errorf("sqlite: decode persona %q: %w", id, err)
	}
	return persona, nil
}
