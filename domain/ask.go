package domain

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	MaxAskItems         = 4
	MinAskOptions       = 2
	MaxAskOptions       = 5
	MinAskDecideMinutes = 5
	MaxAskDecideMinutes = 10080

	maxAskHeaderRunes      = 24
	maxAskQuestionRunes    = 500
	maxAskLabelRunes       = 80
	maxAskDescriptionRunes = 300
	maxAskPreviewRunes     = 4000
	maxAskWhyRunes         = 1000
	maxAskTitleRunes       = 120
	maxAskPlanRunes        = 20000
	maxAskOtherRunes       = 4000
	maxAskNoteRunes        = 1000
	maxAskOwnWordsRunes    = 12000
)

type AskID string

func ParseAskID(s string) (AskID, error) {
	id, err := parseUUID("ask_id", s)
	return AskID(id), err
}

func (id AskID) String() string { return string(id) }

type AskKind string

const (
	AskQuestion AskKind = "question"
	AskPlan     AskKind = "plan"
)

func ParseAskKind(s string) (AskKind, error) {
	switch kind := AskKind(s); kind {
	case AskQuestion, AskPlan:
		return kind, nil
	}
	return "", invalid("kind", "must be question or plan")
}

type AskedIn string

const (
	AskedInConversation AskedIn = "conversation"
	AskedInTask         AskedIn = "task"
	AskedInResearch     AskedIn = "research"
	AskedInPlanning     AskedIn = "planning"
	AskedInReview       AskedIn = "review"
	AskedInRoom         AskedIn = "room"
)

func ParseAskedIn(s string) (AskedIn, error) {
	switch in := AskedIn(s); in {
	case AskedInConversation, AskedInTask, AskedInResearch, AskedInPlanning, AskedInReview, AskedInRoom:
		return in, nil
	}
	return "", invalid("asked_in", "must be conversation, task, research, planning, review or room")
}

func (in AskedIn) EndsWithItsTurn() bool {
	return in == AskedInReview || in == AskedInRoom || in == AskedInPlanning
}

type AskState string

const (
	AskStateOpen      AskState = "open"
	AskStateAnswered  AskState = "answered"
	AskStateDismissed AskState = "dismissed"
	AskStateWithdrawn AskState = "withdrawn"
)

func ParseAskState(s string) (AskState, error) {
	switch state := AskState(s); state {
	case AskStateOpen, AskStateAnswered, AskStateDismissed, AskStateWithdrawn:
		return state, nil
	}
	return "", invalid("state", "must be open, answered, dismissed or withdrawn")
}

type AskVerdict string

const (
	AskApprove  AskVerdict = "approve"
	AskSendBack AskVerdict = "send_back"
)

func ParseAskVerdict(s string) (AskVerdict, error) {
	switch verdict := AskVerdict(s); verdict {
	case AskApprove, AskSendBack:
		return verdict, nil
	}
	return "", invalid("verdict", "must be approve or send_back")
}

type AskRoute string

const (
	AskRouteRun          AskRoute = "run"
	AskRouteNextRun      AskRoute = "next_run"
	AskRouteConversation AskRoute = "conversation"
	AskRouteColleague    AskRoute = "colleague"
)

func ParseAskRoute(s string) (AskRoute, error) {
	switch route := AskRoute(s); route {
	case AskRouteRun, AskRouteNextRun, AskRouteConversation, AskRouteColleague:
		return route, nil
	}
	return "", invalid("route", "must be run, next_run, conversation or colleague")
}

type AskOption struct {
	Label       string
	Description string
	Preview     string
}

type AskItem struct {
	Header      string
	Question    string
	Options     []AskOption
	Recommended []string
	MultiSelect bool
}

type AskBody struct {
	Items []AskItem
	Title string
	Plan  string
}

type AskInput struct {
	Kind            AskKind
	Body            AskBody
	Why             string
	Blocking        bool
	DecideByMinutes int
	To              Role
}

type AskOrigin struct {
	Persona PersonaID
	Run     RunID
	In      AskedIn
	Task    TaskID
	Goal    GoalID
	Room    RoomID
}

