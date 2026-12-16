package mcpgateway

import (
	"context"
	"encoding/json/jsontext"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	knowledgeSaveSchema = `{"type":"object","additionalProperties":false,"properties":{"id":{"type":"string"},"level":{"type":"string","enum":["root","project","global"]},` +
		`"project":{"type":"string"},"root":{"type":"string"},"title":{"type":"string"},"when":{"type":"string"},"text":{"type":"string"}},"required":["title","text"]}`
	knowledgeRetireSchema = `{"type":"object","additionalProperties":false,"properties":{"id":{"type":"string"},"reason":{"type":"string"}},"required":["id","reason"]}`
)

type KnowledgeSave struct {
	ID      string
	Level   string
	Project string
	Root    string
	Title   string
	When    string
	Text    string
}

type KnowledgeKeeper interface {
	Save(ctx context.Context, run domain.RunID, in KnowledgeSave) (string, error)
	Retire(ctx context.Context, run domain.RunID, id, reason string) (string, error)
}

type knowledgeSaveArgs struct {
	ID      string `json:"id"`
	Level   string `json:"level"`
	Project string `json:"project"`
	Root    string `json:"root"`
	Title   string `json:"title"`
	When    string `json:"when"`
	Text    string `json:"text"`
}

type knowledgeRetireArgs struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

func knowledgeTools(run domain.RunID, keeper KnowledgeKeeper) []Tool {
	if keeper == nil {
		return nil
	}
	return []Tool{{
		Name: domain.KnowledgeSaveTool, InputSchema: jsontext.Value(knowledgeSaveSchema), Description: domain.KnowledgeSaveDescription,
		Call: func(ctx context.Context, raw jsontext.Value) (Result, error) {
			var args knowledgeSaveArgs
			if err := decodeArgs(raw, &args); err != nil {
				return Result{Text: err.Error(), IsError: true}, nil
			}
			text, err := keeper.Save(ctx, run, KnowledgeSave(args))
			if err != nil {
				return refusal(err)
			}
			return Result{Text: text}, nil
		},
	}, {
		Name: domain.KnowledgeRetireTool, InputSchema: jsontext.Value(knowledgeRetireSchema), Description: domain.KnowledgeRetireDescription,
		Call: func(ctx context.Context, raw jsontext.Value) (Result, error) {
			var args knowledgeRetireArgs
			if err := decodeArgs(raw, &args); err != nil {
				return Result{Text: err.Error(), IsError: true}, nil
			}
			text, err := keeper.Retire(ctx, run, args.ID, args.Reason)
			if err != nil {
				return refusal(err)
			}
			return Result{Text: text}, nil
		},
	}}
}

func (b *Toolbox) WithKnowledge(keeper KnowledgeKeeper) *Toolbox {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.knowledge = keeper
	return b
}

func (b *Toolbox) kept(run domain.RunID) []Tool {
	b.mu.Lock()
	keeper := b.knowledge
	b.mu.Unlock()
	return knowledgeTools(run, keeper)
}
