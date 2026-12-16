package main

import "strings"

const kindsCompareBrief = "Compare three Go rate-limiting libraries"

var kindsPlan = fakePlan{
	Rationale: "The research picks the algorithm, the contract writes it down, and the limiter implements the contract.",
	Items: []fakeItem{
		researchItem("research", "Pick a rate-limiting algorithm", "Which rate-limiting algorithm should the public API use?"),
		{
			Key: "contract", Title: "Write the rate-limit contract", Objective: "Commit docs/rate-limit.md to the repository.", Criteria: []string{"docs/rate-limit.md exists in the repository"},
			Scope: []string{"docs/**"}, Kind: "document", Role: "architect", Size: "S", DependsOn: []string{"research"},
		},
		builderItem("limiter", "Implement the rate limiter", "limiter.txt", "S", "contract"),
	},
}

var kindsComparePlan = fakePlan{
	Rationale: "One question for the researcher.",
	Items:     []fakeItem{researchItem("libraries", "Compare three Go rate-limiting libraries", "Which of three Go rate-limiting libraries fits the public API best?")},
}

func (f *fake) kindsTurn(text string) {
	f.researchingTurn(text, func(brief string) fakePlan {
		if strings.Contains(brief, kindsCompareBrief) {
			return kindsComparePlan
		}
		return kindsPlan
	})
}
