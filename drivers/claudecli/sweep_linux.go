package claudecli

import (
	"os"
	"path/filepath"
	"strconv"
)

func processesWithin(dir string) []int {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	var pids []int
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid == os.Getpid() {
			continue
		}
		cwd, err := os.Readlink(filepath.Join("/proc", e.Name(), "cwd"))
		if err == nil && within(dir, cwd) {
			pids = append(pids, pid)
		}
	}
	return pids
}