type AskPick struct {
	Picked []string
	Other  string
}

type AskAnswer struct {
	Picks   []AskPick
	Verdict AskVerdict
	Note    string
}

type AskDelivery struct {
	Run   RunID
	Route AskRoute
	At    time.Time
}

type askProblems []error

func (p *askProblems) add(field, reason string) { *p = append(*p, invalid(field, reason)) }

func (p askProblems) err() error { return errors.Join(p...) }

func ParseAsk(in AskInput) (AskInput, error) {
	var problems askProblems
	out := AskInput{Kind: in.Kind, Blocking: in.Blocking, DecideByMinutes: in.DecideByMinutes, Why: strings.TrimSpace(in.Why), To: in.To}
	parseAskTo(in, &problems)
	switch in.Kind {
	case AskQuestion:
		out.Body.Items = parseAskItems(in.Body.Items, &problems)
		if in.Body.Title != "" || in.Body.Plan != "" {
			problems.add("title", "a question has no title or plan: use questions")
		}
	case AskPlan:
		out.Body.Title, out.Body.Plan = strings.TrimSpace(in.Body.Title), strings.TrimSpace(in.Body.Plan)
		checkAskText(&problems, "title", out.Body.Title, maxAskTitleRunes, true)
		if strings.ContainsAny(out.Body.Title, "\n\r") {
			problems.add("title", "must be one line")
		}
		checkAskText(&problems, "plan", out.Body.Plan, maxAskPlanRunes, true)
		if len(in.Body.Items) > 0 {
			problems.add("questions", "a plan has no questions: ask them with owner_ask")
		}
	default:
		problems.add("kind", "must be question or plan")
	}
	checkAskText(&problems, "why", out.Why, maxAskWhyRunes, false)
	if in.DecideByMinutes != 0 && (in.DecideByMinutes < MinAskDecideMinutes || in.DecideByMinutes > MaxAskDecideMinutes) {
		problems.add("decide_by_minutes", "must be from "+strconv.Itoa(MinAskDecideMinutes)+" to "+strconv.Itoa(MaxAskDecideMinutes)+" (a week), or left out")
	}
	if err := problems.err(); err != nil {
		return AskInput{}, err
	}
	return out, nil
}

func parseAskItems(items []AskItem, problems *askProblems) []AskItem {
	if len(items) == 0 || len(items) > MaxAskItems {
		problems.add("questions", "must have one to "+strconv.Itoa(MaxAskItems)+" questions")
	}
	out := make([]AskItem, len(items))
	for i, item := range items {
		at := "questions[" + strconv.Itoa(i) + "]"
		parsed := AskItem{Header: strings.TrimSpace(item.Header), Question: strings.TrimSpace(item.Question), MultiSelect: item.MultiSelect}
		checkAskText(problems, at+".header", parsed.Header, maxAskHeaderRunes, true)
		checkAskText(problems, at+".question", parsed.Question, maxAskQuestionRunes, true)
		if len(item.Options) < MinAskOptions || len(item.Options) > MaxAskOptions {
			problems.add(at+".options", "must have "+strconv.Itoa(MinAskOptions)+" to "+strconv.Itoa(MaxAskOptions)+" options")
		}
		labels := map[string]bool{}
		for j, option := range item.Options {
			field := at + ".options[" + strconv.Itoa(j) + "]"
			o := AskOption{Label: strings.TrimSpace(option.Label), Description: strings.TrimSpace(option.Description), Preview: strings.TrimRight(option.Preview, " \t\r\n")}
			checkAskText(problems, field+".label", o.Label, maxAskLabelRunes, true)
			checkAskText(problems, field+".description", o.Description, maxAskDescriptionRunes, false)
			checkAskText(problems, field+".preview", o.Preview, maxAskPreviewRunes, false)
			switch {
			case strings.EqualFold(o.Label, "other"):
				problems.add(field+".label", "Leave out Other: the owner always has a field for an answer of their own.")
			case labels[o.Label]:
				problems.add(field+".label", "repeats another option's label: labels are unique within a question")
			}
			labels[o.Label] = true
			parsed.Options = append(parsed.Options, o)
		}
		for _, label := range item.Recommended {
			label = strings.TrimSpace(label)
			if !labels[label] {
				problems.add(at+".recommended", "names "+strconv.Quote(label)+", which is not one of the option labels")
				continue
			}
			if !slices.Contains(parsed.Recommended, label) {
				parsed.Recommended = append(parsed.Recommended, label)
			}
		}
		switch {
		case len(parsed.Recommended) == 0:
			problems.add(at+".recommended", "Mark the option you recommend in recommended.")
		case !parsed.MultiSelect && len(parsed.Recommended) > 1:
			problems.add(at+".recommended", "a single-select question recommends one option")
		}
		out[i] = parsed
	}
	return out
}

