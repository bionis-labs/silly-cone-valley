package bridges

import (
	"context"
	"errors"

	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/room"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/work"
)

type roomRuns struct {
	runs       *run.Service
	toolbox    room.Toolbox
	workspaces run.Workspaces
	models     config.Models
	live       func() domain.LiveSettings
}

func (r roomRuns) CanStart(ctx context.Context, persona domain.PersonaID) error {
	err := r.runs.CanStart(persona)
	if errors.Is(err, run.ErrPersonaBusy) && idleChatOf(ctx, r.runs, persona) != "" {
		return nil
	}
	return err
}

func (r roomRuns) modelOf(req room.StartTurn) string {
	switch req.Tier {
	case domain.RoomTierFast:
		return r.live().Models.Fast.Model
	case domain.RoomTierHost:
		return r.models.Host
	}
	return modelOfRole(r.models)(req.Persona.Role())
}

func (r roomRuns) Start(ctx context.Context, req room.StartTurn) error {
	if idle := idleChatOf(ctx, r.runs, req.Persona.ID()); idle != "" {
		if err := r.runs.Stop(ctx, idle); err != nil {
			return err
		}
	}
	dir := req.Dir
	if dir == "" {
		var err error
		if dir, err = r.workspaces.Create(ctx, req.Folder); err != nil {
			return err
		}
	}
	access, err := r.toolbox.OpenRoomTurn(ctx, req.RunID, req.Tool, req.Agent, req.Dir != "")
	if err != nil {
		return err
	}
	turn := turnRun(access, req.Dir != "")
	turn.Model, turn.ModelPinned = r.modelOf(req), req.Tier == domain.RoomTierFast || req.Tier == domain.RoomTierHost
	_, err = r.runs.StartIn(ctx, run.StartInRequest{
		RunID: req.RunID.String(), PersonaID: req.Persona.ID().String(), Workspace: dir, Detached: true, Prompt: req.Prompt, Task: turn,
	})
	return err
}

func turnRun(access run.GatewayAccess, files bool) run.TaskRun {
	if files {
		return run.TaskRun{Regular: true, MCPConfig: access.MCPConfig, Env: access.Env, Gateway: access.Tools}
	}
	return run.TaskRun{MCPConfig: access.MCPConfig, Env: access.Env, Tools: []string{}}
}

func (r roomRuns) Reopen(ctx context.Context, id domain.RunID, tool room.Tool, agent room.Agent, files bool) (run.TaskRun, error) {
	access, err := r.toolbox.OpenRoomTurn(ctx, id, tool, agent, files)
	if err != nil {
		return run.TaskRun{}, err
	}
	return turnRun(access, files), nil
}

func (r roomRuns) Stop(ctx context.Context, id domain.RunID) error {
	return r.runs.Stop(ctx, id.String())
}

func (r roomRuns) Close(id domain.RunID) { r.toolbox.Close(id) }

func (r roomRuns) Paused() bool { return r.runs.Lane().Paused || r.runs.RuntimeRefusal() != "" }

type roomDecisions struct{ rooms *room.Service }

func (d roomDecisions) Decided(ctx context.Context, id domain.TaskID) ([]work.Decision, error) {
	found, err := d.rooms.TaskDecisions(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make([]work.Decision, len(found))
	for i, f := range found {
		out[i] = work.Decision{With: f.With, Text: f.Text, Rationale: f.Rationale}
	}
	return out, nil
}
