package mcpgateway

import (
	"context"
	"encoding/json/jsontext"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	taskProgressName   = "task_progress"
	taskProgressSchema = `{"type":"object","properties":{"items":{"type":"array","minItems":1,"maxItems":20,"items":{"type":"object","properties":{` +
		`"text":{"type":"string","minLength":1,"maxLength":120},"state":{"type":"string","enum":["pending","doing","done","blocked"]}},"required":["text","state"]}}},"required":["items"]}`
	taskProgressDescription = "Keep your checklist for this work, which the owner sees: one to 20 items, each a line of at most 120 characters and a state, pending, doing, done or blocked. " +
		"Each call replaces the whole list, so send every item each time. Keep one item doing while you work on it. Handing the work in marks every item that is not blocked as done, so take out what you skipped before you hand in."
)

type ProgressKeeper interface {
	Set(ctx context.Context, run domain.RunID, items []domain.ProgressItem) (string, error)
}

type progressItemArg struct {
	Text  string `json:"text"`
	State string `json:"state"`
}

type taskProgressArgs struct {
	Items []progressItemArg `json:"items"`
}

func progressTools(run domain.RunID, keeper ProgressKeeper) []Tool {
	if keeper == nil {
		return nil
	}
	return []Tool{{
		Name: taskProgressName, InputSchema: jsontext.Value(taskProgressSchema), Description: taskProgressDescription,
		Call: func(ctx context.Context, raw jsontext.Value) (Result, error) {
			var args taskProgressArgs
			if err := decodeArgs(raw, &args); err != nil {
				return Result{Text: err.Error(), IsError: true}, nil
			}
			items := make([]domain.ProgressItem, len(args.Items))
			for i, item := range args.Items {
				items[i] = domain.ProgressItem{Text: item.Text, State: domain.ProgressState(item.State)}
			}
			text, err := keeper.Set(ctx, run, items)
			if err != nil {
				return refusal(err)
			}
			return Result{Text: text}, nil
		},
	}}
}

func (b *Toolbox) WithProgress(keeper ProgressKeeper) *Toolbox {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.progress = keeper
	return b
}

func (b *Toolbox) checklist(run domain.RunID) []Tool {
	b.mu.Lock()
	keeper := b.progress
	b.mu.Unlock()
	return progressTools(run, keeper)
}
