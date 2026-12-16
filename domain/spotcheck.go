package domain

import (
	"bytes"
	"crypto/sha256"
	"slices"
	"strconv"
	"strings"
)

const (
	spotCheckClaims    = 3
	SourcesCategory    = "sources"
	spotCheckSeparator = "\x00"
)

type SpotClaim struct {
	Claim   Claim
	Line    int
	Sources []Source
}

func SpotCheck(commit GitHash, doc ResearchDocument) []SpotClaim {
	report := doc.Report()
	lines := doc.claimLines()
	var observed []Claim
	for _, c := range report.Claims() {
		if c.Label() == LabelObserved {
			observed = append(observed, c)
		}
	}
	slices.SortFunc(observed, func(a, b Claim) int {
		return bytes.Compare(spotHash(commit, a.ID()), spotHash(commit, b.ID()))
	})
	chosen := make([]SpotClaim, 0, min(len(observed), spotCheckClaims))
	for _, c := range observed[:min(len(observed), spotCheckClaims)] {
		spot := SpotClaim{Claim: c, Line: lines[c.ID()]}
		for _, s := range report.Sources() {
			if slices.Contains(c.Sources(), s.ID()) {
				spot.Sources = append(spot.Sources, s)
			}
		}
		chosen = append(chosen, spot)
	}
	return chosen
}

func spotHash(commit GitHash, claim ClaimID) []byte {
	sum := sha256.Sum256([]byte(commit.String() + spotCheckSeparator + claim.String()))
	return sum[:]
}

func (d ResearchDocument) claimLines() map[ClaimID]int {
	lines := map[ClaimID]int{}
	for i, line := range strings.Split(d.Markdown(), "\n") {
		if m := claimLine.FindStringSubmatch(line); m != nil {
			lines[ClaimID(m[1])] = i + 1
		}
	}
	return lines
}

func UncheckedClaims(chosen []SpotClaim, review Review, evidence ResearchEvidence) []string {
	if review.Verdict() != ReviewApproved {
		return nil
	}
	var cited []int
	for _, r := range review.Results() {
		if r.Category != SourcesCategory {
			continue
		}
		for _, e := range r.Evidence {
			if e.Path == ResearchReportFile {
				cited = append(cited, e.Line)
			}
		}
	}
	var problems []string
	for _, spot := range chosen {
		var missing []string
		if !slices.Contains(cited, spot.Line) {
			missing = append(missing, "the "+SourcesCategory+" category does not cite its line "+strconv.Itoa(spot.Line)+" of "+ResearchReportFile)
		}
		if !slices.ContainsFunc(spot.Sources, evidence.Opens) {
			missing = append(missing, "this review opened none of its sources ("+refsOf(spot.Sources)+")")
		}
		if len(missing) > 0 {
			problems = append(problems, spot.Claim.ID().String()+": "+strings.Join(missing, ", and "))
		}
	}
	return problems
}

func refsOf(sources []Source) string {
	refs := make([]string, len(sources))
	for i, s := range sources {
		refs[i] = s.ID().String() + " " + s.Ref()
	}
	return strings.Join(refs, ", ")
}
