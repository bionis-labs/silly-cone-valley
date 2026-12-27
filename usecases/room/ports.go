package room

import (
	"context"
	"errors"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

type Filter struct {
	Task   domain.TaskID
	Goal   domain.GoalID
	States []domain.RoomState

	Conversed bool
}

type Snapshot struct {
	AsOf  uint64
	Rooms []domain.Room
}

type Repository interface {
	OpenRoom(ctx context.Context, r domain.Room, events ...domain.Event) (existing domain.Room, opened bool, err error)
	UpdateRoom(ctx context.Context, id domain.RoomID, change func(domain.Room) (domain.Room, []domain.Event, error)) (domain.Room, error)
	GetRoom(ctx context.Context, id domain.RoomID) (domain.Room, error)
	Rooms(ctx context.Context, filter Filter) (Snapshot, error)
	RoomHistory(ctx context.Context, id domain.RoomID, after uint64, limit int) ([]feed.Entry, error)
}

type Board interface {
	GetTask(ctx context.Context, id domain.TaskID) (domain.Task, error)
	GetGoal(ctx context.Context, id domain.GoalID) (domain.Goal, error)
	GetProject(ctx context.Context, id domain.ProjectID) (domain.Project, error)
	task.HistoryReader
}

var ErrOtherFolderTaken = errors.New("room: the checkout already has a folder named other")

type Files interface {
	Look(ctx context.Context, repository domain.Repository, name string, commit domain.GitHash) (dir string, err error)
	Unlook(ctx context.Context, repository domain.Repository, dir string) error
	LineCount(ctx context.Context, root string, commit domain.GitHash, path string) (int, error)
	CopyFromGoal(ctx context.Context, root string, commit domain.GitHash, paths []string, dir string) (copied []string, err error)
}

type Stream interface {
	Stream(ctx context.Context, after uint64, send func(feed.Entry) error) error
}

type Environment interface {
	Now() time.Time
	After(d time.Duration) <-chan time.Time
	NewID() string
}

type Asks interface {
	Holds(ctx context.Context) (domain.AskHolds, error)
	WaitedIn(ctx context.Context, run domain.RunID) (bool, error)
}

type Roster interface {
	Snapshot(ctx context.Context) (roster.Snapshot, error)
}

type Tool string

const (
	ToolSay      Tool = "room_say"
	ToolModerate Tool = "room_moderate"
)

type SayInput struct {
	Stance string
	Text   string
	Refs   []string
}

type ModerateInput struct {
	Action    string
	Text      string
	Decision  string
	Rationale string
}

type Ack struct {
	Turn int
	Note string
}

type Agent interface {
	Say(ctx context.Context, id domain.RunID, in SayInput) (Ack, error)
	Moderate(ctx context.Context, id domain.RunID, in ModerateInput) (Ack, error)
}

type StartTurn struct {
	RunID   domain.RunID
	Persona domain.Persona
	Tier    domain.RoomTier
	Folder  string
	Dir     string
	Prompt  string
	Tool    Tool
	Agent   Agent
}

type Runs interface {
	CanStart(ctx context.Context, persona domain.PersonaID) error
	Start(ctx context.Context, req StartTurn) error
	Reopen(ctx context.Context, id domain.RunID, tool Tool, agent Agent, files bool) (run.TaskRun, error)
	Stop(ctx context.Context, id domain.RunID) error
	Close(id domain.RunID)
	Paused() bool
}

type Toolbox interface {
	OpenRoomTurn(ctx context.Context, id domain.RunID, tool Tool, agent Agent, files bool) (run.GatewayAccess, error)
	Close(id domain.RunID)
}