func checkAskText(problems *askProblems, field, text string, most int, required bool) {
	switch {
	case required && text == "":
		problems.add(field, "is empty")
	case !utf8.ValidString(text):
		problems.add(field, "is not valid UTF-8")
	case utf8.RuneCountInString(text) > most:
		problems.add(field, "has "+strconv.Itoa(utf8.RuneCountInString(text))+" characters and at most "+strconv.Itoa(most)+" are allowed")
	case strings.ContainsRune(text, 0):
		problems.add(field, "contains a NUL character")
	}
}

type Ask struct {
	id         AskID
	kind       AskKind
	origin     AskOrigin
	body       AskBody
	why        string
	blocking   bool
	decideBy   time.Time
	askedAt    time.Time
	state      AskState
	answer     AskAnswer
	closedAt   time.Time
	delivery   AskDelivery
	withdrawn  RunID
	to         Role
	handed     AskHandOff
	answeredBy PersonaID
}

func OpenAsk(id AskID, origin AskOrigin, in AskInput, at time.Time) (Ask, []Event, error) {
	if _, err := ParseAskID(id.String()); err != nil {
		return Ask{}, nil, err
	}
	if _, err := ParsePersonaID(origin.Persona.String()); err != nil {
		return Ask{}, nil, err
	}
	if _, err := ParseAskedIn(string(origin.In)); err != nil {
		return Ask{}, nil, err
	}
	parsed, err := ParseAsk(in)
	if err != nil {
		return Ask{}, nil, err
	}
	a := Ask{id: id, kind: parsed.Kind, origin: origin, body: parsed.Body, why: parsed.Why, blocking: parsed.Blocking, askedAt: at, state: AskStateOpen, to: parsed.To}
	if parsed.DecideByMinutes > 0 {
		a.decideBy = at.Add(time.Duration(parsed.DecideByMinutes) * time.Minute)
	}
	return a, []Event{AskOpened{
		AskID: id, Kind: a.kind, PersonaID: origin.Persona, RunID: origin.Run, TaskID: origin.Task, GoalID: origin.Goal, RoomID: origin.Room,
		AskedIn: origin.In, Body: a.Body(), Why: a.why, Blocking: a.blocking, DecideBy: a.decideBy, To: a.to, At: at,
	}}, nil
}

func (a Ask) ID() AskID { return a.id }

func (a Ask) Kind() AskKind { return a.kind }

func (a Ask) Origin() AskOrigin { return a.origin }

func (a Ask) PersonaID() PersonaID { return a.origin.Persona }

func (a Ask) Body() AskBody {
	body := AskBody{Title: a.body.Title, Plan: a.body.Plan}
	for _, item := range a.body.Items {
		item.Options, item.Recommended = slices.Clone(item.Options), slices.Clone(item.Recommended)
		body.Items = append(body.Items, item)
	}
	return body
}

func (a Ask) Title() string {
	switch {
	case a.kind == AskPlan:
		return a.body.Title
	case len(a.body.Items) == 0:
		return ""
	}
	return a.body.Items[0].Header
}

func (a Ask) Why() string { return a.why }

func (a Ask) Blocking() bool { return a.blocking }

func (a Ask) WaitedIn(run RunID) bool {
	return a.blocking && a.origin.Run == run && a.state != AskStateWithdrawn
}

