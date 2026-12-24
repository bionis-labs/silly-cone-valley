package httpapi

import (
	"cmp"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
)

const heartbeatEvery = 15 * time.Second

type eventEnvelope struct {
	Seq  uint64 `json:"seq"`
	Type string `json:"type"`
	V    int    `json:"v"`
	At   string `json:"at"`
	Data any    `json:"data"`
}

type personaCreatedData struct {
	PersonaID string `json:"persona_id"`
	Name      string `json:"name"`
	Role      string `json:"role"`
	Custom    bool   `json:"custom"`
}

type personaDismissedData struct {
	PersonaID string `json:"persona_id"`
}

type personaRehiredData struct {
	PersonaID string `json:"persona_id"`
	Name      string `json:"name"`
	Role      string `json:"role"`
	Custom    bool   `json:"custom"`
}

type personaRoleChangedData struct {
	PersonaID string `json:"persona_id"`
	From      string `json:"from"`
	To        string `json:"to"`
}

type personaBriefSetData struct {
	PersonaID string `json:"persona_id"`
}

type personaTitleSetData struct {
	PersonaID string  `json:"persona_id"`
	JobTitle  *string `json:"title"`
}

type personaPropsSetData struct {
	PersonaID string   `json:"persona_id"`
	DeskProps []string `json:"props"`
}

type personaModelSetData struct {
	PersonaID string  `json:"persona_id"`
	From      *string `json:"from"`
	To        *string `json:"to"`
	FromModel *string `json:"from_model,omitempty"`
	Model     *string `json:"model,omitempty"`
}

type personaSetupSetData struct {
	PersonaID string `json:"persona_id"`
	OwnSetup  bool   `json:"own_setup"`
}

type personaChromeSetData struct {
	PersonaID string  `json:"persona_id"`
	Chrome    *string `json:"chrome"`
}

func chromeRef(choice domain.ChromeChoice) *string {
	if choice == domain.ChromeDefault {
		return nil
	}
	return new(string(choice))
}

type personaRuntimeSetData struct {
	PersonaID string `json:"persona_id"`
	Runtime   string `json:"runtime"`
}

type personaMemorySetData struct {
	PersonaID    string `json:"persona_id"`
	NotesEnabled bool   `json:"notes_enabled"`
	Proposals    bool   `json:"proposals"`
}

type personaDeskSetData struct {
	PersonaID string  `json:"persona_id"`
	From      *string `json:"from"`
	To        *string `json:"to"`
}

type personaUpdatedData struct {
	PersonaID string `json:"persona_id"`
	From      string `json:"from"`
	To        string `json:"to"`
}

type conversationData struct {
	PersonaID string `json:"persona_id"`
	Session   string `json:"session"`
}

type messageQueuedData struct {
	PersonaID string `json:"persona_id"`
	MessageID string `json:"message_id"`
	Text      string `json:"text"`
}

type messageDeliveredData struct {
	PersonaID string `json:"persona_id"`
	MessageID string `json:"message_id"`
	RunID     string `json:"run_id"`
}

type goalSuggestedData struct {
	PersonaID    string `json:"persona_id"`
	SuggestionID string `json:"suggestion_id"`
	Brief        string `json:"brief"`
	From         string `json:"from,omitempty"`
	ProjectID    string `json:"project_id,omitempty"`
}

type suggestionResolvedData struct {
	PersonaID    string `json:"persona_id"`
	SuggestionID string `json:"suggestion_id"`
	Outcome      string `json:"outcome"`
	GoalID       string `json:"goal_id"`
}

type personaSendHomePendingData struct {
	PersonaID string `json:"persona_id"`
}

type personaSendHomeDroppedData struct {
	PersonaID string `json:"persona_id"`
	Reason    string `json:"reason"`
}

type personaRolePendingData struct {
	PersonaID string `json:"persona_id"`
	Role      string `json:"role"`
}

type personaRoleDroppedData struct {
	PersonaID string `json:"persona_id"`
	Reason    string `json:"reason"`
}

type personaHostSwapPendingData struct {
	PersonaID   string `json:"persona_id"`
	OldHostRole string `json:"old_host_role"`
}

