package domain

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
)

type NeedKind string

const (
	NeedApproval   NeedKind = "approval"
	NeedAsk        NeedKind = "ask"
	NeedPlan       NeedKind = "plan"
	NeedShip       NeedKind = "ship"
	NeedTask       NeedKind = "task"
	NeedRoom       NeedKind = "room"
	NeedHire       NeedKind = "hire"
	NeedLane       NeedKind = "lane"
	NeedGitHub     NeedKind = "github"
	NeedDone       NeedKind = "done"
	NeedBrief      NeedKind = "brief"
	NeedSuggestion NeedKind = "suggestion"
	NeedNote       NeedKind = "note"
)

var NeedKinds = []NeedKind{NeedApproval, NeedAsk, NeedPlan, NeedShip, NeedTask, NeedRoom, NeedHire, NeedLane, NeedGitHub, NeedDone, NeedBrief, NeedSuggestion, NeedNote}

func ParseNeedKind(raw string) (NeedKind, error) {
	kind := NeedKind(raw)
	for _, known := range NeedKinds {
		if kind == known {
			return kind, nil
		}
	}
	return "", invalid("kind", "that is not a kind of notification")
}

type Need struct {
	Key     string
	Kind    NeedKind
	Detail  string
	Href    string
	Card    string
	Expires time.Time
}

type NeedApprovalFact struct {
	ID        string
	Persona   string
	Plain     bool
	ExpiresAt time.Time
}

type NeedConfirmationFact struct {
	ID      string
	Persona string
	Card    string
	Command string
}

func (c NeedConfirmationFact) countedByItsTarget() bool {
	return c.Card == "" && (c.Command == "goal.ship" || c.Command == "task.approve")
}

type NeedAskFact struct {
	ID       string
	Kind     string
	Persona  string
	Blocking bool
	To       string
	Hire     bool
}

type NeedTaskFact struct {
	ID              string
	State           string
	GoalID          string
	Attention       string
	WaitingNeedsYou bool
	Attempts        int
}

type NeedGoalFact struct {
	ID        string
	State     string
	Problem   string
	Answered  bool
	Held      bool
	Amendment bool
	TaskIDs   []string
}

type NeedRoomFact struct {
	ID      string
	State   string
	TaskID  string
	Attempt int
}

type NeedLaneFact struct {
	Paused bool
	Reason string
}

type NeedGitHubFact struct {
	Key     string
	Line    string
	Address string
}

type NeedDoneFact struct {
	Key  string
	Line string
	Href string
}

type NeedNoteFact struct {
	ID      string
	Persona string
}

type NeedFacts struct {
	Approvals       []NeedApprovalFact
	Confirmations   []NeedConfirmationFact
	Asks            []NeedAskFact
	Tasks           []NeedTaskFact
	Goals           []NeedGoalFact
	Rooms           []NeedRoomFact
	HireRoles       []string
	BlockedRuntimes []RuntimeKind
	Lane            NeedLaneFact
	GitHub          []NeedGitHubFact
	Done            []NeedDoneFact
	Brief           []NeedDoneFact
	Suggestions     []string
	Notes           []NeedNoteFact
}

const maxNameRunes = 40

func shortName(name string) string {
	runes := []rune(strings.TrimSpace(strings.Map(dropDirectionControls, name)))
	return string(runes[:min(len(runes), maxNameRunes)])
}

const maxDetailRunes = 100

func PlainDetail(text string) string {
	runes := []rune(dropInvisible(text))
	return string(runes[:min(len(runes), maxDetailRunes)])
}

