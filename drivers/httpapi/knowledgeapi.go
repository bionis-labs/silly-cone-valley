package httpapi

import (
	"context"
	"net/http"
	"strconv"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/knowledge"
)

type knowledgeEntryDTO struct {
	ID            string `json:"id"`
	Level         string `json:"level"`
	ProjectID     string `json:"project_id"`
	RootID        string `json:"root_id"`
	Title         string `json:"title"`
	When          string `json:"when"`
	Text          string `json:"text"`
	Status        string `json:"status"`
	Author        string `json:"author"`
	UpdatedBy     string `json:"updated_by"`
	RetiredBy     string `json:"retired_by"`
	RetiredReason string `json:"retired_reason"`
	Item          string `json:"item"`
	Run           string `json:"run"`
	Created       string `json:"created"`
	Updated       string `json:"updated"`
	Stale         bool   `json:"stale"`
	BaseHash      string `json:"base_hash"`
}

type knowledgeCountDTO struct {
	Level     string `json:"level"`
	ProjectID string `json:"project_id"`
	RootID    string `json:"root_id"`
	Count     int    `json:"count"`
}

type knowledgeListDTO struct {
	Entries    []knowledgeEntryDTO `json:"entries"`
	Matched    int                 `json:"matched"`
	Counts     []knowledgeCountDTO `json:"counts"`
	Retired    int                 `json:"retired"`
	Stale      int                 `json:"stale"`
	Unreadable int                 `json:"unreadable"`
}

type knowledgeDetailDTO struct {
	Entry          knowledgeEntryDTO   `json:"entry"`
	History        []recordRevisionDTO `json:"history"`
	HistoryProblem string              `json:"history_problem"`
}

type knowledgeSavedDTO struct {
	Entry       knowledgeEntryDTO `json:"entry"`
	Change      string            `json:"change"`
	From        string            `json:"from"`
	Uncommitted string            `json:"uncommitted"`
}

type knowledgeDeletedDTO struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Commit      string `json:"commit"`
	Uncommitted string `json:"uncommitted"`
}

type knowledgeSavePayload struct {
	ID        string `json:"id"`
	BaseHash  string `json:"base_hash"`
	Level     string `json:"level"`
	ProjectID string `json:"project_id"`
	RootID    string `json:"root_id"`
	Title     string `json:"title"`
	When      string `json:"when"`
	Text      string `json:"text"`
}

type knowledgeRetirePayload struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

type knowledgeIDPayload struct {
	ID string `json:"id"`
}

var knowledgeCommands = map[string]commandSpec{
	"knowledge.save":    spec(`{"id": "optional, to change an entry", "base_hash": "the hash you read", "level": "global|project|root", "project_id": "...", "root_id": "...", "title": "...", "when": "optional, one line", "text": "..."}`, bound((*Server).saveKnowledge)),
	"knowledge.retire":  spec(`{"id": "...", "reason": "optional, one line"}`, bound((*Server).retireKnowledge)),
	"knowledge.restore": spec(`{"id": "..."}`, bound((*Server).restoreKnowledge)),
	"knowledge.delete":  spec(`{"id": "..."}`, bound((*Server).deleteKnowledge)),
}

var ownerWriter = knowledge.Writer{Author: domain.RecordAuthorOwner}

func (s *Server) saveKnowledge(ctx context.Context, p knowledgeSavePayload) (any, error) {
	saved, err := s.opts.Knowledge.Save(ctx, ownerWriter, knowledge.SaveInput{
		ID: p.ID, BaseHash: p.BaseHash, Level: p.Level, Project: p.ProjectID, Root: p.RootID, Title: p.Title, When: p.When, Text: p.Text,
	})
	return s.knowledgeSaved(ctx, saved, err)
}

func (s *Server) retireKnowledge(ctx context.Context, p knowledgeRetirePayload) (any, error) {
	saved, err := s.opts.Knowledge.Retire(ctx, ownerWriter, p.ID, p.Reason)
	return s.knowledgeSaved(ctx, saved, err)
}

func (s *Server) restoreKnowledge(ctx context.Context, p knowledgeIDPayload) (any, error) {
	saved, err := s.opts.Knowledge.Restore(ctx, p.ID)
	return s.knowledgeSaved(ctx, saved, err)
}

