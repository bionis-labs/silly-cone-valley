package domain

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	maxRoomTopicRunes  = 500
	maxRoomFactsQuoted = 2800
	maxRoomTextRunes   = 2000
	maxRoomEndingRunes = 500
	maxRoomRecordRunes = 200
	maxRoomRefRunes    = 200

	maxRoomPostRunes  = 20000
	maxRoomPostsRunes = 60000
	roomRunesPerWord  = 11
)

type RoomID string

func ParseRoomID(s string) (RoomID, error) {
	id, err := parseUUID("room_id", s)
	return RoomID(id), err
}

func (id RoomID) String() string { return string(id) }

type RoomTopic struct{ text string }

func ParseRoomTopic(s string) (RoomTopic, error) {
	s = strings.TrimSpace(s)
	switch {
	case s == "":
		return RoomTopic{}, invalid("topic", "is empty")
	case utf8.RuneCountInString(s) > maxRoomTopicRunes:
		return RoomTopic{}, invalid("topic", "is longer than 500 characters")
	case strings.ContainsFunc(s, func(r rune) bool { return !strconv.IsPrint(r) }):
		return RoomTopic{}, invalid("topic", "is one line of printable characters")
	}
	return RoomTopic{text: s}, nil
}

func (t RoomTopic) String() string { return t.text }

type RoomFacts struct{ text string }

func ParseRoomFacts(s string) (RoomFacts, error) {
	s = strings.TrimSpace(s)
	if strings.ContainsRune(s, 0) {
		return RoomFacts{}, invalid("facts", "hold a NUL character")
	}
	if quoted := QuotedRunes(s); quoted > maxRoomFactsQuoted {
		return RoomFacts{}, invalid("facts", fmt.Sprintf("have %d characters once quoted for the turn packets and the limit is %d", quoted, maxRoomFactsQuoted))
	}
	return RoomFacts{text: s}, nil
}

func (f RoomFacts) String() string { return f.text }

type RoomState string

const (
	RoomStateOpen      RoomState = "open"
	RoomStateDeciding  RoomState = "deciding"
	RoomStateDecided   RoomState = "decided"
	RoomStateEscalated RoomState = "escalated"
	RoomStateClosed    RoomState = "closed"
)

var roomStates = []RoomState{RoomStateOpen, RoomStateDeciding, RoomStateDecided, RoomStateEscalated, RoomStateClosed}

func ParseRoomState(s string) (RoomState, error) {
	if state := RoomState(s); slices.Contains(roomStates, state) {
		return state, nil
	}
	return "", invalid("state", "is not a state of a war room")
}

func (s RoomState) Live() bool { return s == RoomStateOpen || s == RoomStateDeciding }

type RoomPart string

const (
	RoomPartStatement   RoomPart = "statement"
	RoomPartSummary     RoomPart = "summary"
	RoomPartProposal    RoomPart = "proposal"
	RoomPartNoAgreement RoomPart = "no_agreement"
	RoomPartAnswer      RoomPart = "answer"
	RoomPartOwner       RoomPart = "owner"
)

type RoomStance string

const (
	RoomStancePropose  RoomStance = "propose"
	RoomStanceSupport  RoomStance = "support"
	RoomStanceObject   RoomStance = "object"
	RoomStanceQuestion RoomStance = "question"
	RoomStanceAgree    RoomStance = "agree"
)

type RoomAction string

const (
	RoomActionSummary     RoomAction = "summary"
	RoomActionPropose     RoomAction = "propose"
	RoomActionNoAgreement RoomAction = "no_agreement"
)

type RoomActor string

const (
	RoomByEngine RoomActor = "engine"
	RoomByOwner  RoomActor = "owner"
)

type RoomStatement struct {
	Turn      int
	Part      RoomPart
	Persona   PersonaID
	Run       RunID
	Round     int
	Stance    RoomStance
	Text      string
	Rationale string
	Refs      []string
	At        time.Time
}

type RoomDecision struct {
	Text      string
	Rationale string
	By        RoomActor
	At        time.Time
	Record    string
	Replaces  string
}

type RoomOpening struct {
	ID        RoomID
	Trigger   RoomTrigger
	Parties   [2]PersonaID
	Moderator PersonaID
	Topic     RoomTopic
	Facts     RoomFacts
}

