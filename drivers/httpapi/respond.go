package httpapi

import (
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/asks"
	"github.com/bionis-labs/silly-cone-valley/usecases/audit"
	"github.com/bionis-labs/silly-cone-valley/usecases/confirmations"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
	"github.com/bionis-labs/silly-cone-valley/usecases/idempotency"
	"github.com/bionis-labs/silly-cone-valley/usecases/knowledge"
	"github.com/bionis-labs/silly-cone-valley/usecases/proposals"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/skills"
	"github.com/bionis-labs/silly-cone-valley/usecases/standup"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

var runFailures = []struct {
	kind   error
	status int
	code   string
}{
	{run.ErrBeingUpdated, http.StatusConflict, "being_updated"},
	{run.ErrRunBusy, http.StatusConflict, "run_busy"},
	{run.ErrRuntimeUnusable, http.StatusConflict, "runtime_unusable"},
	{run.ErrLanePaused, http.StatusConflict, "lane_paused"},
	{run.ErrShuttingDown, http.StatusConflict, "shutting_down"},
	{run.ErrApprovalClosed, http.StatusConflict, "approval_closed"},
	{run.ErrUnknownRun, http.StatusNotFound, "unknown_run"},
	{run.ErrWorkspaceUnavailable, http.StatusServiceUnavailable, "workspace_unavailable"},
	{task.ErrBaseMissing, http.StatusConflict, "base_missing"},
	{task.ErrNoRemote, http.StatusConflict, "no_remote"},
	{task.ErrNothingSubmitted, http.StatusConflict, "nothing_submitted"},
	{goal.ErrBaseUnreadable, http.StatusConflict, "base_missing"},
	{goal.ErrPlanningOver, http.StatusConflict, "planning_over"},
	{run.ErrStartFailed, http.StatusBadGateway, "start_failed"},
	{run.ErrUnsafeRuntime, http.StatusBadGateway, "start_failed"},
	{standup.ErrUnavailable, http.StatusConflict, "standup_unavailable"},
	{records.ErrCannotOpen, http.StatusConflict, "open_unavailable"},
	{audit.ErrBusy, http.StatusConflict, "audit_busy"},
	{audit.ErrTooSlow, http.StatusServiceUnavailable, "audit_stopped"},
}

type errorDetail struct {
	Code    string             `json:"code"`
	Message string             `json:"message"`
	Field   string             `json:"field,omitzero"`
	Current *editCurrentDTO    `json:"current,omitzero"`
	Entry   *knowledgeEntryDTO `json:"entry,omitzero"`
}

type errorBody struct {
	Error errorDetail `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.MarshalWrite(w, v)
}

func (s *Server) problem(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, errorBody{Error: errorDetail{Code: code, Message: message}})
}

func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	if ve, ok := errors.AsType[*domain.ValidationError](err); ok {
		writeJSON(w, http.StatusBadRequest, errorBody{Error: errorDetail{Code: "invalid", Message: ve.Error(), Field: ve.Field}})
		return
	}
	if refused, ok := errors.AsType[*roster.RefusedError](err); ok {
		s.problem(w, http.StatusConflict, "conflict", refused.Reason)
		return
	}
	if refused, ok := errors.AsType[*skills.RefusedError](err); ok {
		s.problem(w, http.StatusConflict, "conflict", refused.Reason)
		return
	}
	if refused, ok := errors.AsType[*asks.RefusedError](err); ok {
		s.problem(w, http.StatusConflict, "conflict", refused.Reason)
		return
	}
	if refused, ok := errors.AsType[*proposals.RefusedError](err); ok {
		s.problem(w, http.StatusConflict, "conflict", refused.Reason)
		return
	}
	if refused, ok := errors.AsType[*knowledge.RefusedError](err); ok {
		writeJSON(w, http.StatusConflict, errorBody{Error: errorDetail{Code: "conflict", Message: refused.Reason, Entry: knowledgeCurrentOf(refused)}})
		return
	}
	if conflict, ok := errors.AsType[*records.EditConflict](err); ok {
		writeJSON(w, http.StatusConflict, errorBody{Error: errorDetail{Code: "conflict", Message: conflict.Error(), Current: currentOf(conflict)}})
		return
	}
	if readOnly, ok := errors.AsType[*records.ReadOnlyError](err); ok {
		s.problem(w, http.StatusConflict, "read_only", readOnly.Reason)
		return
	}
	if conflict, ok := errors.AsType[*domain.ConflictError](err); ok && conflict.Reason != "" {
		s.problem(w, http.StatusConflict, "conflict", conflict.Reason)
		return
	}
	if errors.Is(err, domain.ErrTooLarge) {
		s.problem(w, http.StatusRequestEntityTooLarge, "too_large", err.Error())
		return
	}
	if refused, ok := errors.AsType[*confirmations.RefusedError](err); ok {
		s.problem(w, http.StatusConflict, "conflict", refused.Reason)
		return
	}
	if errors.Is(err, idempotency.ErrKeyReused) {
		s.problem(w, http.StatusConflict, "idempotency_key_reused", err.Error())
		return
	}
	for _, f := range runFailures {
		if errors.Is(err, f.kind) {
			s.problem(w, f.status, f.code, err.Error())
			return
		}
	}
	switch {
	case errors.Is(err, context.Canceled):
		return
	case errors.Is(err, domain.ErrInvalid):
		s.problem(w, http.StatusBadRequest, "invalid", err.Error())
	case errors.Is(err, domain.ErrNotFound):
		s.problem(w, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, domain.ErrConflict):
		s.problem(w, http.StatusConflict, "conflict", conflictReason(err))
	default:
		s.opts.Logger.ErrorContext(r.Context(), "request failed", "path", r.URL.Path, "error", err)
		s.problem(w, http.StatusInternalServerError, "internal", "something went wrong, see the engine log")
	}
}

func conflictReason(err error) string {
	if reason, ok := strings.CutPrefix(err.Error(), domain.ErrConflict.Error()+": "); ok && reason != "" {
		return reason
	}
	return "the state changed, reload and try again"
}
