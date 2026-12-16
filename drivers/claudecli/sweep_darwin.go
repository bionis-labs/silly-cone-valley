package claudecli

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
)

func processesWithin(dir string) []int {
	out, err := exec.Command("lsof", "-F", "pn", "-d", "cwd").Output()
	if err != nil && len(out) == 0 {
		return nil
	}
	var pids []int
	pid := 0
	for line := range strings.SplitSeq(string(out), "\n") {
		switch {
		case strings.HasPrefix(line, "p"):
			pid, _ = strconv.Atoi(line[1:])
		case strings.HasPrefix(line, "n") && within(dir, line[1:]) && pid != os.Getpid():
			pids = append(pids, pid)
		}
	}
	return pids
}
