package run

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type checkerStub struct {
	missing map[string]bool
	err     error
}

func (c checkerStub) ModelAvailable(_ context.Context, model string) (bool, error) {
	return !c.missing[model], c.err
}

func TestAvailableClaudeModel_AMissingModelFallsDownTheFamilies(t *testing.T) {
	opus, err := domain.ParseModel("opus")
	require.NoError(t, err)
	cases := []struct {
		name    string
		checker ModelChecker
		want    string
	}{
		{"opus exists", checkerStub{}, "opus"},
		{"opus missing falls to sonnet", checkerStub{missing: map[string]bool{"opus": true}}, "sonnet"},
		{"opus and sonnet missing fall to haiku", checkerStub{missing: map[string]bool{"opus": true, "sonnet": true}}, "haiku"},
		{"nothing exists keeps the chosen model", checkerStub{missing: map[string]bool{"opus": true, "sonnet": true, "haiku": true}}, "opus"},
		{"an inconclusive check keeps the chosen model", checkerStub{missing: map[string]bool{"opus": true}, err: errors.New("offline")}, "opus"},
		{"no checker keeps the chosen model", nil, "opus"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			require.Equal(t, c.want, ClaudeModels(c.checker).Pick(t.Context(), opus).String())
		})
	}
}
