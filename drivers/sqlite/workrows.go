package sqlite

import (
	"encoding/json/v2"
	"errors"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type evidencePayload struct {
	Kind    string        `json:"kind"`
	Ref     string        `json:"ref"`
	Summary string        `json:"summary"`
	Rules   []rulePayload `json:"rules,omitempty"`
	Notes   []string      `json:"notes,omitempty"`
}

type rulePayload struct {
	Rule  string `json:"rule"`
	Count int    `json:"count"`
}

func evidencePayloads(evidence []domain.Evidence) []evidencePayload {
	out := make([]evidencePayload, len(evidence))
	for i, e := range evidence {
		out[i] = evidencePayload{Kind: string(e.Kind), Ref: e.Ref, Summary: e.Summary, Notes: e.Notes}
		for _, r := range e.Rules {
			out[i].Rules = append(out[i].Rules, rulePayload{string(r.Rule), r.Count})
		}
	}
	return out
}

type taskRow struct {
	id, project, contract, state, persona, run string
	attempts                                   int
	bases, blocker                             string
	delivery, checklist, frozen                string
	landings                                   string
	goal, deps, role, size, merge              string
	priority                                   int
	stalled, kind, record                      string
	workType, owner, review, ownerComments     string
}

func (r taskRow) restore() (domain.Task, error) {
	var s domain.TaskSnapshot
	var err error
	if s.ID, err = domain.ParseTaskID(r.id); err != nil {
		return domain.Task{}, err
	}
	if s.ProjectID, err = domain.ParseProjectID(r.project); err != nil {
		return domain.Task{}, err
	}
	var contract contractPayload
	if err := json.Unmarshal([]byte(r.contract), &contract); err != nil {
		return domain.Task{}, err
	}
	var checklist []checklistEntryPayload
	if err := json.Unmarshal([]byte(r.checklist), &checklist); err != nil {
		return domain.Task{}, err
	}
	s.Contract, s.Checklist = contract.record(), checklistEntries(checklist)
	s.State, s.Attempts, s.Blocker, s.Frozen = domain.TaskState(r.state), r.attempts, r.blocker, r.frozen
	if r.persona != "" {
		if s.Persona, err = domain.ParsePersonaID(r.persona); err != nil {
			return domain.Task{}, err
		}
	}
	if r.run != "" {
		if s.Run, err = domain.ParseRunID(r.run); err != nil {
			return domain.Task{}, err
		}
	}
	if s.Pin, err = restorePin(r.bases); err != nil {
		return domain.Task{}, err
	}
	if s.Delivery, err = restoreDelivery(r.delivery); err != nil {
		return domain.Task{}, err
	}
	if s.Landings, err = restoreLandings(r.landings); err != nil {
		return domain.Task{}, err
	}
	if r.goal != "" {
		if s.Goal, err = domain.ParseGoalID(r.goal); err != nil {
			return domain.Task{}, err
		}
	}
	var deps []string
	if err := json.Unmarshal([]byte(r.deps), &deps); err != nil {
		return domain.Task{}, err
	}
	for _, dep := range deps {
		id, err := domain.ParseTaskID(dep)
		if err != nil {
			return domain.Task{}, err
		}
		s.Deps = append(s.Deps, id)
	}
	s.Role, s.Kind, s.Size, s.Priority, s.Merge, s.Stalled = domain.Role(r.role), domain.TaskKind(r.kind), domain.Size(r.size), r.priority, r.merge, r.stalled
	s.Record, s.WorkType, s.Owner = domain.RecordID(r.record), domain.WorkType(r.workType), domain.PersonaID(r.owner)
	if r.review != "" {
		var review reviewChoicePayload
		if err := json.Unmarshal([]byte(r.review), &review); err != nil {
			return domain.Task{}, err
		}
		s.Review = review.record()
	}
	if r.ownerComments != "" {
		var ask ownerAskPayload
		if err := json.Unmarshal([]byte(r.ownerComments), &ask); err != nil {
			return domain.Task{}, err
		}
		s.Ask = domain.OwnerAsk{After: ask.After, Commit: ask.Commit, Comments: lineComments(ask.Comments)}
	}
	return domain.RestoreTask(s)
}

type ownerAskPayload struct {
	After    int                  `json:"after"`
	Commit   string               `json:"commit"`
	Comments []lineCommentPayload `json:"comments"`
}

type lineCommentPayload struct {
	Path  string `json:"path"`
	Side  string `json:"side"`
	Line  int    `json:"line"`
	Quote string `json:"quote"`
	Text  string `json:"text"`
}

func ownerAskColumn(ask domain.OwnerAsk) (string, error) {
	if len(ask.Comments) == 0 {
		return "", nil
	}
	data, err := json.Marshal(ownerAskPayload{After: ask.After, Commit: ask.Commit, Comments: lineCommentPayloads(ask.Comments)})
	return string(data), err
}

func lineCommentPayloads(comments []domain.LineComment) []lineCommentPayload {
	out := make([]lineCommentPayload, len(comments))
	for i, c := range comments {
		out[i] = lineCommentPayload(c)
	}
	return out
}

func lineComments(payloads []lineCommentPayload) []domain.LineComment {
	out := make([]domain.LineComment, len(payloads))
	for i, p := range payloads {
		out[i] = domain.LineComment(p)
	}
	return out
}

func taskIDStrings(ids []domain.TaskID) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = id.String()
	}
	return out
}