func (a Ask) AnsweredInTheNextRun() bool { return a.blocking && a.origin.In.EndsWithItsTurn() }

func (a Ask) DecideBy() time.Time { return a.decideBy }

func (a Ask) AskedAt() time.Time { return a.askedAt }

func (a Ask) State() AskState { return a.state }

func (a Ask) Open() bool { return a.state == AskStateOpen }

func (a Ask) Answer() AskAnswer {
	answer := a.answer
	answer.Picks = slices.Clone(answer.Picks)
	return answer
}

func (a Ask) ClosedAt() time.Time { return a.closedAt }

func (a Ask) Delivery() AskDelivery { return a.delivery }

func (a Ask) Delivered() bool { return !a.delivery.At.IsZero() }

func (a Ask) AwaitsDelivery() bool {
	return (a.state == AskStateAnswered || a.state == AskStateDismissed) && !a.Delivered()
}

func (a Ask) PastDeadline(now time.Time) bool { return !a.decideBy.IsZero() && !now.Before(a.decideBy) }

const AskRaisedToWait = "Asked again, this time waiting for the answer."

func (o AskOrigin) samePlace(other AskOrigin) bool {
	return o.Persona == other.Persona && o.In == other.In && o.Task == other.Task && o.Goal == other.Goal && o.Room == other.Room
}

func (a Ask) Same(origin AskOrigin, in AskInput) bool {
	if !a.origin.samePlace(origin) || a.kind != in.Kind || a.to != in.To {
		return false
	}
	if a.kind == AskPlan {
		return a.body.Title == in.Body.Title && a.body.Plan == in.Body.Plan
	}
	return slices.EqualFunc(a.body.Items, in.Body.Items, func(x, y AskItem) bool {
		return x.Header == y.Header && x.Question == y.Question && x.MultiSelect == y.MultiSelect && slices.Equal(x.Options, y.Options)
	})
}

func (a Ask) Respond(answer AskAnswer, at time.Time) (Ask, []Event, error) {
	if err := a.refuseClosed(); err != nil {
		return a, nil, err
	}
	parsed, err := a.parseAnswer(answer)
	if err != nil {
		return a, nil, err
	}
	a.state, a.answer, a.closedAt = AskStateAnswered, parsed, at
	return a, []Event{AskAnswered{AskID: a.id, Answers: slices.Clone(parsed.Picks), Verdict: parsed.Verdict, Note: parsed.Note, At: at}}, nil
}

func (a Ask) Dismiss(note string, at time.Time) (Ask, []Event, error) {
	if err := a.refuseClosed(); err != nil {
		return a, nil, err
	}
	note, err := parseAskNote(note)
	if err != nil {
		return a, nil, err
	}
	a.state, a.answer, a.closedAt = AskStateDismissed, AskAnswer{Note: note}, at
	return a, []Event{AskDismissed{AskID: a.id, Note: note, At: at}}, nil
}

func (a Ask) Withdraw(run RunID, persona PersonaID, reason string, at time.Time) (Ask, []Event, error) {
	if persona != a.origin.Persona {
		return a, nil, NotFound("question", a.id)
	}
	if err := a.refuseClosed(); err != nil {
		return a, nil, err
	}
	reason = strings.TrimSpace(reason)
	var problems askProblems
	checkAskText(&problems, "reason", reason, maxAskWhyRunes, false)
	if err := problems.err(); err != nil {
		return a, nil, err
	}
	a.state, a.answer, a.closedAt, a.withdrawn = AskStateWithdrawn, AskAnswer{Note: reason}, at, run
	return a, []Event{AskWithdrawn{AskID: a.id, RunID: run, Reason: reason, At: at}}, nil
}

func (a Ask) Deliver(run RunID, route AskRoute, at time.Time) (Ask, []Event, error) {
	if !a.AwaitsDelivery() {
		return a, nil, nil
	}
	if _, err := ParseAskRoute(string(route)); err != nil || route == AskRouteColleague {
		return a, nil, invalid("route", "an answer goes into a run, the next run or the conversation")
	}
	a.delivery = AskDelivery{Run: run, Route: route, At: at}
	return a, []Event{AskDelivered{AskID: a.id, RunID: run, Route: route, At: at}}, nil
}

