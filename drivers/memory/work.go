package memory

import (
	"context"
	"maps"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

type goalMark struct {
	state domain.GoalState
	at    time.Time
}

type workState struct {
	projects     map[domain.ProjectID]domain.Project
	projectOrder []domain.ProjectID
	tasks        map[domain.TaskID]domain.Task
	taskOrder    []domain.TaskID
	goals        map[domain.GoalID]domain.Goal
	goalOrder    []domain.GoalID
	receipts     map[domain.TaskID][]domain.Receipt
	stateSince   map[domain.TaskID]time.Time
	goalSince    map[domain.GoalID]goalMark
}

func newWorkState() workState {
	return workState{
		projects: map[domain.ProjectID]domain.Project{},
		tasks:    map[domain.TaskID]domain.Task{},
		goals:    map[domain.GoalID]domain.Goal{},
		receipts: map[domain.TaskID][]domain.Receipt{},

		stateSince: map[domain.TaskID]time.Time{},
		goalSince:  map[domain.GoalID]goalMark{},
	}
}

func (s *Store) SaveProject(_ context.Context, p domain.Project, events ...domain.Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if existing, exists := s.work.projects[p.ID()]; !exists {
		s.work.projectOrder = append(s.work.projectOrder, p.ID())
	} else {
		p = p.WithRootsOf(existing)
	}
	s.work.projects[p.ID()] = p
	s.record(events)
	return nil
}

func (s *Store) GetProject(_ context.Context, id domain.ProjectID) (domain.Project, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.work.projects[id]
	if !ok {
		return domain.Project{}, domain.NotFound("project", id)
	}
	return p, nil
}

func (s *Store) UpdateProject(ctx context.Context, id domain.ProjectID, change func(domain.Project) (domain.Project, []domain.Event, error)) (domain.Project, error) {
	return s.UpdateProjectWithWork(ctx, id, func(p domain.Project, _ task.ProjectWork) (domain.Project, []domain.Event, error) { return change(p) })
}

func (s *Store) UpdateProjectWithWork(_ context.Context, id domain.ProjectID, change func(domain.Project, task.ProjectWork) (domain.Project, []domain.Event, error)) (domain.Project, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	current, ok := s.work.projects[id]
	if !ok {
		return domain.Project{}, domain.NotFound("project", id)
	}
	var work task.ProjectWork
	for _, taskID := range s.work.taskOrder {
		if t := s.work.tasks[taskID]; t.ProjectID() == id {
			work.Tasks = append(work.Tasks, t)
		}
	}
	for _, goalID := range s.work.goalOrder {
		if g := s.work.goals[goalID]; g.ProjectID() == id {
			work.Goals = append(work.Goals, g)
		}
	}
	next, events, err := change(current, work)
	if err != nil {
		return current, err
	}
	s.work.projects[id] = next
	s.record(events)
	return next, nil
}

func (s *Store) SaveTask(_ context.Context, t domain.Task, events ...domain.Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.work.projects[t.ProjectID()]; !ok {
		return domain.NotFound("project", t.ProjectID())
	}
	if _, ok := s.work.goals[t.GoalID()]; t.InGoal() && !ok {
		return domain.NotFound("goal", t.GoalID())
	}
	if _, exists := s.work.tasks[t.ID()]; !exists {
		s.work.taskOrder = append(s.work.taskOrder, t.ID())
	}
	s.work.tasks[t.ID()] = t
	s.record(events)
	return nil
}

func (s *Store) GetTask(_ context.Context, id domain.TaskID) (domain.Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.work.tasks[id]
	if !ok {
		return domain.Task{}, domain.NotFound("task", id)
	}
	return t, nil
}

func (s *Store) UpdateTask(_ context.Context, id domain.TaskID, change func(domain.Task) (domain.Task, []domain.Event, error)) (domain.Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	current, ok := s.work.tasks[id]
	if !ok {
		return domain.Task{}, domain.NotFound("task", id)
	}
	next, events, err := change(current)
	if err != nil {
		return current, err
	}
	s.work.tasks[id] = next
	s.record(events)
	return next, nil
}

func (s *Store) SaveGoal(_ context.Context, g domain.Goal, events ...domain.Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.work.projects[g.ProjectID()]; !ok {
		return domain.NotFound("project", g.ProjectID())
	}
	if _, exists := s.work.goals[g.ID()]; !exists {
		s.work.goalOrder = append(s.work.goalOrder, g.ID())
	}
	s.work.goals[g.ID()] = g
	s.record(events)
	return nil
}

func (s *Store) GetGoal(_ context.Context, id domain.GoalID) (domain.Goal, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	g, ok := s.work.goals[id]
	if !ok {
		return domain.Goal{}, domain.NotFound("goal", id)
	}
	return g, nil
}

func (s *Store) UpdateGoal(_ context.Context, id domain.GoalID, change func(domain.Goal) (domain.Goal, []domain.Event, error)) (domain.Goal, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	current, ok := s.work.goals[id]
	if !ok {
		return domain.Goal{}, domain.NotFound("goal", id)
	}
	next, events, err := change(current)
	if err != nil {
		return current, err
	}
	s.work.goals[id] = next
	s.record(events)
	return next, nil
}

func (s *Store) GoalHistory(_ context.Context, id domain.GoalID, after uint64, limit int) ([]feed.Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []feed.Entry
	for i := after; i < uint64(len(s.events)) && len(out) < limit; i++ {
		if owner, ok := domain.GoalOf(s.events[i]); ok && owner == id {
			out = append(out, feed.Entry{Seq: i + 1, Event: s.events[i]})
		}
	}
	return out, nil
}

func (s *Store) Board(context.Context) (task.Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	snap := task.Snapshot{AsOf: uint64(len(s.events)), StateSince: maps.Clone(s.work.stateSince), GoalSince: map[domain.GoalID]time.Time{}}
	for id, mark := range s.work.goalSince {
		snap.GoalSince[id] = mark.at
	}
	for _, id := range s.work.projectOrder {
		snap.Projects = append(snap.Projects, s.work.projects[id])
	}
	for _, id := range s.work.taskOrder {
		snap.Tasks = append(snap.Tasks, s.work.tasks[id])
	}
	for _, id := range s.work.goalOrder {
		snap.Goals = append(snap.Goals, s.work.goals[id])
	}
	return snap, nil
}

func (s *Store) TaskHistory(_ context.Context, id domain.TaskID, after uint64, limit int) ([]feed.Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []feed.Entry
	for i := after; i < uint64(len(s.events)) && len(out) < limit; i++ {
		if owner, ok := domain.TaskOf(s.events[i]); ok && owner == id {
			out = append(out, feed.Entry{Seq: i + 1, Event: s.events[i]})
		}
	}
	return out, nil
}

func (s *Store) SaveReceipt(_ context.Context, r domain.Receipt, events ...domain.Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.work.tasks[r.Task()]; !ok {
		return domain.NotFound("task", r.Task())
	}
	for _, known := range s.work.receipts[r.Task()] {
		if known.ID() == r.ID() {
			return nil
		}
	}
	s.work.receipts[r.Task()] = append(s.work.receipts[r.Task()], r)
	s.record(events)
	return nil
}

func (s *Store) Receipts(_ context.Context, id domain.TaskID) ([]domain.Receipt, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]domain.Receipt(nil), s.work.receipts[id]...), nil
}
