package httpapi

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

type runRef struct {
	RunID string `json:"run_id"`
}

type backgroundRef struct {
	RunID  string `json:"run_id"`
	WorkID string `json:"work_id"`
}

type sendPayload struct {
	RunID string `json:"run_id"`
	Text  string `json:"text"`
}

type decidePayload struct {
	ApprovalID string `json:"approval_id"`
	Decision   string `json:"decision"`
	Note       string `json:"note"`
	Keep       string `json:"keep"`
}

type none struct{}

type approvalDTO struct {
	ID        string   `json:"id"`
	ToolUseID string   `json:"tool_use_id"`
	Tool      string   `json:"tool"`
	Tier      string   `json:"tier"`
	Reason    string   `json:"reason"`
	Input     string   `json:"input"`
	Hash      string   `json:"hash"`
	Rules     []string `json:"rules"`
	Keeps     []string `json:"keeps"`
	OpenedAt  string   `json:"opened_at"`
	ExpiresAt string   `json:"expires_at"`
}

type runDTO struct {
	ID          string        `json:"id"`
	PersonaID   string        `json:"persona_id"`
	State       string        `json:"state"`
	Waiting     bool          `json:"waiting"`
	TurnRunning bool          `json:"turn_running"`
	Turns       int           `json:"turns"`
	Model       string        `json:"model"`
	Workspace   string        `json:"workspace"`
	Confined    bool          `json:"confined"`
	EndedAs     string        `json:"ended_as"`
	StartedAt   string        `json:"started_at"`
	EndedAt     string        `json:"ended_at"`
	Session     string        `json:"session"`
	Resumes     bool          `json:"resumes_session"`
	Approvals   []approvalDTO `json:"approvals"`
	Reviews     string        `json:"reviews,omitempty"`
}

type interruptDTO struct {
	Cancelled bool `json:"cancelled"`
	Escalated bool `json:"escalated"`
}

type deskResponse struct {
	AsOfSeq    uint64                `json:"as_of_seq"`
	LanePaused bool                  `json:"lane_paused"`
	Lane       laneDTO               `json:"lane"`
	Runtimes   map[string]runtimeDTO `json:"runtimes"`
	FirstRun   firstRunDTO           `json:"first_run"`
	Owner      ownerDTO              `json:"owner"`
	Chip       bool                  `json:"chip"`
	MaxLive    int                   `json:"max_live"`
	Runs       []runDTO              `json:"runs"`
}

type runsResponse struct {
	Runs []runDTO `json:"runs"`
	Next uint64   `json:"next"`
}

type runDetailResponse struct {
	Run       runDTO          `json:"run"`
	Events    []eventEnvelope `json:"events"`
	NextAfter uint64          `json:"next_after"`
	More      bool            `json:"more"`
}

type metricsResponse struct {
	AsOfSeq               uint64   `json:"as_of_seq"`
	CardsOpened           int      `json:"cards_opened"`
	CardsDecided          int      `json:"cards_decided"`
	ActiveSeconds         float64  `json:"active_seconds"`
	CardsPerAgentHour     *float64 `json:"cards_per_agent_hour"`
	MedianDecisionSeconds *float64 `json:"median_decision_seconds"`
}

type deltaData struct {
	RunID string `json:"run_id"`
	Text  string `json:"text"`
	At    string `json:"at"`
}

func toRunDTO(v run.RunView) runDTO {
	dto := runDTO{
		ID: v.ID, PersonaID: v.PersonaID, State: v.State, Waiting: v.Waiting, TurnRunning: v.TurnRunning, Turns: v.Turns,
		Model: v.Model, Workspace: v.Workspace, Confined: v.Confined, EndedAs: v.EndedAs, StartedAt: wireTime(v.StartedAt), EndedAt: wireTime(v.EndedAt), Session: v.Session, Resumes: v.Resumes, Approvals: []approvalDTO{},
	}
	for _, a := range v.Approvals {
		dto.Approvals = append(dto.Approvals, approvalDTO{
			ID: a.ID, ToolUseID: a.ToolUseID, Tool: a.Tool, Tier: a.Tier, Reason: a.Reason, Input: a.Input, Hash: a.Hash, Rules: nonNil(a.Rules), Keeps: nonNil(a.Keeps),
			OpenedAt: a.OpenedAt.UTC().Format(time.RFC3339Nano), ExpiresAt: a.ExpiresAt.UTC().Format(time.RFC3339Nano),
		})
	}
	return dto
}

