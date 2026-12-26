package run

import (
	"context"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
)

type Runtime interface {
	Start(ctx context.Context, spec SessionSpec) (Session, error)
	Sweep(ctx context.Context, dir, session string) (int, error)
	Compact(ctx context.Context, spec CompactSpec) (CompactResult, error)
}

type Session interface {
	ID() string
	Info() RuntimeInfo
	Send(ctx context.Context, text string) error
	Interrupt(ctx context.Context) (InterruptResult, error)
	Events() <-chan Event
	Stop(ctx context.Context, grace time.Duration) (ExitInfo, error)
}

type BackgroundStopper interface {
	StopBackground(ctx context.Context, id string) error
}

const PolicyWait = 30 * time.Second

type Controller interface {
	Decide(ctx context.Context, req ToolRequest) (Decision, error)
	Approve(ctx context.Context, req ToolRequest) (Approval, error)
}

type RuntimeGate interface {
	Refusal() string
	Suspect()
}

type ModelChecker interface {
	ModelAvailable(ctx context.Context, model string) (bool, error)
}

type Workspaces interface {
	Create(ctx context.Context, name string) (root string, err error)
	Locate(ctx context.Context, name string) (root string, err error)
	Resolve(ctx context.Context, root, path string) (string, error)
	Guidance(ctx context.Context, dir string) ([]domain.GuidanceFile, error)
}

type Skills interface {
	OfferSkills(ctx context.Context, persona domain.PersonaID, role domain.Role, run domain.RunID, dir string, modes ...domain.SkillOfferMode) (domain.SkillOffer, error)
	HiddenSkills(ctx context.Context, persona domain.PersonaID, role domain.Role) ([]string, error)
	RestoreSkills(ctx context.Context, refs []domain.OfferedSkill, dir string) error
	DiscardSkills(ctx context.Context, dir string) error
}

type Colours interface {
	Colours(ctx context.Context) (domain.OwnerColours, bool, error)
}

type Checklists interface {
	Checklist(ctx context.Context, run domain.RunID) (domain.Progress, error)
}

type Knowledge interface {
	OfferKnowledge(ctx context.Context, run domain.RunID, dir string, section bool) (string, error)
	ReleaseKnowledge(ctx context.Context, run domain.RunID) error
}

type Team interface {
	Counts(ctx context.Context) (map[domain.Role]int, error)
}

type Environment interface {
	Now() time.Time
	After(d time.Duration) <-chan time.Time
	NewID() string
}

type RunsSnapshot struct {
	AsOf uint64
	Runs []domain.Run
}

type RunsTouched struct {
	AsOf uint64
	Runs []domain.RunID
}

type RunsPage struct {
	Runs []domain.Run
	Next uint64
}

type Repository interface {
	SaveRun(ctx context.Context, r domain.Run, events ...domain.Event) error
	GetRun(ctx context.Context, id domain.RunID) (domain.Run, error)
	Runs(ctx context.Context) (RunsSnapshot, error)
	LiveRuns(ctx context.Context) (RunsSnapshot, error)
	RunsBefore(ctx context.Context, persona domain.PersonaID, cursor uint64, limit int) (RunsPage, error)
	RunOfApproval(ctx context.Context, id domain.ApprovalID) (domain.Run, error)
	RunsIn(ctx context.Context, workspace domain.Workspace) ([]domain.Run, error)
	RunsTouchedAfter(ctx context.Context, after uint64) (RunsTouched, error)
	RunHistory(ctx context.Context, id domain.RunID, after uint64, limit int) ([]feed.Entry, error)
	Get(ctx context.Context, id domain.PersonaID) (domain.Persona, error)
	UpdatePersona(ctx context.Context, id domain.PersonaID, change func(domain.Persona) (domain.Persona, []domain.Event, error)) (domain.Persona, error)
}

type ModelInfo struct {
	ID            string
	Name          string
	Description   string
	Default       bool
	Efforts       []string
	DefaultEffort string
}

type ModelLister interface {
	Models(ctx context.Context) ([]ModelInfo, error)
}
