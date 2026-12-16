package mcpgateway

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"slices"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/room"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

const (
	roomSaySchema = `{"type":"object","additionalProperties":false,"properties":{"stance":{"type":"string","enum":["propose","support","object","question","agree"]},` +
		`"text":{"type":"string"},"refs":{"type":"array","maxItems":5,"items":{"type":"string"}}},"required":["stance","text"]}`
	roomModerateSchema = `{"type":"object","additionalProperties":false,"properties":{"action":{"type":"string","enum":["summary","propose","no_agreement"]},` +
		`"text":{"type":"string"},"decision":{"type":"string"},"rationale":{"type":"string"}},"required":["action"]}`
)

type roomSayArgs struct {
	Stance string   `json:"stance"`
	Text   string   `json:"text"`
	Refs   []string `json:"refs"`
}

type roomModerateArgs struct {
	Action    string `json:"action"`
	Text      string `json:"text"`
	Decision  string `json:"decision"`
	Rationale string `json:"rationale"`
}

func (b *Toolbox) OpenRoomTurn(_ context.Context, id domain.RunID, tool room.Tool, agent room.Agent, files bool) (run.GatewayAccess, error) {
	if agent == nil {
		return run.GatewayAccess{}, errors.New("mcpgateway: a room toolbox needs an agent to hand the turn to")
	}
	switch tool {
	case room.ToolSay:
		tools := []Tool{roomSayTool(id, agent)}
		if files {
			tools = slices.Concat(tools, b.asks(id, false), b.kept(id))
		}
		return b.open(id, tools)
	case room.ToolModerate:
		return b.open(id, []Tool{roomModerateTool(id, agent)})
	}
	return run.GatewayAccess{}, errors.New("mcpgateway: " + string(tool) + " is not a tool of a war room")
}

func roomSayTool(id domain.RunID, agent room.Agent) Tool {
	return Tool{
		Name: string(room.ToolSay), InputSchema: jsontext.Value(roomSaySchema),
		Description: "Say your one statement in this war room: a stance, the text, and refs only when your instructions allow them. " +
			"If the engine refuses the text, for example because it is over its word limit, fix what it names and call again. Once it accepts, stop: the room goes on without you.",
		Call: func(ctx context.Context, raw jsontext.Value) (Result, error) {
			var args roomSayArgs
			if err := decodeArgs(raw, &args); err != nil {
				return Result{Text: err.Error(), IsError: true}, nil
			}
			ack, err := agent.Say(ctx, id, room.SayInput{Stance: args.Stance, Text: args.Text, Refs: args.Refs})
			if err != nil {
				return refusal(err)
			}
			return Result{Text: ack.Note}, nil
		},
	}
}

func roomModerateTool(id domain.RunID, agent room.Agent) Tool {
	return Tool{
		Name: string(room.ToolModerate), InputSchema: jsontext.Value(roomModerateSchema),
		Description: "Moderate this war room once. Action summary and action no_agreement take text. Action propose takes decision and rationale. " +
			"If the engine refuses a field, for example because it is over its word limit, fix what it names and call again. Once it accepts, stop: the room goes on without you.",
		Call: func(ctx context.Context, raw jsontext.Value) (Result, error) {
			var args roomModerateArgs
			if err := decodeArgs(raw, &args); err != nil {
				return Result{Text: err.Error(), IsError: true}, nil
			}
			ack, err := agent.Moderate(ctx, id, room.ModerateInput{Action: args.Action, Text: args.Text, Decision: args.Decision, Rationale: args.Rationale})
			if err != nil {
				return refusal(err)
			}
			return Result{Text: ack.Note}, nil
		},
	}
}
