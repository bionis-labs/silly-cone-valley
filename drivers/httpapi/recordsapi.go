package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
	"github.com/bionis-labs/silly-cone-valley/usecases/standup"
)

type recordCountsDTO struct {
	Note      int `json:"note"`
	Decision  int `json:"decision"`
	Standup   int `json:"standup"`
	Research  int `json:"research"`
	Knowledge int `json:"knowledge"`
}

type vaultStateDTO struct {
	Problem string `json:"problem"`
	Waiting int    `json:"waiting"`
}

type recordEntryDTO struct {
	ID           string `json:"id"`
	Type         string `json:"type"`
	Title        string `json:"title"`
	Author       string `json:"author"`
	Item         string `json:"item"`
	Project      string `json:"project"`
	Status       string `json:"status"`
	Created      string `json:"created"`
	Updated      string `json:"updated"`
	Readable     bool   `json:"readable"`
	Problem      string `json:"problem"`
	Snippet      string `json:"snippet"`
	SnippetStart int    `json:"snippet_start"`
	SnippetEnd   int    `json:"snippet_end"`
}

type recordsResponse struct {
	Indexing   bool             `json:"indexing"`
	Vault      string           `json:"vault"`
	State      vaultStateDTO    `json:"state"`
	Counts     recordCountsDTO  `json:"counts"`
	NotRecords int              `json:"not_records"`
	Partial    bool             `json:"partial"`
	Records    []recordEntryDTO `json:"records"`
}

type recordHeaderDTO struct {
	ID        string `json:"id"`
	Type      string `json:"type"`
	Title     string `json:"title"`
	Author    string `json:"author"`
	DecidedBy string `json:"decided_by"`
	Item      string `json:"item"`
	Run       string `json:"run"`
	Project   string `json:"project"`
	Status    string `json:"status"`
	Created   string `json:"created"`
	Updated   string `json:"updated"`
	Readable  bool   `json:"readable"`
	Problem   string `json:"problem"`
	Untrusted bool   `json:"untrusted"`
}

type recordLinkDTO struct {
	Target string `json:"target"`
	ID     string `json:"id"`
	Title  string `json:"title"`
}

type recordBacklinkDTO struct {
	ID    string `json:"id"`
	Type  string `json:"type"`
	Title string `json:"title"`
}

type recordRevisionDTO struct {
	Commit  string `json:"commit"`
	At      string `json:"at"`
	Author  string `json:"author"`
	Subject string `json:"subject"`
}

type recordSourceDTO struct {
	ID     string `json:"id"`
	URL    string `json:"url"`
	Title  string `json:"title"`
	Opened bool   `json:"opened"`
	Record string `json:"record"`
}

type recordResponse struct {
	Record         recordHeaderDTO     `json:"record"`
	Body           string              `json:"body"`
	BaseHash       string              `json:"base_hash"`
	Editable       bool                `json:"editable"`
	Links          []recordLinkDTO     `json:"links"`
	Backlinks      []recordBacklinkDTO `json:"backlinks"`
	History        []recordRevisionDTO `json:"history"`
	HistoryProblem string              `json:"history_problem"`
	Sources        []recordSourceDTO   `json:"sources"`
}

func recordTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func (s *Server) recordsSnapshot(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	in := records.ListInput{Type: q.Get("type"), Author: q.Get("author"), Item: q.Get("item"), Status: q.Get("status"), Query: q.Get("q")}
	if raw := q.Get("limit"); raw != "" {
		limit, err := strconv.Atoi(raw)
		if err != nil {
			s.fail(w, r, &domain.ValidationError{Field: "limit", Reason: "must be a number"})
			return
		}
		in.Limit = limit
	}
	listing, err := s.opts.Records.List(r.Context(), in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := recordsResponse{
		Indexing: listing.Indexing, Vault: listing.Vault, NotRecords: listing.NotRecords, Partial: listing.Partial, Records: []recordEntryDTO{},
		State:  vaultStateDTO{Problem: listing.State.Problem, Waiting: listing.State.Waiting},
		Counts: recordCountsDTO{Note: listing.Counts.Note, Decision: listing.Counts.Decision, Standup: listing.Counts.Standup, Research: listing.Counts.Research, Knowledge: listing.Counts.Knowledge},
	}
	for _, e := range listing.Records {
		out.Records = append(out.Records, recordEntryDTO{
			ID: e.ID, Type: e.Type, Title: e.Title, Author: e.Author, Item: e.Item, Project: e.Project, Status: e.Status,
			Created: recordTime(e.Created), Updated: recordTime(e.Updated), Readable: e.Readable, Problem: e.Problem, Snippet: e.Snippet,
			SnippetStart: e.SnippetFrom, SnippetEnd: e.SnippetTo,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) recordSnapshot(w http.ResponseWriter, r *http.Request) {
	detail, err := s.opts.Records.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	e := detail.Record
	out := recordResponse{
		Record: recordHeaderDTO{
			ID: e.ID, Type: e.Type, Title: e.Title, Author: e.Author, DecidedBy: e.DecidedBy, Item: e.Item, Run: e.Run, Project: e.Project, Status: e.Status,
			Created: recordTime(e.Created), Updated: recordTime(e.Updated), Readable: e.Readable, Problem: e.Problem, Untrusted: e.Untrusted,
		},
		Body: detail.Body, BaseHash: detail.BaseHash, Editable: detail.Editable, HistoryProblem: detail.HistoryProblem,
		Links: []recordLinkDTO{}, Backlinks: []recordBacklinkDTO{}, History: []recordRevisionDTO{}, Sources: []recordSourceDTO{},
	}
	for _, src := range detail.Sources {
		out.Sources = append(out.Sources, recordSourceDTO{ID: src.ID, URL: src.URL, Title: src.Title, Opened: src.Opened, Record: src.Record})
	}
	for _, l := range detail.Links {
		out.Links = append(out.Links, recordLinkDTO{Target: l.Target, ID: l.ID, Title: l.Title})
	}
	for _, b := range detail.Backlinks {
		out.Backlinks = append(out.Backlinks, recordBacklinkDTO{ID: b.ID, Type: b.Type, Title: b.Title})
	}
	for _, rev := range detail.History {
		out.History = append(out.History, recordRevisionDTO{Commit: rev.Commit, At: recordTime(rev.At), Author: rev.Author, Subject: rev.Subject})
	}
	writeJSON(w, http.StatusOK, out)
}

type recordDiffResponse struct {
	Commit    string `json:"commit"`
	Text      string `json:"text"`
	Truncated bool   `json:"truncated"`
}

func (s *Server) recordDiffSnapshot(w http.ResponseWriter, r *http.Request) {
	diff, err := s.opts.Records.Diff(r.Context(), r.PathValue("id"), r.URL.Query().Get("commit"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, recordDiffResponse{Commit: diff.Commit, Text: diff.Text, Truncated: diff.Truncated})
}

type openSourcePayload struct {
	RecordID   string `json:"record_id"`
	SourceID   string `json:"source_id"`
	ExpectHost string `json:"expect_host"`
}

func (s *Server) openSource(ctx context.Context, p openSourcePayload) (any, error) {
	err := s.opts.Records.OpenSource(ctx, p.RecordID, p.SourceID, p.ExpectHost)
	if errors.Is(err, records.ErrCannotOpen) {
		s.opts.Logger.WarnContext(ctx, "httpapi: a source address could not be opened", "record", p.RecordID, "source", p.SourceID, "error", err)
		return nil, records.ErrCannotOpen
	}
	return none{}, err
}

type webLinkPayload struct {
	URL string `json:"url"`
}

func (s *Server) openWebLink(ctx context.Context, p webLinkPayload) (any, error) {
	err := s.opts.Records.OpenLink(ctx, p.URL)
	if errors.Is(err, records.ErrCannotOpen) {
		s.opts.Logger.WarnContext(ctx, "httpapi: a link could not be opened", "error", err)
		return nil, records.ErrCannotOpen
	}
	return none{}, err
}

type standupWritten struct {
	RecordID string `json:"record_id"`
}

func (s *Server) writeStandup(ctx context.Context, _ none) (any, error) {
	result, err := s.opts.Standup.Write(ctx)
	if errors.Is(err, standup.ErrUnavailable) {
		return nil, err
	}
	if err != nil {
		s.opts.Logger.ErrorContext(ctx, "httpapi: a standup could not be written", "error", err)
		return nil, standup.ErrNotWritten
	}
	if result.Uncommitted != "" {
		s.opts.Logger.WarnContext(ctx, "httpapi: a standup is saved but not committed yet", "standup", result.RecordID, "reason", result.Uncommitted, "error", result.CommitErr)
	}
	return standupWritten{RecordID: result.RecordID}, nil
}

type editPayload struct {
	ID       string `json:"id"`
	BaseHash string `json:"base_hash"`
	Title    string `json:"title"`
	Body     string `json:"body"`
}

type editResult struct {
	ID          string             `json:"id"`
	BaseHash    string             `json:"base_hash"`
	Updated     string             `json:"updated"`
	Revision    *recordRevisionDTO `json:"revision"`
	Uncommitted string             `json:"uncommitted"`
}

func (s *Server) editRecord(ctx context.Context, p editPayload) (any, error) {
	edited, err := s.opts.Records.Edit(ctx, records.EditInput{ID: p.ID, BaseHash: p.BaseHash, Title: p.Title, Body: p.Body})
	if err != nil {
		return nil, err
	}
	if edited.CommitErr != nil {
		s.opts.Logger.WarnContext(ctx, "httpapi: an edited record is saved but not committed yet", "record", edited.ID, "reason", edited.Uncommitted, "error", edited.CommitErr)
	}
	out := editResult{ID: edited.ID, BaseHash: edited.BaseHash, Updated: recordTime(edited.Updated), Uncommitted: edited.Uncommitted}
	if rev := edited.Revision; rev != nil {
		out.Revision = &recordRevisionDTO{Commit: rev.Commit, At: recordTime(rev.At), Author: rev.Author, Subject: rev.Subject}
	}
	return out, nil
}

type editCurrentDTO struct {
	BaseHash string `json:"base_hash"`
	HasText  bool   `json:"has_text"`
	Title    string `json:"title"`
	Body     string `json:"body"`
}

func currentOf(c *records.EditConflict) *editCurrentDTO {
	current := &editCurrentDTO{BaseHash: c.Hash}
	if c.Readable && len(c.Record.Body()) <= domain.MaxRecordEditBodyBytes {
		current.HasText, current.Title, current.Body = true, c.Record.Front().Title, c.Record.Body()
	}
	return current
}
