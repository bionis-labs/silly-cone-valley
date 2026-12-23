package skills

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type Refreshed struct {
	Updated []domain.SkillID
	Failed  []BulkFailure
}

func (s *Service) Refresh(ctx context.Context) (Refreshed, error) {
	entries, err := s.library.Entries(ctx)
	if err != nil {
		return Refreshed{}, fmt.Errorf("skills: read the library: %w", err)
	}
	var targets []bulkTarget
	for _, e := range entries {
		recorded, ok := recordedRef(e)
		if !ok {
			continue
		}
		ref := recorded
		if pin, ok := s.pinOf(e); ok && e.Origin.Ref == "" {
			ref = pin
		}
		if behind(e, ref) {
			targets = append(targets, bulkTarget{skill: domain.CatalogueSkill{Ref: ref}, origin: e.Origin})
		}
	}
	return s.replaceAll(ctx, targets, nil)
}

func (s *Service) replaceAll(ctx context.Context, targets []bulkTarget, failed []BulkFailure) (Refreshed, error) {
	out := Refreshed{Failed: failed}
	if len(targets) > 0 {
		finish, err := s.beginBulk(PhaseIdle, len(targets))
		if err != nil {
			return Refreshed{}, err
		}
		defer finish()
	}
	var mu sync.Mutex
	s.readTargets(ctx, targets, func(i int, got bulkOutcome) {
		ref := targets[i].skill.Ref
		err := got.err
		if err == nil {
			err = s.replaceReviewed(ctx, got.review)
		}
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			failure := BulkFailure{Name: ref.Name(), Reason: err.Error()}
			gone := errors.Is(got.err, domain.ErrNotFound)
			if got.read && got.err != nil {
				s.refuse(refusal{commit: ref.Commit(), failure: failure, gone: gone})
			}
			if gone {
				s.log.InfoContext(ctx, "skills: an installed skill is no longer at its source and stays as it is", "skill", ref.Name(), "reason", failure.Reason)
				return
			}
			out.Failed = append(out.Failed, failure)
			return
		}
		out.Updated = append(out.Updated, ref.Name())
		if left := got.review.Skipped; len(left) > 0 {
			s.log.InfoContext(ctx, "skills: files of an updated skill were left out", "skill", ref.Name(), "files", left)
		}
	})
	if err := ctx.Err(); err != nil {
		return Refreshed{}, err
	}
	slices.Sort(out.Updated)
	slices.SortFunc(out.Failed, func(a, b BulkFailure) int { return cmp.Compare(a.Name, b.Name) })
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stale = out.Failed
	return out, nil
}

func recordedRef(e Entry) (domain.SkillRef, bool) {
	o := e.Origin
	if e.Source != domain.SkillInstalled || e.Damaged != "" || e.Modified || (o.Kind != domain.OriginCatalogue && o.Kind != domain.OriginGithub) {
		return domain.SkillRef{}, false
	}
	ref, err := domain.ParseSkillRef(e.ID().String(), o.Source, o.Path, o.Commit)
	return ref, err == nil
}

func (s *Service) pinOf(e Entry) (domain.SkillRef, bool) {
	if e.Origin.Kind != domain.OriginCatalogue {
		return domain.SkillRef{}, false
	}
	i := slices.IndexFunc(s.catalog, func(c domain.CatalogueSkill) bool { return c.Ref.Name() == e.ID() && c.Ref.Commit() != "" })
	if i < 0 {
		return domain.SkillRef{}, false
	}
	return s.catalog[i].Ref, true
}

func behind(e Entry, ref domain.SkillRef) bool {
	return e.Origin.Reader < domain.SkillReaderGeneration || ref.Commit() != e.Origin.Commit
}

func (s *Service) replaceReviewed(ctx context.Context, review Review) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.library.Package(ctx, review.Package.ID()); err != nil {
		return err
	}
	return s.library.Replace(ctx, review.Package, review.Origin)
}
