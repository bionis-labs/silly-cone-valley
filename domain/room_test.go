package domain_test

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	roomUID = "6d1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"

	pinnedPingPongRoomID = "72005a95-166c-5c27-879b-11d605e92907"

	otherTaskUID = "8a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"
	partyA       = domain.PersonaID("dinesh")
	partyB       = domain.PersonaID("gilfoyle")
	moderator    = domain.PersonaID("erlich")
)

func words(n int) string { return strings.TrimSpace(strings.Repeat("word ", n)) }

func pingPongTrigger() domain.RoomTrigger {
	return domain.RoomTrigger{Kind: domain.RoomTriggerReviewPingPong, TaskID: taskUID, GoalID: goalUID, ProjectID: projectUID, Attempt: 2}
}

func opening(t *testing.T, trigger domain.RoomTrigger) domain.RoomOpening {
	t.Helper()
	id := domain.RoomID(roomUID)
	if derived, ok := trigger.DerivedID(); ok {
		id = derived
	}
	topic, err := domain.ParseRoomTopic("Review ping-pong on Rate limit: tests")
	require.NoError(t, err)
	facts, err := domain.ParseRoomFacts("The reviewer asked for tests twice.")
	require.NoError(t, err)
	return domain.RoomOpening{ID: id, Trigger: trigger, Parties: [2]domain.PersonaID{partyA, partyB}, Moderator: moderator, Topic: topic, Facts: facts}
}

func openRoom(t *testing.T) domain.Room {
	t.Helper()
	room, events, err := domain.OpenRoom(opening(t, pingPongTrigger()), at)
	require.NoError(t, err)
	require.Len(t, events, 1)
	return room
}

func ownerRoom(t *testing.T) domain.Room {
	t.Helper()
	room, _, err := domain.OpenRoom(opening(t, domain.RoomTrigger{Kind: domain.RoomTriggerOwner}), at)
	require.NoError(t, err)
	return room
}

func say(turn int, persona domain.PersonaID, stance domain.RoomStance, text string, refs ...string) domain.RoomSay {
	return domain.RoomSay{Turn: turn, Persona: persona, Name: string(persona), Run: domain.RunID("run-" + strconv.Itoa(turn)), Stance: stance, Text: text, Refs: refs}
}

func moderate(turn int, action domain.RoomAction, text, rationale string) domain.RoomModeration {
	return domain.RoomModeration{Turn: turn, Persona: moderator, Run: domain.RunID("run-" + strconv.Itoa(turn)), Action: action, Text: text, Rationale: rationale}
}

func play(t *testing.T, room domain.Room, turns ...int) domain.Room {
	t.Helper()
	for _, turn := range turns {
		var err error
		switch turn {
		case 1, 5:
			room, _, err = room.Say(say(turn, partyA, domain.RoomStancePropose, "Add the missing test.", "a.go:3"), at)
		case 2, 4:
			room, _, err = room.Say(say(turn, partyB, domain.RoomStanceSupport, "The test is still missing."), at)
		case 3:
			room, _, err = room.Moderate(moderate(3, domain.RoomActionSummary, "Both want a test.", ""), at)
		case 6:
			room, _, err = room.Moderate(moderate(6, domain.RoomActionPropose, "Add the test.", "Both asked for it."), at)
		case 7:
			room, _, err = room.Say(say(7, partyA, domain.RoomStanceAgree, "Agreed."), at)
		case 8:
			room, _, err = room.Say(say(8, partyB, domain.RoomStanceAgree, "Agreed."), at)
		}
		require.NoError(t, err, "turn %d", turn)
	}
	return room
}

func inState(t *testing.T, state domain.RoomState) domain.Room {
	t.Helper()
	var err error
	room := openRoom(t)
	switch state {
	case domain.RoomStateOpen:
		return room
	case domain.RoomStateDeciding:
		return play(t, room, 1, 2, 3, 4, 5, 6)
	case domain.RoomStateDecided:
		return play(t, room, 1, 2, 3, 4, 5, 6, 7, 8)
	case domain.RoomStateEscalated:
		room, _, err = room.Escalate("a breaker stopped a turn", at)
	case domain.RoomStateClosed:
		room, _, err = room.Close(domain.RoomByOwner, "you closed the war room", at)
	}
	require.NoError(t, err)
	return room
}

type turnShape struct {
	number  int
	speaker domain.PersonaID
	part    domain.RoomPart
	round   int
	words   int
	refs    int
	tier    domain.RoomTier
}

func shapeOf(turns []domain.RoomTurn) []turnShape {
	var shapes []turnShape
	for _, turn := range turns {
		shapes = append(shapes, turnShape{turn.Number, turn.Speaker, turn.Part, turn.Round, turn.Words, turn.Refs, turn.Tier})
	}
	return shapes
}

func TestRoomNext_NamesTheTurnOfTheTableAtEveryPrefixOfTheTranscript(t *testing.T) {
	statement := func(n int, who domain.PersonaID, round int) turnShape {
		return turnShape{n, who, domain.RoomPartStatement, round, 150, 5, domain.RoomTierRole}
	}
	answer := func(n int, who domain.PersonaID) turnShape {
		return turnShape{n, who, domain.RoomPartAnswer, 0, 80, 0, domain.RoomTierRole}
	}
	table := []struct {
		played []int
		want   []turnShape
	}{
		{nil, []turnShape{statement(1, partyA, 1)}},
		{[]int{1}, []turnShape{statement(2, partyB, 1)}},
		{[]int{1, 2}, []turnShape{{3, moderator, domain.RoomPartSummary, 1, 80, 0, domain.RoomTierFast}}},
		{[]int{1, 2, 3}, []turnShape{statement(4, partyB, 2)}},
		{[]int{1, 2, 3, 4}, []turnShape{statement(5, partyA, 2)}},
		{[]int{1, 2, 3, 4, 5}, []turnShape{{6, moderator, domain.RoomPartProposal, 2, 150, 0, domain.RoomTierHost}}},
		{[]int{1, 2, 3, 4, 5, 6}, []turnShape{answer(7, partyA), answer(8, partyB)}},
		{[]int{1, 2, 3, 4, 5, 6, 7}, []turnShape{answer(8, partyB)}},
		{[]int{1, 2, 3, 4, 5, 6, 8}, []turnShape{answer(7, partyA)}},
		{[]int{1, 2, 3, 4, 5, 6, 7, 8}, nil},
	}
	for _, c := range table {
		room := play(t, openRoom(t), c.played...)

		require.Equal(t, c.want, shapeOf(room.Next()), "after turns %v", c.played)
	}
}

