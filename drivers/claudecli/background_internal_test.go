package claudecli

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

func TestTranslate_TheBackgroundListLeavesOutWhatClaudeCodeRunsForItself(t *testing.T) {
	raw := `{"type":"system","subtype":"background_tasks_changed","tasks":[{"task_id":"b1","description":"Serve","start_time":1000},{"task_id":"b2","ambient":true}]}`

	events := translate(line{Type: "system", Subtype: "background_tasks_changed"}, []byte(raw))

	require.Len(t, events, 1)
	work := events[0].(run.BackgroundChanged).Work
	require.Len(t, work, 1)
	require.Equal(t, domain.BackgroundWork{ID: "b1", Description: "Serve", StartedAt: work[0].StartedAt}, work[0])
	require.EqualValues(t, 1000, work[0].StartedAt.UnixMilli())
}

func TestNoteRead_AMessageCountsAsReadAtTheFirstReplyAfterAToolAnswered(t *testing.T) {
	s := &session{unread: unreadSent}
	for _, step := range []struct {
		line line
		want unread
	}{
		{line{Type: "assistant"}, unreadSent},
		{line{Type: "user", Parent: "toolu_sub"}, unreadSent},
		{line{Type: "user"}, unreadHanded},
		{line{Type: "assistant", Parent: "toolu_sub"}, unreadHanded},
		{line{Type: "assistant"}, unreadNone},
		{line{Type: "user"}, unreadNone},
	} {
		s.noteRead(step.line)
		require.Equal(t, step.want, s.unread, "%+v", step.line)
	}
}

func TestMarkInit_ATurnClaudeCodeStartsByItselfCanBeInterrupted(t *testing.T) {
	s := &session{}

	s.markInit()

	require.NotNil(t, s.currentTurn())
	zero := 0
	s.finishTurn(&zero)
	require.Nil(t, s.currentTurn())
	require.Zero(t, s.inflight)
}
