package httpapi

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"slices"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

const (
	maxCommandBody = 64 << 10
	maxEditBody    = 2 << 20
)

type commandRequest struct {
	Type    string         `json:"type"`
	Payload jsontext.Value `json:"payload"`

	key string
	raw []byte
}

type renamePayload struct {
	PersonaID string `json:"persona_id"`
	Name      string `json:"name"`
}

type commandResponse struct {
	Accepted bool `json:"accepted"`
	Result   any  `json:"result"`
}

func decodeStrict(data []byte, into any) error {
	return json.Unmarshal(data, into, json.RejectUnknownMembers(true))
}

func (s *Server) commands(w http.ResponseWriter, r *http.Request) {
	var req commandRequest
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxEditBody))
	if err == nil {
		err = json.Unmarshal(data, &req, json.RejectUnknownMembers(true))
	}
	if err != nil {
		s.problem(w, http.StatusBadRequest, "invalid", "expected {\"type\": \"...\", \"payload\": {...}}")
		return
	}
	if len(data) > maxCommandBody && req.Type != "record.edit" && req.Type != "skill.preview" && req.Type != "skill.install" {
		s.problem(w, http.StatusBadRequest, "invalid", "a command may be at most 64 KB")
		return
	}
	req.key, req.raw = r.Header.Get("Idempotency-Key"), data
	do, err := s.commandFor(req)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if stored, found, err := s.opts.Guard.Recorded(r.Context(), req.key, do.digest); err != nil {
		s.fail(w, r, err)
		return
	} else if found {
		writeCommandBody(w, stored, true)
		return
	}
	if held, ran, found, err := s.opts.Confirmations.Held(r.Context(), req.key, req.Type, do.digest); err != nil {
		s.fail(w, r, err)
		return
	} else if ran != nil {
		writeCommandBody(w, ran, true)
		return
	} else if found {
		writeParked(w, held)
		return
	}
	need, err := s.guardOf(r.Context(), req)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if need != nil {
		s.park(w, r, req, do, need)
		return
	}
	body, replayed, err := s.opts.Guard.Once(r.Context(), req.key, do.digest, do.run)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeCommandBody(w, body, replayed)
}

type command struct {
	digest    domain.ArgsDigest
	canonical []byte
	run       func(context.Context) ([]byte, error)
}

func bind[P any](req commandRequest, shape string, do func(context.Context, P) (any, error)) (command, error) {
	payload := req.Payload
	if len(payload) == 0 {
		payload = jsontext.Value("{}")
	}
	var p P
	if err := decodeStrict(payload, &p); err != nil {
		return command{}, fmt.Errorf("%w: payload must be %s", domain.ErrInvalid, shape)
	}
	canonical, err := json.Marshal(p, json.Deterministic(true))
	if err != nil {
		return command{}, fmt.Errorf("httpapi: digest the payload: %w", err)
	}
	return command{digest: domain.DigestOf(slices.Concat([]byte(req.Type), []byte{0}, canonical)), canonical: canonical, run: func(ctx context.Context) ([]byte, error) {
		result, err := do(ctx, p)
		if err != nil {
			return nil, err
		}
		body, err := json.Marshal(commandResponse{Accepted: true, Result: result})
		if err != nil {
			return nil, fmt.Errorf("httpapi: encode result: %w", err)
		}
		return body, nil
	}}, nil
}

