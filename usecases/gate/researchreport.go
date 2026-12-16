package gate

import (
	"context"
	"errors"
	"fmt"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func (s *Service) researchReport(ctx context.Context, r *run) (domain.ReceiptVerdict, []domain.Evidence, error) {
	listing, err := s.tree.Listing(ctx, r.place.Repository, r.place.Subject.Commit())
	if errors.Is(err, ErrTreeTooLarge) {
		return fail("the tree of this commit is too large to list, so the report cannot be found")
	}
	if err != nil {
		return "", nil, err
	}
	entry, found := listing[domain.ResearchReportFile]
	switch {
	case !found:
		return fail(domain.ResearchReportFile + " is not in the commit")
	case entry.Kind != EntryFile:
		return fail(domain.ResearchReportFile + " is not a regular file: a symlink, a submodule or a folder cannot be the report")
	case entry.Size > domain.MaxResearchMarkdownBytes:
		return fail(fmt.Sprintf("%s is larger than %d bytes", domain.ResearchReportFile, domain.MaxResearchMarkdownBytes))
	}
	contents, err := s.tree.Contents(ctx, r.place.Repository, []Entry{entry})
	if err != nil {
		return "", nil, err
	}
	document, err := domain.ParseResearchMarkdown(string(contents[0]))
	if err != nil {
		return fail(domain.ResearchReportFile + " is not the report the engine writes: " + err.Error())
	}
	report := document.Report()
	evidence, err := s.evidenceOf(ctx, r.job.Task)
	if err != nil {
		return "", nil, err
	}
	for _, source := range report.Sources() {
		if mismatch := flagMismatch(source, evidence); mismatch != "" {
			return fail(mismatch)
		}
	}
	return domain.VerdictPass, []domain.Evidence{{Kind: domain.EvidenceArtifact, Summary: fmt.Sprintf("%d claims and %d sources checked", len(report.Claims()), len(report.Sources()))}}, nil
}

func (s *Service) evidenceOf(ctx context.Context, t domain.Task) (domain.ResearchEvidence, error) {
	if s.facts == nil {
		return domain.ResearchEvidence{}, nil
	}
	return s.facts.Evidence(ctx, t)
}

func flagMismatch(source domain.Source, evidence domain.ResearchEvidence) string {
	switch opened := evidence.Opens(source); {
	case source.Opened() && !opened:
		return fmt.Sprintf("source %s is marked opened, and the engine has no record that a run of this task opened %s", source.ID(), source.Ref())
	case !source.Opened() && opened && source.Record() == "":
		return fmt.Sprintf("source %s is marked not opened, and the engine's record says a run of this task opened %s", source.ID(), source.Ref())
	}
	return ""
}

func fail(summary string) (domain.ReceiptVerdict, []domain.Evidence, error) {
	return domain.VerdictFail, []domain.Evidence{{Kind: domain.EvidenceArtifact, Summary: clip(summary)}}, nil
}
