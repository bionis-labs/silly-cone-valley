package history

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/chatsearch"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
)

const (
	maxHits      = 10
	aroundEach   = 3
	maxChatLines = 10_000
	chatPrefix   = "chat:"
)

type Kind string

const (
	KindDecision Kind = "decision"
	KindStandup  Kind = "standup"
	KindNote     Kind = "note"
	KindChat     Kind = "chat"
)

type Records interface {
	Scan(ctx context.Context, types []domain.RecordType, visit func(entry records.Entry, body string) (more bool)) (partial bool, err error)
	Body(ctx context.Context, id string) (records.Content, error)
}

type Chats = chatsearch.Store

type Query struct {
	Text    string
	Kind    Kind
	Project domain.ProjectID
}

type Hit struct {
	ID      string
	Kind    Kind
	Title   string
	Who     string
	At      time.Time
	Project string
	Snippet string
}

type Found struct {
	Hits    []Hit
	Partial bool
}

type Decision struct {
	ID    string
	Title string
	At    time.Time
}

type Reading struct {
	domain.TextPage
	Kind    Kind
	By      string
	Project string
	Status  domain.RecordStatus
}

type Service struct {
	records Records
	chats   Chats
}

func New(records Records, chats Chats) *Service { return &Service{records: records, chats: chats} }

func (s *Service) Search(ctx context.Context, host domain.PersonaID, q Query) (Found, error) {
	if _, err := domain.ParsePersonaID(host.String()); err != nil {
		return Found{}, err
	}
	types, chat, err := scopeOf(q)
	if err != nil || len(chatsearch.Words([]rune(q.Text))) == 0 {
		return Found{}, err
	}
	var found Found
	if len(types) > 0 {
		if found, err = s.searchRecords(ctx, types, q); err != nil {
			return Found{}, err
		}
	}
	if chat {
		said, err := s.searchChat(ctx, host, q.Text)
		if err != nil {
			return Found{}, err
		}
		found.Hits, found.Partial = append(found.Hits, said.Hits...), found.Partial || said.Partial
	}
	slices.SortStableFunc(found.Hits, func(a, b Hit) int { return b.At.Compare(a.At) })
	if len(found.Hits) > maxHits {
		found.Hits, found.Partial = found.Hits[:maxHits], true
	}
	return found, nil
}

func scopeOf(q Query) (types []domain.RecordType, chat bool, err error) {
	inProject := q.Project != ""
	switch q.Kind {
	case "":
		if inProject {
			return []domain.RecordType{domain.RecordDecision}, false, nil
		}
		return domain.HistoryRecordTypes(), true, nil
	case KindDecision:
		return []domain.RecordType{domain.RecordDecision}, false, nil
	case KindStandup, KindNote, KindChat:
		if inProject {
			return nil, false, &domain.ValidationError{Field: "project", Reason: "must be left out: only decisions belong to a project"}
		}
		if q.Kind == KindChat {
			return nil, true, nil
		}
		return []domain.RecordType{domain.RecordType(q.Kind)}, false, nil
	}
	return nil, false, &domain.ValidationError{Field: "kind", Reason: "must be decision, standup, note or chat"}
}

func (s *Service) searchRecords(ctx context.Context, types []domain.RecordType, q Query) (Found, error) {
	var found Found
	partial, err := s.records.Scan(ctx, types, func(e records.Entry, body string) bool {
		if !accepted(e) || q.Project != "" && e.Project != q.Project.String() {
			return true
		}
		if parts, ok := chatsearch.Match(e.Title+"\n"+body, q.Text); ok {
			found.Hits = append(found.Hits, Hit{ID: e.ID, Kind: Kind(e.Type), Title: e.Title, Who: e.Author, At: e.Created, Project: e.Project, Snippet: joined(parts)})
		}
		return len(found.Hits) < maxHits
	})
	found.Partial = partial
	return found, err
}

type window struct {
	Chats
	left int
	cut  bool
}

func (w *window) ChatLines(ctx context.Context, terms []string, before uint64, visit func(chatsearch.Line) bool) error {
	return w.Chats.ChatLines(ctx, terms, before, func(line chatsearch.Line) bool {
		if w.left == 0 {
			w.cut = true
			return false
		}
		w.left--
		return visit(line)
	})
}

