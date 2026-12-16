package skills

import (
	"context"
	"fmt"
	"slices"
	"sync"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type Refreshed struct {
	Updated []domain.SkillID
	Failed  []BulkFailure
}

func (s *Service) RefreshAtStart(ctx context.Context) {
	got, err := s.Refresh(ctx)
	switch {
	case err != nil:
		s.log.WarnContext(ctx, "skills: the installed skills could not be checked against their sources, they stay as they are", "error", err)
	case len(got.Updated)+len(got.Failed) > 0:
		s.log.InfoContext(ctx, "skills: installed skills were refreshed from their sources", "updated", len(got.Updated), "failed", len(got.Failed))
	}
	for _, f := range got.Failed {
		s.log.WarnContext(ctx, "skills: an installed skill could not be refreshed and stays as it is", "skill", f.Name, "reason", f.Reason)
	}
}

func (s *Service) Refresh(ctx context.Context) (Refreshed, error) {
	got, err := s.refresh(ctx)
	if err == nil {
		s.mu.Lock()
		s.stale = got.Failed
		s.mu.Unlock()
	}
	return got, err
}

func (s *Service) refresh(ctx context.Context) (Refreshed, error) {
	targets, err := s.refreshTargets(ctx)
	if err != nil || len(targets) == 0 {
		return Refreshed{}, err
	}
	finish, err := s.beginBulk(PhaseIdle, len(targets))
	if err != nil {
		return Refreshed{}, err
	}
	defer finish()
	var mu sync.Mutex
	var out Refreshed
	s.readTargets(ctx, targets, func(i int, got bulkOutcome) {
		name := targets[i].skill.Ref.Name()
		err := got.err
		if err == nil {
			err = s.replaceReviewed(ctx, got.review)
		}
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			out.Failed = append(out.Failed, BulkFailure{Name: name, Reason: err.Error()})
			return
		}
		out.Updated = append(out.Updated, name)
	})
	slices.Sort(out.Updated)
	return out, nil
}

func (s *Service) refreshTargets(ctx context.Context) ([]bulkTarget, error) {
	entries, err := s.library.Entries(ctx)
	if err != nil {
		return nil, fmt.Errorf("skills: read the library: %w", err)
	}
	var targets []bulkTarget
	for _, e := range entries {
		ref, due := s.refreshRef(e)
		if due {
			targets = append(targets, bulkTarget{skill: domain.CatalogueSkill{Ref: ref}})
		}
	}
	return targets, nil
}

func (s *Service) refreshRef(e Entry) (domain.SkillRef, bool) {
	o := e.Origin
	if e.Source != domain.SkillInstalled || e.Damaged != "" || e.Modified || (o.Kind != domain.OriginCatalogue && o.Kind != domain.OriginGithub) {
		return domain.SkillRef{}, false
	}
	recorded, err := domain.ParseSkillRef(e.ID().String(), o.Source, o.Path, o.Commit)
	if err != nil {
		return domain.SkillRef{}, false
	}
	ref := recorded
	if o.Kind == domain.OriginCatalogue {
		if i := slices.IndexFunc(s.catalog, func(c domain.CatalogueSkill) bool { return c.Ref.Name() == e.ID() && c.Ref.Commit() != "" }); i >= 0 {
			ref = s.catalog[i].Ref
		}
	}
	return ref, o.Reader < domain.SkillReaderGeneration || ref.Commit() != o.Commit
}

func (s *Service) replaceReviewed(ctx context.Context, review Review) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, err := s.entry(ctx, review.Package.ID())
	switch {
	case err != nil:
		return err
	case entry.Source != domain.SkillInstalled || entry.Modified || entry.Damaged != "":
		return Refused("%s was changed in the library while it was read, so it was left as it is", review.Package.ID())
	}
	return s.library.Replace(ctx, review.Package, review.Origin)
}