type personaHostSwapDroppedData struct {
	PersonaID string `json:"persona_id"`
	Reason    string `json:"reason"`
	Note      string `json:"note"`
}

func deskRef(d domain.DeskID) *string {
	if d == "" {
		return nil
	}
	return new(d.String())
}

func tierRef(t domain.ModelTier) *string {
	if !t.Set() {
		return nil
	}
	return new(t.String())
}

func modelRef(m domain.Model) *string {
	if !m.Set() {
		return nil
	}
	return new(m.String())
}

func personaEventData(event domain.Event) (any, bool) {
	switch ev := event.(type) {
	case domain.PersonaCreated:
		return personaCreatedData{PersonaID: ev.PersonaID.String(), Name: ev.Name.String(), Role: ev.Role.String(), Custom: !domain.IsPack(ev.PersonaID)}, true
	case domain.PersonaDismissed:
		return personaDismissedData{PersonaID: ev.PersonaID.String()}, true
	case domain.PersonaRehired:
		return personaRehiredData{PersonaID: ev.PersonaID.String(), Name: ev.Name.String(), Role: ev.Role.String(), Custom: !domain.IsPack(ev.PersonaID)}, true
	case domain.PersonaRoleChanged:
		return personaRoleChangedData{PersonaID: ev.PersonaID.String(), From: ev.From.String(), To: ev.To.String()}, true
	case domain.PersonaBriefSet:
		return personaBriefSetData{PersonaID: ev.PersonaID.String()}, true
	case domain.PersonaLookSet:
		return personaLookSetData{PersonaID: ev.PersonaID.String(), Look: lookDTOOf(ev.Look)}, true
	case domain.PersonaTitleSet:
		return personaTitleSetData{PersonaID: ev.PersonaID.String(), JobTitle: titleRef(ev.JobTitle)}, true
	case domain.PersonaPropsSet:
		return personaPropsSetData{PersonaID: ev.PersonaID.String(), DeskProps: append([]string{}, ev.DeskProps.IDs()...)}, true
	case domain.PersonaDeskSet:
		return personaDeskSetData{PersonaID: ev.PersonaID.String(), From: deskRef(ev.From), To: deskRef(ev.To)}, true
	case domain.PersonaModelSet:
		return personaModelSetData{PersonaID: ev.PersonaID.String(), From: tierRef(ev.From), To: tierRef(ev.To), FromModel: modelRef(ev.FromName), Model: modelRef(ev.Name)}, true
	case domain.PersonaMemorySet:
		return personaMemorySetData{PersonaID: ev.PersonaID.String(), NotesEnabled: ev.NotesEnabled, Proposals: ev.Proposals}, true
	case domain.PersonaRuntimeSet:
		return personaRuntimeSetData{PersonaID: ev.PersonaID.String(), Runtime: string(ev.Runtime)}, true
	case domain.PersonaChromeSet:
		return personaChromeSetData{PersonaID: ev.PersonaID.String(), Chrome: chromeRef(ev.Chrome)}, true
	case domain.PersonaSetupSet:
		return personaSetupSetData{PersonaID: ev.PersonaID.String(), OwnSetup: ev.OwnSetup}, true
	case domain.PersonaSendHomePending:
		return personaSendHomePendingData{PersonaID: ev.PersonaID.String()}, true
	case domain.PersonaSendHomeDropped:
		return personaSendHomeDroppedData{PersonaID: ev.PersonaID.String(), Reason: ev.Reason.String()}, true
	case domain.PersonaRolePending:
		return personaRolePendingData{PersonaID: ev.PersonaID.String(), Role: ev.Role.String()}, true
	case domain.PersonaRoleDropped:
		return personaRoleDroppedData{PersonaID: ev.PersonaID.String(), Reason: ev.Reason.String()}, true
	case domain.PersonaHostSwapPending:
		return personaHostSwapPendingData{PersonaID: ev.PersonaID.String(), OldHostRole: ev.OldHostRole.String()}, true
	case domain.PersonaHostSwapDropped:
		return personaHostSwapDroppedData{PersonaID: ev.PersonaID.String(), Reason: ev.Reason.String(), Note: ev.Note}, true
	case domain.PersonaUpdated:
		return personaUpdatedData{PersonaID: ev.PersonaID.String(), From: ev.From.String(), To: ev.To.String()}, true
	case domain.ConversationStarted:
		return conversationData{PersonaID: ev.PersonaID.String(), Session: ev.Session.String()}, true
	case domain.ConversationEnded:
		return conversationData{PersonaID: ev.PersonaID.String(), Session: ev.Session.String()}, true
	case domain.MessageQueued:
		return messageQueuedData{PersonaID: ev.PersonaID.String(), MessageID: ev.MessageID.String(), Text: ev.Text}, true
	case domain.GoalSuggested:
		return goalSuggestedData{PersonaID: ev.PersonaID.String(), SuggestionID: ev.SuggestionID.String(), Brief: ev.Brief, From: ev.From.String(), ProjectID: string(ev.ProjectID)}, true
	case domain.SuggestionResolved:
		return suggestionResolvedData{PersonaID: ev.PersonaID.String(), SuggestionID: ev.SuggestionID.String(), Outcome: string(ev.Outcome), GoalID: string(ev.GoalID)}, true
	case domain.MessageDelivered:
		return messageDeliveredData{PersonaID: ev.PersonaID.String(), MessageID: ev.MessageID.String(), RunID: ev.RunID.String()}, true
	}
	return nil, false
}

