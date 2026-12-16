package main

import "encoding/json/v2"

func (f *fake) hookedCall(tool, arguments string) (toolReply, error) {
	var input map[string]any
	_ = json.Unmarshal([]byte(arguments), &input)
	useID, decision, reason := f.askDecision(gatewayPrefix+tool, input)
	reply := toolReply{text: reason, isError: true}
	var err error
	if decision != "deny" {
		reply, err = gatewayReply(tool, arguments)
	}
	content := reply.text
	if err != nil {
		content = err.Error()
	}
	f.send(map[string]any{"type": "user", "message": map[string]any{"content": []any{map[string]any{"type": "tool_result", "tool_use_id": useID, "is_error": err != nil || reply.isError, "content": content}}}})
	return reply, err
}
