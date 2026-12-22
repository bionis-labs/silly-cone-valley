package domain

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

const NotifyGap = 10 * time.Second

func ParseQuietHours(raw string) (QuietHours, error) {
	if raw == "" {
		return QuietHours{}, nil
	}
	start, end, found := strings.Cut(raw, "-")
	if !found {
		return QuietHours{}, invalid("quiet", "quiet hours are written as HH:MM-HH:MM")
	}
	from, err := parseTimeOfDay(start)
	if err != nil {
		return QuietHours{}, err
	}
	to, err := parseTimeOfDay(end)
	if err != nil {
		return QuietHours{}, err
	}
	return NewQuietHours(from, to)
}

func parseTimeOfDay(raw string) (TimeOfDay, error) {
	if len(raw) != len("HH:MM") || raw[2] != ':' {
		return TimeOfDay{}, invalid("quiet", "a time is written as HH:MM")
	}
	for _, i := range []int{0, 1, 3, 4} {
		if raw[i] < '0' || raw[i] > '9' {
			return TimeOfDay{}, invalid("quiet", "a time is written as HH:MM")
		}
	}
	hour, minute := int(raw[0]-'0')*10+int(raw[1]-'0'), int(raw[3]-'0')*10+int(raw[4]-'0')
	if hour > 23 || minute > 59 {
		return TimeOfDay{}, invalid("quiet", "a time is written as HH:MM")
	}
	return NewTimeOfDay(hour*60 + minute)
}

func (q QuietHours) On() bool { return q.set }

func (q QuietHours) String() string {
	if !q.set {
		return ""
	}
	return q.from.String() + "-" + q.to.String()
}

func (q QuietHours) ContainsTime(t time.Time) bool { return q.Contains(timeOfDayOf(t)) }

type NotifyPrefs struct {
	disabled []NeedKind
	quiet    QuietHours
}

func NewNotifyPrefs(disabled []string, quiet string) (NotifyPrefs, error) {
	var kinds []NeedKind
	for _, raw := range disabled {
		kind, err := ParseNeedKind(raw)
		if err != nil {
			return NotifyPrefs{}, err
		}
		if !slices.Contains(kinds, kind) {
			kinds = append(kinds, kind)
		}
	}
	hours, err := ParseQuietHours(quiet)
	if err != nil {
		return NotifyPrefs{}, err
	}
	slices.Sort(kinds)
	return NotifyPrefs{disabled: kinds, quiet: hours}, nil
}

func (p NotifyPrefs) Disabled() []NeedKind { return slices.Clone(p.disabled) }

func (p NotifyPrefs) Quiet() QuietHours { return p.quiet }

func (p NotifyPrefs) Wants(kind NeedKind) bool { return !slices.Contains(p.disabled, kind) }

type Notice struct {
	Title string
	Body  string
	Href  string
	Keys  []string
	Card  string
}

type NoticeAction string

const (
	NoticeApprove NoticeAction = "approve"
	NoticeDeny    NoticeAction = "deny"
)

func ParseNoticeAction(raw string) (NoticeAction, error) {
	switch action := NoticeAction(raw); action {
	case NoticeApprove, NoticeDeny:
		return action, nil
	}
	return "", invalid("action", "that is not an action of a notification")
}

func (a NoticeAction) Decision() ApprovalDecision {
	if a == NoticeApprove {
		return ApprovalAllowed
	}
	return ApprovalDenied
}

func (n Notice) Actions() []NoticeAction {
	if n.Card == "" {
		return nil
	}
	return []NoticeAction{NoticeApprove, NoticeDeny}
}

var kindTitles = map[NeedKind]string{
	NeedApproval:   "Needs your approval",
	NeedAsk:        "A question for you",
	NeedPlan:       "A plan needs you",
	NeedShip:       "Ready to push",
	NeedTask:       "A task needs you",
	NeedRoom:       "War room escalated",
	NeedHire:       "Someone needs to be hired",
	NeedLane:       "Work is on hold",
	NeedGitHub:     "GitHub activity",
	NeedDone:       "Goal update",
	NeedBrief:      "Morning brief",
	NeedSuggestion: "A suggested goal",
	NeedNote:       "A note to accept",
}

var kindCounts = map[NeedKind][2]string{
	NeedApproval:   {"request", "requests"},
	NeedAsk:        {"question", "questions"},
	NeedPlan:       {"plan", "plans"},
	NeedShip:       {"push", "pushes"},
	NeedTask:       {"task", "tasks"},
	NeedRoom:       {"war room", "war rooms"},
	NeedHire:       {"hire", "hires"},
	NeedLane:       {"hold", "holds"},
	NeedGitHub:     {"update", "updates"},
	NeedDone:       {"goal update", "goal updates"},
	NeedBrief:      {"morning brief", "morning briefs"},
	NeedSuggestion: {"suggested goal", "suggested goals"},
	NeedNote:       {"note", "notes"},
}

func NoticeOf(needs []Need) Notice {
	if len(needs) == 1 {
		return Notice{Title: kindTitles[needs[0].Kind], Body: PlainDetail(needs[0].Detail), Href: needs[0].Href, Card: needs[0].Card}
	}
	var parts []string
	for _, kind := range NeedKinds {
		count := 0
		for _, need := range needs {
			if need.Kind == kind {
				count++
			}
		}
		if count > 0 {
			word := kindCounts[kind][1]
			if count == 1 {
				word = kindCounts[kind][0]
			}
			parts = append(parts, fmt.Sprintf("%d %s", count, word))
		}
	}
	return Notice{Title: fmt.Sprintf("%d things need you", len(needs)), Body: strings.Join(parts, ", ") + " waiting.", Href: "#/inbox"}
}

type Notifier struct {
	primed   bool
	known    map[string]bool
	held     []Need
	lastPost time.Time
}

func NewNotifier() *Notifier { return &Notifier{known: map[string]bool{}} }

func (n *Notifier) Step(now time.Time, needs []Need, prefs NotifyPrefs) (Notice, bool) {
	present := map[string]bool{}
	for _, need := range needs {
		present[need.Key] = true
	}
	for key := range n.known {
		if !present[key] {
			delete(n.known, key)
		}
	}
	n.held = slices.DeleteFunc(n.held, func(need Need) bool { return !present[need.Key] || !prefs.Wants(need.Kind) })
	for _, need := range needs {
		if n.known[need.Key] {
			continue
		}
		n.known[need.Key] = true
		if n.primed && prefs.Wants(need.Kind) {
			n.held = append(n.held, need)
		}
	}
	n.primed = true
	if len(n.held) == 0 || prefs.Quiet().ContainsTime(now) || (!n.lastPost.IsZero() && now.Sub(n.lastPost) < NotifyGap) {
		return Notice{}, false
	}
	notice := NoticeOf(n.held)
	for _, need := range n.held {
		notice.Keys = append(notice.Keys, need.Key)
	}
	slices.Sort(notice.Keys)
	n.held = nil
	n.lastPost = now
	return notice, true
}
