package domain_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func planItem(key string, deps ...string) domain.PlanItemInput {
	return domain.PlanItemInput{
		Key: key, Role: "builder", Size: "M", DependsOn: deps,
		Contract: domain.ContractInput{Title: "Task " + key, Objective: "Do " + key + ".", Criteria: []string{"It works."}},
		Review:   domain.ReviewChoiceInput{Level: "full", Reason: "The test plan asks for the whole review."},
	}
}

func problemsOf(t *testing.T, in domain.PlanInput) domain.PlanProblems {
	t.Helper()
	_, err := domain.ParsePlan(in)
	require.ErrorIs(t, err, domain.ErrInvalid)
	problems, ok := err.(domain.PlanProblems)
	require.True(t, ok)
	return problems
}

func keysOf(keys []domain.PlanKey) []string {
	out := make([]string, len(keys))
	for i, k := range keys {
		out[i] = k.String()
	}
	return out
}

func TestParsePlan_AcceptsAValidPlanAndKeepsInputOrder(t *testing.T) {
	plan, err := domain.ParsePlan(domain.PlanInput{Rationale: "  endpoint first  ", Items: []domain.PlanItemInput{planItem("docs", "api"), planItem("api")}})

	require.NoError(t, err)
	require.Equal(t, "endpoint first", plan.Rationale())
	items := plan.Items()
	require.Len(t, items, 2)
	require.Equal(t, domain.PlanKey("docs"), items[0].Key())
	require.Equal(t, []domain.PlanKey{"api"}, items[0].DependsOn())
	require.Equal(t, domain.RoleBuilder, items[0].Role())
	require.Equal(t, domain.SizeM, items[0].Size())
	require.Equal(t, "Task docs", items[0].Contract().Title().String())
}

func TestParsePlan_ItemCountIsOneToThirty(t *testing.T) {
	for _, tt := range []struct {
		count int
		ok    bool
	}{{0, false}, {1, true}, {12, true}, {30, true}, {31, false}} {
		t.Run(strconv.Itoa(tt.count), func(t *testing.T) {
			in := domain.PlanInput{}
			for i := range tt.count {
				in.Items = append(in.Items, planItem("t"+strconv.Itoa(i)))
			}

			_, err := domain.ParsePlan(in)

			if tt.ok {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, domain.ErrInvalid)
			require.Contains(t, err.Error(), "plan items:")
		})
	}
}

func TestParsePlan_KeysMatchThePatternAndAreUnique(t *testing.T) {
	for _, good := range []string{"a", "0", "a-b", "x" + strings.Repeat("y", 31)} {
		_, err := domain.ParsePlanKey(good)
		require.NoError(t, err, good)
	}
	for _, bad := range []string{"", "-a", "A", "a_b", "a b", "a.b", "é", strings.Repeat("a", 33)} {
		_, err := domain.ParsePlanKey(bad)
		require.ErrorIs(t, err, domain.ErrInvalid, bad)
	}

	problems := problemsOf(t, domain.PlanInput{Items: []domain.PlanItemInput{planItem("a"), planItem("a"), planItem("Bad Key")}})

	require.Equal(t, []domain.PlanProblem{
		{Item: `item "a"`, Field: "key", Reason: "is used by an earlier item"},
		{Item: `item "Bad Key"`, Field: "key", Reason: "must be 1 to 32 lowercase letters, digits or hyphens and must not start with a hyphen"},
	}, []domain.PlanProblem(problems))
}

func TestParsePlan_EveryItemNeedsAnObjectiveAndACriterion(t *testing.T) {
	noObjective, noCriteria := planItem("a"), planItem("b")
	noObjective.Contract.Objective = " "
	noCriteria.Contract.Criteria = nil

	problems := problemsOf(t, domain.PlanInput{Items: []domain.PlanItemInput{noObjective, noCriteria}})

	require.Len(t, problems, 2)
	require.Equal(t, "objective", problems[0].Field)
	require.Equal(t, `item "a"`, problems[0].Item)
	require.Equal(t, "criteria", problems[1].Field)
	require.Equal(t, `item "b"`, problems[1].Item)
}

func TestParsePlan_AnItemWithNeitherObjectiveNorCriteriaReportsBoth(t *testing.T) {
	bare := planItem("a")
	bare.Contract = domain.ContractInput{Title: "Bare"}

	problems := problemsOf(t, domain.PlanInput{Items: []domain.PlanItemInput{bare}})

	require.Equal(t, []string{"objective", "criteria"}, []string{problems[0].Field, problems[1].Field})
}

