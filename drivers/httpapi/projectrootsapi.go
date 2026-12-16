package httpapi

import (
	"context"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

type rootDTO struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Path   string `json:"path"`
	Branch string `json:"branch"`
}

func toRootDTOs(views []task.RootView) []rootDTO {
	out := []rootDTO{}
	for _, r := range views {
		out = append(out, rootDTO{ID: r.ID, Kind: r.Kind, Path: r.Path, Branch: r.Branch})
	}
	return out
}

type projectRootAddedData struct {
	ProjectID  string `json:"project_id"`
	Root       string `json:"root"`
	Kind       string `json:"kind"`
	Repository string `json:"repository"`
	Branch     string `json:"branch"`
}

type projectRootChangedData struct {
	ProjectID string `json:"project_id"`
	Root      string `json:"root"`
	Branch    string `json:"branch"`
}

type projectRootRemovedData struct {
	ProjectID string `json:"project_id"`
	Root      string `json:"root"`
}

func rootEventData(e domain.Event) (any, bool) {
	switch e := e.(type) {
	case domain.ProjectRootAdded:
		return projectRootAddedData{e.ProjectID.String(), e.Root.String(), string(e.Kind), e.Repository, e.Branch}, true
	case domain.ProjectRootChanged:
		return projectRootChangedData{e.ProjectID.String(), e.Root.String(), e.Branch}, true
	case domain.ProjectRootRemoved:
		return projectRootRemovedData{e.ProjectID.String(), e.Root.String()}, true
	}
	return nil, false
}

type addRootPayload struct {
	ProjectID  string `json:"project_id"`
	Root       string `json:"root,omitempty"`
	Kind       string `json:"kind,omitempty"`
	Repository string `json:"repository"`
	Branch     string `json:"branch"`
}

type rootPayload struct {
	ProjectID string `json:"project_id"`
	Root      string `json:"root"`
}

type setRootPayload struct {
	ProjectID string `json:"project_id"`
	Root      string `json:"root"`
	Branch    string `json:"branch"`
}

func (p addRootPayload) input() task.AddRootInput {
	return task.AddRootInput{ProjectID: p.ProjectID, Root: p.Root, Kind: p.Kind, Repository: p.Repository, Branch: p.Branch}
}

func (s *Server) addRoot(ctx context.Context, p addRootPayload) (any, error) {
	view, err := s.opts.Task.AddRoot(ctx, p.input())
	if err != nil {
		return nil, err
	}
	return toProjectDTO(view), nil
}

func (s *Server) removeRoot(ctx context.Context, p rootPayload) (any, error) {
	view, err := s.opts.Task.RemoveRoot(ctx, task.RootInput{ProjectID: p.ProjectID, Root: p.Root})
	if err != nil {
		return nil, err
	}
	return toProjectDTO(view), nil
}

func (s *Server) setRoot(ctx context.Context, p setRootPayload) (any, error) {
	view, err := s.opts.Task.SetRoot(ctx, task.SetRootInput{ProjectID: p.ProjectID, Root: p.Root, Branch: p.Branch})
	if err != nil {
		return nil, err
	}
	return toProjectDTO(view), nil
}
