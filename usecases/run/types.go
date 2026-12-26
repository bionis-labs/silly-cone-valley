package run

import (
	"context"
	"errors"
	"slices"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

var (
	ErrUnsafeRuntime = errors.New("run: the runtime cannot fail closed on a broken policy hook")
	ErrStartFailed   = errors.New("run: the runtime did not start")
	ErrSessionClosed = errors.New("run: the session has ended")

	ErrWorkspaceUnavailable = errors.New("run: the workspace is not available")
)

type RuntimeInfo struct {
	Version      string
	Capabilities []string
	FailClosed   bool
}

type AgentSpec struct {
	Name        string
	Description string
	Prompt      string
	Model       string
	Tools       []string
}

type SessionSpec struct {
	ID               string
	Session          string
	Resume           bool
	Dir              string
	Model            string
	Tools            []string
	Env              []string
	MCPConfig        string
	Autocompact      int
	Agents           []AgentSpec
	Kind             domain.RuntimeKind
	Regular          bool
	InPlace          bool
	OwnSetup         bool
	Chrome           bool
	Prompt           string
	AddDirs          []string
	Allowed          []string
	Excludes         []string
	HiddenSkills     []string
	Controller       Controller
	YieldsToMessages bool
}

type CompactSpec struct {
	Kind    domain.RuntimeKind
	Session string
	Dir     string
	Model   string
	InPlace bool
}

type CompactResult struct {
	Before int
	After  int
}

type GatewayAccess struct {
	MCPConfig string
	Env       []string
	Tools     []string
}

type TaskRun struct {
	Model       string
	ModelPinned bool
	MCPConfig   string
	Env         []string
	Tools       []string
	Agents      []AgentSpec
	Autocompact int
	Chat        bool
	Regular     bool
	ForTask     bool
	TaskRuns    []domain.RunID
	InPlace     bool
	AddDirs     []string
	Gateway     []string
	Roots       []domain.RootPlace
	Excludes    []string
	Opening     string
}

func (t TaskRun) InRoots(roots []domain.RootPlace) TaskRun {
	t.Roots = roots
	t.InPlace = len(roots) > 0 && roots[0].InPlace
	if len(roots) < 2 {
		return t
	}
	t.AddDirs = slices.Clone(t.AddDirs)
	for _, r := range roots[1:] {
		t.AddDirs = append(t.AddDirs, r.Folder)
	}
	t.Env = append(slices.Clone(t.Env), "CLAUDE_CODE_ADDITIONAL_DIRECTORIES_CLAUDE_MD=1")
	return t
}

type TaskRuns interface {
	Context(ctx context.Context, run domain.RunID) (TaskRun, bool, error)
}

type Diagnostics interface {
	Record(kind, detail, raw string) error
}

type Observer interface {
	RunEnded(run domain.RunID, outcome domain.Outcome)
	LaneOpened()
}

type CapObserver interface {
	CapChanged()
}

type TurnObserver interface {
	TurnCompleted(run domain.RunID)
}

type TurnEndObserver interface {
	TurnEnded(run domain.RunID)
}

type EndingObserver interface {
	RunEnding(run domain.RunID)
}

type FreedObserver interface {
	PersonaFreed(persona domain.PersonaID)
}

type InterruptObserver interface {
	RunInterrupted(run domain.RunID, reason domain.InterruptReason)
}

type StartInRequest struct {
	Owner     bool
	Detached  bool
	RunID     string
	PersonaID string
	Workspace string
	Prompt    string
	Expect    *Basis
	Task      TaskRun
}

type InterruptResult struct {
	Cancelled bool
	Escalated bool
}

type ExitInfo struct {
	Code   int
	Signal string
	Swept  int
}

type Verdict string

const (
	VerdictAllow         Verdict = "allow"
	VerdictDeny          Verdict = "deny"
	VerdictAsk           Verdict = "ask"
	VerdictLeftToRuntime Verdict = "left_to_runtime"
)

type ToolRequest struct {
	SessionID string
	ToolUseID string
	Tool      string
	Input     []byte
	Rules     []string
}

type Decision struct {
	Verdict Verdict
	Reason  string
}

type Approval struct {
	Allow        bool
	Message      string
	UpdatedInput []byte
	Keep         domain.ApprovalKeep
	Rules        []string
}
