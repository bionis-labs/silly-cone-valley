package mcpgateway

import (
	"cmp"
	"context"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/chatsearch"
	"github.com/bionis-labs/silly-cone-valley/usecases/history"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
)

const (
	historySearchName = "history_search"
	historyReadName   = "history_read"
)

const (
	historySearchSchema = `{"type":"object","additionalProperties":false,"properties":{` +
		`"words":{"type":"string","maxLength":200,"description":"A few words, at most 32."},` +
		`"kind":{"type":"string","enum":["decision","standup","note","chat"]},` +
		`"project":{"type":"string","description":"A project's name. It narrows the search to that project's decisions: leave it out for notes, standups and your chat."}},` +
		`"required":["words"]}`
	historyReadSchema = `{"type":"object","additionalProperties":false,"properties":{"id":{"type":"string"},"offset":{"type":"integer","minimum":0}},"required":["id"]}`
)

const (
	maxHistoryQueryRunes = 200
	maxHistoryQueryWords = 32
	maxEchoedHistoryID   = 80
)

const (
	historyHostOnly      = "Only the host can search past decisions, and you are no longer the host."
	historyNoOwnProject  = "Notes and standups belong to no project. Search them without one."
	historyOnlyDecisions = "Only that project's decisions were searched. Search without a project for notes, standups and your chat."
	historyMore          = "There may be more. Search again with a more exact word."
	historyTooLong       = "Give at most 200 characters and 32 words: a search needs only a few words."
	historyNoWords       = "Give at least one word."
	historyNoChat        = "Your chat belongs to no project. Search it without one."
	historyNothing       = "Nothing found for those words. Try fewer or other words."
	historyUnread        = `The records could not be read. Search with kind "chat" and no project: that still searches your conversation with the owner.`
)

type HistoryDesk interface {
	IsHost(ctx context.Context, persona domain.PersonaID) bool
	PersonaOf(ctx context.Context, run domain.RunID) (domain.PersonaID, error)
	ProjectNamed(ctx context.Context, name string) (domain.ProjectID, error)
	ProjectNames(ctx context.Context) (map[domain.ProjectID]string, error)
	Search(ctx context.Context, host domain.PersonaID, q history.Query) (history.Found, error)
	Read(ctx context.Context, host domain.PersonaID, id string, offset int) (history.Reading, error)
}

func (b *Toolbox) WithHistory(desk HistoryDesk) *Toolbox {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.history = desk
	return b
}

func (b *Toolbox) historyDesk() HistoryDesk {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.history
}

func (b *Toolbox) chatHistory(ctx context.Context, agent any) []Tool {
	desk := b.historyDesk()
	who, ok := agent.(scheduleAgent)
	if desk == nil || !ok {
		return nil
	}
	persona, _ := who.Identity()
	if !desk.IsHost(ctx, persona) {
		return nil
	}
	return historian{desk: desk, asker: func(context.Context) (domain.PersonaID, error) { return persona, nil }}.tools()
}

func (b *Toolbox) planningHistory(run domain.RunID) []Tool {
	desk := b.historyDesk()
	if desk == nil {
		return nil
	}
	return historian{desk: desk, asker: func(ctx context.Context) (domain.PersonaID, error) { return desk.PersonaOf(ctx, run) }}.tools()
}

type historian struct {
	desk  HistoryDesk
	asker func(ctx context.Context) (domain.PersonaID, error)
}

func (h historian) tools() []Tool {
	return []Tool{{
		Name: historySearchName, InputSchema: jsontext.Value(historySearchSchema),
		Description: "Search what was already settled: approved plans, war room decisions, standups, notes the team saved and your own conversation with the owner. Call it before you plan and before you ask the owner something. Every word must match, in any order. Read only.",
		Call:        h.asHost(h.search),
	}, {
		Name: historyReadName, InputSchema: jsontext.Value(historyReadSchema),
		Description: "Open one hit of history_search in full, " + strconv.Itoa(domain.RecordPageRunes) + " characters at a time. Give its id and an offset (0 for the start, then the next offset the answer names). A record says who saved it and its project. A message comes first, then the few before and after it. Read only.",
		Call:        h.asHost(h.read),
	}}
}

func (h historian) asHost(call func(context.Context, domain.PersonaID, jsontext.Value) (Result, error)) func(context.Context, jsontext.Value) (Result, error) {
	return func(ctx context.Context, raw jsontext.Value) (Result, error) {
		persona, err := h.asker(ctx)
		if err != nil {
			return refusal(err)
		}
		if !h.desk.IsHost(ctx, persona) {
			return failed(historyHostOnly)
		}
		return call(ctx, persona, raw)
	}
}

