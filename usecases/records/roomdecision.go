package records

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const roomTitlePrefix = "War room: "

type RoomAnswer struct {
	Name   string
	Stance string
	Text   string
}

type RoomDecisionInput struct {
	Room      string
	Task      string
	Goal      string
	Project   string
	Topic     string
	Opened    string
	Host      string
	HostName  string
	Parties   []string
	Decision  string
	Rationale string
	DecidedBy string
	DecidedAt time.Time
	Proposal  string
	Answers   []RoomAnswer
	Overrules bool
	Replaces  string
	Zone      *time.Location
}

func RenderRoomDecision(in RoomDecisionInput) string {
	var b strings.Builder
	when := domain.LocalStamp(in.DecidedAt, in.Zone)
	switch {
	case in.DecidedBy == domain.RecordAuthorEngine.String():
		fmt.Fprintf(&b, "The engine recorded this decision on %s. Both parties agreed.", when)
	case in.Overrules:
		fmt.Fprintf(&b, "The owner overruled the room's earlier decision on %s.", when)
		if in.Replaces != "" {
			fmt.Fprintf(&b, " This replaces [[%s]].", in.Replaces)
		}
	default:
		fmt.Fprintf(&b, "The owner decided this on %s.", when)
	}
	b.WriteString("\n\n## Topic\n\n" + quoted(in.Topic) + "\n\n")
	b.WriteString("## Why the room opened\n\n" + quoted(in.Opened) + "\n\n")
	b.WriteString("## Who took part\n\n")
	for _, party := range in.Parties {
		b.WriteString("- " + domain.FlatLine(party) + "\n")
	}
	fmt.Fprintf(&b, "\n%s moderated.\n\n", domain.FlatLine(cmp.Or(in.HostName, in.Host)))
	b.WriteString("## Decision\n\n" + quoted(in.Decision) + "\n\n")
	if strings.TrimSpace(in.Rationale) != "" {
		b.WriteString("## Why this decision\n\n" + quoted(in.Rationale) + "\n\n")
	}
	if len(in.Answers) > 0 || in.Proposal != "" {
		b.WriteString("## Answers\n")
		if in.Proposal != "" {
			b.WriteString("\nThe host proposed:\n\n" + quoted(in.Proposal) + "\n")
		}
		for _, a := range in.Answers {
			fmt.Fprintf(&b, "\n%s answered %s.\n\n%s\n", domain.FlatLine(a.Name), domain.FlatLine(a.Stance), quoted(a.Text))
		}
		b.WriteString("\n")
	}
	b.WriteString("## Links\n")
	if in.Task != "" {
		b.WriteString("\n- Task: #/tasks/" + in.Task)
	}
	if in.Goal != "" {
		b.WriteString("\n- Goal: #/goals/" + in.Goal)
	}
	b.WriteString("\n- Room: #/rooms/" + in.Room)
	return b.String()
}

func (s *Service) WriteRoomDecision(ctx context.Context, in RoomDecisionInput) (view View, written bool, err error) {
	if in.DecidedAt.IsZero() {
		return View{}, false, &domain.ValidationError{Field: "decided_at", Reason: "a room decision names when it was decided"}
	}
	s.deciding.Lock()
	defer s.deciding.Unlock()
	select {
	case <-s.ready:
	case <-ctx.Done():
		return View{}, false, ctx.Err()
	case <-s.ctx.Done():
		return View{}, false, context.Canceled
	}
	if id, found := s.decisionOf(in.Room, in.DecidedAt); found {
		return View{ID: id.String(), Type: string(domain.RecordDecision), Item: in.Room}, false, nil
	}
	known, err := s.history.DecidedAt(ctx)
	if err != nil {
		if ctx.Err() == nil {
			s.setDecisionsProblem(ProblemDecisions)
		}
		return View{}, false, fmt.Errorf("records: the decisions of rooms that already had a record cannot be read, so none is written: %w", err)
	}
	if slices.ContainsFunc(known, func(d DecidedAt) bool { return d.Item == in.Room && sameSecond(d.Since, in.DecidedAt) }) {
		return View{}, false, nil
	}
	topic := domain.FlatLine(in.Topic)
	zone := s.env.Now().Location()
	in.Zone = zone
	view, err = s.Write(ctx, Draft{
		Type: string(domain.RecordDecision), Author: in.Host, DecidedBy: in.DecidedBy,
		Title: roomTitlePrefix + domain.ClipRunes(topic, maxDecisionTitle-len(roomTitlePrefix)), Name: topic, Body: RenderRoomDecision(in),
		Item: in.Room, Project: in.Project, At: in.DecidedAt.In(zone), Since: in.DecidedAt,
	})
	return view, err == nil, err
}

// shortcut: a record's since holds whole seconds, so an overrule in the same second as the decision before it gets no record, upgrade when the header gains a finer time
func sameSecond(a, b time.Time) bool { return a.Unix() == b.Unix() }

func (s *Service) decisionOf(item string, since time.Time) (domain.RecordID, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, e := range s.files {
		if e.front.Type == domain.RecordDecision && e.front.Item == item && sameSecond(e.front.Since, since) {
			return e.claimed, true
		}
	}
	return "", false
}