var accountCommands = map[string]commandSpec{
	"persona.rename":           spec(`{"persona_id": "...", "name": "..."}`, bound((*Server).rename)),
	"persona.add":              spec(`{"id": "...", "name": "...", "role": "...", "brief": "..."}`, bound((*Server).addPersona)),
	"persona.hire":             spec(`{"persona_id": "...", "desk": "stealth-garage-1-1" or omitted}`, bound((*Server).hirePersona)),
	"persona.set_desk":         spec(`{"persona_id": "...", "desk": "stealth-garage-1-1" or null (the key is needed)}`, bound((*Server).setDesk)),
	"persona.swap_desks":       spec(`{"a": "...", "b": "..."}`, bound((*Server).swapDesks)),
	"persona.dismiss":          spec(`{"persona_id": "..."}`, bound((*Server).dismissPersona)),
	"persona.make_host":        spec(`{"persona_id": "...", "old_host_role": "pm"}`, bound((*Server).makeHost)),
	"persona.set_role":         spec(`{"persona_id": "...", "role": "builder"}`, bound((*Server).setRole)),
	"persona.cancel_pending":   spec(`{"persona_id": "..."}`, bound((*Server).cancelPending)),
	"persona.set_brief":        spec(`{"persona_id": "...", "brief": "..."}`, bound((*Server).setBrief)),
	"persona.set_look":         spec(`{"persona_id": "...", "look": {"skin": "#rrggbb", "hair": "#rrggbb", "style": "...", "shirt": "#rrggbb"} or null}`, bound((*Server).setLook)),
	"persona.set_title":        spec(`{"persona_id": "...", "title": "..." or null (the key is needed)}`, bound((*Server).setTitle)),
	"persona.set_props":        spec(`{"persona_id": "...", "props": ["plant", "mug"] or null (the key is needed)}`, bound((*Server).setProps)),
	"persona.set_model":        spec(`{"persona_id": "...", "tier": "fast|deep" or null (the key is needed)}`, bound((*Server).setModel)),
	"persona.set_memory":       spec(`{"persona_id": "...", "notes_enabled": true|false, "notes_proposals": true|false (either or both)}`, bound((*Server).setMemory)),
	"persona.set_setup":        spec(`{"persona_id": "...", "own_setup": true|false}`, bound((*Server).setSetup)),
	"persona.set_chrome":       spec(`{"persona_id": "...", "chrome": "on|off" or null (the key is needed)}`, bound((*Server).setChrome)),
	"team.set_runtime":         spec(`{"runtime": "claude"|"codex"|"antigravity"}`, bound((*Server).setRuntimeAll)),
	"persona.set_runtime":      spec(`{"persona_id": "...", "runtime": "claude"|"codex"|"antigravity"}`, bound((*Server).setRuntime)),
	"thread.send":              spec(`{"persona_id": "...", "text": "..."}`, bound((*Server).sendToThread)),
	"suggestion.accept":        spec(`{"persona_id": "...", "suggestion_id": "...", "project_id": "..."}`, bound((*Server).acceptSuggestion)),
	"suggestion.dismiss":       spec(`{"persona_id": "...", "suggestion_id": "..."}`, bound((*Server).dismissSuggestion)),
	"persona.new_conversation": spec(`{"persona_id": "..."}`, bound((*Server).newConversation)),
	"run.send":                 spec(`{"run_id": "...", "text": "..."}`, bound((*Server).sendToRun)),
	"run.interrupt":            spec(`{"run_id": "..."}`, bound((*Server).interruptRun)),
	"run.stop":                 spec(`{"run_id": "..."}`, bound((*Server).stopRun)),
	"run.resume":               spec(`{"run_id": "..."}`, bound((*Server).resumeRun)),
	"approval.decide":          spec(`{"approval_id": "...", "decision": "allow|deny", "note": "...", "keep": "task|always", "answers": {"<question>": "<answer>"}}`, bound((*Server).decideApproval)),
	"lane.confirm_login":       spec(`{}`, bound((*Server).confirmLogin)),
	"runtime.check":            spec(`{"kind": "claude|codex|antigravity, claude when omitted"}`, bound((*Server).checkRuntime)),
	"audit.verify":             spec(`{}`, bound((*Server).verifyLog)),
	"firstrun.close":           spec(`{"how": "finished|skipped"}`, bound((*Server).closeFirstRun)),
	"lane.hold":                spec(`{}`, bound((*Server).holdLane)),
	"lane.resume":              spec(`{}`, bound((*Server).resumeLane)),
}