func TestParsePlan_ABrokenContractIsReportedAlongsideTheMissingParts(t *testing.T) {
	bad := planItem("a")
	bad.Contract.Title = ""
	bad.Contract.Criteria = nil
	bad.Contract.Scope = []string{"/abs"}

	problems := problemsOf(t, domain.PlanInput{Items: []domain.PlanItemInput{bad}})

	fields := []string{}
	for _, p := range problems {
		fields = append(fields, p.Field)
	}
	require.Contains(t, fields, "title")
	require.Contains(t, fields, "criteria")
}

func TestParsePlan_ABadScopeIsReportedAsScope(t *testing.T) {
	item := planItem("a")
	item.Contract.Scope = []string{"../escape"}

	problems := problemsOf(t, domain.PlanInput{Items: []domain.PlanItemInput{item}})

	require.Equal(t, "scope", problems[0].Field)
}

func TestParsePlan_EveryKindAndRolePairIsAcceptedOrRefusedWithTheRuleOfItsKind(t *testing.T) {
	for _, tt := range []struct {
		name, kind, role, want string
	}{
		{"code by a builder", "code", "builder", ""},
		{"code by a qa engineer", "code", "qa", ""},
		{"code by a lawyer", "code", "legal", "a code task is built by a builder, a QA engineer, a devops engineer or a UX designer, got legal"},
		{"a document by a pm", "document", "pm", ""},
		{"research by a pm", "research", "pm", ""},
		{"a missing kind by a builder", "", "builder", ""},
		{"code by the architect", "code", "architect", "a code task is built by a builder, a QA engineer, a devops engineer or a UX designer, got architect"},
		{"code by the researcher", "code", "researcher", "a code task is built by a builder, a QA engineer, a devops engineer or a UX designer, got researcher"},
		{"code by nobody", "code", "nobody", `a code task is built by a builder, a QA engineer, a devops engineer or a UX designer, got "nobody"`},
		{"code with no role", "code", "", `a code task is built by a builder, a QA engineer, a devops engineer or a UX designer, got ""`},
		{"a missing kind by the architect", "", "architect", "a code task is built by a builder, a QA engineer, a devops engineer or a UX designer, got architect"},
		{"a document by the architect", "document", "architect", ""},
		{"a document by a builder", "document", "builder", ""},
		{"a document by the researcher", "document", "researcher", "a document task is written by an architect, a builder, a PM, a QA engineer, a lawyer, a growth lead, a devops engineer or a UX designer, got researcher"},
		{"a document by the host", "document", "host", "a document task is written by an architect, a builder, a PM, a QA engineer, a lawyer, a growth lead, a devops engineer or a UX designer, got host"},
		{"a document by the reviewer", "document", "reviewer", "a document task is written by an architect, a builder, a PM, a QA engineer, a lawyer, a growth lead, a devops engineer or a UX designer, got reviewer"},
		{"a document by nobody", "document", "nobody", `a document task is written by an architect, a builder, a PM, a QA engineer, a lawyer, a growth lead, a devops engineer or a UX designer, got "nobody"`},
		{"a document with no role", "document", "", `a document task is written by an architect, a builder, a PM, a QA engineer, a lawyer, a growth lead, a devops engineer or a UX designer, got ""`},
		{"research by the researcher", "research", "researcher", ""},
		{"research by a builder", "research", "builder", "a research task is done by a researcher, a PM, a growth lead, a lawyer or a UX designer, got builder"},
		{"research by the architect", "research", "architect", "a research task is done by a researcher, a PM, a growth lead, a lawyer or a UX designer, got architect"},
		{"research by the reviewer", "research", "reviewer", "a research task is done by a researcher, a PM, a growth lead, a lawyer or a UX designer, got reviewer"},
		{"research by nobody", "research", "nobody", `a research task is done by a researcher, a PM, a growth lead, a lawyer or a UX designer, got "nobody"`},
		{"research with no role", "research", "", `a research task is done by a researcher, a PM, a growth lead, a lawyer or a UX designer, got ""`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			item := planItem("a")
			item.Kind, item.Role = tt.kind, tt.role

			plan, err := domain.ParsePlan(domain.PlanInput{Items: []domain.PlanItemInput{item}})

			if tt.want == "" {
				require.NoError(t, err)
				require.Equal(t, tt.role, plan.Items()[0].Role().String())
				return
			}
			require.Equal(t, domain.PlanProblems{{Item: `item "a"`, Field: "role", Reason: tt.want}}, err)
		})
	}
}