func (a Ask) refuseClosed() error {
	switch a.state {
	case AskStateAnswered:
		return conflict("Already answered: " + a.answerSummary() + ".")
	case AskStateDismissed:
		return conflict("Already dismissed.")
	case AskStateWithdrawn:
		return conflict("Already withdrawn by the persona who asked.")
	}
	return nil
}

func (a Ask) answerSummary() string {
	if a.kind == AskPlan {
		if a.answer.Verdict == AskApprove {
			return "approved"
		}
		return "sent back"
	}
	parts := make([]string, 0, len(a.answer.Picks))
	for _, pick := range a.answer.Picks {
		if pick.Other != "" {
			parts = append(parts, ClipAtWord(OneLine(pick.Other), 60))
			continue
		}
		parts = append(parts, strings.Join(pick.Picked, ", "))
	}
	return strings.Join(parts, "; ")
}

func (a Ask) parseAnswer(answer AskAnswer) (AskAnswer, error) {
	note, err := parseAskNote(answer.Note)
	if err != nil {
		return AskAnswer{}, err
	}
	var problems askProblems
	out := AskAnswer{Note: note}
	if a.kind == AskPlan {
		if len(answer.Picks) > 0 {
			problems.add("answers", "a plan is answered with verdict, not answers")
		}
		verdict, err := ParseAskVerdict(string(answer.Verdict))
		if err != nil {
			problems = append(problems, err)
		}
		if verdict == AskSendBack && note == "" {
			problems.add("note", "say what to change: a plan sent back needs a note")
		}
		out.Verdict = verdict
		return out, problems.err()
	}
	if answer.Verdict != "" {
		problems.add("verdict", "a question is answered with answers, not a verdict")
	}
	if len(answer.Picks) != len(a.body.Items) {
		problems.add("answers", "needs one answer for each of the "+strconv.Itoa(len(a.body.Items))+" questions")
		return AskAnswer{}, problems.err()
	}
	own := utf8.RuneCountInString(note)
	for i, pick := range answer.Picks {
		item, field := a.body.Items[i], "answers["+strconv.Itoa(i)+"]"
		other := strings.TrimSpace(pick.Other)
		checkAskText(&problems, field+".other", other, maxAskOtherRunes, false)
		own += utf8.RuneCountInString(other)
		var picked []string
		for _, label := range pick.Picked {
			switch {
			case !slices.ContainsFunc(item.Options, func(o AskOption) bool { return o.Label == label }):
				problems.add(field+".picked", strconv.Quote(label)+" is not one of the options")
			case !slices.Contains(picked, label):
				picked = append(picked, label)
			}
		}
		switch {
		case len(picked) == 0 && other == "":
			problems.add(field, "pick an option or write an answer of your own")
		case !item.MultiSelect && len(picked) > 1:
			problems.add(field+".picked", "this question takes one option")
		case !item.MultiSelect && len(picked) == 1 && other != "":
			problems.add(field, "this question takes one option or an answer of your own, not both")
		}
		out.Picks = append(out.Picks, AskPick{Picked: picked, Other: other})
	}
	if own > maxAskOwnWordsRunes {
		problems.add("answers", "your own words are too long: keep them under "+strconv.Itoa(maxAskOwnWordsRunes)+" characters in all")
	}
	return out, problems.err()
}

func parseAskNote(note string) (string, error) {
	note = strings.TrimSpace(note)
	var problems askProblems
	checkAskText(&problems, "note", note, maxAskNoteRunes, false)
	return note, problems.err()
}

type AskSnapshot struct {
	ID         AskID
	Kind       AskKind
	Origin     AskOrigin
	Body       AskBody
	Why        string
	Blocking   bool
	DecideBy   time.Time
	AskedAt    time.Time
	State      AskState
	Answer     AskAnswer
	ClosedAt   time.Time
	Delivery   AskDelivery
	Withdrawn  RunID
	To         Role
	Handed     AskHandOff
	AnsweredBy PersonaID
}

