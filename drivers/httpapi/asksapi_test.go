package httpapi_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/asks"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/thread"
)

type askPlaces struct{}

func (askPlaces) OriginOf(_ context.Context, run domain.RunID) (domain.AskOrigin, error) {
	return domain.AskOrigin{Persona: "dinesh", Run: run, In: domain.AskedInConversation}, nil
}

func (askPlaces) Standing(context.Context, domain.AskOrigin) (asks.Standing, error) {
	return asks.Standing{Open: true}, nil
}

type askRecipients struct {
	runs    *run.Service
	threads *thread.Service
}

func (askRecipients) OnFloor(context.Context, domain.PersonaID) (bool, error) { return true, nil }

func (r askRecipients) LiveOf(ctx context.Context, persona domain.PersonaID) (run.LiveRun, bool, error) {
	return r.runs.LiveOf(ctx, persona)
}

func (r askRecipients) SendToRun(ctx context.Context, _ domain.PersonaID, id domain.RunID, text string, _ bool) error {
	return r.runs.Send(ctx, id.String(), text)
}

func (r askRecipients) SendToConversation(ctx context.Context, persona domain.PersonaID, text string, _ bool) (domain.RunID, error) {
	sent, err := r.threads.Send(ctx, persona.String(), text)
	return domain.RunID(sent.RunID), err
}

func (askRecipients) Colleague(_ context.Context, id domain.PersonaID) (asks.Colleague, error) {
	return asks.Colleague{ID: id, Name: id.String(), Role: domain.RoleBuilder}, nil
}

func (askRecipients) Colleagues(context.Context, domain.Role) ([]asks.Colleague, error) {
	return nil, nil
}

func (askRecipients) Board(context.Context, string) (string, error) { return "", nil }

func (askRecipients) HandTo(context.Context, domain.PersonaID, string) (domain.RunID, bool, error) {
	return "", false, nil
}

type askShape struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	PersonaID string `json:"persona_id"`
	AskedIn   string `json:"asked_in"`
	Body      struct {
		Questions []struct {
			Header      string   `json:"header"`
			Recommended []string `json:"recommended"`
		} `json:"questions"`
	} `json:"body"`
	Blocking bool   `json:"blocking"`
	State    string `json:"state"`
	GoesTo   string `json:"goes_to"`
	Answer   *struct {
		Answers []struct {
			Picked []string `json:"picked"`
			Other  string   `json:"other"`
		} `json:"answers"`
		Note string `json:"note"`
	} `json:"answer"`
	WithdrawnReason string `json:"withdrawn_reason"`
	Delivery        struct {
		State string `json:"state"`
	} `json:"delivery"`
}

type asksShape struct {
	AsOfSeq      uint64     `json:"as_of_seq"`
	Open         []askShape `json:"open"`
	PastDeadline []askShape `json:"past_deadline"`
	Recent       []askShape `json:"recent"`
}

type needShape struct {
	Key    string `json:"key"`
	Kind   string `json:"kind"`
	Detail string `json:"detail"`
	Href   string `json:"href"`
}

func (h *harness) askAs(t *testing.T, blocking bool) string {
	t.Helper()
	in := domain.AskInput{Kind: domain.AskQuestion, Blocking: blocking, Body: domain.AskBody{Items: []domain.AskItem{{
		Header: "Database", Question: "Which database for the cache?", Recommended: []string{"SQLite"},
		Options: []domain.AskOption{{Label: "SQLite", Description: "One file."}, {Label: "Postgres", Description: "Already running."}},
	}}}}
	text, err := h.asks.Ask(t.Context(), domain.RunID(fmt.Sprintf("run-%v", blocking)), in)
	require.NoError(t, err)
	list := h.asksList(t)
	for _, a := range list.Open {
		if a.Blocking == blocking {
			require.Contains(t, text, a.ID)
			return a.ID
		}
	}
	t.Fatalf("the ask is not listed: %s", text)
	return ""
}