func TestRoomNext_StancesAndRationaleLimitsComeWithTheTurn(t *testing.T) {
	room := openRoom(t)
	require.Equal(t, []domain.RoomStance{domain.RoomStancePropose, domain.RoomStanceSupport, domain.RoomStanceObject, domain.RoomStanceQuestion}, room.Next()[0].Stances)

	proposal := play(t, room, 1, 2, 3, 4, 5).Next()[0]
	require.Equal(t, 80, proposal.RationaleWords)
	require.Empty(t, proposal.Stances)

	answers := play(t, room, 1, 2, 3, 4, 5, 6).Next()
	require.Equal(t, []domain.RoomStance{domain.RoomStanceAgree, domain.RoomStanceObject}, answers[0].Stances)
}

func TestRoomNext_AnOwnerPostAddsNoTurnAndChangesNone(t *testing.T) {
	room := play(t, openRoom(t), 1, 2)
	before := room.Next()

	posted, events, err := room.Post("Do not touch the scheduler.", at)

	require.NoError(t, err)
	require.Len(t, events, 1)
	require.Equal(t, before, posted.Next())
	require.Equal(t, domain.RoomPartOwner, posted.Said()[2].Part)
	require.Equal(t, 0, posted.Said()[2].Turn)
}

func TestRoomNext_AnEndedRoomHasNoNextTurn(t *testing.T) {
	for _, state := range []domain.RoomState{domain.RoomStateDecided, domain.RoomStateEscalated, domain.RoomStateClosed} {
		require.Empty(t, inState(t, state).Next(), state)
	}
}

func TestRoomSay_RefusesTextOverTheLimitWithTheCountAndTheLimit(t *testing.T) {
	cases := []struct {
		name   string
		room   domain.Room
		turn   domain.RoomSay
		accept bool
		count  string
	}{
		{"150 words in round 1", openRoom(t), say(1, partyA, domain.RoomStancePropose, words(150)), true, ""},
		{"151 words in round 1", openRoom(t), say(1, partyA, domain.RoomStancePropose, words(151)), false, "151 words and the limit is 150"},
		{"80 words in an answer", play(t, openRoom(t), 1, 2, 3, 4, 5, 6), say(7, partyA, domain.RoomStanceAgree, words(80)), true, ""},
		{"81 words in an answer", play(t, openRoom(t), 1, 2, 3, 4, 5, 6), say(7, partyA, domain.RoomStanceAgree, words(81)), false, "81 words and the limit is 80"},
		{"five refs", openRoom(t), say(1, partyA, domain.RoomStancePropose, "ok", "a:1", "b:2", "c:3", "d:4", "e:5"), true, ""},
		{"six refs", openRoom(t), say(1, partyA, domain.RoomStancePropose, "ok", "a:1", "b:2", "c:3", "d:4", "e:5", "f:6"), false, "6 refs and the limit is 5"},
		{"a ref on an answer", play(t, openRoom(t), 1, 2, 3, 4, 5, 6), say(7, partyA, domain.RoomStanceAgree, "ok", "a:1"), false, "1 refs and the limit is 0"},
		{"words are split on any white space", openRoom(t), say(1, partyA, domain.RoomStancePropose, strings.Repeat("word\n\t ", 151)), false, "151 words"},
	}
	for _, c := range cases {
		before := c.room

		next, events, err := c.room.Say(c.turn, at)

		if c.accept {
			require.NoError(t, err, c.name)
			require.Len(t, events, 1, c.name)
			continue
		}
		require.ErrorIs(t, err, domain.ErrInvalid, c.name)
		require.ErrorContains(t, err, c.count, c.name)
		require.Equal(t, before, next, c.name)
		require.Empty(t, events, c.name)
	}
}

func TestRoomSay_RefusesAnEmptyTextAndABadRef(t *testing.T) {
	long := strings.Repeat("x", 201)
	for name, in := range map[string]domain.RoomSay{
		"empty text":      say(1, partyA, domain.RoomStancePropose, "  \n "),
		"an empty ref":    say(1, partyA, domain.RoomStancePropose, "ok", " "),
		"a ref too long":  say(1, partyA, domain.RoomStancePropose, "ok", long),
		"a NUL character": say(1, partyA, domain.RoomStancePropose, "o\x00k"),
	} {
		_, _, err := openRoom(t).Say(in, at)

		require.ErrorIs(t, err, domain.ErrInvalid, name)
	}
}

func TestRoomSay_OnlyTheStancesOfTheTurnAreAllowed(t *testing.T) {
	deciding := play(t, openRoom(t), 1, 2, 3, 4, 5, 6)
	for _, stance := range []domain.RoomStance{domain.RoomStanceAgree, "", "shrug"} {
		_, _, err := openRoom(t).Say(say(1, partyA, stance, "ok"), at)
		require.ErrorIs(t, err, domain.ErrInvalid, "round 1 with %q", stance)
	}
	for _, stance := range []domain.RoomStance{domain.RoomStancePropose, domain.RoomStanceSupport, domain.RoomStanceQuestion, ""} {
		_, _, err := deciding.Say(say(7, partyA, stance, "ok"), at)
		require.ErrorIs(t, err, domain.ErrInvalid, "an answer with %q", stance)
	}
	for _, stance := range []domain.RoomStance{domain.RoomStancePropose, domain.RoomStanceSupport, domain.RoomStanceObject, domain.RoomStanceQuestion} {
		_, _, err := openRoom(t).Say(say(1, partyA, stance, "ok"), at)
		require.NoError(t, err, stance)
	}
}

