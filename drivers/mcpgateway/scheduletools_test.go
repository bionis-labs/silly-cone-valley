package mcpgateway_test

import (
	"context"
	"encoding/json/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/schedules"
)

const (
	shopID   = "5b0b6a3e-9d8b-4a55-9b1a-1d3f0a1c2b10"
	firstID  = "5b0b6a3e-9d8b-4a55-9b1a-1d3f0a1c2b11"
	secondID = "5b0b6a3e-9d8b-4a55-9b1a-1d3f0a1c2b12"
)

var deskNow = time.Date(2026, 12, 24, 10, 0, 0, 0, time.Local)

type stubDesk struct {
	stored  []domain.Schedule
	notes   []domain.ScheduleNote
	owner   bool
	demoted bool
	reading domain.ScheduleReading
	readErr error
}

func newStubDesk() *stubDesk { return &stubDesk{owner: true} }

func (d *stubDesk) SignalsFolder() string { return "/scratch/signals" }

func (d *stubDesk) entry(s domain.Schedule) schedules.Entry {
	return schedules.Entry{Schedule: s, NextAt: s.Next(deskNow, time.Local)}
}

func (d *stubDesk) List(context.Context) (schedules.List, error) {
	var list schedules.List
	for _, s := range d.stored {
		list.Entries = append(list.Entries, d.entry(s))
	}
	return list, nil
}

func (d *stubDesk) at(id string) int {
	return slices.IndexFunc(d.stored, func(s domain.Schedule) bool { return s.ID().String() == id })
}

func (d *stubDesk) Save(_ context.Context, id string, in domain.ScheduleInput, by domain.ScheduleMaker) (schedules.Entry, error) {
	spec, err := domain.ParseSchedule(in)
	if err != nil {
		return schedules.Entry{}, err
	}
	if id != "" {
		i := d.at(id)
		d.stored[i], _ = d.stored[i].Edit(spec, by, deskNow)
		return d.entry(d.stored[i]), nil
	}
	s, _ := domain.NewSchedule([]domain.ScheduleID{firstID, secondID}[len(d.stored)], spec, by, deskNow)
	d.stored = append(d.stored, s)
	return d.entry(s), nil
}

func (d *stubDesk) Preview(context.Context, domain.ScheduleInput) (domain.ScheduleReading, error) {
	return d.reading, d.readErr
}

func (d *stubDesk) Remove(_ context.Context, id string) error {
	i := d.at(id)
	d.stored = slices.Delete(d.stored, i, i+1)
	return nil
}

func (d *stubDesk) IsHost(_ context.Context, persona domain.PersonaID) bool {
	return !d.demoted && persona == "richard"
}

func (d *stubDesk) OwnerAsked(domain.PersonaID) bool { return d.owner }

func (d *stubDesk) Note(_ context.Context, note domain.ScheduleNote) error {
	d.notes = append(d.notes, note)
	return nil
}

func (d *stubDesk) Projects(context.Context) ([]domain.Project, error) {
	name, err := domain.ParseName("Shop")
	return []domain.Project{domain.RestoreProject(domain.ProjectSnapshot{ID: shopID, Name: name})}, err
}

type keeperPersona struct {
	stubPersona
	persona domain.PersonaID
}

func (p *keeperPersona) Identity() (domain.PersonaID, domain.RunID) {
	if p.persona != "" {
		return p.persona, "run-chat"
	}
	return "richard", "run-chat"
}

func keeperRig(t *testing.T) (*stubDesk, func(tool, args string) (string, bool)) {
	t.Helper()
	box, client, _ := toolboxRig(t)
	desk := newStubDesk()
	box.WithSchedules(desk)
	access, err := box.OpenPersona(t.Context(), "run-chat", &keeperPersona{})
	require.NoError(t, err)
	token := tokenOf(t, access)
	return desk, func(tool, args string) (string, bool) {
		_, body := call(client, token, tool, args)
		result := body["result"].(map[string]any)
		failed, _ := result["isError"].(bool)
		return result["content"].([]any)[0].(map[string]any)["text"].(string), failed
	}
}

const weekly = `{"name":"Weekly summary","days":["fri"],"time":"16:00","action":"tell","instructions":"Summarise the week."}`

func TestScheduleSave_AnswersInWordsAndPutsACardInTheChat(t *testing.T) {
	desk, use := keeperRig(t)

	text, failed := use("schedule_save", weekly)

	require.False(t, failed, text)
	require.Contains(t, text, `Made "Weekly summary" (id `+firstID+`).`)
	require.Contains(t, text, "Every Friday at 16:00, next on Fri 25 Dec at 16:00 (this Mac's time).")
	require.Contains(t, text, "It sends you a message.")
	require.Equal(t, []domain.ScheduleNote{{ScheduleID: firstID, Persona: "richard", Run: "run-chat", Change: domain.ScheduleMade, Name: "Weekly summary"}}, desk.notes)
}

