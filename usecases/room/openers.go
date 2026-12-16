package room

import (
	"context"
	"errors"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func (s *Service) BlockNamed(ctx context.Context, blocked, named domain.Task, reason string) (conversing bool, ending string, with domain.TaskID, err error) {
	if !arguable(blocked, named) {
		return false, "", "", nil
	}
	trigger := domain.RoomTrigger{
		Kind: domain.RoomTriggerWorkBlock, TaskID: blocked.ID(), OtherTaskID: named.ID(),
		GoalID: blocked.GoalID(), ProjectID: blocked.ProjectID(), Attempt: blocked.Attempts(),
	}
	opened, err := s.openBetween(ctx, autoOpening{
		task: blocked, trigger: trigger,
		topic:   "Block on " + blocked.Contract().Title().String() + ", against " + named.Contract().Title().String(),
		facts:   blockFacts(blocked, named, reason),
		parties: sidesOf(blocked, named),
	})
	return opened.Conversed(), opened.Ending(), opened.Trigger().OtherTaskID, err
}

func (s *Service) MergeConflict(ctx context.Context, task, other domain.Task, root domain.RootID, tip domain.GitHash, conflicts []string, report string) error {
	if !arguable(task, other) || len(conflicts) == 0 {
		return nil
	}
	trigger := domain.RoomTrigger{
		Kind: domain.RoomTriggerMergeConflict, TaskID: task.ID(), OtherTaskID: other.ID(),
		GoalID: task.GoalID(), ProjectID: task.ProjectID(), Attempt: task.Attempts(),
	}
	_, err := s.openBetween(ctx, autoOpening{
		task: task, trigger: trigger,
		topic:   "Merge conflict on " + task.Contract().Title().String() + ", against " + other.Contract().Title().String(),
		facts:   conflictFacts(task, other, root, tip, conflicts, report),
		parties: sidesOf(task, other),
	})
	return err
}

func (s *Service) openBetween(ctx context.Context, in autoOpening) (domain.Room, error) {
	opened, err := s.openAuto(ctx, in)
	if errors.Is(err, errNobodyToArgue) {
		s.settings.Logger.Warn("room: no war room opened between two tasks", "kind", string(in.trigger.Kind), "task", in.task.ID().String(), "reason", err)
		return domain.Room{}, nil
	}
	return opened, err
}

func arguable(a, b domain.Task) bool {
	return a.InGoal() && b.InGoal() && a.GoalID() == b.GoalID() && a.ID() != b.ID() &&
		a.Kind() != domain.KindResearch && b.Kind() != domain.KindResearch
}

func sidesOf(a, b domain.Task) func(crowd) ([2]domain.PersonaID, bool) {
	return func(people crowd) ([2]domain.PersonaID, bool) {
		_, first := people.byID[a.Persona()]
		_, second := people.byID[b.Persona()]
		if !first || !second || a.Persona() == b.Persona() {
			return [2]domain.PersonaID{}, false
		}
		return [2]domain.PersonaID{a.Persona(), b.Persona()}, true
	}
}
