package e2e_test

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
)

func TestHideWalk_APersonaWithGlobalSkillsLaunchesWithOnlyItsListOnAndTheRestOff(t *testing.T) {
	t.Parallel()
	argsFile := filepath.Join(t.TempDir(), "args.jsonl")
	w := newTaskWorldOn(t, true, "SCV_FAKE_CLAUDE=args", "SCV_FAKE_ARGS_FILE="+argsFile)
	global := filepath.Join(w.cfg.Home, ".claude", "skills")
	elsewhere := filepath.Join(w.cfg.Home, ".agents", "skills")
	names := []string{"grilling", "to-tickets"}
	for i := range 28 {
		names = append(names, fmt.Sprintf("extra-%02d", i))
	}
	require.NoError(t, os.MkdirAll(global, 0o755))
	for _, name := range names {
		require.NoError(t, os.MkdirAll(filepath.Join(elsewhere, name), 0o755))
		require.NoError(t, os.Symlink(filepath.Join(elsewhere, name), filepath.Join(global, name)))
	}

	w.start(t)

	eventually.Until(t, func() bool { return len(argumentLists(t, argsFile)) == 1 }, time.Minute, 50*time.Millisecond, "the run reports its arguments")
	args := argumentLists(t, argsFile)[0]
	var settings struct {
		Overrides map[string]string `json:"skillOverrides"`
	}
	require.NoError(t, json.Unmarshal([]byte(args[slices.Index(args, "--settings")+1]), &settings))
	var hidden []string
	for name, value := range settings.Overrides {
		require.Equal(t, "off", value)
		hidden = append(hidden, name)
	}
	slices.Sort(hidden)
	require.Equal(t, names[2:], hidden, "the host's own core skills stay on, every other folder of the owner's is off")
}