func TestRoomSay_OnlyTheNextTurnOfItsOwnerIsAccepted(t *testing.T) {
	room := openRoom(t)
	cases := map[string]domain.RoomSay{
		"party B speaking first":   say(1, partyB, domain.RoomStancePropose, "ok"),
		"turn 2 before turn 1":     say(2, partyB, domain.RoomStancePropose, "ok"),
		"turn 3 is the host's":     say(3, partyA, domain.RoomStancePropose, "ok"),
		"turn 9 does not exist":    say(9, partyA, domain.RoomStancePropose, "ok"),
		"the host in a party turn": say(1, moderator, domain.RoomStancePropose, "ok"),
	}
	for name, in := range cases {
		next, events, err := room.Say(in, at)

		require.ErrorIs(t, err, domain.ErrConflict, name)
		require.Equal(t, room, next, name)
		require.Empty(t, events, name)
	}
	played := play(t, room, 1)
	_, _, err := played.Say(say(1, partyA, domain.RoomStancePropose, "again"), at)
	require.ErrorIs(t, err, domain.ErrConflict, "a turn said twice")
}

func TestRoomSay_RecordsTheStatementWithItsTurnPartRoundAndRun(t *testing.T) {
	room, events, err := openRoom(t).Say(say(1, partyA, domain.RoomStanceObject, "  The test is missing.  ", "a.go:3", "b.go:9"), at.Add(time.Minute))

	require.NoError(t, err)
	require.Equal(t, []domain.Event{domain.RoomSaid{
		RoomID: roomIDOf(t), Turn: 1, Part: domain.RoomPartStatement, Persona: partyA, Run: "run-1", Round: 1,
		Stance: domain.RoomStanceObject, Text: "The test is missing.", Refs: []string{"a.go:3", "b.go:9"}, At: at.Add(time.Minute),
	}}, events)
	require.Equal(t, domain.RoomStatement{
		Turn: 1, Part: domain.RoomPartStatement, Persona: partyA, Run: "run-1", Round: 1, Stance: domain.RoomStanceObject,
		Text: "The test is missing.", Refs: []string{"a.go:3", "b.go:9"}, At: at.Add(time.Minute),
	}, room.Said()[0])
}

func roomIDOf(t *testing.T) domain.RoomID {
	t.Helper()
	return openRoom(t).ID()
}

func TestRoomModerate_SummaryProposalAndNoAgreement(t *testing.T) {
	afterOne := play(t, openRoom(t), 1, 2)
	_, _, err := afterOne.Moderate(moderate(3, domain.RoomActionSummary, words(81), ""), at)
	require.ErrorContains(t, err, "81 words and the limit is 80")
	_, _, err = afterOne.Moderate(moderate(3, domain.RoomActionSummary, words(80), ""), at)
	require.NoError(t, err)
	_, _, err = afterOne.Moderate(moderate(3, domain.RoomActionPropose, "x", "y"), at)
	require.ErrorIs(t, err, domain.ErrInvalid, "a summary turn cannot propose")
	_, _, err = afterOne.Moderate(moderate(3, domain.RoomActionSummary, "x", "a rationale"), at)
	require.ErrorIs(t, err, domain.ErrInvalid, "only a proposal has a rationale")

	atSix := play(t, openRoom(t), 1, 2, 3, 4, 5)
	for _, c := range []struct {
		decision, rationale string
		ok                  bool
		limit               string
	}{
		{words(150), words(80), true, ""},
		{words(151), words(80), false, "151 words and the limit is 150"},
		{words(150), words(81), false, "81 words and the limit is 80"},
		{words(10), "", false, "rationale"},
	} {
		next, events, err := atSix.Moderate(moderate(6, domain.RoomActionPropose, c.decision, c.rationale), at)
		if !c.ok {
			require.ErrorIs(t, err, domain.ErrInvalid)
			require.ErrorContains(t, err, c.limit)
			continue
		}
		require.NoError(t, err)
		require.Equal(t, domain.RoomStateDeciding, next.State())
		require.Equal(t, domain.RoomPartProposal, events[0].(domain.RoomSaid).Part)
	}
	_, _, err = atSix.Moderate(moderate(6, domain.RoomActionSummary, "x", ""), at)
	require.ErrorIs(t, err, domain.ErrInvalid, "the proposal turn takes a proposal or no agreement")
}

func TestRoomModerate_NoAgreementEscalatesWithTheHostsReason(t *testing.T) {
	room, events, err := play(t, openRoom(t), 1, 2, 3, 4, 5).Moderate(moderate(6, domain.RoomActionNoAgreement, "They disagree on the test.", ""), at)

	require.NoError(t, err)
	require.Equal(t, domain.RoomStateEscalated, room.State())
	require.Equal(t, "The host found no decision both could accept: They disagree on the test.", room.Ending())
	require.Equal(t, domain.RoomPartNoAgreement, events[0].(domain.RoomSaid).Part)
	require.Equal(t, domain.RoomEscalated{RoomID: room.ID(), Reason: room.Ending(), At: at}, events[1])
	_, _, err = play(t, openRoom(t), 1, 2, 3, 4, 5).Moderate(moderate(6, domain.RoomActionNoAgreement, words(81), ""), at)
	require.ErrorContains(t, err, "81 words and the limit is 80")
}

func TestRoomModerate_OnlyTheHostMayModerateHisTurns(t *testing.T) {
	room := play(t, openRoom(t), 1, 2)
	in := moderate(3, domain.RoomActionSummary, "ok", "")
	in.Persona = partyA

	_, _, err := room.Moderate(in, at)

	require.ErrorIs(t, err, domain.ErrConflict)
	_, _, err = openRoom(t).Moderate(moderate(1, domain.RoomActionSummary, "ok", ""), at)
	require.ErrorIs(t, err, domain.ErrConflict, "turn 1 is a party's")
}

func TestRoomAnswers_BothAgreeingDecidesWithTheProposalInEitherOrder(t *testing.T) {
	for _, order := range [][]int{{7, 8}, {8, 7}} {
		room := play(t, openRoom(t), 1, 2, 3, 4, 5, 6, order[0])
		require.Equal(t, domain.RoomStateDeciding, room.State())

		decided, events, err := room.Say(answerOf(order[1], domain.RoomStanceAgree, "Agreed."), at)

		require.NoError(t, err)
		require.Equal(t, domain.RoomStateDecided, decided.State())
		require.Equal(t, domain.RoomDecision{Text: "Add the test.", Rationale: "Both asked for it.", By: domain.RoomByEngine, At: at}, decided.Decision())
		require.Equal(t, at, decided.EndedAt())
		require.Equal(t, domain.RoomDecided{RoomID: decided.ID(), Decision: "Add the test.", Rationale: "Both asked for it.", By: domain.RoomByEngine, At: at}, events[1])
	}
}

