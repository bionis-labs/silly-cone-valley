package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var siteFiles = regexp.MustCompile(`site files \[([a-z-]*)\]`)

const twoSites = "two sites"

func siteItem(key, suffix string) fakeItem {
	return fakeItem{Key: key, Title: "Work on site " + key, Objective: "Change the site files [" + suffix + "].", Criteria: []string{"the files are changed"}, Role: "builder", Size: "S", DependsOn: []string{}, Review: wholeReview}
}

func (f *fake) siteTurn(text string) {
	switch {
	case strings.Contains(text, hostMarker):
		f.init()
		plan := fakePlan{Rationale: "One change.", Items: []fakeItem{siteItem("a", "")}}
		if strings.Contains(text, twoSites) {
			plan = fakePlan{Rationale: "Two changes side by side.", Items: []fakeItem{siteItem("a", "-a"), siteItem("b", "-b")}}
		}
		f.proposeOnce(plan)
		f.result("planned", false, "completed")
	case strings.Contains(text, reviewMarker):
		hold("review", "review")
		f.floorReviewTurn(text)
	case strings.HasPrefix(text, "[scv-work]"):
		f.siteBuildTurn(text)
	default:
		f.echoTurn(text)
	}
}

func (f *fake) siteBuildTurn(text string) {
	f.recordArgs()
	f.init()
	suffix := ""
	if m := siteFiles.FindStringSubmatch(text); m != nil {
		suffix = m[1]
	}
	keep, added, gone := "keep"+suffix+".txt", "new"+suffix+".txt", "gone"+suffix+".txt"
	_ = os.WriteFile(keep, []byte("changed on the site\n"), 0o644)
	_ = os.WriteFile(added, []byte("new on the site\n"), 0o644)
	command := "rm " + gone
	useID, decision, reason := f.askDecision("Bash", map[string]any{"command": command})
	if decision == "deny" {
		f.text("blocked by policy: " + reason)
		f.result("failed", true, "completed")
		return
	}
	out, err := exec.Command("sh", "-c", command).CombinedOutput()
	f.send(map[string]any{"type": "user", "message": map[string]any{"content": []any{map[string]any{"type": "tool_result", "tool_use_id": useID, "is_error": err != nil, "content": string(out)}}}})
	if _, err := os.Stat(".git"); err == nil {
		if err := gitIn(".", "add", "-A"); err == nil {
			_ = gitIn(".", "commit", "--quiet", "-m", "work on the site")
		}
	}
	hold("build"+suffix, "build"+suffix)
	f.submitFloorWork(text, filepath.Base(added))
	f.result("built", false, "completed")
}

func hold(here, until string) {
	dir := os.Getenv(barrierEnv)
	if dir == "" {
		return
	}
	_ = os.WriteFile(filepath.Join(dir, "at-"+here), nil, 0o644)
	for deadline := time.Now().Add(barrierWait); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if _, err := os.Stat(filepath.Join(dir, "go-"+until)); err == nil {
			return
		}
	}
}