var eventDataFamilies = []func(domain.Event) (any, bool){personaEventData, runEventData, workEventData, goalEventData, roomEventData, proposalEventData, askEventData, shareEventData, progressEventData, confirmationEventData, settingsEventData, ownerEventData, snoozeEventData, scheduleEventData}

func envelopeOf(e feed.Entry) (eventEnvelope, error) {
	env := eventEnvelope{Seq: e.Seq, Type: e.Event.EventName(), V: 1, At: e.Event.OccurredAt().UTC().Format(time.RFC3339Nano)}
	for _, family := range eventDataFamilies {
		if data, ok := family(e.Event); ok {
			env.Data = data
			return env, nil
		}
	}
	return eventEnvelope{}, fmt.Errorf("httpapi: no wire shape for event %q", env.Type)
}

type sseWriter struct {
	mu sync.Mutex
	w  http.ResponseWriter
	rc *http.ResponseController
}

func (s *sseWriter) write(frame string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := fmt.Fprint(s.w, frame); err != nil {
		return err
	}
	return s.rc.Flush()
}

func afterFrom(r *http.Request) (uint64, error) {
	raw := cmp.Or(r.Header.Get("Last-Event-ID"), r.URL.Query().Get("after"))
	if raw == "" {
		return 0, nil
	}
	return strconv.ParseUint(raw, 10, 64)
}

func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	after, err := afterFrom(r)
	if err != nil {
		s.problem(w, http.StatusBadRequest, "invalid", "after must be a sequence number")
		return
	}
	out, stop, ok := s.openStream(w)
	if !ok {
		return
	}
	defer stop()

	err = s.opts.Feed.Stream(r.Context(), after, func(e feed.Entry) error {
		env, err := envelopeOf(e)
		if err != nil {
			s.opts.Logger.WarnContext(r.Context(), "event skipped", "seq", e.Seq, "error", err)
			return nil
		}
		data, err := json.Marshal(env)
		if err != nil {
			return err
		}
		return out.write(fmt.Sprintf("id: %d\nevent: %s\ndata: %s\n\n", e.Seq, env.Type, data))
	})
	if errors.Is(err, feed.ErrResync) {
		_ = out.write("event: resync\ndata: {}\n\n")
	}
}

func (s *Server) openStream(w http.ResponseWriter) (out *sseWriter, stop func(), ok bool) {
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	out = &sseWriter{w: w, rc: rc}
	if err := out.write(": connected\n\n"); err != nil {
		return nil, nil, false
	}
	done := make(chan struct{})
	var beating sync.WaitGroup
	beating.Go(func() { s.heartbeat(out, done) })
	return out, func() { close(done); beating.Wait() }, true
}

func (s *Server) heartbeat(out *sseWriter, done <-chan struct{}) {
	t := time.NewTicker(heartbeatEvery)
	defer t.Stop()
	for {
		select {
		case <-done:
			return
		case <-t.C:
			if out.write(": ping\n\n") != nil {
				return
			}
		}
	}
}
