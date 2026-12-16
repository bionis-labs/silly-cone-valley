package main

import (
	"fmt"
	"strings"
)

const (
	consultLead = "You are consulted as"
	consultAsk  = "Does the empty state say what to do next?"
)

type fakeConsult struct {
	Role string `json:"role"`
	Ask  string `json:"ask"`
}

func (i fakeItem) consulting(role, ask string) fakeItem {
	i.Consults = append(i.Consults, fakeConsult{Role: role, Ask: ask})
	return i
}

var consultsPlan = fakePlan{
	Rationale: "One page, reviewed in full and read by the UX designer for its empty state.",
	Items: []fakeItem{
		builderItem("page", "Build the projects page", "page.txt", "S").reviewed("full", "The page is what the owner sees first.").consulting("ux", consultAsk),
	},
}

func (f *fake) consultsTurn(text string) {
	switch {
	case strings.Contains(text, hostMarker):
		f.init()
		f.proposeOnce(consultsPlan)
		f.result("planned", false, "completed")
	case strings.Contains(text, reviewMarker) && strings.Contains(text, consultLead):
		f.consultTurn()
	default:
		f.floorTurn(text)
	}
}

func (f *fake) consultTurn() {
	facts, ok := f.reviewStart()
	if !ok {
		return
	}
	diff, err := gatewayReply("review_diff", "{}")
	if err == nil && strings.Contains(diff.text, "fixed") {
		f.approve(facts)
		f.result("consulted", false, "completed")
		return
	}
	findings := fmt.Sprintf(`[{"severity":"major","category":%q,"path":%q,"line":1,"text":"the empty state names no next step","fix":"add a button that adds a project"}]`, facts.categories[0], facts.path)
	f.giveVerdict(fmt.Sprintf(`{"verdict":"changes_requested","reasoning":"I read the page as someone who has no project yet.","categories":[{"category":%q,"result":"fail","evidence":%s}],"findings":%s}`, facts.categories[0], facts.evidence(), findings))
	f.result("consulted", false, "completed")
}
