package main

import (
	"os"
	"strings"
)

const (
	emptiedTest  = "limit_test.go"
	emptiesTest  = "Commit tidy.txt"
	raisedFile   = "risky.txt"
	builderRaise = `,"review":{"level":"full","reason":"The change touches the limiter's error path."}`
)

func (i fakeItem) reviewed(level, reason string) fakeItem {
	i.Review = fakeReview{Level: level, Reason: reason}
	return i
}

var levelsPlan = fakePlan{
	Rationale: "Six small tasks, each reviewed as closely as its risk needs.",
	Items: []fakeItem{
		builderItem("notes", "Write the release notes", "notes.txt", "S").reviewed("none", "A one-line note; the checks are enough."),
		builderItem("tidy", "Tidy the limiter", "tidy.txt", "S").reviewed("none", "A rename with no change in behaviour."),
		builderItem("quick", "Fix the typo in the limiter", "quick.txt", "S").reviewed("full", "The host reads every change to the limiter."),
		builderItem("risky", "Change the limiter's threshold", "risky.txt", "S").reviewed("light", "A one-number change."),
		builderItem("core", "Build the core", "core.txt", "S", "notes").reviewed("full", "The core carries the goal."),
		builderItem("wiring", "Wire the core", "wiring.txt", "S", "notes").reviewed("full", "The wiring joins two modules."),
	},
}

func (f *fake) levelsTurn(text string) {
	switch {
	case strings.Contains(text, hostMarker):
		f.init()
		f.proposeOnce(levelsPlan)
		f.result("planned", false, "completed")
		return
	case strings.Contains(text, emptiesTest) && !strings.Contains(text, reviewMarker):
		_ = os.WriteFile(emptiedTest, []byte("package demo\n"), 0o644)
	}
	f.floorTurn(text)
}