func (a Ask) Snapshot() AskSnapshot {
	return AskSnapshot{
		ID: a.id, Kind: a.kind, Origin: a.origin, Body: a.Body(), Why: a.why, Blocking: a.blocking, DecideBy: a.decideBy, AskedAt: a.askedAt,
		State: a.state, Answer: a.Answer(), ClosedAt: a.closedAt, Delivery: a.delivery, Withdrawn: a.withdrawn,
		To: a.to, Handed: a.handed, AnsweredBy: a.answeredBy,
	}
}

func RestoreAsk(s AskSnapshot) (Ask, error) {
	if _, err := ParseAskID(s.ID.String()); err != nil {
		return Ask{}, err
	}
	if _, err := ParseAskKind(string(s.Kind)); err != nil {
		return Ask{}, err
	}
	if _, err := ParseAskedIn(string(s.Origin.In)); err != nil {
		return Ask{}, err
	}
	if _, err := ParseAskState(string(s.State)); err != nil {
		return Ask{}, err
	}
	if (s.State == AskStateOpen) != s.ClosedAt.IsZero() {
		return Ask{}, invalid("state", "does not match the time the question was closed")
	}
	if !s.Delivery.At.IsZero() && s.State != AskStateAnswered && s.State != AskStateDismissed {
		return Ask{}, invalid("delivery", "only an answer or a dismissal is delivered")
	}
	if err := restoreColleague(s); err != nil {
		return Ask{}, err
	}
	a := Ask{
		id: s.ID, kind: s.Kind, origin: s.Origin, body: s.Body, why: s.Why, blocking: s.Blocking, decideBy: s.DecideBy, askedAt: s.AskedAt,
		state: s.State, answer: s.Answer, closedAt: s.ClosedAt, delivery: s.Delivery, withdrawn: s.Withdrawn,
		to: s.To, handed: s.Handed, answeredBy: s.AnsweredBy,
	}
	a.body, a.answer = a.Body(), a.Answer()
	return a, nil
}

func (a Ask) AskedText(zone *time.Location) string {
	id := a.id.String()
	var b strings.Builder
	if a.kind == AskPlan {
		b.WriteString("Proposed as plan " + id + ".")
		if a.blocking {
			b.WriteString(" You chose to wait: end your turn now and start nothing else. The answer comes as your next message.")
		} else {
			b.WriteString(" Go on with the parts the owner is unlikely to change, and be ready to change course: the answer comes as a message that starts with \"Answer to plan " + id + "\".")
		}
		if !a.decideBy.IsZero() {
			b.WriteString(" If no answer comes by " + LocalClock(a.decideBy, zone) + ", go on with the plan as you proposed it and say so.")
		}
		return b.String()
	}
	if a.to == "" {
		b.WriteString("Asked as question " + id + ". It stays open until the owner answers.")
	} else {
		b.WriteString("Asked " + a.to.Colleague() + " as question " + id + ". The engine hands it on when " + a.to.Colleague() + " is free; the owner sees it too and may answer it instead.")
	}
	if a.blocking {
		b.WriteString(" You chose to wait: end your turn now and start nothing else. The answer comes as your next message.")
	} else {
		b.WriteString(" Keep working on what does not depend on it. The answer comes as a message that starts with \"Answer to question " + id + "\". If you hand in first, say in the hand-in what you assumed.")
	}
	if !a.decideBy.IsZero() {
		b.WriteString(" If no answer comes by " + LocalClock(a.decideBy, zone) + ", go on with your recommendation and say so.")
	}
	return b.String()
}

func (a Ask) RepeatText(zone *time.Location) string {
	kind, id := string(a.kind), a.id.String()
	text := "You already asked this as " + kind + " " + id + " at " + LocalClock(a.askedAt, zone) + ". It is still open."
	if a.blocking {
		text += " You chose to wait for it: end your turn now and start nothing else. The answer comes as your next message."
	} else {
		text += " Keep working on what does not depend on it. The answer comes as a message that starts with \"Answer to " + kind + " " + id + "\"."
	}
	return text + " Do not ask again."
}

