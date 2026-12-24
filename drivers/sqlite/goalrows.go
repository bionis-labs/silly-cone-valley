package sqlite

import (
	"encoding/json/v2"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type planItemPayload struct {
	Key       string              `json:"key"`
	Contract  contractPayload     `json:"contract"`
	Kind      string              `json:"kind,omitempty"`
	Role      string              `json:"role"`
	Size      string              `json:"size"`
	DependsOn []string            `json:"depends_on"`
	Review    reviewChoicePayload `json:"review,omitzero"`
	Consults  []consultPayload    `json:"consults,omitempty"`
}

type teamNeedPayload struct {
	Role   string `json:"role"`
	Count  int    `json:"count"`
	Reason string `json:"reason"`
}

type planPayload struct {
	Rationale string            `json:"rationale"`
	Items     []planItemPayload `json:"items"`
	TeamNeeds []teamNeedPayload `json:"team_needs,omitempty"`
}

func planPayloadOf(in domain.PlanInput) planPayload {
	items := make([]planItemPayload, len(in.Items))
	for i, item := range in.Items {
		items[i] = planItemPayload{
			Key: item.Key, Contract: contractRecordPayload(domain.ContractRecord(item.Contract)), Kind: item.Kind, Role: item.Role, Size: item.Size,
			DependsOn: append([]string{}, item.DependsOn...), Review: reviewChoicePayload{Level: item.Review.Level, Reason: item.Review.Reason},
			Consults: consultInputPayloads(item.Consults),
		}
	}
	var needs []teamNeedPayload
	for _, need := range in.TeamNeeds {
		needs = append(needs, teamNeedPayload{Role: need.Role, Count: need.Count, Reason: need.Reason})
	}
	return planPayload{Rationale: in.Rationale, Items: items, TeamNeeds: needs}
}

func consultInputPayloads(in []domain.ConsultInput) []consultPayload {
	var out []consultPayload
	for _, c := range in {
		out = append(out, consultPayload(c))
	}
	return out
}

func consultInputsOf(payloads []consultPayload) []domain.ConsultInput {
	var out []domain.ConsultInput
	for _, c := range payloads {
		out = append(out, domain.ConsultInput(c))
	}
	return out
}

func (p planPayload) input() domain.PlanInput {
	in := domain.PlanInput{Rationale: p.Rationale}
	for _, item := range p.Items {
		in.Items = append(in.Items, domain.PlanItemInput{
			Key: item.Key, Contract: domain.ContractInput(item.Contract.record()), Kind: item.Kind, Role: item.Role, Size: item.Size, DependsOn: orNil(item.DependsOn),
			Review: domain.ReviewChoiceInput{Level: item.Review.Level, Reason: item.Review.Reason}, Consults: consultInputsOf(item.Consults),
		})
	}
	for _, need := range p.TeamNeeds {
		in.TeamNeeds = append(in.TeamNeeds, domain.TeamNeedInput{Role: need.Role, Count: need.Count, Reason: need.Reason})
	}
	return in
}

type goalRow struct {
	id, project, brief, rootBases, state, plan, problem, note, tasks string
	landings                                                         string
	autoChecked                                                      bool
	autoReason, autoCheckedAt, heldUntil, approvedBy, approvalNote   string
	reply                                                            string
	planAsked                                                        bool
	branch                                                           string
	pullAddress, pullBranch, pullRoot                                string
	checkLogs, issue                                                 string
	amendment, schedule                                              string
}

func timeText(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}

func parseTimeText(text string) (time.Time, error) {
	if text == "" {
		return time.Time{}, nil
	}
	return time.Parse(time.RFC3339Nano, text)
}

func (r goalRow) restore() (domain.Goal, error) {
	var s domain.GoalSnapshot
	var err error
	if s.ID, err = domain.ParseGoalID(r.id); err != nil {
		return domain.Goal{}, err
	}
	if s.ProjectID, err = domain.ParseProjectID(r.project); err != nil {
		return domain.Goal{}, err
	}
	var bases []rootCommitPayload
	if err := json.Unmarshal([]byte(r.rootBases), &bases); err != nil {
		return domain.Goal{}, err
	}
	if s.RootBases, err = rootCommits(bases); err != nil {
		return domain.Goal{}, err
	}
	var plan planPayload
	if err := json.Unmarshal([]byte(r.plan), &plan); err != nil {
		return domain.Goal{}, err
	}
	var tasks []string
	if err := json.Unmarshal([]byte(r.tasks), &tasks); err != nil {
		return domain.Goal{}, err
	}
	for _, text := range tasks {
		id, err := domain.ParseTaskID(text)
		if err != nil {
			return domain.Goal{}, err
		}
		s.Tasks = append(s.Tasks, id)
	}
	s.Brief, s.State, s.Plan, s.Problem, s.Note = r.brief, domain.GoalState(r.state), plan.input(), r.problem, r.note
	s.AutoChecked, s.AutoReason, s.ApprovedBy, s.ApprovalNote = r.autoChecked, r.autoReason, domain.Approver(r.approvedBy), r.approvalNote
	s.Reply, s.PlanAsked, s.Branch = r.reply, r.planAsked, r.branch
	s.PullAddress, s.PullBranch, s.PullRoot = r.pullAddress, r.pullBranch, domain.RootID(r.pullRoot)
	s.CheckLogs, s.Issue = domain.CheckLogs(r.checkLogs), r.issue
	s.Schedule = domain.ScheduleID(r.schedule)
	if s.HeldUntil, err = parseTimeText(r.heldUntil); err != nil {
		return domain.Goal{}, err
	}
	if s.AutoCheckAt, err = parseTimeText(r.autoCheckedAt); err != nil {
		return domain.Goal{}, err
	}
	if s.Landings, err = restoreLandings(r.landings); err != nil {
		return domain.Goal{}, err
	}
	if s.Amendment, err = decodeAmendment(r.amendment); err != nil {
		return domain.Goal{}, err
	}
	return domain.RestoreGoal(s)
}

type citationPayload struct {
	Path  string `json:"path"`
	Line  int    `json:"line"`
	Quote string `json:"quote"`
}

type categoryPayload struct {
	Category string            `json:"category"`
	Result   string            `json:"result"`
	Evidence []citationPayload `json:"evidence"`
}

type findingPayload struct {
	Severity string `json:"severity"`
	Category string `json:"category"`
	Path     string `json:"path"`
	Line     int    `json:"line"`
	Text     string `json:"text"`
	Fix      string `json:"fix"`
}

type reviewPayload struct {
	Verdict   string            `json:"verdict"`
	Results   []categoryPayload `json:"results"`
	Findings  []findingPayload  `json:"findings"`
	Dropped   int               `json:"dropped"`
	Reasoning string            `json:"reasoning,omitempty"`
	Reviewer  string            `json:"reviewer,omitempty"`
}

func encodeReview(r domain.Review) (string, error) {
	if r.Verdict() == "" {
		return "", nil
	}
	payload := reviewPayload{Verdict: string(r.Verdict()), Results: []categoryPayload{}, Findings: []findingPayload{}, Dropped: r.Dropped(), Reasoning: r.Reasoning(), Reviewer: r.Reviewer().String()}
	for _, c := range r.Results() {
		evidence := make([]citationPayload, len(c.Evidence))
		for i, e := range c.Evidence {
			evidence[i] = citationPayload(e)
		}
		payload.Results = append(payload.Results, categoryPayload{Category: c.Category, Result: string(c.Result), Evidence: evidence})
	}
	for _, f := range r.Findings() {
		payload.Findings = append(payload.Findings, findingPayload{string(f.Severity), f.Category, f.Path, f.Line, f.Text, f.Fix})
	}
	body, err := json.Marshal(payload)
	return string(body), err
}

func decodeReview(text string) (domain.Review, error) {
	var payload reviewPayload
	if err := json.Unmarshal([]byte(text), &payload); err != nil {
		return domain.Review{}, err
	}
	s := domain.ReviewSnapshot{Verdict: domain.ReviewVerdict(payload.Verdict), Dropped: payload.Dropped, Reasoning: payload.Reasoning, Reviewer: domain.PersonaID(payload.Reviewer)}
	for _, c := range payload.Results {
		result := domain.CategoryReview{Category: c.Category, Result: domain.CategoryResult(c.Result)}
		for _, e := range c.Evidence {
			result.Evidence = append(result.Evidence, domain.Citation(e))
		}
		s.Results = append(s.Results, result)
	}
	for _, f := range payload.Findings {
		s.Findings = append(s.Findings, domain.Finding{Severity: domain.Severity(f.Severity), Category: f.Category, Path: f.Path, Line: f.Line, Text: f.Text, Fix: f.Fix})
	}
	return domain.RestoreReview(s)
}
