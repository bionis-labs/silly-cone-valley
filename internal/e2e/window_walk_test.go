package e2e_test

import (
	"bufio"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
)

func argumentLists(t *testing.T, path string) [][]string {
	t.Helper()
	file, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil
	}
	require.NoError(t, err)
	defer file.Close()
	var lists [][]string
	scanner := bufio.NewScanner(file)
	scanner.Buffer(nil, 1<<20)
	for scanner.Scan() {
		var args []string
		require.NoError(t, json.Unmarshal(scanner.Bytes(), &args))
		lists = append(lists, args)
	}
	return lists
}

func TestWindowWalk_ARunResumedAfterAnEngineRestartStillGetsItsCompactionWindow(t *testing.T) {
	t.Parallel()
	argsFile := filepath.Join(t.TempDir(), "args.jsonl")
	w := newTaskWorldOn(t, true, "SCV_FAKE_CLAUDE=args", "SCV_FAKE_ARGS_FILE="+argsFile)
	w.cfg.Windows.Builder = 200000
	w.restart(t)
	started := w.start(t)
	eventually.Until(t, func() bool { return len(argumentLists(t, argsFile)) == 1 }, time.Minute, 50*time.Millisecond, "the first start reports its arguments")
	first := argumentLists(t, argsFile)[0]
	require.Equal(t, "200000", first[slices.Index(first, "--autocompact")+1])

	w.restart(t)
	_, err := w.b.Run.Resume(t.Context(), started.Run)
	require.NoError(t, err)
	eventually.Until(t, func() bool { return len(argumentLists(t, argsFile)) == 2 }, time.Minute, 50*time.Millisecond, "the resumed run reports its arguments")
	resumed := argumentLists(t, argsFile)[1]

	require.Contains(t, resumed, "--resume")
	at := slices.Index(resumed, "--autocompact")
	require.GreaterOrEqual(t, at, 0, "the resumed run keeps the window it started with")
	require.Equal(t, "200000", resumed[at+1])
}
