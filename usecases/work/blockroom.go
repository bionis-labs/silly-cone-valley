package work

import (
	"context"
	"fmt"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type Disputes interface {
	BlockNamed(ctx context.Context, blocked, named domain.Task, reason string) (conversing bool, ending string, with domain.TaskID, err error)
}

func (s *Service) WithDisputes(disputes Disputes) *Service {
	s.disputes = disputes
	return s
}

func (s *Service) Block(ctx context.Context, id domain.RunID, reason, conflictsWith string) (string, error) {
	ctx = context.WithoutCancel(ctx)
	reason = domain.AgentBlockReason(reason)
	current, err := s.taskOfRun(ctx, id)
	if err != nil {
		return "", err
	}
	if _, _, err := current.Block(id, reason, s.env.Now()); err != nil {
		return "", err
	}
	note := ""
	if key := strings.TrimSpace(conflictsWith); key != "" {
		if note, err = s.disputeNote(ctx, current, key, reason); err != nil {
			return "", err
		}
	}
	return note, s.block(ctx, id, reason)
}

func (s *Service) disputeNote(ctx context.Context, blocked domain.Task, key, reason string) (string, error) {
	if !blocked.InGoal() {
		return noRoom("this task is not part of a goal, so it has no other tasks"), nil
	}
	goal, err := s.store.GetGoal(ctx, blocked.GoalID())
	if err != nil {
		return "", err
	}
	named, err := s.namedTask(ctx, goal, blocked, key)
	if err != nil {
		return "", err
	}
	if why := nobodyToArgue(blocked, named); why != "" {
		return noRoom(why), nil
	}
	if s.disputes == nil {
		return noRoom("war rooms are not available"), nil
	}
	conversing, ending, with, err := s.disputes.BlockNamed(ctx, blocked, named, reason)
	switch {
	case err != nil:
		return "", err
	case conversing:
		return fmt.Sprintf("A war room opened between you and %s. Your task waits for its decision and starts again when they settle it.", whoIs(goal, with)), nil
	case ending != "":
		return "A war room opened and went to the owner at once: " + ending, nil
	}
	return noRoom("the engine found nobody to hold it"), nil
}

func whoIs(goal domain.Goal, with domain.TaskID) string {
	for _, p := range goal.PlannedTasks() {
		if p.ID == with {
			return fmt.Sprintf("the persona who works on task %q", p.Key)
		}
	}
	return "the other persona"
}

func (s *Service) namedTask(ctx context.Context, goal domain.Goal, blocked domain.Task, key string) (domain.Task, error) {
	planned := goal.PlannedTasks()
	parsed, err := domain.ParsePlanKey(key)
	if err == nil {
		for _, p := range planned {
			if p.Key == parsed && p.ID != blocked.ID() {
				return s.store.GetTask(ctx, p.ID)
			}
		}
	}
	var others []string
	for _, p := range planned {
		if p.ID != blocked.ID() {
			others = append(others, p.Key.String())
		}
	}
	return domain.Task{}, fmt.Errorf("%w: conflicts_with %q is not another task of this goal; the keys are: %s", domain.ErrInvalid, key, strings.Join(others, ", "))
}

func nobodyToArgue(blocked, named domain.Task) string {
	switch {
	case blocked.Kind() == domain.KindResearch:
		return "a research task has nobody to argue a block with"
	case named.Kind() == domain.KindResearch:
		return "the named task is research, and research is published, never merged"
	case named.State() == domain.TaskStateCancelled || named.State() == domain.TaskStateDeferred:
		return "the named task is " + string(named.State()) + ", so nobody is working on it"
	case named.Attempts() == 0:
		return "the named task has not started, so nobody has built the work you disagree with"
	case named.Persona() == blocked.Persona():
		return "the named task is built by the same persona as yours, so there is nobody to argue with"
	}
	return ""
}

func noRoom(why string) string {
	return "No war room opened: " + why + ". The owner has been told."
}
