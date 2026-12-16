package thread_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/thread"
	"github.com/bionis-labs/silly-cone-valley/usecases/work"
)

const researchRun = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"

func TestThread_ADetachedRunIsLeftOutOfTheContextMeterAndAChatRunOfTheSamePersonaIsNot(t *testing.T) {
	r := newRig(t)
	reader := newCountingReader(run.RunView{ID: longRun, PersonaID: "laurie"}, run.RunView{ID: researchRun, PersonaID: "laurie", Detached: true})
	reader.add(longRun, feed.Entry{Seq: 1, Event: domain.RunTurnCompleted{Context: 30000}})
	reader.add(researchRun, feed.Entry{Seq: 2, Event: domain.RunTurnCompleted{Context: 90000}})
	r.svc.WithReader(reader, reader)

	view, err := r.svc.Thread(t.Context(), "laurie")

	require.NoError(t, err)
	require.Equal(t, 30000, view.Context, "the newer, bigger research run does not move her meter")
}

func TestThread_APersonaWhoseOnlyRunIsDetachedHasNoMeterReadingAtAll(t *testing.T) {
	r := newRig(t)
	reader := newCountingReader(run.RunView{ID: researchRun, PersonaID: "laurie", Detached: true})
	reader.add(researchRun, feed.Entry{Seq: 2, Event: domain.RunTurnCompleted{Context: 90000}})
	r.svc.WithReader(reader, reader)

	view, err := r.svc.Thread(t.Context(), "laurie")

	require.NoError(t, err)
	require.Zero(t, view.Context)
}

func TestThread_TheEnginesResearchPromptIsNotShownAsAMessageOfTheOwner(t *testing.T) {
	r := newRig(t)
	reader := newCountingReader(run.RunView{ID: researchRun, PersonaID: "laurie", Detached: true})
	reader.add(researchRun,
		said(1, researchRun, domain.RoleOwner, work.ResearchPromptMarker+"\nYou are doing a research task."),
		said(2, researchRun, domain.RoleAssistant, "I will answer from what I know."),
		said(3, researchRun, domain.RoleOwner, "a real message of the owner"),
	)
	r.svc.WithReader(reader, reader)

	view, err := r.svc.Thread(t.Context(), "laurie")

	require.NoError(t, err)
	var texts []string
	for _, item := range view.Items {
		if item.Kind == thread.ItemOwner || item.Kind == thread.ItemPersona {
			texts = append(texts, item.Text)
		}
	}
	require.Equal(t, []string{"I will answer from what I know.", "a real message of the owner"}, texts)
}