type Room struct {
	id        RoomID
	trigger   RoomTrigger
	parties   [2]PersonaID
	moderator PersonaID
	topic     RoomTopic
	facts     RoomFacts
	state     RoomState
	conversed bool
	said      []RoomStatement
	failed    [roomTurnCount + 1]int
	decision  RoomDecision
	ending    string
	closedBy  RoomActor
	openedAt  time.Time
	endedAt   time.Time
}

func (in RoomOpening) validate() error {
	parsed, err := ParseRoomID(string(in.ID))
	if err != nil || parsed != in.ID {
		return invalid("room_id", "is not a lowercase uuid")
	}
	if err := in.Trigger.validate(); err != nil {
		return err
	}
	if derived, auto := in.Trigger.DerivedID(); auto && derived != in.ID {
		return invalid("room_id", "is not the id of its trigger")
	}
	a, b := in.Parties[0], in.Parties[1]
	switch {
	case a == "" || b == "":
		return invalid("parties", "need two personas")
	case a == b:
		return invalid("parties", "are one persona")
	case in.Moderator == "":
		return invalid("moderator", "is empty")
	case a == in.Moderator || b == in.Moderator:
		return invalid("parties", "cannot include the host, who moderates the room")
	case in.Topic.text == "":
		return invalid("topic", "is empty")
	}
	return nil
}

func OpenRoom(in RoomOpening, at time.Time) (Room, []Event, error) {
	if err := in.validate(); err != nil {
		return Room{}, nil, err
	}
	room := Room{
		id: in.ID, trigger: in.Trigger, parties: in.Parties, moderator: in.Moderator, topic: in.Topic, facts: in.Facts,
		state: RoomStateOpen, conversed: true, openedAt: at,
	}
	return room, []Event{room.opened(at)}, nil
}

func OpenRoomEscalated(in RoomOpening, ending string, at time.Time) (Room, []Event, error) {
	if err := in.validate(); err != nil {
		return Room{}, nil, err
	}
	ending, err := boundedText("ending", ending, maxRoomEndingRunes)
	if err != nil {
		return Room{}, nil, err
	}
	room := Room{
		id: in.ID, trigger: in.Trigger, parties: in.Parties, moderator: in.Moderator, topic: in.Topic, facts: in.Facts,
		state: RoomStateEscalated, ending: ending, openedAt: at,
	}
	return room, []Event{room.opened(at)}, nil
}

func (r Room) opened(at time.Time) RoomOpened {
	return RoomOpened{
		RoomID: r.id, Trigger: r.trigger, Parties: r.parties, Moderator: r.moderator, Topic: r.topic.text, Facts: r.facts.text,
		State: r.state, Ending: r.ending, At: at,
	}
}

func (r Room) ID() RoomID { return r.id }

func (r Room) Trigger() RoomTrigger { return r.trigger }

func (r Room) Parties() [2]PersonaID { return r.parties }

func (r Room) Moderator() PersonaID { return r.moderator }

func (r Room) Topic() RoomTopic { return r.topic }

func (r Room) Facts() RoomFacts { return r.facts }

func (r Room) State() RoomState { return r.state }

func (r Room) Conversed() bool { return r.conversed }

func (r Room) Said() []RoomStatement { return slices.Clone(r.said) }

func (r Room) Failures(turn int) int {
	if turn < 1 || turn > roomTurnCount {
		return 0
	}
	return r.failed[turn]
}

func (r Room) Decision() RoomDecision { return r.decision }

func (r Room) Ending() string { return r.ending }

func (r Room) ClosedBy() RoomActor { return r.closedBy }

func (r Room) OpenedAt() time.Time { return r.openedAt }

func (r Room) EndedAt() time.Time { return r.endedAt }

func (r Room) withSaid(s RoomStatement) Room {
	r.said = append(slices.Clip(r.said), s)
	return r
}

func (r Room) escalated(reason string, at time.Time) (Room, Event) {
	reason = ClipRunes(OneLine(reason), maxRoomEndingRunes)
	r.state, r.ending = RoomStateEscalated, reason
	return r, RoomEscalated{RoomID: r.id, Reason: reason, At: at}
}