var taskCommands = map[string]commandSpec{
	"project.add":               spec(`{"name": "...", "root": "root id or omitted for the folder's name", "repository": "...", "base_branch": "..."}`, bound((*Server).addProject)),
	"project.set_auto_approval": spec(`{"project_id": "...", "on": true, "max_items": 12, "max_size": "S|M|L", "kinds": ["code", "document", "research"], "hold_seconds": 30}`, bound((*Server).setAutoApproval)),
	"project.root_add":          spec(`{"project_id": "...", "root": "root id or omitted for the folder's name", "repository": "...", "branch": "..."}`, bound((*Server).addRoot)),
	"project.root_remove":       spec(`{"project_id": "...", "root": "..."}`, bound((*Server).removeRoot)),
	"project.root_set":          spec(`{"project_id": "...", "root": "...", "branch": "..."}`, bound((*Server).setRoot)),
	"task.create":               spec(`{"project_id": "...", "title": "...", "objective": "...", "criteria": [], "constraints": [], "scope": [], "work_type": "feature|fix|refactor|tests|chore|spike", "owner": "persona id", "size": "S|M|L|XL", "review": "none|light|full"}`, bound((*Server).createTask)),
	"task.set_review":           spec(`{"task_id": "...", "level": "none|light|full", "reason": "...", "consults": [{"role": "ux", "ask": "..."}]}`, bound((*Server).setReview)),
	"task.edit":                 spec(`{"task_id": "...", "title": "...", "objective": "...", "criteria": [], "constraints": [], "scope": []}`, bound((*Server).editTask)),
	"task.ready":                spec(`{"task_id": "..."}`, moveTask((*task.Service).MakeReady)),
	"task.defer":                spec(`{"task_id": "..."}`, moveTask((*task.Service).Defer)),
	"task.undefer":              spec(`{"task_id": "..."}`, moveTask((*task.Service).Undefer)),
	"task.cancel":               spec(`{"task_id": "..."}`, moveTask((*task.Service).Cancel)),
	"task.unfreeze":             spec(`{"task_id": "..."}`, moveTask((*task.Service).Unfreeze)),
	"task.start":                spec(`{"task_id": "...", "persona_id": "..."}`, bound((*Server).startTask)),
	"task.resume":               spec(`{"task_id": "..."}`, bound((*Server).resumeTask)),
	"task.stop":                 spec(`{"task_id": "..."}`, bound((*Server).stopTask)),
	"task.open_link":            spec(`{"task_id": "...", "root": "root id of the landing", "link": "pull_request|compare"}`, bound((*Server).openLink)),
	"task.approve":              spec(`{"task_id": "...", "stage": "local|pushed|draft_pr|open_pr|merged (optional: the delivery setting of GitHub)"}`, bound((*Server).approveTask)),
	"task.comment":              spec(`{"task_id": "...", "commit": "the commit the comments were written on", "comments": [{"path": "...", "side": "new|old", "line": 1, "quote": "the line's text, at most 200 characters", "text": "..."}]}`, bound((*Server).commentTask)),
	"task.recheck":              spec(`{"task_id": "..."}`, bound((*Server).recheckTask)),
}

var goalCommands = map[string]commandSpec{
	"goal.submit":             spec(`{"project_id": "...", "brief": "...", "issue": "https://github.com/owner/repository/issues/12" or omitted}`, bound((*Server).submitGoal)),
	"goal.approve":            spec(`{"goal_id": "...", "reviews": {"plan item key": "none|light|full"}}`, bound((*Server).approveGoal)),
	"goal.stop_auto_approval": spec(`{"goal_id": "..."}`, moveGoal((*goal.Service).StopHold)),
	"goal.send_back":          spec(`{"goal_id": "...", "note": "..."}`, bound((*Server).sendGoalBack)),
	"goal.replan":             spec(`{"goal_id": "..."}`, moveGoal((*goal.Service).Replan)),
	"goal.amend":              spec(`{"goal_id": "...", "reason": "...", "brief": "(optional) the new brief", "add": [{"key": "...", "title": "...", "objective": "...", "criteria": [], "constraints": [], "scope": [], "kind": "code|document|research", "role": "builder", "size": "S|M|L", "depends_on": [], "review": "none|light|full", "review_reason": "..."}], "drop": ["plan item key of a task that has not started"]}`, bound((*Server).amendGoal)),
	"goal.approve_amendment":  spec(`{"goal_id": "..."}`, moveGoal((*goal.Service).ApproveAmendment)),
	"goal.reject_amendment":   spec(`{"goal_id": "...", "note": "(optional)"}`, bound((*Server).rejectAmendment)),
	"goal.cancel":             spec(`{"goal_id": "..."}`, moveGoal((*goal.Service).Cancel)),
	"goal.ship":               spec(`{"goal_id": "...", "stage": "local|pushed|draft_pr|open_pr|merged (optional: the delivery setting of GitHub)"}`, bound((*Server).shipGoal)),
	"goal.open_link":          spec(`{"goal_id": "...", "root": "root id of the landing", "link": "pull_request|compare"}`, bound((*Server).openGoalLink)),
	"standup.write":           spec(`{}`, bound((*Server).writeStandup)),
	"record.edit":             spec(`{"id": "...", "base_hash": "...", "title": "...", "body": "..."}`, bound((*Server).editRecord)),
	"record.open_source":      spec(`{"record_id": "...", "source_id": "...", "expect_host": "..."}`, bound((*Server).openSource)),
	"link.open":               spec(`{"url": "https://..."}`, bound((*Server).openWebLink)),
}

