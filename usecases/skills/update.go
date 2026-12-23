package skills

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	UpdateEvery  = time.Hour
	UpdateTick   = time.Minute
	maxRefsBytes = 16 << 20
)

type Environment interface {
	Now() time.Time
	After(d time.Duration) <-chan time.Time
}

type refusal struct {
	commit  string
	failure BulkFailure
	gone    bool
}

type sourceRefs struct {
	list string
	err  error
}

var errUnreached = errors.New("GitHub was not reached")

func (s *Service) KeepUpdated(ctx context.Context, env Environment, newest func() bool) {
	if !newest() {
		s.logged(ctx, s.Refresh)
	}
	var last time.Time
	for {
		if now := env.Now().Round(0); newest() && (last.IsZero() || now.Sub(last) >= UpdateEvery) && s.logged(ctx, s.Update) {
			last = now
		}
		select {
		case <-env.After(UpdateTick):
		case <-ctx.Done():
			return
		}
	}
}

func (s *Service) logged(ctx context.Context, pass func(context.Context) (Refreshed, error)) bool {
	got, err := pass(ctx)
	switch {
	case ctx.Err() != nil:
		return false
	case err != nil:
		s.log.InfoContext(ctx, "skills: the installed skills could not be checked against their sources, they stay as they are", "error", err)
		return false
	case len(got.Updated)+len(got.Failed) > 0:
		s.log.InfoContext(ctx, "skills: installed skills were read again from their sources", "updated", len(got.Updated), "failed", len(got.Failed))
	}
	for _, f := range got.Failed {
		s.log.WarnContext(ctx, "skills: an installed skill could not be updated and stays as it is", "skill", f.Name, "reason", f.Reason)
	}
	return true
}

func (s *Service) Update(ctx context.Context) (Refreshed, error) {
	entries, err := s.library.Entries(ctx)
	if err != nil {
		return Refreshed{}, fmt.Errorf("skills: read the library: %w", err)
	}
	sources := map[string]sourceRefs{}
	for _, e := range entries {
		if recorded, ok := recordedRef(e); ok && !domain.ValidCommit(e.Origin.Ref) {
			sources[recorded.Source()] = sourceRefs{}
		}
	}
	if err := s.readRefs(ctx, sources); err != nil {
		return Refreshed{}, err
	}
	var targets []bulkTarget
	var failed []BulkFailure
	for _, e := range entries {
		ref, ok := recordedRef(e)
		if !ok {
			continue
		}
		origin := e.Origin
		if !domain.ValidCommit(origin.Ref) {
			origin.Ref = cmp.Or(origin.Ref, domain.DefaultSkillRef)
			if ref, err = s.newestRef(e, ref, origin.Ref, sources[ref.Source()]); err != nil {
				failed = append(failed, BulkFailure{Name: e.ID(), Reason: err.Error()})
				continue
			}
		}
		if !behind(e, ref) {
			continue
		}
		if known, ok := s.refusedAt(e.ID(), ref.Commit()); ok {
			if !known.gone {
				failed = append(failed, known.failure)
			}
			continue
		}
		targets = append(targets, bulkTarget{skill: domain.CatalogueSkill{Ref: ref}, origin: origin})
	}
	return s.replaceAll(ctx, targets, failed)
}

func (s *Service) newestRef(e Entry, recorded domain.SkillRef, follow string, refs sourceRefs) (domain.SkillRef, error) {
	if refs.err != nil {
		return domain.SkillRef{}, refs.err
	}
	commit := commitOf(refs.list, follow)
	if commit == "" {
		return domain.SkillRef{}, Refused("GitHub has no %s in %s", follow, recorded.Source())
	}
	path := recorded.Path()
	if pin, ok := s.pinOf(e); ok && pin.Source() == recorded.Source() {
		path = pin.Path()
	}
	return domain.ParseSkillRef(e.ID().String(), recorded.Source(), path, commit)
}

func (s *Service) readRefs(ctx context.Context, sources map[string]sourceRefs) error {
	var mu sync.Mutex
	var wg sync.WaitGroup
	slots := make(chan struct{}, bulkWorkers)
	names := make([]string, 0, len(sources))
	for source := range sources {
		names = append(names, source)
	}
	unreached := 0
	for _, source := range names {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			list, err := s.refsOf(ctx, source)
			mu.Lock()
			defer mu.Unlock()
			sources[source] = sourceRefs{list: list, err: err}
			if errors.Is(err, errUnreached) {
				unreached++
			}
		})
	}
	wg.Wait()
	if len(names) > 0 && unreached == len(names) {
		return errUnreached
	}
	return ctx.Err()
}

func (s *Service) refsOf(ctx context.Context, source string) (string, error) {
	if s.loader == nil {
		return "", Refused("this engine has no web fetcher")
	}
	gh, err := domain.ParseGithubSkill(source, "", "")
	if err != nil {
		return "", err
	}
	address, err := gh.RefsAddress()
	if err != nil {
		return "", err
	}
	got, err := s.loader.Download(ctx, address, maxRefsBytes, domain.SkillRefsHosts)
	switch {
	case err != nil:
		return "", fmt.Errorf("%w for %s: %w", errUnreached, source, err)
	case !domain.OpensPage(got.Status):
		return "", Refused("GitHub answered with the status %d for %s. The repository may be gone or private", got.Status, source)
	}
	return string(got.Data), nil
}

func commitOf(refs, follow string) string {
	names := []string{follow, "refs/heads/" + follow, "refs/tags/" + follow + "^{}", "refs/tags/" + follow}
	found := make([]string, len(names))
	for line := range strings.SplitSeq(refs, "\n") {
		line, _, _ = strings.Cut(line, "\x00")
		left, name, _ := strings.Cut(line, " ")
		for i, wanted := range names {
			if commit := left[max(0, len(left)-domain.CommitLength):]; name == wanted && domain.ValidCommit(commit) {
				found[i] = commit
			}
		}
	}
	return cmp.Or(found...)
}

func (s *Service) refuse(r refusal) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refused[r.failure.Name] = r
}

func (s *Service) refusedAt(id domain.SkillID, commit string) (refusal, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	known, ok := s.refused[id]
	return known, ok && known.commit == commit
}
