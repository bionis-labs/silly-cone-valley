package memory

import (
	"context"
	"maps"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type progressState struct {
	tasks    map[domain.TaskID]domain.Progress
	personas map[domain.PersonaID]domain.Progress
}

func newProgressState() progressState {
	return progressState{tasks: map[domain.TaskID]domain.Progress{}, personas: map[domain.PersonaID]domain.Progress{}}
}

func (s *Store) SetProgress(_ context.Context, set domain.ProgressSet) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.record([]domain.Event{set})
	return nil
}

func (s *Store) keepProgress(mark domain.ProgressMark) {
	if mark.Task != "" {
		if _, known := s.work.tasks[mark.Task]; known {
			s.progress.tasks[mark.Task] = mark.List
		}
		return
	}
	if _, known := s.personas[mark.Persona]; !known {
		return
	}
	if !mark.List.Kept() {
		delete(s.progress.personas, mark.Persona)
		return
	}
	s.progress.personas[mark.Persona] = mark.List
}

func (s *Store) PersonaProgress(context.Context) (map[domain.PersonaID]domain.Progress, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return maps.Clone(s.progress.personas), nil
}

func (s *Store) TasksProgress(context.Context) (map[domain.TaskID]domain.Progress, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return maps.Clone(s.progress.tasks), nil
}

func (s *Store) TaskProgress(_ context.Context, id domain.TaskID) (domain.Progress, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.progress.tasks[id], nil
}