func TestScheduleSave_SaysWhatEachRuleReadsAndThatAMissingFileIsFine(t *testing.T) {
	desk, use := keeperRig(t)
	desk.reading = domain.ScheduleReading{Rules: []domain.RuleReading{{Value: 0, Known: true}}}

	text, failed := use("schedule_save", `{"name":"Errors","every":15,"path":"/scratch/signals/e.jsonl","rules":[{"measure":"count","where":"level=error","operator":">=","number":3}],"action":"goal","project":"shop","instructions":"Fix them."}`)

	require.False(t, failed, text)
	require.Contains(t, text, "Every 15 minutes, next on ")
	require.Contains(t, text, "It starts a goal in Shop.")
	require.Contains(t, text, "count where level=error (asked >= 3): 0")
	require.Contains(t, text, "The file has no lines now; a file that is not there yet reads the same way.")
	require.Contains(t, text, "It runs once, then again only after the rules have stopped holding.")
	require.Equal(t, domain.ProjectID(shopID), desk.stored[0].Spec().Project())
}

func TestScheduleSave_ARuleThatCannotBeReadMakesNothing(t *testing.T) {
	desk, use := keeperRig(t)
	desk.readErr = &domain.ValidationError{Field: "rules[0].where", Reason: "is not a query: a quote is not closed"}

	text, failed := use("schedule_save", `{"name":"Errors","every":15,"path":"/scratch/signals/e.jsonl","rules":[{"measure":"count","where":"a=b","operator":">=","number":3}],"action":"tell","instructions":"Look."}`)

	require.True(t, failed)
	require.Equal(t, "rules[0].where: is not a query: a quote is not closed", text)
	require.Empty(t, desk.stored)
	require.Empty(t, desk.notes)
}

func TestScheduleSave_AWrongInputSaysWhatIsAllowed(t *testing.T) {
	_, use := keeperRig(t)

	text, failed := use("schedule_save", `{"name":"x","every":9999,"action":"tell","instructions":"y"}`)
	require.True(t, failed)
	require.Contains(t, text, "every: is 1 to 1440 minutes")

	text, failed = use("schedule_save", `{"name":"x","every":5,"action":"goal","project":"Blog","instructions":"y"}`)
	require.True(t, failed)
	require.Equal(t, `project: no project is named "Blog": the projects are Shop`, text)
}

func TestScheduleTools_ChangingAndRemovingSayWhatWasThere(t *testing.T) {
	desk, use := keeperRig(t)
	spec, err := domain.ParseSchedule(domain.ScheduleInput{Name: "Mine", Every: 30, Action: "tell", Instructions: "Look at the board."})
	require.NoError(t, err)
	owned, _ := domain.NewSchedule(firstID, spec, domain.ScheduleByOwner, deskNow)
	desk.stored = []domain.Schedule{owned}

	text, failed := use("schedule_save", `{"id":"`+firstID+`","name":"Mine","every":60,"action":"tell","instructions":"Look at the board."}`)
	require.False(t, failed, text)
	require.Contains(t, text, `Before: "Mine": Every 30 minutes; then tells the host: Look at the board.`)

	text, failed = use("schedule_remove", `{"id":"`+firstID+`"}`)
	require.False(t, failed, text)
	require.Equal(t, `Removed "Mine". It was: "Mine": Every 60 minutes; then tells the host: Look at the board.`, text)
	require.Empty(t, desk.stored)
	require.Equal(t, domain.ScheduleRemoval, desk.notes[1].Change)
}

func TestScheduleTools_OnlyTheOwnersTurnMayChangeThemAndOnlyTheHost(t *testing.T) {
	desk, use := keeperRig(t)
	_, failed := use("schedule_save", weekly)
	require.False(t, failed)

	desk.owner = false
	for _, c := range [][2]string{{"schedule_save", weekly}, {"schedule_remove", `{"id":"` + firstID + `"}`}} {
		text, failed := use(c[0], c[1])
		require.True(t, failed)
		require.Contains(t, text, "did not start with the owner's own message")
	}
	text, failed := use("schedules_read", `{}`)
	require.False(t, failed, text)

	desk.owner, desk.demoted = true, true
	for _, c := range [][2]string{{"schedules_read", `{}`}, {"schedule_save", weekly}, {"schedule_remove", `{"id":"` + firstID + `"}`}} {
		text, failed := use(c[0], c[1])
		require.True(t, failed)
		require.Equal(t, "Only the host keeps schedules, and you are no longer the host.", text)
	}
	require.Len(t, desk.stored, 1)
}

func TestSchedulesRead_GivesADefinitionThatSavesBack(t *testing.T) {
	desk, use := keeperRig(t)
	_, failed := use("schedule_save", weekly)
	require.False(t, failed)

	text, failed := use("schedules_read", `{}`)

	require.False(t, failed, text)
	require.Contains(t, text, "Signals folder: /scratch/signals")
	require.Contains(t, text, "Made by the host. State: waiting.")
	_, rest, found := strings.Cut(text, "Definition: ")
	require.True(t, found)
	definition, _, _ := strings.Cut(rest, "\n")
	var back map[string]any
	require.NoError(t, json.Unmarshal([]byte(definition), &back))
	require.Equal(t, firstID, back["id"])
	_, failed = use("schedule_save", definition)
	require.False(t, failed)
	require.Len(t, desk.stored, 1)
}
