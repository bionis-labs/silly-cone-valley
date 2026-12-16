package claudecli

import (
	"context"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	defaultSweepGrace = 3 * time.Second
	sweepPoll         = 50 * time.Millisecond
)

func sweepDir(ctx context.Context, dir string, grace time.Duration, only func(pid int) bool) int {
	dir = realPath(dir)
	processes := func() []int {
		found := processesWithin(dir)
		if only != nil {
			found = slices.DeleteFunc(found, func(pid int) bool { return !only(pid) })
		}
		return found
	}
	found := processes()
	for _, pid := range found {
		termPID(pid)
	}
	expired := time.After(grace)
	for len(found) > 0 {
		left := processes()
		if len(left) == 0 {
			return len(found)
		}
		select {
		case <-time.After(sweepPoll):
			continue
		case <-expired:
		case <-ctx.Done():
		}
		for _, pid := range left {
			killPID(pid)
		}
		return len(found)
	}
	return 0
}

func within(dir, path string) bool {
	return path == dir || strings.HasPrefix(path, dir+string(filepath.Separator))
}

func commandOf(pid int) string {
	out, err := exec.Command("ps", "-o", "command=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		return ""
	}
	return string(out)
}

func launchedByTheEngine(pid int) bool {
	command := commandOf(pid)
	return strings.Contains(command, "claude") && strings.Contains(command, "--input-format stream-json")
}

func carriesSession(pid int, session string) bool {
	command := commandOf(pid)
	return strings.Contains(command, "claude") && strings.Contains(command, "--input-format stream-json") && slices.Contains(strings.Fields(command), session)
}