func (s *Service) searchChat(ctx context.Context, host domain.PersonaID, text string) (Found, error) {
	recent := &window{Chats: s.chats, left: maxChatLines}
	page, err := chatsearch.New(recent).Search(ctx, chatsearch.Query{Text: text, Persona: host.String(), OwnChat: true})
	if err != nil {
		return Found{}, err
	}
	found := Found{Partial: recent.cut || len(page.Results) > maxHits}
	for _, r := range page.Results[:min(maxHits, len(page.Results))] {
		found.Hits = append(found.Hits, Hit{ID: chatPrefix + strconv.FormatUint(r.Seq, 10), Kind: KindChat, Who: speaker(r.Role == chatsearch.RoleOwner, r.Engine), At: r.At, Snippet: joined(r.Snippet)})
	}
	return found, nil
}

func (s *Service) Read(ctx context.Context, host domain.PersonaID, id string, offset int) (Reading, error) {
	if seq, ok := strings.CutPrefix(id, chatPrefix); ok {
		return s.readChat(ctx, host, seq, offset)
	}
	recordID, err := domain.ParseRecordID(id)
	if err != nil {
		return Reading{}, fmt.Errorf("%w: record %q", domain.ErrNotFound, id)
	}
	content, err := s.records.Body(ctx, recordID.String())
	if errors.Is(err, domain.ErrNotFound) {
		if _, unread := s.records.Scan(ctx, nil, func(records.Entry, string) bool { return false }); unread != nil {
			return Reading{}, unread
		}
	}
	if err != nil {
		return Reading{}, err
	}
	if !slices.Contains(domain.HistoryRecordTypes(), content.Type) {
		return Reading{}, domain.NotFound("record", recordID)
	}
	page, err := domain.PageOfRecord(content.Body, offset)
	return Reading{TextPage: page, Kind: Kind(content.Type), By: content.Author, Project: content.Project, Status: content.Status}, err
}

var lineBreaks = strings.NewReplacer("\r\n", "\n  ", "\n", "\n  ", "\r", "\n  ", "\v", "\n  ", "\f", "\n  ", "\u0085", "\n  ", "\u2028", "\n  ", "\u2029", "\n  ")

func (s *Service) readChat(ctx context.Context, host domain.PersonaID, rawSeq string, offset int) (Reading, error) {
	seq, err := strconv.ParseUint(rawSeq, 10, 64)
	if err != nil {
		return Reading{}, fmt.Errorf("%w: message %q", domain.ErrNotFound, rawSeq)
	}
	lines, err := chatsearch.New(s.chats).Around(ctx, host, seq, aroundEach)
	if err != nil {
		return Reading{}, err
	}
	asked := slices.IndexFunc(lines, func(l chatsearch.Line) bool { return l.Seq == seq })
	said := make([]string, 0, len(lines))
	add := func(mark string, l chatsearch.Line) {
		said = append(said, mark+" "+speaker(l.Owner, l.Engine())+": "+domain.LocalStamp(l.At, time.Local)+" "+lineBreaks.Replace(l.Text))
	}
	add("[the message asked for]", lines[asked])
	for _, l := range lines[:asked] {
		add("[before it]", l)
	}
	for _, l := range lines[asked+1:] {
		add("[after it]", l)
	}
	page, err := domain.PageOfRecord(strings.Join(said, "\n\n"), offset)
	return Reading{TextPage: page, Kind: KindChat}, err
}

func (s *Service) Decisions(ctx context.Context, project domain.ProjectID, limit int) ([]Decision, error) {
	var out []Decision
	if limit <= 0 {
		return out, nil
	}
	_, err := s.records.Scan(ctx, []domain.RecordType{domain.RecordDecision}, func(e records.Entry, _ string) bool {
		if accepted(e) && e.Project == project.String() {
			out = append(out, Decision{ID: e.ID, Title: e.Title, At: e.Created})
		}
		return len(out) < limit
	})
	return out, err
}

func accepted(e records.Entry) bool { return e.Status == string(domain.RecordAccepted) }

func speaker(owner bool, engine domain.EngineMessage) string {
	switch {
	case !owner:
		return "You"
	case engine.Kind == domain.ColleagueAnswer:
		return engine.From
	case engine.Kind == domain.EngineNews:
		return "Engine"
	}
	return "Owner"
}

func joined(parts []chatsearch.Part) string {
	var b strings.Builder
	for _, p := range parts {
		b.WriteString(p.Text)
	}
	return b.String()
}
