package review

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type researchCheck struct {
	spot   []domain.SpotClaim
	web    domain.WebAccess
	inputs bool
}

func (s *Service) WithResearch(research Research) *Service {
	s.research = research
	return s
}

func (s *Service) researchCheckOf(ctx context.Context, req Request) (researchCheck, error) {
	body, truncated, err := s.git.Show(ctx, req.Repository.String(), req.Subject.Commit(), domain.ResearchReportFile)
	if err != nil {
		return researchCheck{}, fmt.Errorf("review: read the report: %w", err)
	}
	if truncated {
		return researchCheck{}, fmt.Errorf("%w: %s is too large to read", domain.ErrInvalid, domain.ResearchReportFile)
	}
	doc, err := domain.ParseResearchMarkdown(body)
	if err != nil {
		return researchCheck{}, fmt.Errorf("review: %s is not the report the engine writes: %w", domain.ResearchReportFile, err)
	}
	var evidence domain.ResearchEvidence
	if s.research != nil {
		if evidence, err = s.research.Evidence(ctx, req.Task); err != nil {
			return researchCheck{}, fmt.Errorf("review: read what the research opened: %w", err)
		}
	}
	var cited []domain.WebAddress
	for _, source := range doc.Report().Sources() {
		if source.Record() == "" && evidence.Opens(source) {
			cited = append(cited, source.Address())
		}
	}
	return researchCheck{spot: domain.SpotCheck(req.Subject.Commit(), doc), web: domain.CitedWeb(cited...), inputs: len(evidence.Inputs) > 0}, nil
}

func (s *Service) researchSession(id domain.RunID) (*session, error) {
	sess, err := s.liveSession(id)
	switch {
	case err != nil:
		return nil, err
	case !detachedFor(sess.req.Task):
		return nil, fmt.Errorf("%w: only the review of a research task opens sources", domain.ErrConflict)
	case s.research == nil:
		return nil, fmt.Errorf("%w: this engine cannot open the sources of a report", domain.ErrConflict)
	}
	return sess, nil
}

func (s *Service) FetchPage(ctx context.Context, id domain.RunID, url string, offset int) (string, error) {
	sess, err := s.researchSession(id)
	if err != nil {
		return "", err
	}
	address, err := domain.ParseWebAddress(url)
	if err != nil {
		return "", err
	}
	if !slices.Contains(sess.research.web.Cited(), address) {
		return "", fmt.Errorf("%w: this review opens only the addresses the report cites and the research opened, and %s is not one of them", domain.ErrInvalid, address)
	}
	return s.research.ReviewFetch(ctx, sess.req.Task.ID(), id, url, offset)
}

func (s *Service) HasInputs(_ context.Context, id domain.RunID) (bool, error) {
	sess, err := s.liveSession(id)
	if err != nil {
		return false, err
	}
	return sess.research.inputs, nil
}

func (s *Service) ReadRecord(ctx context.Context, id domain.RunID, record string, offset int) (string, error) {
	sess, err := s.researchSession(id)
	if err != nil {
		return "", err
	}
	return s.research.ReadInput(ctx, sess.req.Task, record, offset)
}

func (s *Service) uncheckedClaims(ctx context.Context, sess *session, id domain.RunID, review domain.Review) error {
	if len(sess.research.spot) == 0 || review.Verdict() != domain.ReviewApproved {
		return nil
	}
	var evidence domain.ResearchEvidence
	if s.research != nil {
		var err error
		if evidence, err = s.research.ReviewEvidence(ctx, sess.req.Task, id); err != nil {
			return fmt.Errorf("review: read what this review opened: %w", err)
		}
	}
	problems := domain.UncheckedClaims(sess.research.spot, review, evidence)
	if len(problems) == 0 {
		return nil
	}
	return fmt.Errorf("%w: an approval needs the spot check of every claim review_context lists: cite the claim's line of %s in the %s category and open at least one of its sources in this review, with web_fetch for an address or records_read for a record. Not done yet: %s",
		domain.ErrInvalid, domain.ResearchReportFile, domain.SourcesCategory, strings.Join(problems, "; "))
}

func spotCheckOf(spot []domain.SpotClaim) []SpotClaim {
	out := make([]SpotClaim, 0, len(spot))
	for _, c := range spot {
		claim := SpotClaim{Claim: c.Claim.ID().String(), Line: c.Line}
		for _, source := range c.Sources {
			tool := domain.WebFetchTool
			if source.Record() != "" {
				tool = domain.RecordsReadTool
			}
			claim.Sources = append(claim.Sources, SpotSource{Source: source.ID().String(), Ref: source.Ref(), Tool: tool})
		}
		out = append(out, claim)
	}
	return out
}