func (a Ask) WithdrawnText() string {
	if a.to != "" {
		return "Withdrew question " + a.id.String() + ". It is no longer open to " + a.to.Colleague() + " or the owner."
	}
	return "Withdrew " + string(a.kind) + " " + a.id.String() + ". The owner no longer sees it."
}

type AskPlace struct {
	In    AskedIn
	Title string
	By    string
}

func (p AskPlace) answerer() string {
	if p.By == "" {
		return "the owner"
	}
	return p.By
}

func (p AskPlace) phrase() string {
	title := quoted(ClipAtWord(OneLine(p.Title), maxAskTitleRunes))
	switch {
	case p.In == AskedInConversation:
		return "in your conversation"
	case p.Title == "":
		return ""
	case p.In == AskedInTask || p.In == AskedInResearch:
		return "in the task " + title
	case p.In == AskedInReview:
		return "in your review of " + title
	case p.In == AskedInPlanning:
		return "while planning " + title
	case p.In == AskedInRoom:
		return "in the war room on " + title
	}
	return ""
}

func (a Ask) AnswerText(place AskPlace, zone *time.Location) string {
	id := a.id.String()
	var lines []string
	switch {
	case a.state == AskStateDismissed && a.to != "":
		lines = append(lines, "The owner dismissed your question "+id+" to "+a.to.Colleague()+" without an answer. Go on with your own judgement and say what you chose.")
		if a.answer.Note != "" {
			lines = append(lines, "The owner's note: "+quoted(a.answer.Note))
		}
	case a.state == AskStateDismissed:
		lines = append(lines, "The owner dismissed your "+string(a.kind)+" "+id+" without an answer. Go on with your own judgement and say what you chose.")
		if a.answer.Note != "" {
			lines = append(lines, "The owner's note: "+quoted(a.answer.Note))
		}
	case a.kind == AskPlan:
		head := "Answer to plan " + id + " (" + quoted(a.body.Title) + "): "
		if a.answer.Verdict == AskApprove {
			lines = append(lines, head+"approved. Go ahead.")
			if a.answer.Note != "" {
				lines = append(lines, "The owner's note: "+quoted(a.answer.Note))
			}
		} else {
			lines = append(lines, head+"sent back. The owner's note: "+quoted(a.answer.Note)+". Change the plan and propose it again with owner_propose, or ask with owner_ask if the note is unclear.")
		}
	default:
		who := place.answerer()
		where := "you asked at " + LocalClock(a.askedAt, zone)
		if a.to != "" {
			where = "you asked " + a.to.Colleague() + " at " + LocalClock(a.askedAt, zone)
		}
		if phrase := place.phrase(); phrase != "" {
			where += ", " + phrase
		}
		head := "Answer to question " + id + " (" + where + ")"
		if a.to != "" {
			head += ", from " + who
		}
		lines = append(lines, head+":")
		for i, item := range a.body.Items {
			if i < len(a.answer.Picks) {
				lines = append(lines, pickLine(item, a.answer.Picks[i], who))
			}
		}
		if a.answer.Note != "" {
			lines = append(lines, capitalFirst(possessive(who))+" own words: "+quoted(a.answer.Note))
		}
		lines = append(lines, "If you already went another way, say so and ask with owner_ask whether to change it. Do not undo finished work without asking.")
	}
	if late := a.lateLine(zone); late != "" {
		lines = append(lines, late)
	}
	return strings.Join(lines, "\n")
}

func possessive(who string) string { return who + "'s" }

func capitalFirst(s string) string {
	if rest, ok := strings.CutPrefix(s, "the "); ok {
		return "The " + rest
	}
	return s
}

