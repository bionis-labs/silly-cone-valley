package mcpgateway

import (
	"context"
	"encoding/json/jsontext"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	ownerShareName   = "owner_share"
	ownerShareSchema = `{"type":"object","properties":{"title":{"type":"string","minLength":1,"maxLength":120},"note":{"type":"string","maxLength":1000},` +
		`"files":{"type":"array","minItems":1,"maxItems":10,"items":{"type":"string"}}},"required":["title","files"]}`
	ownerShareDescription = "Give the owner files they can look at in the conversation: a screenshot, a report, a table, a page. Send a title on one line, an optional note, and one to ten paths of regular files inside your own folders (your worktree, your folder and the other roots of this work); a path may be relative to your folder. " +
		"The engine copies each file, tells what it is by its content and shows it to the owner: images, Markdown, text and tables are drawn, an HTML page is a preview that runs in a sandbox, and anything else is a download. At most 10 MiB a file and 25 MiB in all. The call returns at once and the copy no longer depends on your folder. " +
		"A short table or text needs no file: put it in your reply."
)

type Sharer interface {
	Share(ctx context.Context, run domain.RunID, title, note string, paths []string) (string, error)
}

type ownerShareArgs struct {
	Title string   `json:"title"`
	Note  string   `json:"note"`
	Files []string `json:"files"`
}

func shareTools(run domain.RunID, sharer Sharer) []Tool {
	if sharer == nil {
		return nil
	}
	return []Tool{{
		Name: ownerShareName, InputSchema: jsontext.Value(ownerShareSchema), Description: ownerShareDescription,
		Call: func(ctx context.Context, raw jsontext.Value) (Result, error) {
			var args ownerShareArgs
			if err := decodeArgs(raw, &args); err != nil {
				return Result{Text: err.Error(), IsError: true}, nil
			}
			text, err := sharer.Share(ctx, run, args.Title, args.Note, args.Files)
			if err != nil {
				return refusal(err)
			}
			return Result{Text: text}, nil
		},
	}}
}

func (b *Toolbox) WithShares(sharer Sharer) *Toolbox {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.sharer = sharer
	return b
}

func (b *Toolbox) shared(run domain.RunID) []Tool {
	b.mu.Lock()
	sharer := b.sharer
	b.mu.Unlock()
	return shareTools(run, sharer)
}
