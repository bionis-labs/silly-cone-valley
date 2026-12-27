package domain

import (
	"cmp"
	"errors"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	maxPlanItems      = 30
	maxGoalTasks      = 200
	maxPlanKeyLength  = 32
	maxRationaleRunes = 4000
	maxKeyEcho        = 40
)

type PlanKey string

func ParsePlanKey(s string) (PlanKey, error) {
	if s == "" || len(s) > maxPlanKeyLength || s[0] == '-' || strings.ContainsFunc(s, func(r rune) bool { return !isIDRune(r) }) {
		return "", invalid("key", "must be 1 to 32 lowercase letters, digits or hyphens and must not start with a hyphen")
	}
	return PlanKey(s), nil
}

func (k PlanKey) String() string { return string(k) }

type Size string

const (
	SizeS Size = "S"
	SizeM Size = "M"
	SizeL Size = "L"

	SizeXL Size = "XL"
)

var (
	planSizes = []Size{SizeS, SizeM, SizeL}
	taskSizes = []Size{SizeS, SizeM, SizeL, SizeXL}
)

func ParseSize(s string) (Size, error) {
	if size := Size(strings.ToUpper(strings.TrimSpace(s))); slices.Contains(planSizes, size) {
		return size, nil
	}
	return "", invalid("size", "must be S, M or L")
}

func ParseTaskSize(s string) (Size, error) {
	if size := Size(strings.ToUpper(strings.TrimSpace(s))); slices.Contains(taskSizes, size) {
		return size, nil
	}
	return "", invalid("size", "must be S, M, L or XL")
}

func (s Size) String() string { return string(s) }

type PlanItemInput struct {
	Key       string
	Contract  ContractInput
	Kind      string
	Role      string
	Size      string
	DependsOn []string
	Review    ReviewChoiceInput
	Consults  []ConsultInput
}

type PlanInput struct {
	Rationale string
	Items     []PlanItemInput
	TeamNeeds []TeamNeedInput
}

type PlanItem struct {
	key       PlanKey
	contract  Contract
	kind      TaskKind
	role      Role
	size      Size
	dependsOn []PlanKey
	review    ReviewChoice
}

func (i PlanItem) Key() PlanKey { return i.key }

func (i PlanItem) Contract() Contract { return i.contract }

func (i PlanItem) Kind() TaskKind { return cmp.Or(i.kind, KindCode) }

func (i PlanItem) Role() Role { return i.role }

func (i PlanItem) RoleFitsKind() bool { return slices.Contains(i.Kind().Roles(), i.role) }

func (i PlanItem) Size() Size { return i.size }

func (i PlanItem) DependsOn() []PlanKey { return slices.Clone(i.dependsOn) }

func (i PlanItem) Review() ReviewChoice { return i.review }

type Plan struct {
	rationale string
	items     []PlanItem
	teamNeeds []TeamNeed
}

func (p Plan) TeamNeeds() []TeamNeed { return slices.Clone(p.teamNeeds) }

func (p Plan) Rationale() string { return p.rationale }

func (p Plan) Items() []PlanItem { return slices.Clone(p.items) }

func (p Plan) Input() PlanInput {
	in := PlanInput{Rationale: p.rationale}
	for _, item := range p.items {
		deps := make([]string, len(item.dependsOn))
		for i, dep := range item.dependsOn {
			deps[i] = dep.String()
		}
		in.Items = append(in.Items, PlanItemInput{
			Key: item.key.String(), Contract: ContractInput(item.contract.record()), Kind: item.kind.String(), Role: item.role.String(), Size: item.size.String(), DependsOn: deps,
			Review: item.review.input(), Consults: consultInputs(item.review.consults),
		})
	}
	for _, need := range p.teamNeeds {
		in.TeamNeeds = append(in.TeamNeeds, need.Input())
	}
	return in
}

func (p Plan) Fingerprint() string {
	in := p.Input()
	lists := [][]string{{in.Rationale}, {strconv.Itoa(len(in.Items))}}
	for _, item := range in.Items {
		head := []string{item.Key, item.Role, item.Size, item.Contract.Title, item.Contract.Objective}
		if item.Kind != "" {
			head = append(head, item.Kind)
		}
		lists = append(lists, head, item.Contract.Criteria, item.Contract.Constraints, item.Contract.Scope, item.DependsOn)
	}
	for _, need := range in.TeamNeeds {
		lists = append(lists, []string{need.Role, strconv.Itoa(need.Count), need.Reason})
	}
	return digest(lists...)
}