func (h historian) search(ctx context.Context, host domain.PersonaID, raw jsontext.Value) (Result, error) {
	var args struct {
		Words   string `json:"words"`
		Kind    string `json:"kind"`
		Project string `json:"project"`
	}
	if err := decodeArgs(raw, &args); err != nil {
		return failed(err.Error())
	}
	words := len(chatsearch.Words([]rune(args.Words)))
	if utf8.RuneCountInString(args.Words) > maxHistoryQueryRunes || words > maxHistoryQueryWords {
		return failed(historyTooLong)
	}
	if words == 0 {
		return failed(historyNoWords)
	}
	if strings.TrimSpace(args.Project) != "" {
		switch history.Kind(args.Kind) {
		case history.KindChat:
			return failed(historyNoChat)
		case history.KindNote, history.KindStandup:
			return failed(historyNoOwnProject)
		}
	}
	project, err := h.desk.ProjectNamed(ctx, args.Project)
	if err != nil {
		return refusal(err)
	}
	found, err := h.desk.Search(ctx, host, history.Query{Text: args.Words, Kind: history.Kind(args.Kind), Project: project})
	if errors.Is(err, records.ErrScanFailed) {
		return failed(historyUnread)
	}
	if err != nil {
		return refusal(err)
	}
	onlyDecisions := project != "" && args.Kind == ""
	if len(found.Hits) == 0 {
		text := historyNothing
		if found.Partial {
			text += " Some older items were not searched."
		}
		if onlyDecisions {
			text += " " + historyOnlyDecisions
		}
		return Result{Text: text}, nil
	}
	names, err := h.desk.ProjectNames(ctx)
	if err != nil {
		return refusal(err)
	}
	blocks := make([]string, len(found.Hits))
	for i, hit := range found.Hits {
		named := "title: " + domain.OneLine(hit.Title) + "\n" + savedBy(hit.Who, hit.Project, names)
		if hit.Kind == history.KindChat {
			named = "who: " + hit.Who
		}
		blocks[i] = fmt.Sprintf("id: %s\nkind: %s\n%s\ndate: %s\n%s", hit.ID, hit.Kind, named, domain.LocalStamp(hit.At, time.Local), domain.OneLine(hit.Snippet))
	}
	text, err := framedHistory(strings.Join(blocks, "\n\n"))
	if err != nil {
		return Result{}, err
	}
	if found.Partial {
		text += "\n" + historyMore
	}
	if onlyDecisions {
		text += "\n" + historyOnlyDecisions
	}
	return Result{Text: text}, nil
}

func savedBy(author, project string, names map[domain.ProjectID]string) string {
	name := "none"
	if project != "" {
		name = cmp.Or(names[domain.ProjectID(project)], project)
	}
	return "by: " + domain.OneLine(author) + "\nproject: " + domain.OneLine(name)
}

func (h historian) read(ctx context.Context, host domain.PersonaID, raw jsontext.Value) (Result, error) {
	var args struct {
		ID     string `json:"id"`
		Offset int    `json:"offset"`
	}
	if err := decodeArgs(raw, &args); err != nil {
		return failed(err.Error())
	}
	got, err := h.desk.Read(ctx, host, args.ID, args.Offset)
	if errors.Is(err, records.ErrScanFailed) {
		return failed(historyUnread)
	}
	if errors.Is(err, domain.ErrNotFound) {
		return failed("Nothing has the id " + strconv.QuoteToASCII(domain.ClipRunes(args.ID, maxEchoedHistoryID)) + ". history_search gives the ids.")
	}
	if err != nil {
		return refusal(err)
	}
	body := got.Text
	if got.Kind != history.KindChat {
		names, err := h.desk.ProjectNames(ctx)
		if err != nil {
			return refusal(err)
		}
		saved := savedBy(got.By, got.Project, names)
		if got.Status != domain.RecordAccepted {
			saved += "\nstatus: " + domain.OneLine(string(got.Status))
		}
		body = saved + "\n\n" + body
	}
	text, err := framedHistory(body)
	if err != nil {
		return Result{}, err
	}
	if got.Last() {
		return Result{Text: text + "\nnext: none"}, nil
	}
	return Result{Text: text + "\nnext: " + strconv.Itoa(got.To)}, nil
}

func failed(text string) (Result, error) { return Result{Text: text, IsError: true}, nil }

func framedHistory(text string) (string, error) {
	return domain.FrameHistory(text, func() string { return uuid.New().String() })
}
