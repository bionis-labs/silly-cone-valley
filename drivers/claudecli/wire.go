package claudecli

import "encoding/json/jsontext"

type line struct {
	Type      string         `json:"type"`
	Parent    string         `json:"parent_tool_use_id"`
	Subtype   string         `json:"subtype"`
	RequestID string         `json:"request_id"`
	Request   jsontext.Value `json:"request"`
	Response  jsontext.Value `json:"response"`
}

type reply struct {
	Subtype   string         `json:"subtype"`
	RequestID string         `json:"request_id"`
	Response  jsontext.Value `json:"response"`
	Error     string         `json:"error"`
}

type inbound struct {
	Subtype string `json:"subtype"`
}

type initResponse struct {
	Version        string   `json:"claude_code_version"`
	FailClosed     bool     `json:"hook_on_failure_supported"`
	HooksApplied   *bool    `json:"hooks_applied"`
	Capabilities   []string `json:"capabilities"`
	PermissionMode string   `json:"current_permission_mode"`
}

type hookInput struct {
	Event  string         `json:"hook_event_name"`
	Tool   string         `json:"tool_name"`
	ToolIn jsontext.Value `json:"tool_input"`
}

type hookRequest struct {
	CallbackID string    `json:"callback_id"`
	Input      hookInput `json:"input"`
	ToolUseID  string    `json:"tool_use_id"`
}

type toolRequest struct {
	Tool        string             `json:"tool_name"`
	Input       jsontext.Value     `json:"input"`
	ToolUseID   string             `json:"tool_use_id"`
	Suggestions []permissionUpdate `json:"permission_suggestions"`
	NoKeep      bool               `json:"suppress_always_allow_rule"`
}

type initLine struct {
	SessionID  string   `json:"session_id"`
	Model      string   `json:"model"`
	Tools      []string `json:"tools"`
	MCPServers []struct {
		Name   string `json:"name"`
		Status string `json:"status"`
	} `json:"mcp_servers"`
	PermissionMode string   `json:"permissionMode"`
	APIKeySource   string   `json:"apiKeySource"`
	Capabilities   []string `json:"capabilities"`
}

type contentBlock struct {
	Type      string         `json:"type"`
	Text      string         `json:"text"`
	ID        string         `json:"id"`
	Name      string         `json:"name"`
	Input     jsontext.Value `json:"input"`
	ToolUseID string         `json:"tool_use_id"`
	IsError   bool           `json:"is_error"`
	Content   jsontext.Value `json:"content"`
}

type messageLine struct {
	ParentToolUseID string `json:"parent_tool_use_id"`
	Message         struct {
		Content []contentBlock `json:"content"`
		Usage   struct {
			InputTokens              int `json:"input_tokens"`
			CacheReadInputTokens     int `json:"cache_read_input_tokens"`
			CacheCreationInputTokens int `json:"cache_creation_input_tokens"`
		} `json:"usage"`
	} `json:"message"`
}

type statusLine struct {
	Status        string `json:"status"`
	CompactResult string `json:"compact_result"`
	CompactError  string `json:"compact_error"`
}

type taskStartedLine struct {
	Backgrounded bool `json:"is_backgrounded"`
}

type backgroundLine struct {
	Tasks []struct {
		ID          string `json:"task_id"`
		Description string `json:"description"`
		StartTime   int64  `json:"start_time"`
		Ambient     bool   `json:"ambient"`
	} `json:"tasks"`
}

type compactBoundaryLine struct {
	Metadata struct {
		Trigger    string `json:"trigger"`
		PreTokens  int    `json:"pre_tokens"`
		PostTokens int    `json:"post_tokens"`
	} `json:"compact_metadata"`
}

type deltaLine struct {
	Event struct {
		Type  string `json:"type"`
		Delta struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"delta"`
	} `json:"event"`
}

type modelUsage struct {
	InputTokens              int     `json:"inputTokens"`
	OutputTokens             int     `json:"outputTokens"`
	CacheReadInputTokens     int     `json:"cacheReadInputTokens"`
	CacheCreationInputTokens int     `json:"cacheCreationInputTokens"`
	CostUSD                  float64 `json:"costUSD"`
}

type resultLine struct {
	IsError        bool                  `json:"is_error"`
	TerminalReason string                `json:"terminal_reason"`
	StopReason     string                `json:"stop_reason"`
	NumTurns       int                   `json:"num_turns"`
	QueuedTurns    *int                  `json:"queued_turn_count"`
	Result         string                `json:"result"`
	APIError       string                `json:"api_error"`
	APIErrorStatus int                   `json:"api_error_status"`
	UsageSince     map[string]modelUsage `json:"model_usage_since_last_result"`
}

type rateLimitLine struct {
	Info struct {
		Status      string   `json:"status"`
		Type        string   `json:"rateLimitType"`
		Utilization *float64 `json:"utilization"`
		ResetsAt    float64  `json:"resetsAt"`
		ErrorCode   string   `json:"errorCode"`
	} `json:"rate_limit_info"`
}

type retryLine struct {
	Attempt int    `json:"attempt"`
	Error   string `json:"error"`
}
