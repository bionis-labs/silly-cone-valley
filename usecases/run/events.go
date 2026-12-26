package run

import (
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type Event interface {
	isEvent()
}

type SessionStarted struct {
	SessionID      string
	Model          string
	Tools          []string
	MCPServers     map[string]string
	PermissionMode string
	APIKeySource   string
	Capabilities   []string
	Note           string
}

type Message struct {
	Role string
	Text string
}

type Delta struct {
	Text string
	At   time.Time
}

type ToolRequested struct {
	ToolUseID string
	Tool      string
	Input     []byte
}

type ToolCompleted struct {
	ToolUseID string
	IsError   bool
	Size      int
	Output    string
}

type Usage struct {
	Model      string
	Input      int
	Output     int
	CacheRead  int
	CacheWrite int
	CostUSD    float64
}

type Context struct {
	Tokens int
}

type TurnCompleted struct {
	IsError        bool
	TerminalReason string
	StopReason     string
	NumTurns       int
	Result         string
}

type BackgroundChanged struct {
	Work []domain.BackgroundWork
}

type StatusKind string

const (
	StatusRateLimited  StatusKind = "rate_limited"
	StatusUsageLimit   StatusKind = "usage_limit"
	StatusRetrying     StatusKind = "retrying"
	StatusAuthFailed   StatusKind = "auth_failed"
	StatusOversize     StatusKind = "oversize_event"
	StatusInitMismatch StatusKind = "init_mismatch"
	StatusWindow       StatusKind = "window"
	StatusCompacting   StatusKind = "compacting"
	StatusCompacted    StatusKind = "compacted"
	StatusCompactFail  StatusKind = "compact_failed"
)

type Status struct {
	Kind          StatusKind
	Detail        string
	ResetsAt      time.Time
	Raw           string
	Window        string
	Utilization   float64
	NoUtilization bool
	Tokens        int
}

type Unknown struct {
	Raw []byte
}

type Exited struct {
	Code   int
	Signal string
	Err    string
}

func (SessionStarted) isEvent()    {}
func (BackgroundChanged) isEvent() {}
func (Message) isEvent()           {}
func (Context) isEvent()           {}
func (Delta) isEvent()             {}
func (ToolRequested) isEvent()     {}
func (ToolCompleted) isEvent()     {}
func (Usage) isEvent()             {}
func (TurnCompleted) isEvent()     {}
func (Status) isEvent()            {}
func (Unknown) isEvent()           {}
func (Exited) isEvent()            {}
