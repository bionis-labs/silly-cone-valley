package e2e_test

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

func everyRun(t *testing.T, runs *run.Service) (run.DeskView, error) {
	t.Helper()
	var all []run.RunView
	for cursor := uint64(0); ; {
		page, err := runs.History(t.Context(), "", cursor, 200)
		require.NoError(t, err)
		all = append(all, page.Runs...)
		if page.Next == 0 {
			break
		}
		cursor = page.Next
	}
	slices.Reverse(all)
	return run.DeskView{Runs: all}, nil
}
