package memory

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
	"github.com/bionis-labs/silly-cone-valley/usecases/room"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

const goalHistoryLimit = 1000

type TaskReader interface {
	Board(ctx context.Context) (task.BoardView, error)
	Receipts(ctx context.Context, id string) ([]task.ReceiptView, error)
	Attempts(ctx context.Context, id string) ([]domain.TaskAttempt, error)
}

type GoalReader interface {
	List(ctx context.Context) (goal.GoalList, error)
}

type GoalHistories interface {
	GoalHistory(ctx context.Context, id domain.GoalID, after uint64, limit int) ([]feed.Entry, error)
}

type RoomReader interface {
	Rooms(ctx context.Context, f room.Filter) (room.List, error)
}

type WorkLog struct {
	Tasks     TaskReader
	Goals     GoalReader
	Histories GoalHistories
	Rooms     RoomReader
}

func shortHash(commit string) string {
	if len(commit) > 10 {
		return commit[:10]
	}
	return commit
}

func (w WorkLog) Entries(ctx context.Context, persona domain.PersonaID, role domain.Role) ([]LogEntry, error) {
	own, err := w.ownEntries(ctx, persona, role)
	if err != nil {
		return nil, err
	}
	rooms, err := w.roomEntries(ctx, persona)
	return slices.Concat(own, rooms), err
}

func (w WorkLog) ownEntries(ctx context.Context, persona domain.PersonaID, role domain.Role) ([]LogEntry, error) {
	switch role {
	case domain.RoleHost:
		return w.hostEntries(ctx)
	case domain.RoleReviewer:
		return w.reviewerEntries(ctx)
	}
	return w.builderEntries(ctx, persona)
}

func (w WorkLog) roomEntries(ctx context.Context, persona domain.PersonaID) ([]LogEntry, error) {
	list, err := w.Rooms.Rooms(ctx, room.Filter{})
	if err != nil {
		return nil, err
	}
	var entries []LogEntry
	for _, v := range list.Rooms {
		moderated := v.Moderator.ID == persona.String()
		if !moderated && v.Parties[0].ID != persona.String() && v.Parties[1].ID != persona.String() {
			continue
		}
		at := v.EndedAt
		if at.IsZero() {
			at = v.OpenedAt
		}
		entries = append(entries, LogEntry{At: at, Kind: "room", Subject: v.Topic, Text: roomLine(v, moderated, persona)})
	}
	return entries, nil
}

func roomLine(v room.RoomView, moderated bool, persona domain.PersonaID) string {
	who := "took part in a war room with " + otherParty(v, persona)
	if moderated {
		who = fmt.Sprintf("moderated a war room between %s and %s", v.Parties[0].Name, v.Parties[1].Name)
	}
	switch {
	case v.Decision != nil:
		return domain.OneLine(fmt.Sprintf("%s. %s decided: %s", who, deciderOf(v.Decision.By), v.Decision.Text))
	case v.State == string(domain.RoomStateEscalated):
		return domain.OneLine(fmt.Sprintf("%s. It was sent to the owner: %s", who, v.Ending))
	case v.State == string(domain.RoomStateClosed):
		return domain.OneLine(fmt.Sprintf("%s. It was closed: %s", who, v.Ending))
	}
	return who + ". It is still talking."
}

func otherParty(v room.RoomView, persona domain.PersonaID) string {
	if v.Parties[0].ID == persona.String() {
		return v.Parties[1].Name
	}
	return v.Parties[0].Name
}

func deciderOf(by string) string {
	if by == string(domain.RoomByEngine) {
		return "both agreed and"
	}
	return "the owner"
}

func (w WorkLog) builderEntries(ctx context.Context, persona domain.PersonaID) ([]LogEntry, error) {
	board, err := w.Tasks.Board(ctx)
	if err != nil {
		return nil, err
	}
	var entries []LogEntry
	for _, t := range board.Tasks {
		attempts, err := w.Tasks.Attempts(ctx, t.ID)
		if err != nil {
			return nil, err
		}
		for _, a := range attempts {
			if a.Persona != persona {
				continue
			}
			for _, e := range a.Events {
				if text, ok := builderEvent(e, t.Branch, a); ok {
					entries = append(entries, LogEntry{At: e.OccurredAt(), Kind: "task", Subject: t.Title, Text: text})
				}
			}
		}
	}
	return entries, nil
}