func (s *Server) withReview(dto runDTO) runDTO {
	if s.opts.Reviews == nil {
		return dto
	}
	if id, ok := s.opts.Reviews.TaskOfRun(domain.RunID(dto.ID)); ok {
		dto.Reviews = id.String()
	}
	return dto
}

func (s *Server) sendToRun(ctx context.Context, p sendPayload) (any, error) {
	return none{}, s.opts.Thread.SendToRun(ctx, p.RunID, p.Text)
}

func (s *Server) interruptRun(ctx context.Context, p runRef) (any, error) {
	view, err := s.opts.Run.Interrupt(ctx, p.RunID)
	if err != nil {
		return nil, err
	}
	return interruptDTO{Cancelled: view.Cancelled, Escalated: view.Escalated}, nil
}

func (s *Server) stopBackground(ctx context.Context, p backgroundRef) (any, error) {
	return none{}, s.opts.Run.StopBackground(ctx, p.RunID, p.WorkID)
}

func (s *Server) stopRun(ctx context.Context, p runRef) (any, error) {
	return none{}, s.opts.Run.Stop(ctx, p.RunID)
}

func (s *Server) resumeRun(ctx context.Context, p runRef) (any, error) {
	view, err := s.opts.Run.Resume(ctx, p.RunID)
	if err != nil {
		return nil, err
	}
	return toRunDTO(view), nil
}

func (s *Server) decideApproval(ctx context.Context, p decidePayload) (any, error) {
	return none{}, s.opts.Run.Decide(ctx, p.ApprovalID, run.DecideInput{Decision: p.Decision, Note: p.Note, Keep: p.Keep})
}

func (s *Server) confirmLogin(context.Context, none) (any, error) {
	s.opts.Run.ConfirmLogin()
	return none{}, nil
}

