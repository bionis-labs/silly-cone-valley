package domain

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

const (
	roomTurnCount      = 8
	statementWords     = 150
	shortWords         = 80
	maxRoomStatements  = 5
	hostIndex          = 2
	firstAnswerTurn    = 7
	proposalTurn       = 6
	agreementsToDecide = 2
	failuresBeforeYou  = 2
)

type RoomTier string

const (
	RoomTierRole RoomTier = "role"
	RoomTierFast RoomTier = "fast"
	RoomTierHost RoomTier = "host"
)

type RoomTurn struct {
	Number         int
	Speaker        PersonaID
	Part           RoomPart
	Round          int
	Stances        []RoomStance
	Words          int
	RationaleWords int
	Refs           int
	Tier           RoomTier
}

type turnSpec struct {
	speaker        int
	part           RoomPart
	round          int
	stances        []RoomStance
	words          int
	rationaleWords int
	refs           int
	tier           RoomTier
}

var (
	argueStances  = []RoomStance{RoomStancePropose, RoomStanceSupport, RoomStanceObject, RoomStanceQuestion}
	answerStances = []RoomStance{RoomStanceAgree, RoomStanceObject}
)

var turnSpecs = [roomTurnCount + 1]turnSpec{
	1: {0, RoomPartStatement, 1, argueStances, statementWords, 0, maxRoomStatements, RoomTierRole},
	2: {1, RoomPartStatement, 1, argueStances, statementWords, 0, maxRoomStatements, RoomTierRole},
	3: {hostIndex, RoomPartSummary, 1, nil, shortWords, 0, 0, RoomTierFast},
	4: {1, RoomPartStatement, 2, argueStances, statementWords, 0, maxRoomStatements, RoomTierRole},
	5: {0, RoomPartStatement, 2, argueStances, statementWords, 0, maxRoomStatements, RoomTierRole},
	6: {hostIndex, RoomPartProposal, 2, nil, statementWords, shortWords, 0, RoomTierHost},
	7: {0, RoomPartAnswer, 0, answerStances, shortWords, 0, 0, RoomTierRole},
	8: {1, RoomPartAnswer, 0, answerStances, shortWords, 0, 0, RoomTierRole},
}

func (r Room) turn(number int) RoomTurn {
	spec := turnSpecs[number]
	speaker := r.moderator
	if spec.speaker != hostIndex {
		speaker = r.parties[spec.speaker]
	}
	return RoomTurn{
		Number: number, Speaker: speaker, Part: spec.part, Round: spec.round, Stances: slices.Clone(spec.stances),
		Words: spec.words, RationaleWords: spec.rationaleWords, Refs: spec.refs, Tier: spec.tier,
	}
}

func (r Room) spoke(turn int) bool {
	return slices.ContainsFunc(r.said, func(s RoomStatement) bool { return s.Turn == turn })
}

func (r Room) Next() []RoomTurn {
	switch r.state {
	case RoomStateOpen:
		for number := 1; number <= proposalTurn; number++ {
			if !r.spoke(number) {
				return []RoomTurn{r.turn(number)}
			}
		}
	case RoomStateDeciding:
		var turns []RoomTurn
		for number := firstAnswerTurn; number <= roomTurnCount; number++ {
			if !r.spoke(number) {
				turns = append(turns, r.turn(number))
			}
		}
		return turns
	}
	return nil
}

func (r Room) pendingTurn(number int) (RoomTurn, error) {
	if !r.state.Live() {
		return RoomTurn{}, conflict("a " + string(r.state) + " war room takes no turns")
	}
	next := r.Next()
	i := slices.IndexFunc(next, func(t RoomTurn) bool { return t.Number == number })
	if i < 0 {
		return RoomTurn{}, conflict(fmt.Sprintf("turn %d is not the next turn", number))
	}
	return next[i], nil
}

func (r Room) takeTurn(number int, persona PersonaID, parts ...RoomPart) (RoomTurn, error) {
	turn, err := r.pendingTurn(number)
	if err != nil {
		return RoomTurn{}, err
	}
	if turn.Speaker != persona || !slices.Contains(parts, turn.Part) {
		return RoomTurn{}, conflict(fmt.Sprintf("turn %d is not this persona's to take", number))
	}
	return turn, nil
}

type RoomSay struct {
	Turn    int
	Persona PersonaID
	Name    string
	Run     RunID
	Stance  RoomStance
	Text    string
	Refs    []string
}