func builderEvent(e domain.Event, branch string, attempt domain.TaskAttempt) (string, bool) {
	switch ev := e.(type) {
	case domain.TaskStarted:
		return fmt.Sprintf("started attempt %d on branch %s", ev.Attempt, branch), true
	case domain.TaskSubmitted:
		return "submitted " + commitsText(ev.Commit, attempt), true
	case domain.TaskChangesRequested:
		return fmt.Sprintf("the %s check asked for changes on %s", ev.Gate, commitsText(ev.Commit, attempt)), true
	case domain.TaskBlocked:
		return "reported a block: " + ev.Reason, true
	case domain.TaskNoted:
		return "left a note: " + ev.Text, true
	case domain.TaskVerified:
		return "passed every check on " + commitsText(ev.Commit, attempt), true
	case domain.TaskLanded:
		return landed(ev.Landings), true
	}
	return "", false
}

func commitsText(commit string, attempt domain.TaskAttempt) string {
	roots := attempt.RootsOf(commit)
	if roots == nil {
		return "commit " + shortHash(commit)
	}
	parts := make([]string, 0, len(roots))
	folders := 0
	for _, r := range roots {
		if r.InFolder() {
			folders++
			parts = append(parts, "changes in place in the folder "+r.Root.String())
			continue
		}
		parts = append(parts, shortHash(r.Subject.Commit().String())+" in "+r.Root.String())
	}
	switch {
	case folders == len(parts):
		return strings.Join(parts, ", ")
	case len(parts)-folders == 1:
		return "commit " + strings.Join(parts, ", ")
	}
	return "commits " + strings.Join(parts, ", ")
}

func landed(landings []domain.RootLanding) string {
	if len(landings) == 0 {
		return "finished in place, with nothing to push"
	}
	text := "pushed branch " + landings[0].Landing.Branch().String()
	for _, l := range landings {
		if len(landings) > 1 {
			text += ", in " + l.Root.String()
		}
		switch {
		case l.Landing.PullRequest() != "":
			text += ", pull request " + l.Landing.PullRequest()
		case l.Landing.Compare() != "":
			text += ", compare " + l.Landing.Compare()
		}
	}
	return text
}

func (w WorkLog) reviewerEntries(ctx context.Context) ([]LogEntry, error) {
	board, err := w.Tasks.Board(ctx)
	if err != nil {
		return nil, err
	}
	var entries []LogEntry
	for _, t := range board.Tasks {
		if t.Commit == "" {
			continue
		}
		receipts, err := w.Tasks.Receipts(ctx, t.ID)
		if err != nil {
			return nil, err
		}
		for _, r := range receipts {
			if r.Gate != "review" || r.Review == nil {
				continue
			}
			text := fmt.Sprintf("%s on commit %s. Reasoning: %s", r.Review.Verdict, shortHash(r.Commit), r.Review.Reasoning)
			for _, f := range r.Review.Findings {
				text += fmt.Sprintf(" Finding [%s] %s:%d %s", f.Severity, f.Path, f.Line, f.Text)
			}
			entries = append(entries, LogEntry{At: r.EndedAt, Kind: "review", Subject: t.Title, Text: strings.TrimSpace(text)})
		}
	}
	return entries, nil
}

func (w WorkLog) hostEntries(ctx context.Context) ([]LogEntry, error) {
	list, err := w.Goals.List(ctx)
	if err != nil {
		return nil, err
	}
	var entries []LogEntry
	for _, g := range list.Goals {
		history, err := w.Histories.GoalHistory(ctx, domain.GoalID(g.ID), 0, goalHistoryLimit)
		if err != nil {
			return nil, err
		}
		subject := domain.FirstLine(g.Brief)
		for _, e := range history {
			entry := func(text string, at domain.Event) {
				entries = append(entries, LogEntry{At: at.OccurredAt(), Kind: "goal", Subject: subject, Text: text})
			}
			switch ev := e.Event.(type) {
			case domain.GoalSubmitted:
				entry("the owner gave this goal", ev)
			case domain.GoalPlanProposed:
				entry(fmt.Sprintf("proposed a plan of %d tasks. %s", len(ev.Plan.Items), ev.Plan.Rationale), ev)
			case domain.GoalApproved:
				entry(approvedText(ev), ev)
			case domain.GoalAutoApprovalHeld:
				entry("the plan qualified for auto-approval and starts when its hold ends, unless the owner stops it", ev)
			case domain.GoalAutoApprovalStopped:
				entry("the automatic approval was stopped, the plan waits for the owner", ev)
			case domain.GoalReady:
				entry("every task merged, ready to push", ev)
			case domain.GoalShipped:
				entry(landed(ev.Landings), ev)
			case domain.GoalPublished:
				entry("the research was published to Records, nothing was pushed", ev)
			case domain.GoalCancelled:
				entry("the goal was cancelled", ev)
			}
		}
	}
	return entries, nil
}

func approvedText(ev domain.GoalApproved) string {
	if ev.By == domain.ApprovedByEngine {
		return fmt.Sprintf("%s, %d tasks started", ev.Note, len(ev.TaskIDs))
	}
	return fmt.Sprintf("the owner approved the plan, %d tasks started", len(ev.TaskIDs))
}
