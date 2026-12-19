package run_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

type fakeColours struct {
	colours domain.OwnerColours
	found   bool
	err     error
}

func (f *fakeColours) Colours(context.Context) (domain.OwnerColours, bool, error) {
	return f.colours, f.found, f.err
}

func pickedColours(t *testing.T, primary, accent string) *fakeColours {
	t.Helper()
	colours, err := domain.ParseOwnerColours(primary, accent, "system")
	require.NoError(t, err)
	return &fakeColours{colours: colours, found: true}
}

func TestStartIn_ARegularRunGetsTheColoursTheOwnerPickedLast(t *testing.T) {
	r := newRig(t)
	picked := pickedColours(t, "#e8590c", "#3be3ff")
	r.svc.WithColours(picked)
	req := skilledRequest()
	req.Task.Env = []string{"A=1"}

	_, err := r.svc.StartIn(t.Context(), req)

	require.NoError(t, err)
	assert.Equal(t, []string{"A=1", "SCV_OWNER_PRIMARY=#e8590c", "SCV_OWNER_ACCENT=#3be3ff"}, r.rt.last().spec.Env)
	assert.Equal(t, []string{"A=1"}, req.Task.Env)
}

func TestStartIn_ARunStartsWithoutColoursWhenThereAreNoneToGive(t *testing.T) {
	for name, colours := range map[string]*fakeColours{
		"none picked yet": {},
		"unreadable":      {err: errors.New("disk")},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			r.svc.WithColours(colours)

			_, err := r.svc.StartIn(t.Context(), skilledRequest())

			require.NoError(t, err)
			assert.Equal(t, startRequest().Task.Env, r.rt.last().spec.Env)
		})
	}
}

func TestStartIn_AConfinedRunGetsNoColours(t *testing.T) {
	r := newRig(t)
	r.svc.WithColours(pickedColours(t, "#e8590c", "#3be3ff"))

	_, err := r.svc.StartIn(t.Context(), startRequest())

	require.NoError(t, err)
	assert.Equal(t, startRequest().Task.Env, r.rt.last().spec.Env)
}

var _ run.Colours = (*fakeColours)(nil)
