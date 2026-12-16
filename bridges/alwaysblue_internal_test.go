package bridges

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
)

func TestAlwaysBluePeople_ACastMemberNobodyHiredIsNotOnTheFloor(t *testing.T) {
	people := alwaysBluePeople{roster: roster.New(memory.NewStore(), time.Now)}

	known, err := people.Known(t.Context(), "dinesh")

	require.NoError(t, err)
	require.False(t, known)
	require.True(t, domain.IsPack("dinesh"), "dinesh is in the cast, and that alone is not enough")
}

func TestAlwaysBluePeople_SomeoneOnTheRosterIsKnown(t *testing.T) {
	service := roster.New(memory.NewStore(), time.Now)
	_, err := service.Add(t.Context(), roster.AddInput{ID: "celeste", Name: "Celeste", Role: "pm"})
	require.NoError(t, err)

	known, err := alwaysBluePeople{roster: service}.Known(t.Context(), "celeste")

	require.NoError(t, err)
	require.True(t, known)
}
