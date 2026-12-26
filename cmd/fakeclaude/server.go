package main

import (
	"maps"
	"slices"
	"strings"
	"time"
)

const (
	serverTask       = "bserver1"
	serverStartsIn   = 300 * time.Millisecond
	serverDescribed  = "Start the dev server"
	serverToolResult = "Command was manually backgrounded by user with ID: " + serverTask
)

func (f *fake) serverTurn() {
	f.scenario = ""
	f.init()
	id := "toolu_server"
	f.send(map[string]any{"type": "assistant", "message": map[string]any{"content": []any{map[string]any{"type": "tool_use", "id": id, "name": "Bash", "input": map[string]any{"command": "npm run dev", "description": serverDescribed}}}}})
	started, running := time.After(serverStartsIn), false
	var said []string
	for {
		select {
		case <-started:
			running = true
			f.send(map[string]any{"type": "system", "subtype": "task_started", "task_id": serverTask, "tool_use_id": id, "is_backgrounded": false})
		case msg, open := <-f.in:
			if !open {
				return
			}
			req, _ := msg["request"].(map[string]any)
			switch {
			case msg["type"] == "user":
				said = append(said, userText(msg))
			case req["subtype"] == "background_tasks" && running:
				f.handleControl(msg)
				f.keepRunning(serverTask, serverDescribed)
				f.send(map[string]any{"type": "user", "message": map[string]any{"content": []any{map[string]any{"type": "tool_result", "tool_use_id": id, "content": serverToolResult, "is_error": false}}}})
				f.text("read: " + strings.Join(said, " and "))
				f.result("served", false, "completed")
				return
			case msg["type"] == "control_request":
				f.handleControl(msg)
			}
		}
	}
}

func (f *fake) keepRunning(id, description string) {
	f.background[id] = map[string]any{"task_id": id, "task_type": "local_bash", "description": description, "start_time": time.Now().UnixMilli()}
	f.tellBackground()
}

func (f *fake) stopTask(id string) {
	delete(f.background, id)
	f.tellBackground()
}

func (f *fake) tellBackground() {
	f.send(map[string]any{"type": "system", "subtype": "background_tasks_changed", "tasks": slices.AppendSeq([]map[string]any{}, maps.Values(f.background))})
}
