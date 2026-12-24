package domain

import (
	"fmt"
	"strings"
)

type PullRef struct {
	Repo   string
	Number int
}

func (r PullRef) String() string { return fmt.Sprintf("%s#%d", r.Repo, r.Number) }

type PullState string

const (
	PullOpen   PullState = "open"
	PullMerged PullState = "merged"
	PullClosed PullState = "closed"
)

type PullChecks string

const (
	ChecksNone       PullChecks = "none"
	ChecksPending    PullChecks = "pending"
	ChecksPassing    PullChecks = "passing"
	ChecksFailing    PullChecks = "failing"
	ChecksUnfinished PullChecks = "unfinished"
)

type PullDecision string

const (
	DecisionNone             PullDecision = ""
	DecisionApproved         PullDecision = "approved"
	DecisionChangesRequested PullDecision = "changes_requested"
)

type PullSight struct {
	Ref               PullRef
	Title             string
	Address           string
	Author            string
	State             PullState
	Draft             bool
	Checks            PullChecks
	Decision          PullDecision
	Conflicts         bool
	Talk              int
	LastVoice         string
	ReviewRequested   bool
	Mentioned         bool
	AuthoredByWatcher bool
	Head              string
	Fork              bool
}

type PullEventKind string

const (
	EventReviewRequested PullEventKind = "review_requested"
	EventMentioned       PullEventKind = "mentioned"
	EventCommented       PullEventKind = "commented"
	EventChangesAsked    PullEventKind = "changes_requested"
	EventApproved        PullEventKind = "approved"
	EventChecksFailed    PullEventKind = "checks_failed"
	EventChecksPassed    PullEventKind = "checks_passed"
	EventConflicts       PullEventKind = "conflicts"
	EventMerged          PullEventKind = "merged"
	EventClosed          PullEventKind = "closed"
	EventFixesSpent      PullEventKind = "fixes_spent"
)

type PullEvent struct {
	Kind  PullEventKind
	Pull  PullSight
	Actor string
}

func (e PullEvent) Line() string {
	what := map[PullEventKind]string{
		EventReviewRequested: "asked you to review",
		EventMentioned:       "mentioned you in",
		EventCommented:       "commented on",
		EventChangesAsked:    "asked for changes on",
		EventApproved:        "approved",
		EventChecksFailed:    "the checks failed on",
		EventChecksPassed:    "the checks passed on",
		EventConflicts:       "a merge conflict appeared on",
		EventMerged:          "merged",
		EventClosed:          "closed",
		EventFixesSpent:      "two fixes did not turn the checks green on",
	}[e.Kind]
	subject := fmt.Sprintf("%s %q (%s)", e.Pull.Ref, e.Pull.Title, e.Pull.Address)
	if e.Actor == "" || e.Kind == EventFixesSpent || e.Kind == EventChecksFailed || e.Kind == EventChecksPassed || e.Kind == EventConflicts {
		return fmt.Sprintf("%s: %s", what, subject)
	}
	return fmt.Sprintf("%s %s %s", e.Actor, what, subject)
}

func isBot(login string) bool { return strings.HasSuffix(login, "[bot]") }

func DiffPull(prev *PullSight, next PullSight, me string) []PullEvent {
	var events []PullEvent
	add := func(kind PullEventKind, actor string) {
		events = append(events, PullEvent{Kind: kind, Pull: next, Actor: actor})
	}
	next.AuthoredByWatcher = next.Author == me
	mine := next.AuthoredByWatcher
	wasRequested := prev != nil && prev.ReviewRequested
	wasMentioned := prev != nil && prev.Mentioned

	if next.ReviewRequested && !wasRequested && !mine && next.State == PullOpen {
		add(EventReviewRequested, next.Author)
	}
	if next.Mentioned && !wasMentioned && !mine && !next.ReviewRequested && next.State == PullOpen {
		add(EventMentioned, next.Author)
	}
	if prev == nil {
		return events
	}
	involved := mine || next.ReviewRequested || next.Mentioned
	if !involved {
		return events
	}
	if next.Talk > prev.Talk && next.LastVoice != me && !isBot(next.LastVoice) {
		add(EventCommented, next.LastVoice)
	}
	if !mine {
		return events
	}
	if next.Decision != prev.Decision {
		switch next.Decision {
		case DecisionChangesRequested:
			add(EventChangesAsked, next.LastVoice)
		case DecisionApproved:
			add(EventApproved, next.LastVoice)
		}
	}
	if next.Checks == ChecksPassing && (prev.Checks == ChecksFailing || prev.Checks == ChecksUnfinished || prev.Checks == ChecksPending) {
		add(EventChecksPassed, "")
	}
	if next.Conflicts && !prev.Conflicts {
		add(EventConflicts, "")
	}
	if next.State != prev.State {
		switch next.State {
		case PullMerged:
			add(EventMerged, "")
		case PullClosed:
			add(EventClosed, "")
		}
	}
	return events
}
