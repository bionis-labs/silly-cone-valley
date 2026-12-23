package skills

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	ScopeFloor = "floor"
	ScopeAll   = "all"
	ScopeRole  = "role"

	ScopeCatalogue = "catalogue"

	bulkWorkers = 4
	bulkTimeout = 3 * time.Minute

	PhaseIdle       = "idle"
	PhasePreviewing = "previewing"
	PhaseInstalling = "installing"
)

type RecommendScope struct {
	Kind string
	Role domain.Role
}

func ParseRecommendScope(kind, role string) (RecommendScope, error) {
	switch kind {
	case ScopeFloor, ScopeAll, ScopeCatalogue:
		return RecommendScope{Kind: kind}, nil
	case ScopeRole:
		parsed, err := domain.ParseRole(role)
		if err != nil {
			return RecommendScope{}, err
		}
		return RecommendScope{Kind: kind, Role: parsed}, nil
	}
	return RecommendScope{}, fmt.Errorf("%w: choose floor, all, role or catalogue", domain.ErrInvalid)
}

type BulkItem struct {
	Name        domain.SkillID
	Description string
	Source      string
	Path        string
	Commit      string
	Hash        string
	Size        int
	Skipped     []string
	Roles       []domain.Role
}

type BulkFailure struct {
	Name   domain.SkillID
	Reason string
}

type BulkLeft struct {
	Name   domain.SkillID
	Reason string
}

type BulkReview struct {
	Items  []BulkItem
	Failed []BulkFailure
	Left   []BulkLeft
	Size   int
}

type BulkResult struct {
	Installed []domain.SkillID
	Already   []domain.SkillID
	Failed    []BulkFailure
}

type BulkProgress struct {
	Phase string
	Done  int
	Total int
}

type bulkRun struct {
	phase atomic.Value
	done  atomic.Int64
	total atomic.Int64
}

func (s *Service) Progress() BulkProgress {
	phase, _ := s.bulk.phase.Load().(string)
	if phase == "" {
		phase = PhaseIdle
	}
	return BulkProgress{Phase: phase, Done: int(s.bulk.done.Load()), Total: int(s.bulk.total.Load())}
}

func (s *Service) beginBulk(phase string, total int) (func(), error) {
	if !s.bulkMu.TryLock() {
		return nil, Refused("another bulk install is already running. Wait for it to finish")
	}
	s.bulk.phase.Store(phase)
	s.bulk.done.Store(0)
	s.bulk.total.Store(int64(total))
	return func() {
		s.bulk.phase.Store(PhaseIdle)
		s.bulkMu.Unlock()
	}, nil
}

type bulkTarget struct {
	skill  domain.CatalogueSkill
	roles  []domain.Role
	origin domain.SkillOrigin
}

func (s *Service) rolesOf(ctx context.Context, scope RecommendScope) ([]domain.Role, error) {
	switch scope.Kind {
	case ScopeAll:
		return domain.Roles(), nil
	case ScopeRole:
		return []domain.Role{scope.Role}, nil
	}
	floor, err := s.people.Floor(ctx)
	if err != nil {
		return nil, fmt.Errorf("skills: read the roster: %w", err)
	}
	var roles []domain.Role
	for _, p := range floor {
		if !slices.Contains(roles, p.Role) {
			roles = append(roles, p.Role)
		}
	}
	return roles, nil
}

func (s *Service) catalogueTargets(entries []Entry) ([]bulkTarget, []BulkLeft) {
	var targets []bulkTarget
	var left []BulkLeft
	for _, c := range s.catalog {
		id := c.Ref.Name()
		switch {
		case slices.ContainsFunc(entries, func(e Entry) bool { return e.ID() == id }):
			left = append(left, BulkLeft{Name: id, Reason: "already in the library"})
		case c.Ref.Commit() == "":
			left = append(left, BulkLeft{Name: id, Reason: "the catalogue pins no commit for it"})
		default:
			roles := make([]domain.Role, 0, len(c.Roles))
			for _, r := range c.Roles {
				roles = append(roles, r.Role)
			}
			targets = append(targets, bulkTarget{skill: c, roles: roles})
		}
	}
	return targets, left
}

