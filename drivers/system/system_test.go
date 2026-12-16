package system_test

import (
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/drivers/system"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

var _ run.Environment = system.Environment{}

func TestNow_IsTheWallClock(t *testing.T) {
	require.WithinDuration(t, time.Now(), system.New().Now(), time.Second)
}

func TestAfter_FiresOnceTheDurationHasPassed(t *testing.T) {
	started := time.Now()

	<-system.New().After(30 * time.Millisecond)

	require.GreaterOrEqual(t, time.Since(started), 30*time.Millisecond)
}

func TestNewID_IsAUniqueUUID(t *testing.T) {
	env := system.New()
	first, second := env.NewID(), env.NewID()

	_, err := uuid.Parse(first)

	require.NoError(t, err)
	require.NotEqual(t, first, second)
}
