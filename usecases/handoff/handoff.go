package handoff

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
	"github.com/bionis-labs/silly-cone-valley/usecases/lifecycle"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
)

const (
	PromptMarker = "[scv-handoff]"

	maxBriefRunes = 600
	maxTitleRunes = 120
	maxTasks      = 20
	maxFiles      = 8
)

type Team interface {
	Snapshot(ctx context.Context) (roster.Snapshot, error)
}

type Goals interface {
	Detail(ctx context.Context, id string) (goal.Detail, error)
}

type Tell func(ctx context.Context, persona domain.PersonaID, text string) error

type Service struct {
	team  Team
	goals Goals
	tell  Tell
	log   *slog.Logger
	group lifecycle.Group
}

func New(team Team, goals Goals, tell Tell) *Service {
	return &Service{team: team, goals: goals, tell: tell, log: slog.Default()}
}

func (s *Service) WithLogger(log *slog.Logger) *Service {
	s.log = log
	return s
}

func (s *Service) Finished(ctx context.Context, id domain.GoalID) {
	ctx = context.WithoutCancel(ctx)
	s.group.Go(func() {
		if err := s.announce(ctx, id); err != nil {
			s.log.WarnContext(ctx, "handoff: the host could not be asked to say what the finished goal delivered", "goal", id.String(), "error", err)
		}
	})
}

func (s *Service) Drain() { s.group.Close() }

func (s *Service) announce(ctx context.Context, id domain.GoalID) error {
	team, err := s.team.Snapshot(ctx)
	if err != nil {
		return err
	}
	host, ok := domain.HostOf(team.Personas)
	if !ok {
		return nil
	}
	detail, err := s.goals.Detail(ctx, id.String())
	if err != nil {
		return err
	}
	return s.tell(ctx, host.ID(), Prompt(detail))
}

func Prompt(d goal.Detail) string {
	var b strings.Builder
	b.WriteString(PromptMarker + "\n")
	b.WriteString("A goal you planned has finished. Write the owner one short message in this conversation about it, in your own voice. The owner has not seen this note.\n\n")
	brief := domain.ClipRunes(strings.Join(strings.Fields(d.Goal.Brief), " "), maxBriefRunes)
	fmt.Fprintf(&b, "Goal: %s\n", d.Goal.Issue.MarkedBrief(brief))
	fmt.Fprintf(&b, "Outcome: %s\n", outcomeOf(d.Goal))
	writeTasks(&b, d)
	writeChanges(&b, d.Ship)
	b.WriteString("\nWhat to write:\n")
	b.WriteString("- What now exists, in plain words. Not a list of tasks.\n")
	b.WriteString("- Exactly how to try it. Read the README and the changed files if you need to, then give the command to run or the path to open. If you cannot tell how, say so instead of guessing.\n")
	if pushWaits(d.Goal) {
		b.WriteString("- The owner can try the branch first, and approving the push in the Inbox sends the branch to origin and opens one draft pull request. The decision is theirs.\n")
	}
	b.WriteString("- Offer to walk through it together.\n")
	b.WriteString("Keep it to a few short lines and start no new work.\n")
	return b.String()
}

func pushWaits(g goal.GoalView) bool { return g.State == string(domain.GoalStateReadyToShip) }

func outcomeOf(g goal.GoalView) string {
	switch {
	case pushWaits(g):
		return fmt.Sprintf("ready to push on branch %s. Nothing has left this machine yet.", g.Branch)
	case g.Published:
		return "published to Records. There is nothing to push."
	default:
		return "finished. The work changed folders in place, so there is nothing to push."
	}
}

func writeTasks(b *strings.Builder, d goal.Detail) {
	b.WriteString("Tasks:\n")
	for i, t := range d.Tasks {
		if i == maxTasks {
			fmt.Fprintf(b, "- and %d more\n", len(d.Tasks)-maxTasks)
			return
		}
		review := ""
		if t.Review != nil {
			review = ", review: " + t.Review.Verdict
		}
		fmt.Fprintf(b, "- %s (%s%s)\n", domain.ClipRunes(t.Title, maxTitleRunes), t.Kind, review)
	}
}

func writeChanges(b *strings.Builder, ship *goal.ShipCard) {
	if ship == nil || ship.Diff == nil {
		return
	}
	diff := ship.Diff
	fmt.Fprintf(b, "Changes: %d files, +%d -%d.", diff.Total, diff.Added, diff.Removed)
	paths := make([]string, 0, maxFiles)
	for _, f := range diff.Files[:min(len(diff.Files), maxFiles)] {
		paths = append(paths, domain.ClipRunes(f.Path, maxTitleRunes))
	}
	if len(paths) > 0 {
		fmt.Fprintf(b, " Among them: %s.", strings.Join(paths, ", "))
	}
	b.WriteString("\n")
}