func (h *harness) asksList(t *testing.T) asksShape {
	t.Helper()
	resp := h.do(t, http.MethodGet, "/api/v1/snapshot/asks", "", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	return decode[asksShape](t, resp)
}

func TestAsks_TheOwnerSeesAQuestionAnswersItOnceAndItLeavesTheNeeds(t *testing.T) {
	h := start(t)
	h.login(t)
	id := h.askAs(t, true)

	list := h.asksList(t)
	require.Len(t, list.Open, 1)
	got := list.Open[0]
	require.Equal(t, "dinesh", got.PersonaID)
	require.Equal(t, "question", got.Kind)
	require.Equal(t, "conversation", got.AskedIn)
	require.Equal(t, []string{"SQLite"}, got.Body.Questions[0].Recommended)
	require.Equal(t, "open", got.State)
	require.Equal(t, "conversation", got.GoesTo)
	require.Equal(t, "none", got.Delivery.State)
	require.Nil(t, got.Answer)
	require.Empty(t, list.PastDeadline)
	require.Empty(t, list.Recent)

	one := h.do(t, http.MethodGet, "/api/v1/snapshot/ask/"+id, "", nil)
	require.Equal(t, http.StatusOK, one.StatusCode)
	require.Equal(t, id, decode[askShape](t, one).ID)

	needs := decode[struct {
		Needs []needShape `json:"needs"`
	}](t, h.do(t, http.MethodGet, "/api/v1/snapshot/needs", "", nil))
	require.Contains(t, needs.Needs, needShape{Key: "ask:" + id, Kind: "ask", Detail: "Dinesh is waiting for your answer.", Href: "#/questions/" + id})

	answered := h.send(t, "ask.answer", fmt.Sprintf(`{"ask_id":%q,"answers":[{"picked":["Postgres"]}],"note":"We run it already."}`, id))
	require.Equal(t, http.StatusOK, answered.StatusCode)
	result := decode[commandResult[askShape]](t, answered).Result
	require.Equal(t, "answered", result.State)
	require.Equal(t, []string{"Postgres"}, result.Answer.Answers[0].Picked)
	require.Equal(t, "We run it already.", result.Answer.Note)

	code, message, _ := h.refusal(t, "ask.answer", fmt.Sprintf(`{"ask_id":%q,"answers":[{"picked":["SQLite"]}]}`, id), http.StatusConflict)
	require.Equal(t, "conflict", code)
	require.Equal(t, "Already answered: Postgres.", message)

	after := h.asksList(t)
	require.Empty(t, after.Open)
	require.Len(t, after.Recent, 1)
	require.Equal(t, "answered", after.Recent[0].State)
}

func TestAsks_TheOwnerDismissesAQuestionAndBadAnswersAreRefusedByName(t *testing.T) {
	h := start(t)
	h.login(t)
	id := h.askAs(t, false)

	code, _, field := h.refusal(t, "ask.answer", fmt.Sprintf(`{"ask_id":%q,"answers":[{"picked":["MySQL"]}]}`, id), http.StatusBadRequest)
	require.Equal(t, "invalid", code)
	require.NotEmpty(t, field)
	code, _, _ = h.refusal(t, "ask.answer", fmt.Sprintf(`{"ask_id":%q,"verdict":"maybe"}`, id), http.StatusBadRequest)
	require.Equal(t, "invalid", code)
	code, _, _ = h.refusal(t, "ask.dismiss", `{"ask_id":"7d0c8a52-9a2e-4f0e-9f4e-3c1b2a0d9e11"}`, http.StatusNotFound)
	require.Equal(t, "not_found", code)

	dismissed := h.send(t, "ask.dismiss", fmt.Sprintf(`{"ask_id":%q,"note":"Not now."}`, id))
	require.Equal(t, http.StatusOK, dismissed.StatusCode)
	require.Equal(t, "dismissed", decode[commandResult[askShape]](t, dismissed).Result.State)

	code, message, _ := h.refusal(t, "ask.dismiss", fmt.Sprintf(`{"ask_id":%q}`, id), http.StatusConflict)
	require.Equal(t, "conflict", code)
	require.Equal(t, "Already dismissed.", message)
}

func TestAsks_AWithdrawnAskCarriesThePersonasReasonAndNoAnswer(t *testing.T) {
	h := start(t)
	h.login(t)
	id := h.askAs(t, false)

	_, err := h.asks.Withdraw(t.Context(), "run-false", id, "Found it in the README.")
	require.NoError(t, err)

	list := h.asksList(t)
	require.Empty(t, list.Open)
	require.Len(t, list.Recent, 1)
	require.Equal(t, "withdrawn", list.Recent[0].State)
	require.Equal(t, "Found it in the README.", list.Recent[0].WithdrawnReason)
	require.Nil(t, list.Recent[0].Answer)
}

type stubAskCards struct{}

func (stubAskCards) Cards(_ context.Context, persona domain.PersonaID) ([]thread.AskCard, error) {
	if persona != "gilfoyle" {
		return nil, nil
	}
	return []thread.AskCard{
		{Seq: 6, Run: "run-1", Ask: "5b0e4c1a-2d3f-4a5b-8c6d-7e8f9a0b1c2d", Kind: "plan", Title: "Move the cache", State: "open"},
		{Seq: 9, Run: "run-2", Ask: "6c1f5d2b-3e4a-4b6c-9d7e-8f9a0b1c2d3e", Kind: "question", Title: "Which store?", State: "answered", To: "reviewer", From: "dinesh"},
	}, nil
}

type threadAskShape struct {
	Items []struct {
		Kind string `json:"kind"`
		Seq  uint64 `json:"seq"`
		Ask  *struct {
			ID    string `json:"id"`
			Kind  string `json:"kind"`
			Title string `json:"title"`
			State string `json:"state"`
			To    string `json:"to"`
			From  string `json:"from"`
		} `json:"ask"`
	} `json:"items"`
}

func TestThread_AnAskMarkerCarriesItsIDKindTitleStateAndColleaguesOnTheWire(t *testing.T) {
	h := start(t)
	h.login(t)

	got := decode[threadAskShape](t, h.do(t, http.MethodGet, "/api/v1/snapshot/thread/gilfoyle", "", nil))

	require.Len(t, got.Items, 2)
	require.Equal(t, "ask", got.Items[0].Kind)
	require.Equal(t, uint64(6), got.Items[0].Seq)
	require.Equal(t, "5b0e4c1a-2d3f-4a5b-8c6d-7e8f9a0b1c2d", got.Items[0].Ask.ID)
	require.Equal(t, "plan", got.Items[0].Ask.Kind)
	require.Equal(t, "Move the cache", got.Items[0].Ask.Title)
	require.Equal(t, "open", got.Items[0].Ask.State)
	require.Empty(t, got.Items[0].Ask.To)
	require.Empty(t, got.Items[0].Ask.From)
	require.Equal(t, "reviewer", got.Items[1].Ask.To)
	require.Equal(t, "dinesh", got.Items[1].Ask.From)
}