func (s *Service) targets(ctx context.Context, scope RecommendScope) ([]bulkTarget, []BulkLeft, error) {
	if scope.Kind == ScopeCatalogue {
		entries, err := s.library.Entries(ctx)
		if err != nil {
			return nil, nil, fmt.Errorf("skills: read the library: %w", err)
		}
		targets, left := s.catalogueTargets(entries)
		return targets, left, nil
	}
	roles, err := s.rolesOf(ctx, scope)
	if err != nil {
		return nil, nil, err
	}
	entries, err := s.library.Entries(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("skills: read the library: %w", err)
	}
	var targets []bulkTarget
	var left []BulkLeft
	seen := map[domain.SkillID]int{}
	for _, role := range roles {
		for _, id := range domain.SkillsOfRole(role).Core {
			if i, ok := seen[id]; ok {
				if i >= 0 {
					targets[i].roles = append(targets[i].roles, role)
				}
				continue
			}
			seen[id] = -1
			catalogued := slices.IndexFunc(s.catalog, func(c domain.CatalogueSkill) bool { return c.Ref.Name() == id })
			switch {
			case slices.ContainsFunc(entries, func(e Entry) bool { return e.ID() == id }):
				left = append(left, BulkLeft{Name: id, Reason: "already in the library"})
			case !domain.SkillOnByDefault(id, role, false):
				left = append(left, BulkLeft{Name: id, Reason: "ships with the app"})
			case catalogued < 0:
				left = append(left, BulkLeft{Name: id, Reason: "not in the catalogue"})
			case s.catalog[catalogued].Ref.Commit() == "":
				left = append(left, BulkLeft{Name: id, Reason: "the catalogue pins no commit for it"})
			default:
				seen[id] = len(targets)
				targets = append(targets, bulkTarget{skill: s.catalog[catalogued], roles: []domain.Role{role}})
			}
		}
	}
	return targets, left, nil
}

type bulkGroup struct {
	source  string
	commit  string
	members []int
}

func groupsOf(targets []bulkTarget) []bulkGroup {
	var groups []bulkGroup
	for i, t := range targets {
		at := slices.IndexFunc(groups, func(g bulkGroup) bool { return g.source == t.skill.Ref.Source() && g.commit == t.skill.Ref.Commit() })
		if at < 0 {
			groups = append(groups, bulkGroup{source: t.skill.Ref.Source(), commit: t.skill.Ref.Commit()})
			at = len(groups) - 1
		}
		groups[at].members = append(groups[at].members, i)
	}
	return groups
}

type bulkOutcome struct {
	review Review
	read   bool
	err    error
}

func (s *Service) readGroup(ctx context.Context, targets []bulkTarget, group bulkGroup, each func(i int, out bulkOutcome)) {
	first := targets[group.members[0]].skill.Ref
	failAll := func(err error) {
		for _, i := range group.members {
			each(i, bulkOutcome{err: err})
		}
	}
	gh, err := domain.ParseGithubSkill(first.Source(), first.Path(), first.Commit())
	if err != nil {
		failAll(err)
		return
	}
	downloadCtx, cancel := context.WithTimeout(ctx, bulkTimeout)
	data, err := s.download(downloadCtx, gh)
	cancel()
	if err != nil {
		failAll(err)
		return
	}
	for _, i := range group.members {
		ref := targets[i].skill.Ref
		member, err := domain.ParseGithubSkill(ref.Source(), ref.Path(), ref.Commit())
		if err != nil {
			each(i, bulkOutcome{err: err})
			continue
		}
		asked := targets[i].origin
		got, err := s.githubIn(cmp.Or(asked.Kind, domain.OriginCatalogue), member, data)
		if err != nil {
			each(i, bulkOutcome{read: true, err: err})
			continue
		}
		got.folder, got.named, got.origin.Ref = ref.Name().String(), ref.Name(), asked.Ref
		review, err := s.finish(got)
		each(i, bulkOutcome{review: review, read: true, err: err})
	}
}

