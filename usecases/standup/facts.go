package standup

import (
	"context"
	"time"
)

type Window struct {
	Since time.Time
	Until time.Time
}

type State interface {
	Gather(ctx context.Context, w Window) (Gathered, error)
}

type NeedKind string

const (
	NeedPlan       NeedKind = "plan"
	NeedReplan     NeedKind = "replan"
	NeedPushGoal   NeedKind = "push_goal"
	NeedPushTask   NeedKind = "push_task"
	NeedBlocked    NeedKind = "blocked"
	NeedFrozen     NeedKind = "frozen"
	NeedWaiting    NeedKind = "waiting"
	NeedApproval   NeedKind = "approval"
	NeedSuggestion NeedKind = "suggestion"
)

type Need struct {
	At      time.Time
	Kind    NeedKind
	ID      string
	Title   string
	Detail  string
	Persona string
}

type Receipt struct {
	ID     string
	Gate   string
	Passed bool
}

type DeliveredTask struct {
	ID       string
	Title    string
	Receipts []Receipt
	Record   string
}

type Delivery struct {
	At        time.Time
	Goal      bool
	Published bool
	ID        string
	Title     string
	Branch    string
	Landings  []Landing
	Folders   []string
	Tasks     []DeliveredTask
}

type Landing struct {
	Root        string
	PullRequest string
	Compare     string
}

type Decision struct {
	At    time.Time
	ID    string
	Title string
}

type Progress struct {
	ID        string
	Goal      bool
	Title     string
	State     string
	Persona   string
	Attempt   int
	Done      int
	Published int
	Research  int
	Cancelled int
	Total     int
}

type RiskKind string

const (
	RiskStalled RiskKind = "stalled"
	RiskRetry   RiskKind = "retry"
)

type Risk struct {
	At      time.Time
	Kind    RiskKind
	ID      string
	Title   string
	Detail  string
	Attempt int
}

type Lane string

const (
	LaneOpen       Lane = ""
	LaneUsageLimit Lane = "usage_limit"
	LaneLogin      Lane = "login"
	LaneOwner      Lane = "owner"
	LanePaused     Lane = "paused"
)

type Usage struct {
	Runs         int
	Turns        int
	InputTokens  int
	OutputTokens int
	LimitPauses  int
	Lane         Lane
	LaneResumes  time.Time
}

type Gathered struct {
	Needs    []Need
	Shipped  []Delivery
	Progress []Progress
	Risks    []Risk
	Usage    Usage
}

type KnowledgeTally struct {
	Kept    int
	Changed int
	Retired int
	Stale   int
}

type Facts struct {
	At        time.Time
	Since     time.Time
	Previous  string
	Decided   []Decision
	Lede      LedeText
	Knowledge *KnowledgeTally
	Gathered
}
