package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const handInsEnv = "SCV_FAKE_HANDINS"

type handIns struct {
	dir   string
	wants []int
}

func openHandIns() (handIns, bool) {
	dir, counts, ok := strings.Cut(os.Getenv(handInsEnv), ",")
	if !ok {
		return handIns{}, false
	}
	var wants []int
	for count := range strings.SplitSeq(counts, ",") {
		want, err := strconv.Atoi(count)
		if err != nil {
			return handIns{}, false
		}
		wants = append(wants, want)
	}
	return handIns{dir: dir, wants: wants}, true
}

func (h handIns) count(pattern string) int {
	found, err := filepath.Glob(filepath.Join(h.dir, pattern))
	if err != nil {
		return 0
	}
	return len(found)
}

func (h handIns) gather(pattern string, want int) {
	for deadline := time.Now().Add(barrierWait); h.count(pattern) < want && time.Now().Before(deadline); {
		time.Sleep(50 * time.Millisecond)
	}
}

func handingIn(file string) (accepted func()) {
	h, ok := openHandIns()
	if !ok {
		return func() {}
	}
	name := strings.ReplaceAll(file, "/", "_")
	round := h.count(name+"-*.in") + 1
	if round > len(h.wants) {
		return func() {}
	}
	_ = os.WriteFile(filepath.Join(h.dir, fmt.Sprintf("%s-%d.ready", name, round)), nil, 0o644)
	h.gather(fmt.Sprintf("*-%d.ready", round), h.wants[round-1])
	return func() { _ = os.WriteFile(filepath.Join(h.dir, fmt.Sprintf("%s-%d.in", name, round)), nil, 0o644) }
}

func awaitHandIns(text string) {
	h, ok := openHandIns()
	m := fileInObjective.FindStringSubmatch(text)
	if !ok || m == nil {
		return
	}
	round := h.count(strings.ReplaceAll(m[1], "/", "_") + "-*.ready")
	if round > 0 {
		h.gather(fmt.Sprintf("*-%d.in", round), h.wants[round-1])
	}
}