func TestParsePlan_ADocumentKeepsItsKindAndACodeItemKeepsNone(t *testing.T) {
	doc := planItem("a")
	doc.Kind, doc.Role = "document", "architect"

	plan, err := domain.ParsePlan(domain.PlanInput{Items: []domain.PlanItemInput{doc, planItem("b", "a")}})

	require.NoError(t, err)
	require.Equal(t, []domain.TaskKind{domain.KindDocument, domain.KindCode}, []domain.TaskKind{plan.Items()[0].Kind(), plan.Items()[1].Kind()})
	require.Equal(t, []string{"document", ""}, []string{plan.Input().Items[0].Kind, plan.Input().Items[1].Kind})
}

func TestParsePlan_SizeIsRequiredAndIsSMOrL(t *testing.T) {
	for _, good := range []string{"S", "M", "L", "m", " l "} {
		_, err := domain.ParseSize(good)
		require.NoError(t, err, good)
	}
	for _, bad := range []string{"", "XL", "medium"} {
		item := planItem("a")
		item.Size = bad

		problems := problemsOf(t, domain.PlanInput{Items: []domain.PlanItemInput{item}})

		require.Equal(t, "size", problems[0].Field, bad)
	}
}

func TestParsePlan_DependenciesMustExistBeOtherItemsAndBeListedOnce(t *testing.T) {
	problems := problemsOf(t, domain.PlanInput{Items: []domain.PlanItemInput{
		planItem("a", "ghost"), planItem("b", "b"), planItem("c", "a", "a"),
	}})

	require.Equal(t, []domain.PlanProblem{
		{Item: `item "a"`, Field: "depends_on", Reason: `refers to "ghost", which is not an item of this plan`},
		{Item: `item "b"`, Field: "depends_on", Reason: "depends on itself"},
		{Item: `item "c"`, Field: "depends_on", Reason: `lists "a" twice`},
	}, []domain.PlanProblem(problems))
}

func TestParsePlan_ADependencyCycleNamesItsKeys(t *testing.T) {
	problems := problemsOf(t, domain.PlanInput{Items: []domain.PlanItemInput{planItem("a", "c"), planItem("b", "a"), planItem("c", "b"), planItem("free")}})

	require.Len(t, problems, 1)
	require.Equal(t, `"a"`, problems[0].Item)
	require.Equal(t, "depends_on", problems[0].Field)
	require.Equal(t, "is part of a dependency cycle: a -> c -> b -> a", problems[0].Reason)
}

func TestParsePlan_TwoItemsThatWaitForEachOtherAreACycle(t *testing.T) {
	problems := problemsOf(t, domain.PlanInput{Items: []domain.PlanItemInput{planItem("a", "b"), planItem("b", "a")}})

	require.Len(t, problems, 1)
	require.Contains(t, problems[0].Reason, "a -> b -> a")
}

func TestParsePlan_ARationaleLongerThanFourThousandRunesIsRefused(t *testing.T) {
	_, err := domain.ParsePlan(domain.PlanInput{Rationale: strings.Repeat("é", 4000), Items: []domain.PlanItemInput{planItem("a")}})
	require.NoError(t, err)

	problems := problemsOf(t, domain.PlanInput{Rationale: strings.Repeat("é", 4001), Items: []domain.PlanItemInput{planItem("a")}})

	require.Equal(t, "rationale", problems[0].Field)
}

func TestParsePlan_CollectsEveryProblemInOneErrorWithOneLineEach(t *testing.T) {
	noCriteria := planItem("one")
	noCriteria.Contract.Criteria = nil
	badRole := planItem("two", "ghost")
	badRole.Role = "pm"
	noSize := planItem("three", "four")
	noSize.Size = ""
	cyc := planItem("four", "three")

	_, err := domain.ParsePlan(domain.PlanInput{Rationale: strings.Repeat("x", 4001), Items: []domain.PlanItemInput{noCriteria, badRole, noSize, cyc}})

	require.ErrorIs(t, err, domain.ErrInvalid)
	lines := strings.Split(err.Error(), "\n")
	require.Equal(t, "the plan has 6 problems", lines[0])
	require.Len(t, lines, 7)
	for _, line := range lines[1:] {
		require.True(t, strings.HasPrefix(line, "- "), line)
	}
	for _, want := range []string{`plan rationale:`, `item "one" criteria:`, `item "two" role:`, `item "two" depends_on:`, `item "three" size:`, `item "three"`} {
		require.Contains(t, err.Error(), want)
	}
}