func (s *Service) readTargets(ctx context.Context, targets []bulkTarget, each func(i int, out bulkOutcome)) {
	groups := groupsOf(targets)
	work := make(chan bulkGroup)
	var wg sync.WaitGroup
	for range min(bulkWorkers, len(groups)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for group := range work {
				s.readGroup(ctx, targets, group, func(i int, out bulkOutcome) {
					each(i, out)
					s.bulk.done.Add(1)
				})
			}
		}()
	}
	for _, group := range groups {
		work <- group
	}
	close(work)
	wg.Wait()
}

func (s *Service) PreviewRecommended(ctx context.Context, scope RecommendScope) (BulkReview, error) {
	targets, left, err := s.targets(ctx, scope)
	if err != nil {
		return BulkReview{}, err
	}
	finish, err := s.beginBulk(PhasePreviewing, len(targets))
	if err != nil {
		return BulkReview{}, err
	}
	defer finish()
	outcomes := make([]bulkOutcome, len(targets))
	var mu sync.Mutex
	s.readTargets(ctx, targets, func(i int, out bulkOutcome) {
		mu.Lock()
		outcomes[i] = out
		mu.Unlock()
	})
	review := BulkReview{Items: []BulkItem{}, Failed: []BulkFailure{}, Left: left}
	if review.Left == nil {
		review.Left = []BulkLeft{}
	}
	for i, out := range outcomes {
		t := targets[i]
		switch {
		case out.err != nil:
			review.Failed = append(review.Failed, BulkFailure{Name: t.skill.Ref.Name(), Reason: out.err.Error()})
		default:
			pkg := out.review.Package
			review.Items = append(review.Items, BulkItem{
				Name: pkg.ID(), Description: pkg.Description(), Source: out.review.Origin.Source, Path: out.review.Origin.Path, Commit: out.review.Origin.Commit,
				Hash: pkg.Hash(), Size: pkg.Size(), Skipped: out.review.Skipped, Roles: t.roles,
			})
			review.Size += pkg.Size()
		}
	}
	return review, nil
}

func (s *Service) InstallRecommended(ctx context.Context, scope RecommendScope, hashes map[domain.SkillID]string) (BulkResult, error) {
	targets, _, err := s.targets(ctx, scope)
	if err != nil {
		return BulkResult{}, err
	}
	result := BulkResult{Installed: []domain.SkillID{}, Already: []domain.SkillID{}, Failed: []BulkFailure{}}
	var chosen []bulkTarget
	for _, name := range slices.Sorted(maps.Keys(hashes)) {
		at := slices.IndexFunc(targets, func(t bulkTarget) bool { return t.skill.Ref.Name() == name })
		switch {
		case at >= 0:
			chosen = append(chosen, targets[at])
		case s.installedAlready(ctx, name):
			result.Already = append(result.Already, name)
		default:
			result.Failed = append(result.Failed, BulkFailure{Name: name, Reason: "it is not part of this install, so it was not installed"})
		}
	}
	finish, err := s.beginBulk(PhaseInstalling, len(chosen))
	if err != nil {
		return BulkResult{}, err
	}
	defer finish()
	var mu sync.Mutex
	s.readTargets(ctx, chosen, func(i int, out bulkOutcome) {
		name := chosen[i].skill.Ref.Name()
		var err error
		if out.err == nil {
			_, err = s.installReviewed(ctx, out.review, hashes[name])
		} else {
			err = out.err
		}
		mu.Lock()
		defer mu.Unlock()
		switch {
		case err == nil:
			result.Installed = append(result.Installed, name)
		case s.installedAlready(ctx, name):
			result.Already = append(result.Already, name)
		default:
			result.Failed = append(result.Failed, BulkFailure{Name: name, Reason: err.Error()})
		}
	})
	slices.Sort(result.Installed)
	slices.Sort(result.Already)
	slices.SortFunc(result.Failed, func(a, b BulkFailure) int { return cmp.Compare(a.Name, b.Name) })
	return result, nil
}

func (s *Service) installedAlready(ctx context.Context, id domain.SkillID) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.entry(ctx, id)
	return err == nil
}
