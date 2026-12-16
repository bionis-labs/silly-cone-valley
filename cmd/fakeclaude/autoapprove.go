package main

import "strings"

const (
	autoBriefFive     = "[five]"
	autoBriefResearch = "[research]"
	autoBriefOne      = "[one]"
	autoBriefDeps     = "[deps]"
)

var onePlan = fakePlan{
	Rationale: "One small module.",
	Items:     []fakeItem{builderItem("solo", "Build the solo module", "solo.txt", "S")},
}

var depsPlan = fakePlan{
	Rationale: "The lockfile changes in one task the other depends on.",
	Items: []fakeItem{
		builderItem("lock", "Pin the dependencies", "deps.lock", "S"),
		builderItem("user", "Use the pinned dependencies", "user.txt", "S", "lock"),
	},
}

var smallPlan = fakePlan{
	Rationale: "Three small modules that do not wait for each other.",
	Items: []fakeItem{
		builderItem("alpha", "Build the alpha module", "alpha.txt", "S"),
		builderItem("beta", "Build the beta module", "beta.txt", "M"),
		builderItem("gamma", "Build the gamma module", "gamma.txt", "S"),
	},
}

func (f *fake) autoApproveTurn(text string) {
	f.researchingTurn(text, func(brief string) fakePlan {
		switch {
		case strings.Contains(brief, autoBriefFive):
			return validPlan
		case strings.Contains(brief, autoBriefResearch):
			return researchPlan
		case strings.Contains(brief, autoBriefOne):
			return onePlan
		case strings.Contains(brief, autoBriefDeps):
			return depsPlan
		}
		return smallPlan
	})
}
