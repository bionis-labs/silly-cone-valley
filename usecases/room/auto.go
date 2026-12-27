package room

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

const (
	MaxConversingRoomsPerGoal = 3
	topicRunes                = 200
)

type autoOpening struct {
	task    domain.Task
	trigger domain.RoomTrigger
	topic   string
	facts   string
	parties func(crowd) ([2]domain.PersonaID, bool)
}

func (s *Service) ReviewSettled(ctx context.Context, t domain.Task, receipts []domain.Receipt) error {
	if !t.InGoal() {
		return nil
	}
	shared := domain.ReviewPingPong(receipts)
	if len(shared) == 0 || !domain.NewestReviewIs(receipts, t.Submitted()) {
		return nil
	}
	trigger := domain.RoomTrigger{Kind: domain.RoomTriggerReviewPingPong, TaskID: t.ID(), GoalID: t.GoalID(), ProjectID: t.ProjectID(), Attempt: t.Attempts()}
	_, err := s.openAuto(ctx, autoOpening{
		task: t, trigger: trigger,
		topic:   "Review ping-pong on " + t.Contract().Title().String() + ": " + strings.Join(shared, ", "),
		facts:   pingPongFacts(t, receipts, shared),
		parties: func(people crowd) ([2]domain.PersonaID, bool) { return partiesOf(people, t, newestReviewer(receipts)) },
	})
	if errors.Is(err, errNobodyToArgue) {
		s.settings.Logger.Warn("room: no war room opened for a review ping-pong", "task", t.ID().String(), "reason", err)
		return nil
	}
	return err
}

var errNobodyToArgue = errors.New("room: a party is not on the roster, or nobody can moderate")

func (s *Service) openAuto(ctx context.Context, in autoOpening) (domain.Room, error) {
	id, _ := in.trigger.DerivedID()
	unlock := s.lockGoal(in.trigger.GoalID)
	defer unlock()
	if existing, err := s.repo.GetRoom(ctx, id); err == nil {
		return existing, nil
	} else if !errors.Is(err, domain.ErrNotFound) {
		return domain.Room{}, err
	}
	opening, err := s.openingOf(ctx, id, in)
	if err != nil {
		return domain.Room{}, err
	}
	if ended, err := s.endOf(ctx, in.trigger); err != nil || ended != "" {
		return domain.Room{}, err
	}
	limit, err := s.limitOn(ctx, in)
	if err != nil {
		return domain.Room{}, err
	}
	if limit != "" && in.trigger.Kind == domain.RoomTriggerMergeConflict {
		s.settings.Logger.Info("room: no war room for a merge conflict, the task goes back to its builder", "task", in.task.ID().String(), "reason", limit)
		return domain.Room{}, nil
	}
	opened, events, err := open(opening, limit, s.env.Now())
	if err != nil {
		return domain.Room{}, err
	}
	created, fresh, err := s.repo.OpenRoom(ctx, opened, events...)
	if err != nil {
		return domain.Room{}, err
	}
	if fresh {
		if err := s.reconcileRoom(ctx, created); err != nil {
			s.settings.Logger.Warn("room: a new war room could not be checked against its task", "room", created.ID().String(), "error", err)
		}
		s.changed()
		if created.State().Live() {
			s.start(created.ID())
		}
	}
	return created, nil
}

func (s *Service) openingOf(ctx context.Context, id domain.RoomID, in autoOpening) (domain.RoomOpening, error) {
	people, err := s.people(ctx)
	if err != nil {
		return domain.RoomOpening{}, err
	}
	parties, ok := in.parties(people)
	if !ok || people.host == "" || slices.Contains(parties[:], people.host) {
		return domain.RoomOpening{}, errNobodyToArgue
	}
	topic, err := domain.ParseRoomTopic(printable(in.topic, topicRunes))
	if err != nil {
		return domain.RoomOpening{}, err
	}
	facts, err := domain.ParseRoomFacts(clipQuoted(in.facts, factsQuotedLimit))
	if err != nil {
		return domain.RoomOpening{}, err
	}
	return domain.RoomOpening{ID: id, Trigger: in.trigger, Parties: parties, Moderator: people.host, Topic: topic, Facts: facts}, nil
}

func open(opening domain.RoomOpening, limit string, at time.Time) (domain.Room, []domain.Event, error) {
	if limit == "" {
		return domain.OpenRoom(opening, at)
	}
	return domain.OpenRoomEscalated(opening, limit, at)
}

func (s *Service) limitOn(ctx context.Context, in autoOpening) (string, error) {
	same, err := s.repo.Rooms(ctx, Filter{Task: in.task.ID()})
	if err != nil {
		return "", err
	}
	if slices.ContainsFunc(same.Rooms, func(r domain.Room) bool { return r.Trigger().Kind == in.trigger.Kind }) {
		return "A war room already met about this task for the same reason, and it came back. It is yours to decide.", nil
	}
	used, err := s.usedItsAttempts(ctx, in)
	if err != nil {
		return "", err
	}
	if used {
		return fmt.Sprintf("The task has used its %d attempts, so an agreement could not start it again. It is yours to decide.", s.maxAttempts), nil
	}
	conversing, err := s.repo.Rooms(ctx, Filter{Goal: in.trigger.GoalID, Conversed: true})
	if err != nil {
		return "", err
	}
	if len(conversing.Rooms) >= MaxConversingRoomsPerGoal {
		return fmt.Sprintf("This goal already had %d war rooms. It is yours to decide.", MaxConversingRoomsPerGoal), nil
	}
	return "", nil
}

func (s *Service) usedItsAttempts(ctx context.Context, in autoOpening) (bool, error) {
	if s.maxAttempts == 0 || in.task.Attempts() < s.maxAttempts || in.trigger.Kind == domain.RoomTriggerMergeConflict {
		return false, nil
	}
	spent, err := task.SpentAttempts(ctx, s.board, in.task)
	return spent >= s.maxAttempts, err
}

func newestReviewer(receipts []domain.Receipt) domain.PersonaID {
	reviews := domain.MainReviews(receipts)
	return reviews[len(reviews)-1].Review().Reviewer()
}

func partiesOf(people crowd, t domain.Task, wrote domain.PersonaID) ([2]domain.PersonaID, bool) {
	author, found := people.byID[t.Persona()]
	if !found {
		return [2]domain.PersonaID{}, false
	}
	var second domain.PersonaID
	for _, p := range people.list {
		if p.Role() == domain.RoleReviewer && p.ID() != author.ID() && (second == "" || p.ID() == wrote) {
			second = p.ID()
		}
	}
	return [2]domain.PersonaID{author.ID(), second}, second != ""
}

func (s *Service) lockGoal(goal domain.GoalID) (unlock func()) {
	s.mu.Lock()
	lock, found := s.goalLocks[goal]
	if !found {
		lock = &sync.Mutex{}
		s.goalLocks[goal] = lock
	}
	s.mu.Unlock()
	lock.Lock()
	return lock.Unlock
}