func (p Plan) Order() []PlanKey {
	placed := make(map[PlanKey]bool, len(p.items))
	order := make([]PlanKey, 0, len(p.items))
	for len(order) < len(p.items) {
		next := slices.IndexFunc(p.items, func(item PlanItem) bool {
			return !placed[item.key] && slices.IndexFunc(item.dependsOn, func(dep PlanKey) bool { return !placed[dep] }) < 0
		})
		if next < 0 {
			break
		}
		placed[p.items[next].key] = true
		order = append(order, p.items[next].key)
	}
	return order
}

type PlanProblem struct {
	Item   string
	Field  string
	Reason string
}

func (p PlanProblem) String() string {
	subject := "plan"
	if p.Item != "" {
		subject = p.Item
	}
	return subject + " " + p.Field + ": " + p.Reason
}

type PlanProblems []PlanProblem

func (p PlanProblems) Error() string {
	lines := make([]string, 0, len(p)+1)
	lines = append(lines, "the plan has "+strconv.Itoa(len(p))+" problems")
	for _, problem := range p {
		lines = append(lines, "- "+problem.String())
	}
	return strings.Join(lines, "\n")
}

func (p PlanProblems) Unwrap() error { return ErrInvalid }

type planParser struct {
	problems PlanProblems
	labels   []string
	items    []PlanItem
	keys     map[PlanKey]bool
	unique   []PlanKey
	rules    itemRules
	proposed bool
}

func (p *planParser) add(item, field, reason string) {
	p.problems = append(p.problems, PlanProblem{Item: item, Field: field, Reason: reason})
}

func ParsePlan(in PlanInput) (Plan, error) {
	return parsePlan(in, proposedItemRules, true, maxPlanItems)
}

func restorePlan(in PlanInput) (Plan, error) {
	return parsePlan(in, storedItemRules, false, maxGoalTasks)
}

func parsePlan(in PlanInput, rules itemRules, proposed bool, most int) (Plan, error) {
	p := &planParser{labels: make([]string, len(in.Items)), items: make([]PlanItem, len(in.Items)), keys: map[PlanKey]bool{}, rules: rules, proposed: proposed}
	rationale := strings.TrimSpace(in.Rationale)
	if utf8.RuneCountInString(rationale) > maxRationaleRunes || strings.ContainsRune(rationale, 0) {
		p.add("", "rationale", "must be at most "+strconv.Itoa(maxRationaleRunes)+" characters without a NUL character")
	}
	switch n := len(in.Items); {
	case n == 0:
		p.add("", "items", "needs at least one item")
	case n > most:
		p.add("", "items", "has "+strconv.Itoa(n)+" items and at most "+strconv.Itoa(most)+" are allowed")
	}
	for i, raw := range in.Items {
		p.labels[i] = itemLabel(i, raw.Key)
		p.parseItem(i, raw)
	}
	p.parseDependencies(in.Items)
	needs := parseTeamNeeds(in.TeamNeeds, p.add)
	if len(p.problems) > 0 {
		return Plan{}, p.problems
	}
	return Plan{rationale: rationale, items: p.items, teamNeeds: needs}, nil
}

func (p *planParser) parseItem(i int, raw PlanItemInput) {
	label := p.labels[i]
	key, err := ParsePlanKey(raw.Key)
	switch {
	case err != nil:
		p.add(label, "key", reasonOf(err))
	case p.keys[key]:
		p.add(label, "key", "is used by an earlier item")
	default:
		p.keys[key] = true
		p.unique = append(p.unique, key)
	}
	contract, err := ParseContract(raw.Contract)
	if err != nil {
		field, reason := fieldAndReason(err)
		p.add(label, contractField(field), reason)
	}
	for _, part := range incompleteParts(strings.TrimSpace(raw.Contract.Objective), len(raw.Contract.Criteria)) {
		p.add(label, part.Field, part.Reason)
	}
	kind, role, problems := p.rules(label, raw)
	p.problems = append(p.problems, problems...)
	size, err := ParseSize(raw.Size)
	if err != nil {
		p.add(label, "size", reasonOf(err))
	}
	review, err := p.reviewOf(raw.Review)
	if err != nil {
		p.add(label, "review", reasonOf(err))
	}
	consults, err := ParseConsults(raw.Consults, kind, role)
	if err != nil {
		p.add(label, "consults", reasonOf(err))
	}
	review = review.WithConsults(consults)
	p.items[i] = PlanItem{key: key, contract: contract, kind: kind, role: role, size: size, review: review}
}

func (p *planParser) reviewOf(raw ReviewChoiceInput) (ReviewChoice, error) {
	if !p.proposed && raw == (ReviewChoiceInput{}) {
		return ReviewChoice{}, nil
	}
	if strings.TrimSpace(raw.Level) == "" {
		return ReviewChoice{}, invalid("review", "needs a level (none, light or full) and a reason")
	}
	return ParseReviewChoice(raw, ChosenByHost)
}