func (r Room) Say(in RoomSay, at time.Time) (Room, []Event, error) {
	turn, err := r.takeTurn(in.Turn, in.Persona, RoomPartStatement, RoomPartAnswer)
	if err != nil {
		return r, nil, err
	}
	if !slices.Contains(turn.Stances, in.Stance) {
		return r, nil, invalid("stance", fmt.Sprintf("is not one of %v on this turn", turn.Stances))
	}
	text, err := roomWordLimit("text", in.Text, turn.Words)
	if err != nil {
		return r, nil, err
	}
	refs, err := parseRoomRefs(in.Refs, turn.Refs)
	if err != nil {
		return r, nil, err
	}
	said := RoomStatement{Turn: turn.Number, Part: turn.Part, Persona: in.Persona, Run: in.Run, Round: turn.Round, Stance: in.Stance, Text: text, Refs: refs, At: at}
	next, events := r.withSaid(said), []Event{said.event(r.id)}
	if turn.Part != RoomPartAnswer {
		return next, events, nil
	}
	return next.answered(said, in.Name, at, events)
}

func (r Room) answered(said RoomStatement, name string, at time.Time, events []Event) (Room, []Event, error) {
	if said.Stance == RoomStanceObject {
		if name = strings.TrimSpace(name); name == "" {
			name = said.Persona.String()
		}
		next, escalated := r.escalated(name+" objected: "+said.Text, at)
		return next, append(events, escalated), nil
	}
	agreed := 0
	for _, s := range r.said {
		if s.Part == RoomPartAnswer && s.Stance == RoomStanceAgree {
			agreed++
		}
	}
	if agreed < agreementsToDecide {
		return r, events, nil
	}
	found := slices.IndexFunc(r.said, func(s RoomStatement) bool { return s.Part == RoomPartProposal })
	if found < 0 {
		return r, nil, conflict("the room has no proposal to agree to")
	}
	proposal := r.said[found]
	r.state, r.endedAt = RoomStateDecided, at
	r.decision = RoomDecision{Text: proposal.Text, Rationale: proposal.Rationale, By: RoomByEngine, At: at}
	return r, append(events, RoomDecided{RoomID: r.id, Decision: proposal.Text, Rationale: proposal.Rationale, By: RoomByEngine, At: at}), nil
}

type RoomModeration struct {
	Turn      int
	Persona   PersonaID
	Run       RunID
	Action    RoomAction
	Text      string
	Rationale string
}

func (r Room) Moderate(in RoomModeration, at time.Time) (Room, []Event, error) {
	turn, err := r.takeTurn(in.Turn, in.Persona, RoomPartSummary, RoomPartProposal)
	if err != nil {
		return r, nil, err
	}
	if !turn.allows(in.Action) {
		return r, nil, invalid("action", "is not allowed on this turn")
	}
	limit, rationale := turn.Words, ""
	if in.Action == RoomActionNoAgreement {
		limit = shortWords
	}
	text, err := roomWordLimit("text", in.Text, limit)
	if err != nil {
		return r, nil, err
	}
	if in.Action == RoomActionPropose {
		if rationale, err = roomWordLimit("rationale", in.Rationale, turn.RationaleWords); err != nil {
			return r, nil, err
		}
	} else if strings.TrimSpace(in.Rationale) != "" {
		return r, nil, invalid("rationale", "is only for a proposal")
	}
	said := RoomStatement{Turn: turn.Number, Part: turn.Part, Persona: in.Persona, Run: in.Run, Round: turn.Round, Text: text, Rationale: rationale, At: at}
	switch in.Action {
	case RoomActionPropose:
		next := r.withSaid(said)
		next.state = RoomStateDeciding
		return next, []Event{said.event(r.id)}, nil
	case RoomActionNoAgreement:
		said.Part = RoomPartNoAgreement
		next, escalated := r.withSaid(said).escalated("The host found no decision both could accept: "+text, at)
		return next, []Event{said.event(r.id), escalated}, nil
	}
	return r.withSaid(said), []Event{said.event(r.id)}, nil
}

func (t RoomTurn) allows(action RoomAction) bool {
	if t.Part == RoomPartSummary {
		return action == RoomActionSummary
	}
	return action == RoomActionPropose || action == RoomActionNoAgreement
}

func (r Room) FailTurn(number int, run RunID, reason, who string, at time.Time) (Room, []Event, error) {
	turn, err := r.pendingTurn(number)
	if err != nil {
		return r, nil, err
	}
	reason = ClipRunes(OneLine(reason), maxRoomEndingRunes)
	r.failed[number]++
	events := []Event{RoomTurnFailed{RoomID: r.id, Turn: number, Run: run, Reason: reason, At: at}}
	if r.failed[number] < failuresBeforeYou {
		return r, events, nil
	}
	if who = strings.TrimSpace(who); who == "" {
		who = turn.Speaker.String()
	}
	next, escalated := r.escalated(fmt.Sprintf("%s did not speak in turn %d twice.", who, number), at)
	return next, append(events, escalated), nil
}