func TestParsePlan_AnItemWithoutAKeyIsNamedByItsPosition(t *testing.T) {
	item := planItem("")

	problems := problemsOf(t, domain.PlanInput{Items: []domain.PlanItemInput{planItem("a"), item}})

	require.Equal(t, "item 2", problems[0].Item)
}

func TestPlan_OrderPutsDependenciesFirstAndBreaksTiesByInputOrder(t *testing.T) {
	plan, err := domain.ParsePlan(domain.PlanInput{Items: []domain.PlanItemInput{
		planItem("docs", "api", "ui"), planItem("ui", "api"), planItem("api"), planItem("lint"),
	}})
	require.NoError(t, err)

	require.Equal(t, []string{"api", "ui", "docs", "lint"}, keysOf(plan.Order()))
	require.Equal(t, keysOf(plan.Order()), keysOf(plan.Order()))
}

func TestPlan_OrderOfIndependentItemsIsInputOrder(t *testing.T) {
	plan, err := domain.ParsePlan(domain.PlanInput{Items: []domain.PlanItemInput{planItem("c"), planItem("a"), planItem("b")}})
	require.NoError(t, err)

	require.Equal(t, []string{"c", "a", "b"}, keysOf(plan.Order()))
}

func TestPlan_InputRoundTripsThroughParsePlan(t *testing.T) {
	first := planItem("a")
	first.Contract.Constraints = []string{"Keep it small."}
	first.Contract.Scope = []string{"internal/**"}
	plan, err := domain.ParsePlan(domain.PlanInput{Rationale: "why", Items: []domain.PlanItemInput{planItem("b", "a"), first}})
	require.NoError(t, err)

	again, err := domain.ParsePlan(plan.Input())

	require.NoError(t, err)
	require.Equal(t, plan.Input(), again.Input())
}

func TestPlanProblems_UnwrapToInvalid(t *testing.T) {
	require.ErrorIs(t, domain.PlanProblems{{Field: "items", Reason: "x"}}, domain.ErrInvalid)
}

func TestPlanFingerprint_IsTheSameForTheSamePlanAndDiffersForAnyChange(t *testing.T) {
	build := func(mutate func(*domain.PlanInput)) string {
		in := domain.PlanInput{Rationale: "why", Items: []domain.PlanItemInput{planItem("a"), planItem("b", "a")}}
		mutate(&in)
		plan, err := domain.ParsePlan(in)
		require.NoError(t, err)
		return plan.Fingerprint()
	}
	base := build(func(*domain.PlanInput) {})

	require.Equal(t, base, build(func(*domain.PlanInput) {}))
	require.Len(t, base, 64)
	changes := map[string]func(*domain.PlanInput){
		"rationale":  func(in *domain.PlanInput) { in.Rationale = "other" },
		"title":      func(in *domain.PlanInput) { in.Items[0].Contract.Title = "Other" },
		"objective":  func(in *domain.PlanInput) { in.Items[0].Contract.Objective = "Other." },
		"criteria":   func(in *domain.PlanInput) { in.Items[0].Contract.Criteria = []string{"It works.", "More."} },
		"constraint": func(in *domain.PlanInput) { in.Items[1].Contract.Constraints = []string{"no network"} },
		"scope":      func(in *domain.PlanInput) { in.Items[1].Contract.Scope = []string{"docs/**"} },
		"size":       func(in *domain.PlanInput) { in.Items[0].Size = "L" },
		"dependency": func(in *domain.PlanInput) { in.Items[1].DependsOn = nil },
		"key":        func(in *domain.PlanInput) { in.Items[0].Key = "c"; in.Items[1].DependsOn = []string{"c"} },
		"order":      func(in *domain.PlanInput) { in.Items[0], in.Items[1] = in.Items[1], in.Items[0] },
		"dropped":    func(in *domain.PlanInput) { in.Items = in.Items[:1] },
	}
	for name, change := range changes {
		require.NotEqual(t, base, build(change), name)
	}
}

func TestPlanFingerprint_DoesNotConfuseWhereOneTextEndsAndTheNextBegins(t *testing.T) {
	one := planItem("a")
	one.Contract.Criteria = []string{"x", "yz"}
	other := planItem("a")
	other.Contract.Criteria = []string{"xy", "z"}
	planOne, err := domain.ParsePlan(domain.PlanInput{Items: []domain.PlanItemInput{one}})
	require.NoError(t, err)
	planOther, err := domain.ParsePlan(domain.PlanInput{Items: []domain.PlanItemInput{other}})
	require.NoError(t, err)

	require.NotEqual(t, planOne.Fingerprint(), planOther.Fingerprint())
}

