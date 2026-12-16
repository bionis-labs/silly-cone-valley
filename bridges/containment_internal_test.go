package bridges

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type closeRecorder struct{ closed []domain.RunID }

func (c *closeRecorder) Close(id domain.RunID) { c.closed = append(c.closed, id) }

func TestRunObservers_TheTokenOfARunIsClosedWhenItStartsEnding(t *testing.T) {
	box := &closeRecorder{}
	observers := runObservers{toolbox: box}

	observers.RunEnding("run-1")

	require.Equal(t, []domain.RunID{"run-1"}, box.closed)
}