func (r Room) Escalate(reason string, at time.Time) (Room, []Event, error) {
	if !r.state.Live() {
		return r, nil, conflict("a " + string(r.state) + " war room cannot be sent to you")
	}
	reason, err := boundedText("reason", reason, maxRoomEndingRunes)
	if err != nil {
		return r, nil, err
	}
	next, event := r.escalated(reason, at)
	return next, []Event{event}, nil
}

func (r Room) Close(by RoomActor, reason string, at time.Time) (Room, []Event, error) {
	if r.state == RoomStateDecided || r.state == RoomStateClosed {
		return r, nil, conflict("a " + string(r.state) + " war room cannot be closed")
	}
	if by != RoomByEngine && by != RoomByOwner {
		return r, nil, invalid("by", "is not the engine or the owner")
	}
	reason, err := boundedText("reason", reason, maxRoomEndingRunes)
	if err != nil {
		return r, nil, err
	}
	r.state, r.closedBy, r.ending, r.endedAt = RoomStateClosed, by, reason, at
	return r, []Event{RoomClosed{RoomID: r.id, By: by, Reason: reason, At: at}}, nil
}

func (r Room) Decide(decision string, at time.Time) (Room, []Event, error) {
	if r.state == RoomStateClosed {
		return r, nil, conflict("a closed war room cannot be decided")
	}
	decision, err := boundedText("decision", decision, maxRoomTextRunes)
	if err != nil {
		return r, nil, err
	}
	replaces := r.decision.Record
	r.state, r.endedAt = RoomStateDecided, at
	r.decision = RoomDecision{Text: decision, By: RoomByOwner, At: at, Replaces: replaces}
	return r, []Event{RoomDecided{RoomID: r.id, Decision: decision, By: RoomByOwner, Replaces: replaces, At: at}}, nil
}

func (r Room) Recorded(decidedAt time.Time, record string) (Room, error) {
	if r.state != RoomStateDecided {
		return r, conflict("only a decided war room has a record")
	}
	if !decidedAt.Equal(r.decision.At) {
		return r, conflict("the record is not of the decision the room stands on")
	}
	record, err := boundedText("record", record, maxRoomRecordRunes)
	if err != nil {
		return r, err
	}
	if r.decision.Record != "" && r.decision.Record != record {
		return r, conflict("the decision already has another record")
	}
	r.decision.Record = record
	return r, nil
}

func RoomTextCharacters(words int) int { return words * roomRunesPerWord }

func QuotedRunes(s string) int { return utf8.RuneCountInString(strconv.Quote(s)) }

func (r Room) postedRunes() int {
	total := 0
	for _, s := range r.said {
		if s.Part == RoomPartOwner {
			total += QuotedRunes(s.Text)
		}
	}
	return total
}

func (r Room) Post(text string, at time.Time) (Room, []Event, error) {
	prompt, err := ParsePrompt(text)
	if err != nil {
		return r, nil, err
	}
	quoted := QuotedRunes(prompt.String())
	if quoted > maxRoomPostRunes {
		return r, nil, invalid("text", fmt.Sprintf("has %d characters once quoted for the turn packets and the limit is %d", quoted, maxRoomPostRunes))
	}
	if total := r.postedRunes() + quoted; total > maxRoomPostsRunes {
		return r, nil, invalid("text", fmt.Sprintf("would bring the owner's posts in this room to %d characters once quoted and the limit is %d", total, maxRoomPostsRunes))
	}
	said := RoomStatement{Part: RoomPartOwner, Text: prompt.String(), At: at}
	return r.withSaid(said), []Event{said.event(r.id)}, nil
}

func (s RoomStatement) event(room RoomID) RoomSaid {
	return RoomSaid{
		RoomID: room, Turn: s.Turn, Part: s.Part, Persona: s.Persona, Run: s.Run, Round: s.Round, Stance: s.Stance,
		Text: s.Text, Rationale: s.Rationale, Refs: s.Refs, At: s.At,
	}
}

type RoomSnapshot struct {
	ID        RoomID
	Trigger   RoomTrigger
	Parties   [2]PersonaID
	Moderator PersonaID
	Topic     RoomTopic
	Facts     RoomFacts
	State     RoomState
	Conversed bool
	Said      []RoomStatement
	Failed    map[int]int
	Decision  RoomDecision
	Ending    string
	ClosedBy  RoomActor
	OpenedAt  time.Time
	EndedAt   time.Time
}