func (s *Server) rename(ctx context.Context, p renamePayload) (any, error) {
	view, err := s.opts.Roster.Rename(ctx, roster.RenameInput{PersonaID: p.PersonaID, Name: p.Name})
	if err != nil {
		return nil, err
	}
	return dtoOf(view), nil
}

type addPersonaPayload struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Role  string `json:"role"`
	Brief string `json:"brief"`
}

type hirePayload struct {
	PersonaID string  `json:"persona_id"`
	Desk      *string `json:"desk"`
}

type setDeskPayload struct {
	PersonaID string         `json:"persona_id"`
	Desk      jsontext.Value `json:"desk"`
}

type swapDesksPayload struct {
	A string `json:"a"`
	B string `json:"b"`
}

type swapDesksResult struct {
	Personas []personaDTO `json:"personas"`
}

type dismissPayload struct {
	PersonaID string `json:"persona_id"`
}

type makeHostPayload struct {
	PersonaID   string `json:"persona_id"`
	OldHostRole string `json:"old_host_role"`
}

type setBriefPayload struct {
	PersonaID string `json:"persona_id"`
	Brief     string `json:"brief"`
}

type setLookPayload struct {
	PersonaID string         `json:"persona_id"`
	Look      jsontext.Value `json:"look"`
}

type setTitlePayload struct {
	PersonaID string         `json:"persona_id"`
	Title     jsontext.Value `json:"title"`
}

type setPropsPayload struct {
	PersonaID string         `json:"persona_id"`
	Props     jsontext.Value `json:"props"`
}

type makeHostResult struct {
	NewHost    personaDTO `json:"new_host"`
	OldHost    personaDTO `json:"old_host"`
	WaitingFor []string   `json:"waiting_for,omitempty"`
}

func (s *Server) addPersona(ctx context.Context, p addPersonaPayload) (any, error) {
	view, err := s.opts.Roster.Add(ctx, roster.AddInput{ID: p.ID, Name: p.Name, Role: p.Role, Brief: p.Brief})
	if err != nil {
		return nil, err
	}
	return dtoOf(view), nil
}

func (s *Server) hirePersona(ctx context.Context, p hirePayload) (any, error) {
	view, err := s.opts.Roster.Hire(ctx, roster.HireInput{PersonaID: p.PersonaID, Desk: p.Desk})
	if err != nil {
		return nil, err
	}
	return dtoOf(view), nil
}

func deskOf(raw jsontext.Value) (*string, error) {
	switch trimmed := bytes.TrimSpace(raw); {
	case len(trimmed) == 0:
		return nil, &domain.ValidationError{Field: "desk", Reason: "Send a desk id, or null to let the office choose."}
	case string(trimmed) == "null":
		return nil, nil
	}
	var id string
	if err := json.Unmarshal(raw, &id); err != nil {
		return nil, &domain.ValidationError{Field: "desk", Reason: "The desk must be a desk id or null."}
	}
	return &id, nil
}

