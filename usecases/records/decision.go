package records

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	decisionTitlePrefix = "Plan approved: "
	maxDecisionTitle    = 160
	noneText            = "none"
)

type DecisionItem struct {
	Key       string
	Title     string
	Size      string
	Kind      string
	Role      string
	Task      string
	DependsOn []string
}

type DecisionInput struct {
	Goal       string
	Project    string
	Brief      string
	Issue      domain.IssueRef
	Rationale  string
	Host       string
	Items      []DecisionItem
	ApprovedAt time.Time
	FromLog    bool
	Automatic  string
	Zone       *time.Location
}

type DecisionSource interface {
	Approved(ctx context.Context) ([]DecisionInput, error)
}

func RenderDecision(in DecisionInput) string {
	var b strings.Builder
	when := domain.LocalStamp(in.ApprovedAt, in.Zone)
	approved := "The owner approved this plan on " + when + "."
	if in.Automatic != "" {
		approved = domain.FlatLine(in.Automatic) + ". The engine approved this plan on " + when + ", once its hold had ended with nobody stopping it."
	}
	if in.FromLog {
		fmt.Fprintf(&b, "%s This decision was written at start from the goal's history; %s is the host now.\n\n", approved, in.Host)
	} else {
		fmt.Fprintf(&b, "%s %s proposed it.\n\n", approved, in.Host)
	}
	b.WriteString("## Goal\n\n" + quoted(in.Issue.MarkedBrief(in.Brief)) + "\n\n")
	b.WriteString("## Why this plan\n\n" + quoted(in.Rationale) + "\n\n")
	b.WriteString("## Tasks\n")
	for _, item := range in.Items {
		waits := noneText
		if len(item.DependsOn) > 0 {
			waits = strings.Join(item.DependsOn, ", ")
		}
		task := noneText
		if item.Task != "" {
			task = item.Task
		}
		kind := ""
		if item.Kind != "" && item.Kind != string(domain.KindCode) {
			kind = ", kind " + item.Kind
		}
		fmt.Fprintf(&b, "\n- %s: %s. Size %s%s, role %s, task %s, waits for %s.", item.Key, item.Title, item.Size, kind, item.Role, task, waits)
	}
	return b.String()
}

func quoted(text string) string {
	lines := strings.Split(strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(text), "\r\n", "\n"), "\r", "\n"), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimSpace("> " + line)
	}
	return strings.Join(lines, "\n")
}

func decisionName(in DecisionInput) string {
	if !in.Issue.IsZero() {
		return in.Issue.Subject(in.Brief)
	}
	line, _, _ := strings.Cut(strings.TrimSpace(in.Brief), "\n")
	return domain.FlatLine(line)
}

func (s *Service) WriteDecision(ctx context.Context, in DecisionInput) (view View, written bool, err error) {
	s.deciding.Lock()
	defer s.deciding.Unlock()
	if s.decided(in) {
		return View{}, false, nil
	}
	name := decisionName(in)
	zone := s.env.Now().Location()
	in.Zone = zone
	decidedBy := domain.RecordAuthorOwner
	if in.Automatic != "" {
		decidedBy = domain.RecordAuthorEngine
	}
	view, err = s.Write(ctx, Draft{
		Type: string(domain.RecordDecision), Author: in.Host, DecidedBy: decidedBy.String(),
		Title: decisionTitlePrefix + domain.ClipRunes(name, maxDecisionTitle), Name: name, Body: RenderDecision(in),
		Item: in.Goal, Project: in.Project, At: in.ApprovedAt.In(zone), Since: in.ApprovedAt,
	})
	return view, err == nil, err
}

func (s *Service) decided(in DecisionInput) bool {
	_, found := s.decisionOf(in.Goal, in.ApprovedAt)
	return found
}

func (s *Service) CatchUpDecisions(ctx context.Context, source DecisionSource) (int, error) {
	select {
	case <-s.ready:
	case <-ctx.Done():
		return 0, ctx.Err()
	}
	inputs, err := source.Approved(ctx)
	if err != nil {
		return 0, err
	}
	inputs = slices.DeleteFunc(slices.Clone(inputs), s.decided)
	if len(inputs) == 0 {
		s.setDecisionsProblem("")
		return 0, nil
	}
	decided, err := s.history.DecidedItems(ctx)
	if err != nil {
		if ctx.Err() == nil {
			s.setDecisionsProblem(ProblemDecisions)
		}
		return 0, fmt.Errorf("records: the goals that already had a decision cannot be read, so none is written: %w", err)
	}
	s.setDecisionsProblem("")
	var errs []error
	written := 0
	for _, in := range inputs {
		if slices.Contains(decided, in.Goal) {
			continue
		}
		in.FromLog = true
		_, wrote, err := s.WriteDecision(ctx, in)
		if wrote {
			written++
		}
		errs = append(errs, err)
	}
	return written, errors.Join(errs...)
}

func (s *Service) setDecisionsProblem(problem string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.decisionsProblem = problem
}

func (s *Service) StartDecisionCatchUp(source DecisionSource, done func(written int, err error)) {
	s.gate.Lock()
	closed := s.closed
	if !closed {
		s.wg.Go(func() {
			written, err := s.CatchUpDecisions(s.ctx, source)
			done(written, err)
		})
	}
	s.gate.Unlock()
	if closed {
		done(0, context.Canceled)
	}
}
