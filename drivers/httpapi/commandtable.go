package httpapi

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"sync"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

type commandSpec struct {
	shape string
	build func(s *Server, req commandRequest) (command, error)
}

func spec[P any](shape string, handler func(*Server) func(context.Context, P) (any, error)) commandSpec {
	return commandSpec{shape: shape, build: func(s *Server, req commandRequest) (command, error) {
		return bind(req, shape, handler(s))
	}}
}

func bound[P any](do func(*Server, context.Context, P) (any, error)) func(*Server) func(context.Context, P) (any, error) {
	return func(s *Server) func(context.Context, P) (any, error) {
		return func(ctx context.Context, p P) (any, error) { return do(s, ctx, p) }
	}
}

func moveTask(move func(*task.Service, context.Context, string) (task.TaskView, error)) func(*Server) func(context.Context, taskRef) (any, error) {
	return func(s *Server) func(context.Context, taskRef) (any, error) { return s.taskMove(move) }
}

func moveGoal(move func(*goal.Service, context.Context, string) (goal.GoalView, error)) func(*Server) func(context.Context, goalRef) (any, error) {
	return func(s *Server) func(context.Context, goalRef) (any, error) { return s.goalMove(move) }
}

var commandTables = []map[string]commandSpec{
	accountCommands, taskCommands, goalCommands, roomCommands, alwaysBlueCommands, notifyCommands, appearanceCommands, weatherCommands, updateCommands, githubCommands, settingsCommands, skillCommands, proposalCommands, askCommands, shareCommands, confirmationCommands, ownerCommands, knowledgeCommands, pairingCommands, phoneCommands, pushCommands, snoozeCommands, scheduleCommands,
}

var allCommands = sync.OnceValue(func() map[string]commandSpec {
	merged := map[string]commandSpec{}
	for _, table := range commandTables {
		for name, known := range table {
			if _, twice := merged[name]; twice {
				panic("httpapi: command " + name + " is in two command tables")
			}
			merged[name] = known
		}
	}
	return merged
})

func (s *Server) commandFor(req commandRequest) (command, error) {
	spec, known := allCommands()[req.Type]
	if !known {
		return command{}, fmt.Errorf("%w: unknown command type %q", domain.ErrInvalid, req.Type)
	}
	return spec.build(s, req)
}

var snapshotCapabilities = []string{
	"snapshot.desk", "snapshot.needs", "snapshot.runs", "snapshot.run", "snapshot.roster", "snapshot.skill", "snapshot.task_review", "snapshot.task_image", "snapshot.metrics", "snapshot.footprint", "snapshot.settings", "snapshot.board", "snapshot.folders", "snapshot.city", "snapshot.city_file", "snapshot.city_work", "snapshot.wrap", "snapshot.models", "snapshot.task",
	"snapshot.usage", "snapshot.weather", "snapshot.update", "snapshot.github", "snapshot.thread", "snapshot.chat_search", "snapshot.persona", "snapshot.memory", "snapshot.goals", "snapshot.goal", "snapshot.goal_pull_requests", "snapshot.project_issues", "snapshot.task_pull_requests", "snapshot.records", "snapshot.record", "snapshot.record_diff", "snapshot.knowledge", "snapshot.knowledge_diff", "snapshot.rooms", "snapshot.room", "snapshot.always_blue", "snapshot.notify", "snapshot.appearance", "snapshot.skills", "snapshot.skills_global", "snapshot.skills_bulk", "snapshot.note_proposals", "snapshot.asks", "snapshot.ask", "snapshot.shares", "snapshot.confirmations", "snapshot.phone_host", "snapshot.phones", "snapshot.phone_pairing", "snapshot.push", "snapshot.snoozes", "snapshot.schedules", "live.run",
}

func capabilityNames() []string {
	return slices.Concat(slices.Sorted(maps.Keys(allCommands())), snapshotCapabilities)
}