func answerOf(turn int, stance domain.RoomStance, text string) domain.RoomSay {
	if turn == 7 {
		return say(7, partyA, stance, text)
	}
	return say(8, partyB, stance, text)
}

func TestRoomAnswers_AnObjectionEscalatesAtOnceNamingWhoObjected(t *testing.T) {
	for _, turn := range []int{7, 8} {
		room := play(t, openRoom(t), 1, 2, 3, 4, 5, 6)
		in := answerOf(turn, domain.RoomStanceObject, "It breaks the scope.")
		in.Name = "Gilfoyle"

		escalated, events, err := room.Say(in, at)

		require.NoError(t, err)
		require.Equal(t, domain.RoomStateEscalated, escalated.State())
		require.Equal(t, "Gilfoyle objected: It breaks the scope.", escalated.Ending())
		require.Equal(t, domain.RoomEscalated{RoomID: room.ID(), Reason: "Gilfoyle objected: It breaks the scope.", At: at}, events[1])
		require.Empty(t, escalated.Next())
		other := 15 - turn
		_, _, err = escalated.Say(answerOf(other, domain.RoomStanceAgree, "Agreed."), at)
		require.ErrorIs(t, err, domain.ErrConflict, "the other answer lands after the escalation")
	}
}

func TestRoomFailTurn_TheSecondFailureOfATurnEscalatesAndTheCountSurvivesARestore(t *testing.T) {
	room := play(t, openRoom(t), 1)

	once, events, err := room.FailTurn(2, "run-x", "ended without its tool call", "Gilfoyle", at)
	require.NoError(t, err)
	require.Equal(t, domain.RoomStateOpen, once.State())
	require.Equal(t, 1, once.Failures(2))
	require.Equal(t, []domain.Event{domain.RoomTurnFailed{RoomID: room.ID(), Turn: 2, Run: "run-x", Reason: "ended without its tool call", At: at}}, events)
	restored, err := domain.RestoreRoom(once.Snapshot())
	require.NoError(t, err)
	require.Equal(t, once, restored)

	twice, events, err := restored.FailTurn(2, "run-y", "again", "Gilfoyle", at)

	require.NoError(t, err)
	require.Equal(t, domain.RoomStateEscalated, twice.State())
	require.Equal(t, "Gilfoyle did not speak in turn 2 twice.", twice.Ending())
	require.Len(t, events, 2)
	require.Equal(t, domain.RoomEscalated{RoomID: room.ID(), Reason: twice.Ending(), At: at}, events[1])
}

func TestRoomFailTurn_OnlyTheTurnThatIsNextCanFail(t *testing.T) {
	_, _, err := openRoom(t).FailTurn(5, "r", "x", "Dinesh", at)
	require.ErrorIs(t, err, domain.ErrConflict)
	_, _, err = inState(t, domain.RoomStateDecided).FailTurn(1, "r", "x", "Dinesh", at)
	require.ErrorIs(t, err, domain.ErrConflict)
}

func TestRoom_EveryMoveANonOpenStateDoesNotAllowIsAConflict(t *testing.T) {
	type move func(domain.Room) (domain.Room, []domain.Event, error)
	moves := map[string]move{
		"escalate": func(r domain.Room) (domain.Room, []domain.Event, error) { return r.Escalate("why", at) },
		"close": func(r domain.Room) (domain.Room, []domain.Event, error) {
			return r.Close(domain.RoomByEngine, "why", at)
		},
		"decide": func(r domain.Room) (domain.Room, []domain.Event, error) { return r.Decide("Do it.", at) },
		"post":   func(r domain.Room) (domain.Room, []domain.Event, error) { return r.Post("hello", at) },
		"say 1": func(r domain.Room) (domain.Room, []domain.Event, error) {
			return r.Say(say(1, partyA, domain.RoomStancePropose, "ok"), at)
		},
		"moderate": func(r domain.Room) (domain.Room, []domain.Event, error) {
			return r.Moderate(moderate(3, domain.RoomActionSummary, "ok", ""), at)
		},
		"fail turn": func(r domain.Room) (domain.Room, []domain.Event, error) { return r.FailTurn(1, "r", "x", "Dinesh", at) },
	}
	allowed := map[domain.RoomState]map[string]bool{
		domain.RoomStateOpen:      {"escalate": true, "close": true, "decide": true, "post": true, "say 1": true, "fail turn": true},
		domain.RoomStateDeciding:  {"escalate": true, "close": true, "decide": true, "post": true},
		domain.RoomStateDecided:   {"decide": true, "post": true},
		domain.RoomStateEscalated: {"close": true, "decide": true, "post": true},
		domain.RoomStateClosed:    {"post": true},
	}
	for state, ok := range allowed {
		for name, run := range moves {
			room := inState(t, state)

			next, events, err := run(room)

			if ok[name] {
				require.NoError(t, err, "%s in %s", name, state)
				continue
			}
			require.ErrorIs(t, err, domain.ErrConflict, "%s in %s", name, state)
			require.Equal(t, room, next, "%s in %s", name, state)
			require.Empty(t, events, "%s in %s", name, state)
		}
	}
}

func TestRoomModerate_AMidRoomStateTakesOnlyItsOwnTurns(t *testing.T) {
	deciding := inState(t, domain.RoomStateDeciding)

	_, _, err := deciding.Moderate(moderate(6, domain.RoomActionPropose, "x", "y"), at)

	require.ErrorIs(t, err, domain.ErrConflict)
}

func TestRoomDecide_TheOwnerDecidesFromAnyLiveStateAndMayOverrule(t *testing.T) {
	for _, state := range []domain.RoomState{domain.RoomStateOpen, domain.RoomStateDeciding, domain.RoomStateEscalated} {
		decided, events, err := inState(t, state).Decide("  Use the shared fixture.  ", at.Add(time.Hour))

		require.NoError(t, err, state)
		require.Equal(t, domain.RoomStateDecided, decided.State())
		require.Equal(t, domain.RoomDecision{Text: "Use the shared fixture.", By: domain.RoomByOwner, At: at.Add(time.Hour)}, decided.Decision())
		require.Equal(t, []domain.Event{domain.RoomDecided{RoomID: decided.ID(), Decision: "Use the shared fixture.", By: domain.RoomByOwner, At: at.Add(time.Hour)}}, events)
	}
}