func restoreLandings(text string) ([]domain.RootLanding, error) {
	var payloads []rootLandingPayload
	if err := json.Unmarshal([]byte(text), &payloads); err != nil {
		return nil, err
	}
	return rootLandings(payloads)
}

func restoreDelivery(text string) (domain.Delivery, error) {
	var payloads []rootSubjectPayload
	if err := json.Unmarshal([]byte(text), &payloads); err != nil || len(payloads) == 0 {
		return domain.Delivery{}, err
	}
	roots, err := rootSubjects(payloads)
	if err != nil {
		return domain.Delivery{}, err
	}
	return domain.NewDelivery(roots)
}

func restorePin(bases string) (domain.Pin, error) {
	var payloads []rootCommitPayload
	if err := json.Unmarshal([]byte(bases), &payloads); err != nil {
		return domain.Pin{}, err
	}
	if len(payloads) == 0 {
		return domain.Pin{}, nil
	}
	b, err := rootCommits(payloads)
	return domain.NewPin(b), err
}

type receiptRow struct {
	root, gate, commit, tree, verdict, evidence, started, ended, review string
}

func (r receiptRow) restore(task domain.TaskID) (domain.Receipt, error) {
	gate, err := domain.ParseGateID(r.gate)
	if err != nil {
		return domain.Receipt{}, err
	}
	subject, err := domain.ParseSubject(r.commit, r.tree)
	if err != nil {
		return domain.Receipt{}, err
	}
	verdict, err := domain.ParseReceiptVerdict(r.verdict)
	if err != nil {
		return domain.Receipt{}, err
	}
	var payloads []evidencePayload
	if err := json.Unmarshal([]byte(r.evidence), &payloads); err != nil {
		return domain.Receipt{}, err
	}
	var evidence []domain.Evidence
	for _, p := range payloads {
		decoded := domain.Evidence{Kind: domain.EvidenceKind(p.Kind), Ref: p.Ref, Summary: p.Summary, Notes: p.Notes}
		for _, rule := range p.Rules {
			decoded.Rules = append(decoded.Rules, domain.RuleCount{Rule: domain.GuardRule(rule.Rule), Count: rule.Count})
		}
		evidence = append(evidence, decoded)
	}
	started, err := parseTime(r.started)
	if err != nil {
		return domain.Receipt{}, err
	}
	ended, err := parseTime(r.ended)
	if err != nil {
		return domain.Receipt{}, err
	}
	root, err := rootIDOf(r.root)
	if err != nil {
		return domain.Receipt{}, err
	}
	if r.review == "" {
		receipt, err := domain.NewReceipt(task, gate, subject, verdict, evidence, started, ended)
		return receipt.In(root), err
	}
	review, err := decodeReview(r.review)
	if err != nil {
		return domain.Receipt{}, err
	}
	receipt, err := domain.NewReviewReceipt(task, gate, subject, review, started, ended)
	if err == nil && receipt.Verdict() != verdict {
		return domain.Receipt{}, errors.New("the stored verdict does not match the stored review")
	}
	return receipt.In(root), err
}

func reviewColumn(r domain.ReviewRecord) (string, error) {
	if r.IsZero() {
		return "", nil
	}
	raw, err := json.Marshal(reviewChoiceOf(r))
	return string(raw), err
}