func (s *Server) setDesk(ctx context.Context, p setDeskPayload) (any, error) {
	desk, err := deskOf(p.Desk)
	if err != nil {
		return nil, err
	}
	view, err := s.opts.Roster.SetDesk(ctx, roster.SetDeskInput{PersonaID: p.PersonaID, Desk: desk})
	if err != nil {
		return nil, err
	}
	return dtoOf(view), nil
}

func (s *Server) swapDesks(ctx context.Context, p swapDesksPayload) (any, error) {
	views, err := s.opts.Roster.SwapDesks(ctx, roster.SwapDesksInput{A: p.A, B: p.B})
	if err != nil {
		return nil, err
	}
	out := make([]personaDTO, 0, len(views))
	for _, v := range views {
		out = append(out, dtoOf(v))
	}
	return swapDesksResult{Personas: out}, nil
}

func (s *Server) dismissPersona(ctx context.Context, p dismissPayload) (any, error) {
	view, err := s.opts.Roster.SendHome(ctx, roster.SendHomeInput{PersonaID: p.PersonaID})
	if err != nil {
		return nil, err
	}
	return dtoOf(view), nil
}

func (s *Server) makeHost(ctx context.Context, p makeHostPayload) (any, error) {
	change, err := s.opts.Roster.MakeHost(ctx, roster.MakeHostInput{PersonaID: p.PersonaID, OldHostRole: p.OldHostRole})
	if err != nil {
		return nil, err
	}
	return makeHostResult{NewHost: dtoOf(change.NewHost), OldHost: dtoOf(change.OldHost), WaitingFor: change.WaitingFor}, nil
}

type setRolePayload struct {
	PersonaID string `json:"persona_id"`
	Role      string `json:"role"`
}

func (s *Server) setRole(ctx context.Context, p setRolePayload) (any, error) {
	view, err := s.opts.Roster.SetRole(ctx, p.PersonaID, p.Role)
	if err != nil {
		return nil, err
	}
	return dtoOf(view), nil
}

func (s *Server) cancelPending(ctx context.Context, p dismissPayload) (any, error) {
	view, err := s.opts.Roster.CancelPending(ctx, p.PersonaID)
	if err != nil {
		return nil, err
	}
	return dtoOf(view), nil
}

func (s *Server) setBrief(ctx context.Context, p setBriefPayload) (any, error) {
	view, err := s.opts.Roster.SetBrief(ctx, p.PersonaID, p.Brief)
	if err != nil {
		return nil, err
	}
	return s.detailOf(ctx, view), nil
}

func (s *Server) setLook(ctx context.Context, p setLookPayload) (any, error) {
	parts, err := lookPartsOf(p.Look)
	if err != nil {
		return nil, err
	}
	view, err := s.opts.Roster.SetLook(ctx, p.PersonaID, parts)
	if err != nil {
		return nil, err
	}
	return s.detailOf(ctx, view), nil
}

func (s *Server) setTitle(ctx context.Context, p setTitlePayload) (any, error) {
	title, err := titleOf(p.Title)
	if err != nil {
		return nil, err
	}
	view, err := s.opts.Roster.SetJobTitle(ctx, p.PersonaID, title)
	if err != nil {
		return nil, err
	}
	return s.detailOf(ctx, view), nil
}

func (s *Server) setProps(ctx context.Context, p setPropsPayload) (any, error) {
	props, err := propsOf(p.Props)
	if err != nil {
		return nil, err
	}
	view, err := s.opts.Roster.SetDeskProps(ctx, p.PersonaID, props)
	if err != nil {
		return nil, err
	}
	return s.detailOf(ctx, view), nil
}

type setModelPayload struct {
	PersonaID string         `json:"persona_id"`
	Tier      jsontext.Value `json:"tier"`
	Model     jsontext.Value `json:"model"`
}

type setMemoryPayload struct {
	PersonaID    string `json:"persona_id"`
	NotesEnabled *bool  `json:"notes_enabled"`
	Proposals    *bool  `json:"notes_proposals"`
}

type setSetupPayload struct {
	PersonaID string `json:"persona_id"`
	OwnSetup  *bool  `json:"own_setup"`
}

