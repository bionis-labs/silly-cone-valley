package domain

import "slices"

type ApprovalCause string

const CauseRuntimeAsk ApprovalCause = "runtime_ask"

var approvalCauses = []ApprovalCause{CauseRuntimeAsk}

func ApprovalCauses() []ApprovalCause { return slices.Clone(approvalCauses) }

func ParseApprovalCause(s string) (ApprovalCause, error) {
	if c := ApprovalCause(s); slices.Contains(approvalCauses, c) {
		return c, nil
	}
	return "", invalid("reason", "is not a kind of request the engine knows")
}

func (c ApprovalCause) String() string { return string(c) }

func CardPublishes(tool string, input []byte) bool {
	call, err := ParseToolCall(tool, input)
	return err == nil && call.Command() != "" && shellMayPublish(call.Command())
}

func CardIsPlain(cause ApprovalCause, tool string, input []byte) bool {
	_, err := ParseToolCall(tool, input)
	return cause == CauseRuntimeAsk && err == nil && !CardPublishes(tool, input)
}

func shellMayPublish(command string) bool {
	f := ClassifyShell(command)
	return f.Publishes || f.Unparsed
}
