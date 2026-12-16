package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var (
	rootLine     = regexp.MustCompile(`(?m)^- ([a-z0-9-]+): (.+?), branch \S+`)
	rootFiles    = regexp.MustCompile(`root files \[([^\]]+)\]`)
	conflictRoot = regexp.MustCompile("on your branch of the root ([a-z0-9-]+)")
)

const (
	rootsAfterLanding = "once the other task has landed"
	rootsResolved     = "resolve"
)

var rootsPlan = fakePlan{
	Rationale: "The page comes first; the api and its page follow it in both repositories.",
	Items: []fakeItem{
		{
			Key: "page", Title: "Add the shared page", Objective: "Commit root files [web/shared.txt] in their roots.",
			Criteria: []string{"web/shared.txt exists"}, Scope: []string{"web/**"}, Role: "builder", Size: "S", DependsOn: []string{},
		},
		{
			Key: "both", Title: "Add the api and its page", Objective: "Commit root files [source/both.txt web/shared.txt] in their roots, " + rootsAfterLanding + ".",
			Criteria: []string{"source/both.txt and web/shared.txt exist"}, Scope: []string{"source/**", "web/**"}, Role: "builder", Size: "S", DependsOn: []string{},
		},
	},
}

func (f *fake) rootsTurn(text string) {
	switch {
	case strings.Contains(text, hostMarker):
		f.init()
		f.proposeOnce(rootsPlan)
		f.result("planned", false, "completed")
	case strings.Contains(text, reviewMarker):
		f.floorReviewTurn()
	default:
		f.rootsBuildTurn(text)
	}
}

func (f *fake) rootsBuildTurn(text string) {
	f.recordArgs()
	f.init()
	folders := map[string]string{}
	for _, m := range rootLine.FindAllStringSubmatch(text, -1) {
		folders[m[1]] = m[2]
	}
	m := rootFiles.FindStringSubmatch(text)
	if len(folders) < 2 || m == nil {
		f.text("This stand-in only builds tasks over two roots.")
		f.result("failed", true, "completed")
		return
	}
	touched := map[string]bool{}
	if sent := conflictRoot.FindStringSubmatch(text); sent != nil && strings.Contains(text, sentBackByMerge) {
		f.barrier(rootsResolved)
		dir := folders[sent[1]]
		if tip := goalTipHash.FindStringSubmatch(text); tip != nil {
			_ = gitIn(dir, "merge", "--no-edit", tip[1])
		}
		_ = os.WriteFile(filepath.Join(dir, sharedFile), []byte("both sides kept\n"), 0o644)
		touched[dir] = true
	} else {
		if strings.Contains(text, rootsAfterLanding) {
			awaitGoalFile(folders["web"], sharedFile)
		}
		for file := range strings.FieldsSeq(m[1]) {
			root, path, _ := strings.Cut(file, "/")
			dir := folders[root]
			_ = os.MkdirAll(filepath.Dir(filepath.Join(dir, path)), 0o755)
			_ = os.WriteFile(filepath.Join(dir, path), []byte(file+" from "+filepath.Base(dir)+"\n"), 0o644)
			touched[dir] = true
		}
	}
	for dir := range touched {
		if err := gitIn(dir, "add", "-A"); err == nil {
			_ = gitIn(dir, "commit", "--quiet", "-m", "work in "+filepath.Base(dir))
		}
	}
	f.submitFloorWork(text, m[1])
	f.result("built", false, "completed")
}

func awaitGoalFile(dir, file string) {
	for deadline := time.Now().Add(barrierWait); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		out, err := exec.Command("git", "-C", dir, "for-each-ref", "--format=%(refname)", "refs/heads/scv/goal-*").Output()
		if err != nil {
			continue
		}
		for ref := range strings.FieldsSeq(string(out)) {
			if exec.Command("git", "-C", dir, "cat-file", "-e", ref+":"+file).Run() == nil {
				return
			}
		}
	}
}
