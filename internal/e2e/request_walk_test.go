package e2e_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
)

const requestCall = `fake:mcponce work_request {"what":"Redo the header so it reads on a phone","why":"I cannot judge spacing","role":"ux"}`

func (f *floor) hostRequests(t *testing.T) []string {
	t.Helper()
	host, err := f.store.Get(t.Context(), "erlich")
	require.NoError(t, err)
	var ids []string
	for _, g := range host.Suggestions() {
		if g.From != "" {
			ids = append(ids, g.ID.String())
		}
	}
	return ids
}

func TestRequestWalk_ABuilderAsksTheHostForWorkTheOwnerTakesItUpAndTheBuilderIsTold(t *testing.T) {
	t.Parallel()
	f := newFloor(t, []floorTask{{key: "x"}})
	f.b.Schedule.Kick()
	first := f.awaitLive(t, "x")
	require.NoError(t, f.b.Run.Send(t.Context(), first.Run, requestCall))

	var ids []string
	eventually.Until(t, func() bool {
		ids = f.hostRequests(t)
		return len(ids) == 1
	}, time.Minute, 20*time.Millisecond, "the host holds the request")
	host, err := f.store.Get(t.Context(), "erlich")
	require.NoError(t, err)
	card := host.Suggestions()[0]
	require.Equal(t, first.Persona, card.From.String())
	require.Equal(t, f.project, string(card.Project))
	require.Contains(t, card.Brief.String(), "Redo the header so it reads on a phone")
	require.Contains(t, card.Brief.String(), "Wanted: ux.")

	_, err = f.b.Suggestion.Accept(t.Context(), "erlich", ids[0], f.project)
	require.NoError(t, err)

	eventually.Until(t, func() bool {
		texts, _ := f.runTexts(t, first.Run)
		return hasText(texts, "The owner took up your request")
	}, time.Minute, 20*time.Millisecond, "the builder is told")
	require.Empty(t, f.hostRequests(t))
	texts, _ := f.runTexts(t, first.Run)
	require.Equal(t, 1, messagesStarting(texts, "The owner took up your request"), "the builder is told once")
}

func TestRequestWalk_ADismissedRequestTellsTheBuilderToCarryOn(t *testing.T) {
	t.Parallel()
	f := newFloor(t, []floorTask{{key: "x"}})
	f.b.Schedule.Kick()
	first := f.awaitLive(t, "x")
	require.NoError(t, f.b.Run.Send(t.Context(), first.Run, requestCall))
	var ids []string
	eventually.Until(t, func() bool {
		ids = f.hostRequests(t)
		return len(ids) == 1
	}, time.Minute, 20*time.Millisecond, "the host holds the request")

	require.NoError(t, f.b.Suggestion.Dismiss(t.Context(), "erlich", ids[0]))

	eventually.Until(t, func() bool {
		texts, _ := f.runTexts(t, first.Run)
		return hasText(texts, "The owner did not take up your request")
	}, time.Minute, 20*time.Millisecond, "the builder is told")
}