func pickLine(item AskItem, pick AskPick, who string) string {
	var line string
	switch {
	case len(pick.Picked) > 0 && pick.Other != "":
		line = item.Header + ": " + strings.Join(pick.Picked, ", ") + ", and in " + possessive(who) + " own words: " + quoted(pick.Other) + "."
	case pick.Other != "":
		line = item.Header + ": in " + possessive(who) + " own words: " + quoted(pick.Other) + "."
	default:
		line = item.Header + ": " + strings.Join(pick.Picked, ", ") + "."
	}
	if slices.Equal(sortedLabels(pick.Picked), sortedLabels(item.Recommended)) && pick.Other == "" {
		return line + " As you recommended."
	}
	return line + " You recommended " + strings.Join(item.Recommended, ", ") + "."
}

func quoted(s string) string { return "\"" + s + "\"" }

func sortedLabels(labels []string) []string {
	return slices.Sorted(slices.Values(labels))
}

func (a Ask) lateLine(zone *time.Location) string {
	if a.decideBy.IsZero() || !a.closedAt.After(a.decideBy) {
		return ""
	}
	if a.kind == AskPlan {
		return "This came after your deadline of " + LocalClock(a.decideBy, zone) + ", when you said you would go on with the plan as you proposed it."
	}
	var recommended []string
	for _, item := range a.body.Items {
		recommended = append(recommended, strings.Join(item.Recommended, ", "))
	}
	return "This came after your deadline of " + LocalClock(a.decideBy, zone) + ", when you said you would go on with " + strings.Join(recommended, "; ") + "."
}

type askHoldKey struct {
	place   string
	persona PersonaID
}

type AskHolds struct {
	held map[askHoldKey]bool
}

func HoldsOf(asks []Ask) AskHolds {
	h := AskHolds{held: map[askHoldKey]bool{}}
	for _, a := range asks {
		if !a.Open() || !a.blocking {
			continue
		}
		switch o := a.origin; o.In {
		case AskedInTask, AskedInResearch:
			h.held[askHoldKey{place: "task:" + o.Task.String()}] = true
		case AskedInReview:
			h.held[askHoldKey{place: "review:" + o.Task.String()}] = true
		case AskedInRoom:
			h.held[askHoldKey{place: "room:" + o.Room.String(), persona: o.Persona}] = true
		case AskedInPlanning:
			h.held[askHoldKey{place: "goal:" + o.Goal.String()}] = true
		}
	}
	return h
}

func (h AskHolds) Task(id TaskID) bool { return h.held[askHoldKey{place: "task:" + id.String()}] }

func (h AskHolds) Review(id TaskID) bool { return h.held[askHoldKey{place: "review:" + id.String()}] }

func (h AskHolds) Turn(room RoomID, persona PersonaID) bool {
	return h.held[askHoldKey{place: "room:" + room.String(), persona: persona}]
}

func (h AskHolds) Planning(id GoalID) bool { return h.held[askHoldKey{place: "goal:" + id.String()}] }

func AskGuidance(gateway []string) string {
	if !slices.Contains(gateway, GatewayToolPrefix+"owner_ask") {
		return ""
	}
	text := "To ask the owner anything, call " + GatewayToolPrefix + "owner_ask: two to five options, the one you recommend marked, a line on what each means. Never ask in your reply text."
	if slices.Contains(gateway, GatewayToolPrefix+ColleagueAskTool) {
		text += " To ask another role (a PM, a UX designer, the host) the same way, call " + GatewayToolPrefix + ColleagueAskTool + " with role; answer a question put to you with " + GatewayToolPrefix + ColleagueAnswerTool + "."
	}
	if slices.Contains(gateway, GatewayToolPrefix+"owner_propose") {
		text += " For a plan, call " + GatewayToolPrefix + "owner_propose."
	}
	if KeepsChecklist(gateway) {
		text += " Keep your checklist with " + GatewayToolPrefix + progressToolName + "."
	}
	if slices.Contains(gateway, GatewayToolPrefix+"owner_share") {
		text += " To show the owner a file (a screenshot, a report, a page), call " + GatewayToolPrefix + "owner_share; a short table or text goes in your reply. For a change the owner can see on a screen, owner_share can also take a before and after pair."
	}
	return text + " Wait (blocking) only when nothing useful can be done without the answer."
}
