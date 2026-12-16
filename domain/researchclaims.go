package domain

import (
	"slices"
	"strconv"
	"strings"
)

func (p *reportParser) parseClaims(in []ClaimInput) ([]Claim, []string) {
	var problems []string
	switch n := len(in); {
	case n == 0:
		problems = append(problems, problemLine("claims", "", "needs at least one claim"))
	case n > maxClaims:
		problems = append(problems, problemLine("claims", "", "has "+strconv.Itoa(n)+" claims and at most "+strconv.Itoa(maxClaims)+" are allowed"))
	}
	p.claims = map[ClaimID]bool{}
	claims := make([]Claim, len(in))
	for i, raw := range in {
		claim, found := p.parseClaimFields(i, raw)
		claims[i] = claim
		problems = append(problems, found...)
	}
	for i, raw := range in {
		claims[i].from, problems = p.parseOrigins(i, raw, problems)
		problems = append(problems, p.labelRules(i, raw, claims[i])...)
	}
	return claims, append(problems, claimCycles(claims)...)
}

func (p *reportParser) parseClaimFields(index int, raw ClaimInput) (Claim, []string) {
	var problems []string
	subject := claimSubject(index, raw.ID)
	id, err := parseClaimID(raw.ID)
	switch {
	case err != nil:
		problems = append(problems, problemLine(subject, "id", reasonOf(err)+", got "+echoed(raw.ID)))
	case p.claims[id]:
		problems = append(problems, problemLine(subject, "id", "is used by an earlier claim"))
	default:
		p.claims[id] = true
	}
	label, err := parseClaimLabel(raw.Label)
	if err != nil {
		problems = append(problems, problemLine(subject, "label", reasonOf(err)+", got "+echoed(raw.Label)))
	}
	text, textProblems := p.oneLine(subject, "text", raw.Text, maxClaimRunes)
	problems = append(problems, textProblems...)
	cited, citeProblems := p.parseCitations(subject, raw.Sources)
	return Claim{id: id, label: label, text: text, sources: cited}, append(problems, citeProblems...)
}

func (p *reportParser) parseCitations(subject string, raw []string) ([]SourceID, []string) {
	var problems []string
	cited := make([]SourceID, 0, len(raw))
	for _, text := range raw {
		id := SourceID(text)
		_, known := p.sources[id]
		switch {
		case !known:
			problems = append(problems, problemLine(subject, "sources", "refers to "+echoed(text)+", which is not a source of this report"))
		case slices.Contains(cited, id):
			problems = append(problems, problemLine(subject, "sources", "lists "+echoed(text)+" twice"))
		default:
			cited = append(cited, id)
		}
	}
	return cited, problems
}

func (p *reportParser) parseOrigins(index int, raw ClaimInput, problems []string) ([]ClaimID, []string) {
	subject := claimSubject(index, raw.ID)
	origins := make([]ClaimID, 0, len(raw.From))
	for _, text := range raw.From {
		id := ClaimID(text)
		switch {
		case !p.claims[id]:
			problems = append(problems, problemLine(subject, "from", "refers to "+echoed(text)+", which is not a claim of this report"))
		case text == raw.ID:
			problems = append(problems, problemLine(subject, "from", "names the claim itself"))
		case slices.Contains(origins, id):
			problems = append(problems, problemLine(subject, "from", "lists "+echoed(text)+" twice"))
		default:
			origins = append(origins, id)
		}
	}
	return origins, problems
}

func (p *reportParser) labelRules(index int, raw ClaimInput, claim Claim) []string {
	subject := claimSubject(index, raw.ID)
	var problems []string
	count := strconv.Itoa(len(raw.Sources))
	switch claim.label {
	case LabelObserved:
		switch n := len(raw.Sources); {
		case n < 1 || n > maxSourcesPerClaim:
			problems = append(problems, problemLine(subject, "sources", "an observed claim needs 1 to "+strconv.Itoa(maxSourcesPerClaim)+" sources, got "+count))
		case len(claim.sources) == n && !p.anyOpened(claim.sources):
			problems = append(problems, problemLine(subject, "sources", p.notOpenedReason()))
		}
	case LabelSingleSource:
		if len(raw.Sources) != 1 {
			problems = append(problems, problemLine(subject, "sources", "a single-source claim needs exactly 1 source, got "+count))
		}
	case LabelInferred:
		if n := len(raw.From); n < 1 || n > maxClaimOrigins {
			problems = append(problems, problemLine(subject, "from", "an inferred claim names 1 to "+strconv.Itoa(maxClaimOrigins)+" other claims, got "+strconv.Itoa(n)))
		}
		if len(raw.Sources) > maxSourcesPerClaim {
			problems = append(problems, problemLine(subject, "sources", "has "+count+" sources and at most "+strconv.Itoa(maxSourcesPerClaim)+" are allowed"))
		}
	}
	if claim.label != LabelInferred && claim.label != "" && len(raw.From) > 0 {
		problems = append(problems, problemLine(subject, "from", "only an inferred claim names the claims it comes from"))
	}
	return problems
}

func (p *reportParser) anyOpened(cited []SourceID) bool {
	return slices.ContainsFunc(cited, func(id SourceID) bool { return p.found[p.sources[id]].opened })
}

func (p *reportParser) notOpenedReason() string {
	if p.nothingOpened && len(p.inputs) > 0 {
		return "this task has opened no source yet, so no claim can be observed; read an input record in full with records_read and cite it as record:<id>, or label the claim single-source or inferred"
	}
	if p.nothingOpened {
		return "this task has opened no source yet, so no claim can be observed; label the claim single-source or inferred"
	}
	return "none of its sources was opened by this task; cite one that was, or label the claim single-source"
}

func claimCycles(claims []Claim) []string {
	graph := map[ClaimID][]ClaimID{}
	keys := make([]ClaimID, 0, len(claims))
	position := map[ClaimID]int{}
	for i, c := range claims {
		if c.id == "" {
			continue
		}
		keys = append(keys, c.id)
		position[c.id] = i
		graph[c.id] = c.from
	}
	var problems []string
	for _, cycle := range dependencyCycles(keys, graph) {
		names := make([]string, 0, len(cycle)+1)
		for _, id := range append(cycle, cycle[0]) {
			names = append(names, id.String())
		}
		subject := claimSubject(position[cycle[0]], cycle[0].String())
		problems = append(problems, problemLine(subject, "from", "is part of a cycle: "+strings.Join(names, " -> ")))
	}
	return problems
}