func (s *Server) knowledgeSaved(ctx context.Context, saved knowledge.Saved, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	if saved.CommitErr != nil {
		s.opts.Logger.WarnContext(ctx, "httpapi: a knowledge entry is saved but not committed yet", "entry", saved.Entry.ID, "reason", saved.Uncommitted, "error", saved.CommitErr)
	}
	return knowledgeSavedDTO{Entry: knowledgeEntryOf(saved.Entry), Change: string(saved.Change), From: saved.From.String(), Uncommitted: saved.Uncommitted}, nil
}

func (s *Server) deleteKnowledge(ctx context.Context, p knowledgeIDPayload) (any, error) {
	deleted, err := s.opts.Knowledge.Delete(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	if deleted.CommitErr != nil {
		s.opts.Logger.WarnContext(ctx, "httpapi: a knowledge entry is deleted but the deletion is not committed yet", "entry", deleted.ID, "reason", deleted.Uncommitted, "error", deleted.CommitErr)
	}
	return knowledgeDeletedDTO{ID: deleted.ID.String(), Title: deleted.Title, Commit: deleted.Commit, Uncommitted: deleted.Uncommitted}, nil
}

func (s *Server) knowledgeSnapshot(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	in := knowledge.ListInput{Level: q.Get("level"), Project: q.Get("project"), Root: q.Get("root"), Author: q.Get("author"), Item: q.Get("item"), Query: q.Get("query"), Retired: q.Get("retired") == "1", Stale: q.Get("stale") == "1"}
	if raw := q.Get("limit"); raw != "" {
		limit, err := strconv.Atoi(raw)
		if err != nil {
			s.fail(w, r, &domain.ValidationError{Field: "limit", Reason: "must be a number"})
			return
		}
		in.Limit = limit
	}
	listing, err := s.opts.Knowledge.List(r.Context(), in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := knowledgeListDTO{Entries: make([]knowledgeEntryDTO, 0, len(listing.Entries)), Counts: make([]knowledgeCountDTO, 0, len(listing.Counts)), Matched: listing.Matched, Retired: listing.Retired, Stale: listing.Stale, Unreadable: listing.Unreadable}
	for _, e := range listing.Entries {
		out.Entries = append(out.Entries, knowledgeEntryOf(e))
	}
	for _, c := range listing.Counts {
		out.Counts = append(out.Counts, knowledgeCountDTO{Level: c.Place.Level.String(), ProjectID: c.Place.Project.String(), RootID: c.Place.Root.String(), Count: c.Count})
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) knowledgeEntrySnapshot(w http.ResponseWriter, r *http.Request) {
	detail, err := s.opts.Knowledge.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := knowledgeDetailDTO{Entry: knowledgeEntryOf(detail.Entry), History: make([]recordRevisionDTO, 0, len(detail.History)), HistoryProblem: detail.HistoryProblem}
	for _, rev := range detail.History {
		out.History = append(out.History, recordRevisionDTO{Commit: rev.Commit, At: recordTime(rev.At), Author: rev.Author, Subject: rev.Subject})
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) knowledgeDiffSnapshot(w http.ResponseWriter, r *http.Request) {
	diff, err := s.opts.Knowledge.Diff(r.Context(), r.PathValue("id"), r.URL.Query().Get("commit"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, recordDiffResponse{Commit: diff.Commit, Text: diff.Text, Truncated: diff.Truncated})
}

func knowledgeEntryOf(e knowledge.Entry) knowledgeEntryDTO {
	status := domain.RecordAccepted
	if e.Retired {
		status = domain.RecordRetired
	}
	return knowledgeEntryDTO{
		ID: e.ID.String(), Level: e.Place.Level.String(), ProjectID: e.Place.Project.String(), RootID: e.Place.Root.String(), Title: e.Title, When: e.When, Text: e.Text,
		Status: string(status), Author: e.Author.String(), UpdatedBy: e.UpdatedBy.String(), RetiredBy: e.RetiredBy.String(), RetiredReason: e.RetiredReason,
		Item: e.Item, Run: e.Run.String(), Created: recordTime(e.Created), Updated: recordTime(e.Updated), Stale: e.Stale, BaseHash: e.Hash,
	}
}

func knowledgeCurrentOf(refused *knowledge.RefusedError) *knowledgeEntryDTO {
	if refused.Current == nil {
		return nil
	}
	current := knowledgeEntryOf(*refused.Current)
	return &current
}