func (s *Server) setSetup(ctx context.Context, p setSetupPayload) (any, error) {
	if p.OwnSetup == nil {
		return nil, &domain.ValidationError{Field: "own_setup", Reason: "Send own_setup, true or false."}
	}
	view, err := s.opts.Roster.SetOwnSetup(ctx, p.PersonaID, *p.OwnSetup)
	if err != nil {
		return nil, err
	}
	return s.detailOf(ctx, view), nil
}

type setChromePayload struct {
	PersonaID string         `json:"persona_id"`
	Chrome    jsontext.Value `json:"chrome"`
}

func (s *Server) setChrome(ctx context.Context, p setChromePayload) (any, error) {
	if len(bytes.TrimSpace(p.Chrome)) == 0 {
		return nil, &domain.ValidationError{Field: "chrome", Reason: "Send chrome, on, off or null. Null follows the setting for everyone."}
	}
	choice, err := nullableText(p.Chrome, "chrome", "Chrome must be on, off or null.")
	if err != nil {
		return nil, err
	}
	view, err := s.opts.Roster.SetChrome(ctx, p.PersonaID, choice)
	if err != nil {
		return nil, err
	}
	return s.detailOf(ctx, view), nil
}

type setRuntimePayload struct {
	PersonaID string `json:"persona_id"`
	Runtime   string `json:"runtime"`
}

func (s *Server) setRuntime(ctx context.Context, p setRuntimePayload) (any, error) {
	view, err := s.opts.Roster.SetRuntime(ctx, p.PersonaID, p.Runtime)
	if err != nil {
		return nil, err
	}
	return s.detailOf(ctx, view), nil
}

type setRuntimeAllPayload struct {
	Runtime string `json:"runtime"`
}

type runtimeAllResponse struct {
	Runtime string `json:"runtime"`
	Moved   int    `json:"moved"`
}

func (s *Server) setRuntimeAll(ctx context.Context, p setRuntimeAllPayload) (any, error) {
	kind, err := domain.ParseRuntimeKind(p.Runtime)
	if err != nil {
		return nil, err
	}
	if _, err := s.opts.Settings.Set(ctx, string(domain.LiveDefaultRuntime), new(string(kind))); err != nil {
		return nil, err
	}
	moved, err := s.opts.Roster.SetRuntimeAll(ctx, p.Runtime)
	if err != nil {
		return nil, err
	}
	return runtimeAllResponse{Runtime: string(kind), Moved: moved}, nil
}

func nullableText(raw jsontext.Value, field, reason string) (*string, error) {
	if trimmed := bytes.TrimSpace(raw); len(trimmed) == 0 || string(trimmed) == "null" {
		return nil, nil
	}
	var text string
	if err := json.Unmarshal(raw, &text); err != nil {
		return nil, &domain.ValidationError{Field: field, Reason: reason}
	}
	return &text, nil
}

func (s *Server) setModel(ctx context.Context, p setModelPayload) (any, error) {
	if len(bytes.TrimSpace(p.Tier)) == 0 && len(bytes.TrimSpace(p.Model)) == 0 {
		return nil, &domain.ValidationError{Field: "tier", Reason: "Send tier (fast, deep or null) or model (a model name or null). Null follows the role's setting."}
	}
	tier, err := nullableText(p.Tier, "tier", "The tier must be fast, deep or null.")
	if err != nil {
		return nil, err
	}
	name, err := nullableText(p.Model, "model", "The model must be a model name or null.")
	if err != nil {
		return nil, err
	}
	view, err := s.opts.Roster.SetModel(ctx, p.PersonaID, tier, name)
	if err != nil {
		return nil, err
	}
	return s.detailOf(ctx, view), nil
}

func (s *Server) setMemory(ctx context.Context, p setMemoryPayload) (any, error) {
	if p.NotesEnabled == nil && p.Proposals == nil {
		return nil, &domain.ValidationError{Field: "notes_enabled", Reason: "Send notes_enabled or notes_proposals, true or false."}
	}
	view, err := s.opts.Roster.SetNotes(ctx, p.PersonaID, p.NotesEnabled, p.Proposals)
	if err != nil {
		return nil, err
	}
	return s.detailOf(ctx, view), nil
}
