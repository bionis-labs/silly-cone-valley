package httpapi

import (
	"context"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type progressItemDTO struct {
	Text  string `json:"text"`
	State string `json:"state"`
}

type progressDTO struct {
	RunID string            `json:"run_id"`
	At    string            `json:"at"`
	Items []progressItemDTO `json:"items"`
}

type progressSetData struct {
	PersonaID string            `json:"persona_id"`
	RunID     string            `json:"run_id"`
	TaskID    string            `json:"task_id"`
	Items     []progressItemDTO `json:"items"`
}

func progressItemDTOs(items []domain.ProgressItem) []progressItemDTO {
	out := make([]progressItemDTO, len(items))
	for i, item := range items {
		out[i] = progressItemDTO{Text: item.Text, State: string(item.State)}
	}
	return out
}

func progressDTOOf(p domain.Progress) *progressDTO {
	if !p.Kept() {
		return nil
	}
	return &progressDTO{RunID: p.Run.String(), At: p.At.UTC().Format(time.RFC3339Nano), Items: progressItemDTOs(p.Items)}
}

func progressEventData(e domain.Event) (any, bool) {
	set, ok := e.(domain.ProgressSet)
	if !ok {
		return nil, false
	}
	return progressSetData{PersonaID: set.PersonaID.String(), RunID: set.RunID.String(), TaskID: set.TaskID.String(), Items: progressItemDTOs(set.Items)}, true
}

func (s *Server) personaLists(ctx context.Context) map[domain.PersonaID]domain.Progress {
	lists, err := s.opts.Progress.OfPersonas(ctx)
	if err != nil {
		s.opts.Logger.WarnContext(ctx, "checklists not read", "error", err)
	}
	return lists
}

func (s *Server) taskList(ctx context.Context, id string) domain.Progress {
	list, err := s.opts.Progress.OfTask(ctx, id)
	if err != nil {
		s.opts.Logger.WarnContext(ctx, "checklist not read", "task", id, "error", err)
	}
	return list
}

func (s *Server) taskLists(ctx context.Context) map[domain.TaskID]domain.Progress {
	lists, err := s.opts.Progress.OfTasks(ctx)
	if err != nil {
		s.opts.Logger.WarnContext(ctx, "checklists not read", "error", err)
	}
	return lists
}