func dropInvisible(text string) string {
	cleaned := strings.Map(func(r rune) rune {
		if r == '\u2028' || r == '\u2029' || unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, text)
	return strings.TrimSpace(cleaned)
}

func dropDirectionControls(r rune) rune {
	if r == '\u200e' || r == '\u200f' || r == '\u061c' || r == '\u2028' || r == '\u2029' || (r >= '\u202a' && r <= '\u202e') || (r >= '\u2066' && r <= '\u2069') {
		return -1
	}
	return r
}

func GoalHref(id GoalID) string { return segment("#/goals/", id.String()) }

func segment(prefix, id string) string {
	var out strings.Builder
	out.WriteString(prefix)
	for _, b := range []byte(id) {
		if isUnreserved(b) {
			out.WriteByte(b)
		} else {
			fmt.Fprintf(&out, "%%%02X", b)
		}
	}
	return out.String()
}

func isUnreserved(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || strings.IndexByte("-_.!~*'()", b) >= 0
}

func taskNeeds(task NeedTaskFact) bool {
	switch task.Attention {
	case "blocked", "frozen", "stalled":
		return true
	}
	return task.WaitingNeedsYou || (task.State == "verified" && task.GoalID == "")
}

func taskDetail(task NeedTaskFact) string {
	switch task.Attention {
	case "blocked":
		return "A task is blocked."
	case "frozen":
		return "A task was stopped and frozen."
	case "stalled":
		return "A task has stalled."
	}
	if task.WaitingNeedsYou {
		return "A task is waiting for you."
	}
	return "A task is ready for you to approve."
}

func NeedsOf(facts NeedFacts) []Need {
	var needs []Need
	needs = append(needs, approvalNeeds(facts.Approvals, facts.Confirmations)...)
	expiries := map[string]time.Time{}
	for _, card := range facts.Approvals {
		expiries[card.ID] = card.ExpiresAt
	}
	for _, c := range facts.Confirmations {
		if c.countedByItsTarget() {
			continue
		}
		detail := "A request waits for your confirmation."
		if name := shortName(c.Persona); name != "" {
			detail = name + "'s push waits for your confirmation."
		}
		needs = append(needs, Need{Key: "confirmation:" + c.ID, Kind: NeedApproval, Detail: detail, Href: "#/inbox", Expires: expiries[c.Card]})
	}
	needs = append(needs, askNeeds(facts.Asks)...)
	needs = append(needs, goalNeeds(facts.Goals, facts.Tasks)...)
	for _, task := range facts.Tasks {
		if !taskNeeds(task) {
			continue
		}
		if room, ok := roomOfTask(task, facts.Rooms); ok {
			needs = append(needs, Need{Key: "room:" + room.ID, Kind: NeedRoom, Detail: "A war room could not settle and is waiting for you.", Href: segment("#/rooms/", room.ID)})
			continue
		}
		needs = append(needs, Need{Key: "task:" + task.ID, Kind: NeedTask, Detail: taskDetail(task), Href: segment("#/tasks/", task.ID)})
	}
	for _, room := range facts.Rooms {
		if room.State == "escalated" && room.TaskID == "" {
			needs = append(needs, Need{Key: "room:" + room.ID, Kind: NeedRoom, Detail: "A war room could not settle and is waiting for you.", Href: segment("#/rooms/", room.ID)})
		}
	}
	for _, role := range facts.HireRoles {
		needs = append(needs, Need{Key: "hire:" + role, Kind: NeedHire, Detail: "Waiting tasks need someone to be hired.", Href: "#/inbox"})
	}
	for _, kind := range facts.BlockedRuntimes {
		needs = append(needs, Need{Key: "runtime:" + string(kind), Kind: NeedLane, Detail: kind.Label() + " is not ready, so people who run on it cannot start runs.", Href: "#/settings"})
	}
	if facts.Lane.Paused {
		switch facts.Lane.Reason {
		case "usage_limit":
			needs = append(needs, Need{Key: "lane:usage_limit", Kind: NeedLane, Detail: "Work is paused at the usage limit.", Href: "#/usage"})
		case "login":
			if len(facts.BlockedRuntimes) > 0 {
				break
			}
			needs = append(needs, Need{Key: "lane:login", Kind: NeedLane, Detail: "A run reported a failed sign-in.", Href: "#/settings"})
		}
	}
	for _, event := range facts.GitHub {
		needs = append(needs, Need{Key: event.Key, Kind: NeedGitHub, Detail: PlainDetail(strings.TrimSuffix(event.Line, " ("+event.Address+")")), Href: "#/settings"})
	}
	for _, done := range facts.Done {
		needs = append(needs, Need{Key: done.Key, Kind: NeedDone, Detail: PlainDetail(done.Line), Href: done.Href})
	}
	for _, brief := range facts.Brief {
		needs = append(needs, Need{Key: brief.Key, Kind: NeedBrief, Detail: PlainDetail(brief.Line), Href: brief.Href})
	}
	for _, id := range facts.Suggestions {
		needs = append(needs, Need{Key: "suggestion:" + id, Kind: NeedSuggestion, Detail: "The host suggests a goal.", Href: "#/inbox"})
	}
	for _, note := range facts.Notes {
		detail := "A note waits for you to accept."
		if name := shortName(note.Persona); name != "" {
			detail = name + " has a note for you to accept."
		}
		needs = append(needs, Need{Key: "note:" + note.ID, Kind: NeedNote, Detail: detail, Href: "#/inbox"})
	}
	return needs
}

func approvalNeeds(approvals []NeedApprovalFact, confirmations []NeedConfirmationFact) []Need {
	confirming := map[string]bool{}
	for _, c := range confirmations {
		if c.Card != "" {
			confirming[c.Card] = true
		}
	}
	var needs []Need
	for _, card := range approvals {
		if confirming[card.ID] {
			continue
		}
		detail := "A request is waiting for your approval."
		if name := shortName(card.Persona); name != "" {
			detail = name + " is waiting for your approval."
		}
		need := Need{Key: "approval:" + card.ID, Kind: NeedApproval, Detail: detail, Href: "#/inbox", Expires: card.ExpiresAt}
		if card.Plain {
			need.Card = card.ID
		}
		needs = append(needs, need)
	}
	return needs
}

func goalNeeds(goals []NeedGoalFact, tasks []NeedTaskFact) []Need {
	var needs []Need
	for _, goal := range goals {
		switch {
		case goal.State == "planning" && goal.Answered:
			needs = append(needs, Need{Key: "goal:" + goal.ID + ":answered", Kind: NeedPlan, Detail: "The host answered a goal instead of planning it.", Href: segment("#/goals/", goal.ID)})
		case goal.State == "planning" && goal.Problem != "":
			needs = append(needs, Need{Key: "goal:" + goal.ID + ":plan_failed", Kind: NeedPlan, Detail: "Planning a goal failed.", Href: segment("#/goals/", goal.ID)})
		case goal.State == "proposed" && !goal.Held:
			needs = append(needs, Need{Key: "goal:" + goal.ID + ":plan", Kind: NeedPlan, Detail: "A plan is ready for you to read.", Href: segment("#/goals/", goal.ID)})
		case (goal.State == "running" || goal.State == "ready_to_ship") && goal.Amendment && !goal.Held:
			needs = append(needs, Need{Key: "goal:" + goal.ID + ":amendment", Kind: NeedPlan, Detail: "A change to a running goal is ready for you to read.", Href: segment("#/goals/", goal.ID)})
		case goal.State == "ready_to_ship":
			needs = append(needs, Need{Key: "goal:" + goal.ID + ":ship", Kind: NeedShip, Detail: "A goal is ready to push.", Href: segment("#/goals/", goal.ID)})
		case goal.State == "cancelled" && openTaskOf(goal, tasks):
			needs = append(needs, Need{Key: "goal:" + goal.ID + ":cancel_open", Kind: NeedTask, Detail: "A cancelled goal still has open tasks.", Href: segment("#/goals/", goal.ID)})
		}
	}
	return needs
}

func askNeeds(asks []NeedAskFact) []Need {
	var needs []Need
	for _, ask := range asks {
		if ask.To != "" && !ask.Hire {
			continue
		}
		needs = append(needs, Need{Key: "ask:" + ask.ID, Kind: NeedAsk, Detail: askDetail(ask), Href: segment("#/questions/", ask.ID)})
	}
	return needs
}

func askDetail(ask NeedAskFact) string {
	name := shortName(ask.Persona)
	if name == "" {
		name = "Someone"
	}
	switch {
	case ask.To != "":
		return name + "'s question for " + Role(ask.To).Colleague() + " waits for you to hire one."
	case ask.Blocking:
		return name + " is waiting for your answer."
	case ask.Kind == "plan":
		return name + " proposes a plan."
	}
	return name + " asks you a question."
}

func openTaskOf(goal NeedGoalFact, tasks []NeedTaskFact) bool {
	for _, task := range tasks {
		if task.GoalID == goal.ID && task.State != "done" && task.State != "cancelled" && slices.Contains(goal.TaskIDs, task.ID) {
			return true
		}
	}
	return false
}

func roomOfTask(task NeedTaskFact, rooms []NeedRoomFact) (NeedRoomFact, bool) {
	if task.Attention != "" || !task.WaitingNeedsYou {
		return NeedRoomFact{}, false
	}
	for _, room := range rooms {
		if room.TaskID == task.ID && room.Attempt == task.Attempts && room.State == "escalated" {
			return room, true
		}
	}
	return NeedRoomFact{}, false
}