type itemRules func(label string, raw PlanItemInput) (TaskKind, Role, PlanProblems)

func proposedItemRules(label string, raw PlanItemInput) (TaskKind, Role, PlanProblems) {
	kind, err := ParseTaskKind(raw.Kind)
	role, roleErr := ParseRole(raw.Role)
	switch {
	case err != nil:
		return "", role, PlanProblems{{Item: label, Field: "kind", Reason: "must be code, document or research, got " + strconv.QuoteToASCII(clip(raw.Kind, maxKeyEcho))}}
	case roleErr != nil || !slices.Contains(kind.Roles(), role):
		echo := role.String()
		if roleErr != nil {
			echo = strconv.QuoteToASCII(clip(raw.Role, maxKeyEcho))
		}
		return kind.unlessCode(), role, PlanProblems{{Item: label, Field: "role", Reason: kind.roleRule() + ", got " + echo}}
	}
	return kind.unlessCode(), role, nil
}

func storedItemRules(label string, raw PlanItemInput) (TaskKind, Role, PlanProblems) {
	var problems PlanProblems
	kind, err := ParseTaskKind(raw.Kind)
	if err != nil {
		problems = append(problems, PlanProblem{Item: label, Field: "kind", Reason: "is not a known kind"})
	}
	role, err := ParseRole(raw.Role)
	if err != nil {
		problems = append(problems, PlanProblem{Item: label, Field: "role", Reason: "is not a known role"})
	}
	return kind.unlessCode(), role, problems
}

func (p *planParser) parseDependencies(raw []PlanItemInput) {
	graph := map[PlanKey][]PlanKey{}
	for i, item := range raw {
		seen := map[PlanKey]bool{}
		for _, text := range item.DependsOn {
			dep, own := PlanKey(text), p.items[i].key
			switch {
			case !p.keys[dep]:
				p.add(p.labels[i], "depends_on", "refers to "+strconv.Quote(clip(text, maxKeyEcho))+", which is not an item of this plan")
			case dep == own:
				p.add(p.labels[i], "depends_on", "depends on itself")
			case seen[dep]:
				p.add(p.labels[i], "depends_on", "lists "+strconv.Quote(text)+" twice")
			default:
				seen[dep] = true
				p.items[i].dependsOn = append(p.items[i].dependsOn, dep)
				graph[own] = append(graph[own], dep)
				p.checkResearchWait(i, dep)
			}
		}
	}
	for _, cycle := range dependencyCycles(p.unique, graph) {
		names := make([]string, 0, len(cycle)+1)
		for _, key := range append(cycle, cycle[0]) {
			names = append(names, key.String())
		}
		p.add(strconv.Quote(cycle[0].String()), "depends_on", "is part of a dependency cycle: "+strings.Join(names, " -> "))
	}
}

func (p *planParser) checkResearchWait(i int, dep PlanKey) {
	if !p.proposed || p.items[i].Kind() != KindResearch {
		return
	}
	j := slices.IndexFunc(p.items, func(item PlanItem) bool { return item.key == dep })
	if kind := p.items[j].Kind(); kind != KindResearch {
		p.add(p.labels[i], "depends_on", "a research task waits only for other research tasks, and "+strconv.Quote(dep.String())+" is a "+kind.String()+" task")
	}
}

func itemLabel(index int, key string) string {
	if key == "" {
		return "item " + strconv.Itoa(index+1)
	}
	return "item " + strconv.Quote(clip(key, maxKeyEcho))
}

func reasonOf(err error) string {
	_, reason := fieldAndReason(err)
	return reason
}

func fieldAndReason(err error) (string, string) {
	if ve, ok := errors.AsType[*ValidationError](err); ok {
		return ve.Field, ve.Reason
	}
	return "contract", err.Error()
}

func contractField(field string) string {
	if field == "path" {
		return "scope"
	}
	return field
}

func dependencyCycles[K comparable](keys []K, graph map[K][]K) [][]K {
	const (
		unseen = iota
		walking
		finished
	)
	state := map[K]int{}
	var stack []K
	var cycles [][]K
	var visit func(K)
	visit = func(key K) {
		state[key] = walking
		stack = append(stack, key)
		for _, dep := range graph[key] {
			switch state[dep] {
			case unseen:
				visit(dep)
			case walking:
				cycles = append(cycles, slices.Clone(stack[slices.Index(stack, dep):]))
			}
		}
		stack = stack[:len(stack)-1]
		state[key] = finished
	}
	for _, key := range keys {
		if state[key] == unseen {
			visit(key)
		}
	}
	return cycles
}