func (s *Server) deskSnapshot(w http.ResponseWriter, r *http.Request) {
	desk, err := s.opts.Run.Snapshot(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	firstRun, err := s.opts.FirstRun.State(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	ownerLook, err := s.opts.Owner.Look(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := deskResponse{AsOfSeq: desk.AsOf, LanePaused: desk.LanePaused, Lane: toLaneDTO(desk.Lane), Runtimes: s.runtimesNow(), FirstRun: toFirstRunDTO(firstRun), Owner: ownerDTO{Look: lookDTOOf(ownerLook)}, Chip: desk.Chip, MaxLive: desk.MaxLive, Runs: []runDTO{}}
	for _, v := range desk.Runs {
		out.Runs = append(out.Runs, s.withReview(toRunDTO(v)))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) runsSnapshot(w http.ResponseWriter, r *http.Request) {
	before, limit, err := pageFrom(r, "before")
	if err != nil {
		s.problem(w, http.StatusBadRequest, "invalid", "before and limit must be numbers")
		return
	}
	persona, err := optionalPersona(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	history, err := s.opts.Run.History(r.Context(), persona, before, limit)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := runsResponse{Runs: []runDTO{}, Next: history.Next}
	for _, v := range history.Runs {
		out.Runs = append(out.Runs, toRunDTO(v))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) runSnapshot(w http.ResponseWriter, r *http.Request) {
	after, limit, err := pageFrom(r, "after")
	if err != nil {
		s.problem(w, http.StatusBadRequest, "invalid", "after and limit must be numbers")
		return
	}
	detail, err := s.opts.Run.Detail(r.Context(), r.PathValue("id"), after, limit)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := runDetailResponse{Run: toRunDTO(detail.Run), Events: []eventEnvelope{}, NextAfter: after, More: detail.More}
	for _, entry := range detail.Events {
		env, err := envelopeOf(entry)
		if err != nil {
			s.opts.Logger.WarnContext(r.Context(), "event skipped", "seq", entry.Seq, "error", err)
		} else {
			out.Events = append(out.Events, env)
		}
		out.NextAfter = entry.Seq
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) metricsSnapshot(w http.ResponseWriter, r *http.Request) {
	m, err := s.opts.Run.Metrics(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, metricsResponse{
		AsOfSeq: m.AsOf, CardsOpened: m.Opened, CardsDecided: m.Decided, ActiveSeconds: m.ActiveSeconds,
		CardsPerAgentHour: m.CardsPerAgentHour, MedianDecisionSeconds: m.MedianDecisionSeconds,
	})
}

func optionalPersona(r *http.Request) (domain.PersonaID, error) {
	raw := r.URL.Query().Get("persona")
	if raw == "" {
		return "", nil
	}
	return domain.ParsePersonaID(raw)
}

func pageFrom(r *http.Request, cursor string) (after uint64, limit int, err error) {
	q := r.URL.Query()
	if raw := q.Get(cursor); raw != "" {
		if after, err = strconv.ParseUint(raw, 10, 63); err != nil {
			return 0, 0, err
		}
	}
	if raw := q.Get("limit"); raw != "" {
		if limit, err = strconv.Atoi(raw); err != nil {
			return 0, 0, err
		}
	}
	return after, limit, nil
}

func (s *Server) live(w http.ResponseWriter, r *http.Request) {
	runID := r.PathValue("run")
	deltas, err := s.opts.Run.SubscribeLive(r.Context(), runID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out, stop, ok := s.openStream(w)
	if !ok {
		return
	}
	defer stop()
	for delta := range deltas {
		data, err := json.Marshal(deltaData{RunID: runID, Text: delta.Text, At: delta.At.UTC().Format(time.RFC3339Nano)})
		if err != nil || out.write(fmt.Sprintf("event: delta\ndata: %s\n\n", data)) != nil {
			return
		}
	}
}

type footprintFolderDTO struct {
	Path      string  `json:"path"`
	SizeBytes int64   `json:"size_bytes"`
	LastWrite *string `json:"last_write"`
}

type footprintCheckedDTO struct {
	Title     string  `json:"title"`
	Base      string  `json:"base"`
	Reason    string  `json:"reason"`
	Supported bool    `json:"supported"`
	Expected  int     `json:"expected"`
	Found     int     `json:"found"`
	SizeBytes int64   `json:"size_bytes"`
	LastWrite *string `json:"last_write"`
}

type footprintUncheckedDTO struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

type footprintResponse struct {
	App       footprintFolderDTO      `json:"app_folder"`
	Checked   []footprintCheckedDTO   `json:"checked"`
	Unchecked []footprintUncheckedDTO `json:"unchecked"`
}

func timeOrNil(t time.Time) *string {
	if t.IsZero() {
		return nil
	}
	formatted := t.UTC().Format(time.RFC3339)
	return &formatted
}

func (s *Server) footprintSnapshot(w http.ResponseWriter, r *http.Request) {
	view, err := s.opts.Footprint.View(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := footprintResponse{
		App:     footprintFolderDTO{Path: view.App.Path, SizeBytes: view.App.Bytes, LastWrite: timeOrNil(view.App.LastWrite)},
		Checked: []footprintCheckedDTO{}, Unchecked: []footprintUncheckedDTO{},
	}
	for _, c := range view.Checked {
		out.Checked = append(out.Checked, footprintCheckedDTO{
			Title: c.Title, Base: c.Base, Reason: c.Reason, Supported: c.Supported, Expected: c.Expected, Found: c.Found,
			SizeBytes: c.Bytes, LastWrite: timeOrNil(c.LastWrite),
		})
	}
	for _, u := range view.Unchecked {
		out.Unchecked = append(out.Unchecked, footprintUncheckedDTO{Path: u.Path, Reason: u.Reason})
	}
	writeJSON(w, http.StatusOK, out)
}

func wireTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}