func TestParsePlan_AMissingKindAndTheCodeKindAreTheSameItem(t *testing.T) {
	missing := planItem("a")
	explicit := planItem("a")
	explicit.Kind = "code"

	for name, item := range map[string]domain.PlanItemInput{"missing": missing, "explicit": explicit} {
		plan, err := domain.ParsePlan(domain.PlanInput{Items: []domain.PlanItemInput{item}})

		require.NoError(t, err, name)
		require.Equal(t, domain.KindCode, plan.Items()[0].Kind(), name)
		require.Empty(t, plan.Input().Items[0].Kind, name)
	}
}

func TestParsePlan_AResearchItemKeepsItsKindAndItsResearcher(t *testing.T) {
	item := planItem("a")
	item.Kind, item.Role = "research", "researcher"

	plan, err := domain.ParsePlan(domain.PlanInput{Items: []domain.PlanItemInput{item, planItem("b", "a")}})

	require.NoError(t, err)
	require.Equal(t, domain.KindResearch, plan.Items()[0].Kind())
	require.Equal(t, domain.RoleResearcher, plan.Items()[0].Role())
	require.Equal(t, "research", plan.Input().Items[0].Kind)
	require.Equal(t, domain.KindCode, plan.Items()[1].Kind())
}

func TestParsePlan_AResearchTaskWaitsOnlyForOtherResearchTasks(t *testing.T) {
	research := func(key string, deps ...string) domain.PlanItemInput {
		item := planItem(key, deps...)
		item.Kind, item.Role = "research", "researcher"
		return item
	}
	document := planItem("doc")
	document.Kind, document.Role = "document", "architect"

	for name, tt := range map[string]struct {
		items []domain.PlanItemInput
		want  string
	}{
		"research after research":   {[]domain.PlanItemInput{research("a"), research("b", "a")}, ""},
		"research after code":       {[]domain.PlanItemInput{planItem("a"), research("b", "a")}, `a research task waits only for other research tasks, and "a" is a code task`},
		"research after a document": {[]domain.PlanItemInput{document, research("b", "doc")}, `a research task waits only for other research tasks, and "doc" is a document task`},
		"code after research":       {[]domain.PlanItemInput{research("a"), planItem("b", "a")}, ""},
		"a document after research": {[]domain.PlanItemInput{research("a"), func() domain.PlanItemInput { d := document; d.DependsOn = []string{"a"}; return d }()}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := domain.ParsePlan(domain.PlanInput{Items: tt.items})

			if tt.want == "" {
				require.NoError(t, err)
				return
			}
			require.Equal(t, domain.PlanProblems{{Item: `item "b"`, Field: "depends_on", Reason: tt.want}}, err)
		})
	}
}

func TestParsePlan_RefusesAnUnknownKindAndEchoesAtMostAShortPart(t *testing.T) {
	item := planItem("a")
	item.Kind = "poetry"
	long := planItem("b")
	long.Kind = strings.Repeat("x", 200)

	problems := problemsOf(t, domain.PlanInput{Items: []domain.PlanItemInput{item, long}})

	require.Len(t, problems, 2)
	require.Equal(t, `item "a" kind: must be code, document or research, got "poetry"`, problems[0].String())
	require.Less(t, len(problems[1].String()), 120)
	require.Contains(t, problems[1].String(), "must be code, document or research")
}

func TestParsePlan_AKindThatLooksLikeCodeIsEchoedInAsciiSoItCannotBeMistakenForIt(t *testing.T) {
	item := planItem("a")
	item.Kind = "\u0441\u043ede"

	problems := problemsOf(t, domain.PlanInput{Items: []domain.PlanItemInput{item}})

	require.Equal(t, `item "a" kind: must be code, document or research, got "\u0441\u043ede"`, problems[0].String())
}

func TestParsePlan_ListsAKindProblemBesideTheOtherProblemsOfTheItem(t *testing.T) {
	item := planItem("a")
	item.Kind = "research"
	item.Size = "XL"

	problems := problemsOf(t, domain.PlanInput{Items: []domain.PlanItemInput{item}})

	require.Len(t, problems, 2)
}

func TestPlanFingerprint_OfACodePlanKeepsItsValueFromBeforeKindsExisted(t *testing.T) {
	plan, err := domain.ParsePlan(domain.PlanInput{Rationale: "why", Items: []domain.PlanItemInput{planItem("a"), planItem("b", "a")}})
	require.NoError(t, err)

	require.Equal(t, "70c6c12d5bbb96bb8927cc95a439079ec15d9ebd78f0d13842db90fc47a8325e", plan.Fingerprint())
}
