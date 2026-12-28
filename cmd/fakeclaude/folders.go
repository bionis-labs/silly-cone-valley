package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	folderLine     = regexp.MustCompile(`(?m)^- ([a-z0-9-]+): (.+?), a folder changed in place, with no branch`)
	folderHome     = regexp.MustCompile(`Your working folder is the owner's own folder (.+?), and you change its files in place`)
	folderTogether = "together with the other task"
)

var folderPlan = fakePlan{
	Rationale: "Two notes, written side by side in the owner's folder.",
	Items: []fakeItem{
		{Key: "a", Title: "Write the first note", Objective: "Write root files [notes/a.md] in place, " + folderTogether + ".", Criteria: []string{"a.md exists"}, Role: "builder", Size: "S", DependsOn: []string{}},
		{Key: "b", Title: "Write the second note", Objective: "Write root files [notes/b.md] in place, " + folderTogether + ".", Criteria: []string{"b.md exists"}, Role: "builder", Size: "S", DependsOn: []string{}},
	},
}

var mixedFolderPlan = fakePlan{
	Rationale: "The api goes in the repository and its note in the owner's folder.",
	Items: []fakeItem{
		{Key: "both", Title: "Add the api and its note", Objective: "Write root files [source/api.txt notes/api.md] in place.", Criteria: []string{"source/api.txt and notes/api.md exist"}, Role: "builder", Size: "S", DependsOn: []string{}},
	},
}

func (f *fake) foldersTurn(text string) {
	switch {
	case strings.Contains(text, hostMarker):
		f.init()
		plan := mixedFolderPlan
		if strings.Contains(text, "a folder changed in place (the home root)") {
			plan = folderPlan
		}
		f.proposeOnce(plan)
		f.result("planned", false, "completed")
	case strings.Contains(text, reviewMarker):
		f.floorReviewTurn(text)
	default:
		f.foldersBuildTurn(text)
	}
}

func (f *fake) foldersBuildTurn(text string) {
	f.recordArgs()
	f.init()
	repos, folders := map[string]string{}, map[string]string{}
	for _, m := range rootLine.FindAllStringSubmatch(text, -1) {
		repos[m[1]] = m[2]
	}
	for _, m := range folderLine.FindAllStringSubmatch(text, -1) {
		folders[m[1]] = m[2]
	}
	home := folderHome.FindStringSubmatch(text)
	m := rootFiles.FindStringSubmatch(text)
	if m == nil {
		f.text("This stand-in only builds tasks that name their root files.")
		f.result("failed", true, "completed")
		return
	}
	files := strings.Fields(m[1])
	if len(repos)+len(folders) == 0 && home == nil {
		root, _, _ := strings.Cut(files[0], "/")
		repos[root], _ = os.Getwd()
	}
	if strings.Contains(text, folderTogether) {
		f.barrier(filepath.Base(files[0]))
	}
	touched := map[string]bool{}
	for _, file := range files {
		root, path, _ := strings.Cut(file, "/")
		dir, repo := repos[root]
		if !repo {
			dir = folders[root]
		}
		if dir == "" && home != nil {
			dir = home[1]
		}
		_ = os.MkdirAll(filepath.Dir(filepath.Join(dir, path)), 0o755)
		_ = os.WriteFile(filepath.Join(dir, path), []byte(file+"\n"), 0o644)
		if repo {
			touched[dir] = true
		}
	}
	for dir := range touched {
		if err := gitIn(dir, "add", "-A"); err == nil {
			_ = gitIn(dir, "commit", "--quiet", "-m", "work in "+filepath.Base(dir))
		}
	}
	f.submitFloorWork(text, files[0])
	f.result("built", false, "completed")
}