func (r Room) Snapshot() RoomSnapshot {
	failed := map[int]int{}
	for turn, count := range r.failed {
		if count > 0 {
			failed[turn] = count
		}
	}
	return RoomSnapshot{
		ID: r.id, Trigger: r.trigger, Parties: r.parties, Moderator: r.moderator, Topic: r.topic, Facts: r.facts, State: r.state, Conversed: r.conversed,
		Said: slices.Clone(r.said), Failed: failed, Decision: r.decision, Ending: r.ending, ClosedBy: r.closedBy, OpenedAt: r.openedAt, EndedAt: r.endedAt,
	}
}

func RestoreRoom(s RoomSnapshot) (Room, error) {
	opening := RoomOpening{ID: s.ID, Trigger: s.Trigger, Parties: s.Parties, Moderator: s.Moderator, Topic: s.Topic, Facts: s.Facts}
	if err := opening.validate(); err != nil {
		return Room{}, err
	}
	if err := s.validateEnding(); err != nil {
		return Room{}, err
	}
	room := Room{
		id: s.ID, trigger: s.Trigger, parties: s.Parties, moderator: s.Moderator, topic: s.Topic, facts: s.Facts, state: s.State, conversed: s.Conversed,
		said: slices.Clone(s.Said), decision: s.Decision, ending: s.Ending, closedBy: s.ClosedBy, openedAt: s.OpenedAt, endedAt: s.EndedAt,
	}
	for turn, count := range s.Failed {
		if turn < 1 || turn > roomTurnCount || count < 1 {
			return Room{}, invalid("failed", "names a turn that does not exist")
		}
		room.failed[turn] = count
	}
	return room, nil
}

func (s RoomSnapshot) validateEnding() error {
	switch {
	case !slices.Contains(roomStates, s.State):
		return invalid("state", "is not a state of a war room")
	case s.State == RoomStateDecided && (s.Decision.Text == "" || s.Decision.By == ""):
		return invalid("decision", "a decided war room has a decision and who made it")
	case s.State == RoomStateEscalated && s.Ending == "":
		return invalid("ending", "an escalated war room says why")
	case s.State == RoomStateClosed && s.ClosedBy == "":
		return invalid("closed_by", "a closed war room says who closed it")
	case !s.Conversed && (s.State.Live() || slices.ContainsFunc(s.Said, func(st RoomStatement) bool { return st.Part != RoomPartOwner })):
		return invalid("conversed", "a war room that never conversed has no turns and is never live")
	case s.needsProposal() && !slices.ContainsFunc(s.Said, func(st RoomStatement) bool { return st.Part == RoomPartProposal }):
		return invalid("said", "a war room that is deciding, or decided by agreement, holds the proposal")
	}
	return nil
}

func (s RoomSnapshot) needsProposal() bool {
	return s.State == RoomStateDeciding || s.State == RoomStateDecided && s.Decision.By == RoomByEngine
}

func roomWordLimit(field, text string, limit int) (string, error) {
	text = strings.TrimSpace(text)
	count := len(strings.Fields(text))
	switch {
	case count == 0:
		return "", invalid(field, "is empty")
	case count > limit:
		return "", invalid(field, fmt.Sprintf("has %d words and the limit is %d", count, limit))
	case QuotedRunes(text) > RoomTextCharacters(limit):
		return "", invalid(field, fmt.Sprintf("has %d characters once quoted and the limit is %d (a quote mark, a backslash or a line break counts as two)", QuotedRunes(text), RoomTextCharacters(limit)))
	case strings.ContainsRune(text, 0):
		return "", invalid(field, "holds a NUL character")
	}
	return text, nil
}

func parseRoomRefs(refs []string, limit int) ([]string, error) {
	if len(refs) > limit {
		return nil, invalid("refs", fmt.Sprintf("has %d refs and the limit is %d", len(refs), limit))
	}
	var out []string
	for _, ref := range refs {
		ref = strings.TrimSpace(ref)
		if ref == "" || utf8.RuneCountInString(ref) > maxRoomRefRunes || strings.ContainsRune(ref, 0) {
			return nil, invalid("refs", "each ref is 1 to 200 characters")
		}
		out = append(out, ref)
	}
	return out, nil
}