func TestRoomDecide_AnOverruleNamesTheRecordItReplacesOnceThatRecordExists(t *testing.T) {
	agreed := inState(t, domain.RoomStateDecided)
	unwritten, events, err := agreed.Decide("Do the other thing.", at)
	require.NoError(t, err)
	require.Empty(t, events[0].(domain.RoomDecided).Replaces)
	require.Empty(t, unwritten.Decision().Record)

	recorded, err := agreed.Recorded(at, "decisions/2026-11-30-war-room")
	require.NoError(t, err)
	require.Equal(t, "decisions/2026-11-30-war-room", recorded.Decision().Record)
	again, err := recorded.Recorded(at, "decisions/2026-11-30-war-room")
	require.NoError(t, err)
	require.Equal(t, recorded, again)
	_, err = recorded.Recorded(at, "decisions/another")
	require.ErrorIs(t, err, domain.ErrConflict)

	overruled, events, err := recorded.Decide("Do the other thing.", at.Add(time.Hour))

	require.NoError(t, err)
	require.Equal(t, "decisions/2026-11-30-war-room", events[0].(domain.RoomDecided).Replaces)
	require.Equal(t, domain.RoomByOwner, overruled.Decision().By)
	require.Empty(t, overruled.Decision().Record)
}

func TestRoomRecorded_OnlyADecidedRoomHasARecord(t *testing.T) {
	_, err := openRoom(t).Recorded(at, "decisions/x")
	require.ErrorIs(t, err, domain.ErrConflict)
	_, err = inState(t, domain.RoomStateDecided).Recorded(at, " ")
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestRoomRecorded_TheAgreementsRecordCannotAttachToALaterOverrule(t *testing.T) {
	overruleTime := at.Add(time.Hour)
	overruled, _, err := inState(t, domain.RoomStateDecided).Decide("Do the other thing.", overruleTime)
	require.NoError(t, err)

	stale, err := overruled.Recorded(at, "decisions/agreement")
	require.ErrorIs(t, err, domain.ErrConflict)
	require.Equal(t, overruled, stale)
	current, err := overruled.Recorded(overruleTime, "decisions/overrule")

	require.NoError(t, err)
	require.Equal(t, "decisions/overrule", current.Decision().Record)
	_, err = inState(t, domain.RoomStateDecided).Recorded(overruleTime, "decisions/x")
	require.ErrorIs(t, err, domain.ErrConflict, "the agreement was not made at the overrule's time")
}

func TestRoom_ItKeepsWhetherItOpenedConversingOrEscalated(t *testing.T) {
	conversing := openRoom(t)
	escalated, _, err := domain.OpenRoomEscalated(opening(t, pingPongTrigger()), "This goal already had 3 war rooms.", at)
	require.NoError(t, err)
	require.True(t, conversing.Conversed())
	require.False(t, escalated.Conversed())
	require.True(t, ownerRoom(t).Conversed())

	closedConversing, _, err := conversing.Close(domain.RoomByOwner, "you closed the war room", at)
	require.NoError(t, err)
	closedEscalated, _, err := escalated.Close(domain.RoomByOwner, "you closed the war room", at)
	require.NoError(t, err)

	require.True(t, closedConversing.Conversed())
	require.False(t, closedEscalated.Conversed())
	require.NotEqual(t, closedConversing.Snapshot(), closedEscalated.Snapshot())
	for _, room := range []domain.Room{closedConversing, closedEscalated, escalated} {
		restored, err := domain.RestoreRoom(room.Snapshot())
		require.NoError(t, err)
		require.Equal(t, room.Conversed(), restored.Conversed())
	}
}

func TestRestoreRoom_ARoomThatNeverConversedHasNoTurnsAndIsNeverLive(t *testing.T) {
	escalated, _, err := domain.OpenRoomEscalated(opening(t, pingPongTrigger()), "A repeat goes to you.", at)
	require.NoError(t, err)

	snap := escalated.Snapshot()
	snap.State = domain.RoomStateOpen
	_, err = domain.RestoreRoom(snap)
	require.ErrorIs(t, err, domain.ErrInvalid, "a room that never conversed cannot be open")

	snap = escalated.Snapshot()
	snap.Said = []domain.RoomStatement{{Turn: 1, Part: domain.RoomPartStatement, Persona: partyA, Round: 1, Stance: domain.RoomStancePropose, Text: "ok", At: at}}
	_, err = domain.RestoreRoom(snap)
	require.ErrorIs(t, err, domain.ErrInvalid, "a room that never conversed has no turns")
}

func TestRestoreRoom_ADecidingRoomAndAnEngineDecisionNeedTheProposalTheyCameFrom(t *testing.T) {
	withoutProposal := func(room domain.Room) domain.RoomSnapshot {
		snap := room.Snapshot()
		snap.Said = slices.DeleteFunc(snap.Said, func(s domain.RoomStatement) bool { return s.Part == domain.RoomPartProposal })
		return snap
	}

	_, err := domain.RestoreRoom(withoutProposal(inState(t, domain.RoomStateDeciding)))
	require.ErrorIs(t, err, domain.ErrInvalid, "a deciding room has a proposal")
	_, err = domain.RestoreRoom(withoutProposal(inState(t, domain.RoomStateDecided)))
	require.ErrorIs(t, err, domain.ErrInvalid, "an agreement decides a proposal")
	owner, _, err := openRoom(t).Decide("Use the shared fixture.", at)
	require.NoError(t, err)
	_, err = domain.RestoreRoom(withoutProposal(owner))
	require.NoError(t, err, "the owner may decide with no proposal")
}

func TestRoomSay_RefusesTextOverTheCharacterCapWithTheCountAndTheLimit(t *testing.T) {
	long := strings.TrimSpace(strings.Repeat(strings.Repeat("x", 25)+" ", 100))

	_, _, err := openRoom(t).Say(say(1, partyA, domain.RoomStancePropose, long), at)

	require.ErrorIs(t, err, domain.ErrInvalid)
	require.ErrorContains(t, err, "has 2601 characters once quoted and the limit is 1650")
}

func TestRoomDecide_RefusesAnEmptyOrOverlongDecision(t *testing.T) {
	_, _, err := openRoom(t).Decide("  ", at)
	require.ErrorIs(t, err, domain.ErrInvalid)
	_, _, err = openRoom(t).Decide(strings.Repeat("x", 2001), at)
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestRoomClose_RecordsWhoClosedItAndWhy(t *testing.T) {
	closed, events, err := inState(t, domain.RoomStateEscalated).Close(domain.RoomByOwner, "you closed the war room", at.Add(time.Hour))

	require.NoError(t, err)
	require.Equal(t, domain.RoomStateClosed, closed.State())
	require.Equal(t, domain.RoomByOwner, closed.ClosedBy())
	require.Equal(t, at.Add(time.Hour), closed.EndedAt())
	require.Equal(t, []domain.Event{domain.RoomClosed{RoomID: closed.ID(), By: domain.RoomByOwner, Reason: "you closed the war room", At: at.Add(time.Hour)}}, events)
}

func TestRoomPost_TakesTheLengthRuleOfAThreadMessage(t *testing.T) {
	_, _, err := openRoom(t).Post(" ", at)
	require.ErrorIs(t, err, domain.ErrInvalid)
	_, _, err = openRoom(t).Post(strings.Repeat("x", 100000), at)
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func quotedPostOf(runes int) string {
	return "a" + strings.Repeat("\n", (runes-4)/2) + "a"
}

func TestRoomPost_CountsAPostAfterQuotingAndRefusesOneOverTheLimitWithTheCountAndTheLimit(t *testing.T) {
	atTheLimit := quotedPostOf(20000)
	posted, _, err := openRoom(t).Post(atTheLimit, at)
	require.NoError(t, err, "a post of exactly 20000 characters once quoted is kept")
	require.Len(t, posted.Said(), 1)

	overTheLimit := quotedPostOf(20002)
	_, _, err = openRoom(t).Post(overTheLimit, at)

	require.ErrorIs(t, err, domain.ErrInvalid)
	require.ErrorContains(t, err, "has 20002 characters once quoted for the turn packets and the limit is 20000")
	require.Less(t, len([]rune(overTheLimit)), 10100, "the raw post is far shorter than the quoted one")
}

func TestRoomPost_KeepsTheTotalOfTheOwnersPostsUnderTheLimitWithTheCountAndTheLimit(t *testing.T) {
	r := openRoom(t)
	for range 3 {
		next, _, err := r.Post(quotedPostOf(20000), at)
		require.NoError(t, err)
		r = next
	}

	_, _, err := r.Post("one word more", at)

	require.ErrorIs(t, err, domain.ErrInvalid)
	require.ErrorContains(t, err, "would bring the owner's posts in this room to 60015 characters once quoted and the limit is 60000")
	require.Len(t, r.Said(), 3)
}

func TestRoomPost_DoesNotCountTheStatementsOfThePartiesAgainstTheOwnersPosts(t *testing.T) {
	r, _, err := openRoom(t).Say(say(1, partyA, domain.RoomStancePropose, strings.TrimSpace(strings.Repeat("abcdefghi ", 150))), at)
	require.NoError(t, err)
	for range 2 {
		r, _, err = r.Post(quotedPostOf(20000), at)
		require.NoError(t, err)
	}
	require.Len(t, r.Said(), 3)
}

func TestOpenRoom_RefusesPartiesThatAreTheHostOrTheSamePersona(t *testing.T) {
	cases := map[string][2]domain.PersonaID{
		"party A is the host": {moderator, partyB},
		"party B is the host": {partyA, moderator},
		"one persona twice":   {partyA, partyA},
		"no party A":          {"", partyB},
		"no party B":          {partyA, ""},
	}
	for name, parties := range cases {
		in := opening(t, pingPongTrigger())
		in.Parties = parties

		room, events, err := domain.OpenRoom(in, at)

		require.ErrorIs(t, err, domain.ErrInvalid, name)
		require.Equal(t, domain.Room{}, room, name)
		require.Empty(t, events, name)
	}
	in := opening(t, pingPongTrigger())
	in.Moderator = ""
	_, _, err := domain.OpenRoom(in, at)
	require.ErrorIs(t, err, domain.ErrInvalid, "no moderator")
}

func TestOpenRoom_AnAutoRoomTakesTheIdOfItsTriggerAndNoOther(t *testing.T) {
	in := opening(t, pingPongTrigger())
	in.ID = domain.RoomID(roomUID)

	_, _, err := domain.OpenRoom(in, at)

	require.ErrorIs(t, err, domain.ErrInvalid)
	own := opening(t, domain.RoomTrigger{Kind: domain.RoomTriggerOwner})
	_, _, err = domain.OpenRoom(own, at)
	require.NoError(t, err, "an owner room takes a fresh id")
	own.ID = "not-a-uuid"
	_, _, err = domain.OpenRoom(own, at)
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestOpenRoom_RecordsTheOpeningInOneEventAndStartsOpen(t *testing.T) {
	room, events, err := domain.OpenRoom(opening(t, pingPongTrigger()), at)

	require.NoError(t, err)
	require.Equal(t, domain.RoomStateOpen, room.State())
	require.Equal(t, at, room.OpenedAt())
	require.True(t, room.EndedAt().IsZero())
	require.Equal(t, []domain.PersonaID{partyA, partyB}, []domain.PersonaID{room.Parties()[0], room.Parties()[1]})
	require.Equal(t, []domain.Event{domain.RoomOpened{
		RoomID: room.ID(), Trigger: pingPongTrigger(), Parties: [2]domain.PersonaID{partyA, partyB}, Moderator: moderator,
		Topic: "Review ping-pong on Rate limit: tests", Facts: "The reviewer asked for tests twice.", State: domain.RoomStateOpen, At: at,
	}}, events)
}

func TestOpenRoomEscalated_OpensWithNoTurnsAndTheReason(t *testing.T) {
	room, events, err := domain.OpenRoomEscalated(opening(t, pingPongTrigger()), "This goal already had 3 war rooms.", at)

	require.NoError(t, err)
	require.Equal(t, domain.RoomStateEscalated, room.State())
	require.Equal(t, "This goal already had 3 war rooms.", room.Ending())
	require.Empty(t, room.Next())
	require.Equal(t, domain.RoomStateEscalated, events[0].(domain.RoomOpened).State)
	require.Equal(t, "This goal already had 3 war rooms.", events[0].(domain.RoomOpened).Ending)
	_, _, err = domain.OpenRoomEscalated(opening(t, pingPongTrigger()), " ", at)
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestRoomTrigger_RulesPerKind(t *testing.T) {
	cases := map[string]struct {
		trigger domain.RoomTrigger
		ok      bool
	}{
		"ping-pong":                     {pingPongTrigger(), true},
		"ping-pong with another task":   {domain.RoomTrigger{Kind: domain.RoomTriggerReviewPingPong, TaskID: taskUID, OtherTaskID: otherTaskUID, GoalID: goalUID, ProjectID: projectUID, Attempt: 2}, false},
		"block naming another task":     {domain.RoomTrigger{Kind: domain.RoomTriggerWorkBlock, TaskID: taskUID, OtherTaskID: otherTaskUID, GoalID: goalUID, ProjectID: projectUID, Attempt: 1}, true},
		"block naming itself":           {domain.RoomTrigger{Kind: domain.RoomTriggerWorkBlock, TaskID: taskUID, OtherTaskID: taskUID, GoalID: goalUID, ProjectID: projectUID, Attempt: 1}, false},
		"conflict without another task": {domain.RoomTrigger{Kind: domain.RoomTriggerMergeConflict, TaskID: taskUID, GoalID: goalUID, ProjectID: projectUID, Attempt: 1}, false},
		"conflict":                      {domain.RoomTrigger{Kind: domain.RoomTriggerMergeConflict, TaskID: taskUID, OtherTaskID: otherTaskUID, GoalID: goalUID, ProjectID: projectUID, Attempt: 1}, true},
		"attempt zero":                  {domain.RoomTrigger{Kind: domain.RoomTriggerReviewPingPong, TaskID: taskUID, GoalID: goalUID, ProjectID: projectUID}, false},
		"no goal":                       {domain.RoomTrigger{Kind: domain.RoomTriggerReviewPingPong, TaskID: taskUID, ProjectID: projectUID, Attempt: 1}, false},
		"unknown kind":                  {domain.RoomTrigger{Kind: "mood", TaskID: taskUID, GoalID: goalUID, ProjectID: projectUID, Attempt: 1}, false},
		"owner":                         {domain.RoomTrigger{Kind: domain.RoomTriggerOwner}, true},
		"owner naming a task":           {domain.RoomTrigger{Kind: domain.RoomTriggerOwner, TaskID: taskUID}, false},
		"task that is not a uuid":       {domain.RoomTrigger{Kind: domain.RoomTriggerReviewPingPong, TaskID: "nope", GoalID: goalUID, ProjectID: projectUID, Attempt: 1}, false},
	}
	for name, c := range cases {
		_, _, err := domain.OpenRoom(opening(t, c.trigger), at)

		if c.ok {
			require.NoError(t, err, name)
		} else {
			require.ErrorIs(t, err, domain.ErrInvalid, name)
		}
	}
}

func TestRoomTrigger_AKnownTriggerKeepsItsExactId(t *testing.T) {
	id, ok := pingPongTrigger().DerivedID()

	require.True(t, ok)
	require.Equal(t, domain.RoomID(pinnedPingPongRoomID), id, "changing what the id is made of is a migration, not a refactor")
}

func TestRoomTrigger_IdsMustBeCanonicalLowercaseUuids(t *testing.T) {
	upper := strings.ToUpper(taskUID)
	braced := "{" + taskUID + "}"
	cases := map[string]func(*domain.RoomTrigger){
		"an upper-case task": func(tr *domain.RoomTrigger) { tr.TaskID = domain.TaskID(upper) },
		"a braced task":      func(tr *domain.RoomTrigger) { tr.TaskID = domain.TaskID(braced) },
		"an upper-case other": func(tr *domain.RoomTrigger) {
			tr.Kind, tr.OtherTaskID = domain.RoomTriggerWorkBlock, domain.TaskID(strings.ToUpper(otherTaskUID))
		},
		"a braced other": func(tr *domain.RoomTrigger) {
			tr.Kind, tr.OtherTaskID = domain.RoomTriggerWorkBlock, domain.TaskID("{"+otherTaskUID+"}")
		},
		"an upper-case goal":    func(tr *domain.RoomTrigger) { tr.GoalID = domain.GoalID(strings.ToUpper(goalUID)) },
		"an upper-case project": func(tr *domain.RoomTrigger) { tr.ProjectID = domain.ProjectID(strings.ToUpper(projectUID)) },
	}
	for name, spoil := range cases {
		trigger := pingPongTrigger()
		spoil(&trigger)
		in := opening(t, pingPongTrigger())
		in.Trigger = trigger

		_, _, err := domain.OpenRoom(in, at)

		require.ErrorIs(t, err, domain.ErrInvalid, name)
	}
}

func TestRoomTrigger_TheDerivedIdIsOneIdPerFiringAndAVersion5Uuid(t *testing.T) {
	base := pingPongTrigger()
	id, ok := base.DerivedID()
	require.True(t, ok)
	again, _ := base.DerivedID()
	require.Equal(t, id, again)
	_, err := domain.ParseRoomID(id.String())
	require.NoError(t, err)
	require.Equal(t, byte('5'), id.String()[14])
	require.Contains(t, "89ab", string(id.String()[19]))

	otherAttempt := base
	otherAttempt.Attempt = 3
	otherTask := base
	otherTask.TaskID = otherTaskUID
	otherKind := base
	otherKind.Kind = domain.RoomTriggerWorkBlock
	otherKind.OtherTaskID = otherTaskUID
	seen := map[domain.RoomID]bool{id: true}
	for _, t2 := range []domain.RoomTrigger{otherAttempt, otherTask, otherKind} {
		derived, _ := t2.DerivedID()
		require.False(t, seen[derived], "two firings share an id")
		seen[derived] = true
	}
	_, ok = domain.RoomTrigger{Kind: domain.RoomTriggerOwner}.DerivedID()
	require.False(t, ok)
}

func TestRoomTopicAndFacts_AreBounded(t *testing.T) {
	_, err := domain.ParseRoomTopic(strings.Repeat("x", 500))
	require.NoError(t, err)
	for _, bad := range []string{"", " ", strings.Repeat("x", 501), "two\nlines", "tab\tin"} {
		_, err = domain.ParseRoomTopic(bad)
		require.ErrorIs(t, err, domain.ErrInvalid, bad)
	}
	_, err = domain.ParseRoomFacts("")
	require.NoError(t, err, "an owner room has no facts")
	_, err = domain.ParseRoomFacts(strings.Repeat("x", 2798))
	require.NoError(t, err)
	_, err = domain.ParseRoomFacts(strings.Repeat("x", 2799))
	require.ErrorIs(t, err, domain.ErrInvalid, "the limit counts the quote marks around the text")
}

func TestRoomFacts_CountOnceQuotedBecauseThePacketQuotesThem(t *testing.T) {
	_, err := domain.ParseRoomFacts(strings.Repeat(`"`, 1399))
	require.NoError(t, err)
	_, err = domain.ParseRoomFacts(strings.Repeat(`"`, 1400))
	require.ErrorIs(t, err, domain.ErrInvalid, "a quote mark counts as two")
	_, err = domain.ParseRoomFacts(strings.Repeat(`\`, 1400))
	require.ErrorIs(t, err, domain.ErrInvalid, "a backslash counts as two")
	_, err = domain.ParseRoomFacts(strings.Repeat("\U000e0041", 279))
	require.NoError(t, err)
	_, err = domain.ParseRoomFacts(strings.Repeat("\U000e0041", 280))
	require.ErrorIs(t, err, domain.ErrInvalid, "a tag character quotes to ten characters")
}

func TestRoomTopic_RefusesRunesThatQuoteToMoreThanTwoCharacters(t *testing.T) {
	for name, bad := range map[string]string{
		"a tag character": strings.Repeat("\U000e0041", 200), "a non-breaking space": "a\u00a0b", "a zero width joiner": "a\u200db", "a line separator": "a\u2028b",
	} {
		_, err := domain.ParseRoomTopic(bad)
		require.ErrorIs(t, err, domain.ErrInvalid, name)
	}
	quoteMarks := strings.Repeat(`"`, 200)
	topic, err := domain.ParseRoomTopic(quoteMarks)
	require.NoError(t, err)
	require.Equal(t, quoteMarks, topic.String(), "a topic of quote marks quotes to 402 characters, the most a legal topic can")
}

func TestRoomSay_CountsTheTextOnceQuotedAndSaysSo(t *testing.T) {
	for name, filler := range map[string]string{"quote marks": `"""""""""`, "backslashes": `\\\\\`, "tag characters": "\U000e0041\U000e0041"} {
		text := strings.TrimSpace(strings.Repeat(filler+" ", 150))

		_, _, err := openRoom(t).Say(say(1, partyA, domain.RoomStancePropose, text), at)

		require.ErrorIs(t, err, domain.ErrInvalid, name)
		require.ErrorContains(t, err, "once quoted", name)
		require.ErrorContains(t, err, "the limit is 1650", name)
		require.ErrorContains(t, err, "a quote mark, a backslash or a line break counts as two", name)
	}
	plain := strings.TrimSpace(strings.Repeat("abcdefghi ", 150))
	_, _, err := openRoom(t).Say(say(1, partyA, domain.RoomStancePropose, plain), at)
	require.NoError(t, err, "150 plain words of 9 letters fit")
}

func TestRoomModerate_CountsTheSummaryAndTheProposalOnceQuotedToo(t *testing.T) {
	heavy := func(words int) string { return strings.TrimSpace(strings.Repeat(`""""""""" `, words)) }
	r := openRoom(t)
	for _, step := range []struct {
		turn int
		who  domain.PersonaID
		text string
	}{{1, partyA, "a"}, {2, partyB, "b"}} {
		next, _, err := r.Say(say(step.turn, step.who, domain.RoomStancePropose, step.text), at)
		require.NoError(t, err)
		r = next
	}

	_, _, err := r.Moderate(domain.RoomModeration{Turn: 3, Persona: moderator, Action: domain.RoomActionSummary, Text: heavy(80)}, at)

	require.ErrorIs(t, err, domain.ErrInvalid)
	require.ErrorContains(t, err, "the limit is 880")
}

func TestRoom_ASnapshotRestoresEveryStateOfARoomExactly(t *testing.T) {
	states := []domain.Room{
		openRoom(t), ownerRoom(t), play(t, openRoom(t), 1, 2, 3), inState(t, domain.RoomStateDeciding), inState(t, domain.RoomStateDecided),
		inState(t, domain.RoomStateEscalated), inState(t, domain.RoomStateClosed),
	}
	posted, _, err := states[2].Post("an owner word", at)
	require.NoError(t, err)
	states = append(states, posted)
	for _, room := range states {
		restored, err := domain.RestoreRoom(room.Snapshot())

		require.NoError(t, err, room.State())
		require.Equal(t, room, restored)
	}
}

func TestRestoreRoom_RefusesWhatNoBehaviourCouldHaveMade(t *testing.T) {
	snap := openRoom(t).Snapshot()
	snap.State = "sleeping"
	_, err := domain.RestoreRoom(snap)
	require.ErrorIs(t, err, domain.ErrInvalid)

	snap = inState(t, domain.RoomStateDecided).Snapshot()
	snap.Decision = domain.RoomDecision{}
	_, err = domain.RestoreRoom(snap)
	require.ErrorIs(t, err, domain.ErrInvalid, "a decided room has a decision")

	snap = openRoom(t).Snapshot()
	snap.Parties = [2]domain.PersonaID{partyA, partyA}
	_, err = domain.RestoreRoom(snap)
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestRoom_BehavioursDoNotMutateTheReceiver(t *testing.T) {
	room := play(t, openRoom(t), 1)
	before := room.Said()

	_, _, err := room.Say(say(2, partyB, domain.RoomStanceSupport, "ok"), at)
	require.NoError(t, err)
	_, _, err = room.Say(say(2, partyB, domain.RoomStanceObject, "other"), at)
	require.NoError(t, err)

	require.Equal(t, before, room.Said())
	require.Len(t, room.Said(), 1)
}

func TestParseRoomState_AcceptsEachStateOfAWarRoomAndRefusesAnythingElse(t *testing.T) {
	for _, state := range []string{"open", "deciding", "decided", "escalated", "closed"} {
		got, err := domain.ParseRoomState(state)
		require.NoError(t, err)
		require.Equal(t, domain.RoomState(state), got)
	}
	for _, bad := range []string{"", "Open", "requested", "convened"} {
		_, err := domain.ParseRoomState(bad)
		require.ErrorIs(t, err, domain.ErrInvalid, bad)
	}
}
