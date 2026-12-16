package knowledge

import (
	"context"
	"path"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type offer struct {
	dir     string
	project domain.ProjectID
	folders map[domain.ProjectID]string
	files   map[domain.RecordID]string
	bases   map[domain.RecordID]string
}

type OfferInput struct {
	Run     domain.RunID
	Dir     string
	Project domain.ProjectID
	Section bool
}

func (s *Service) Offer(ctx context.Context, in OfferInput) (string, error) {
	if s.copies == nil || in.Dir == "" {
		return "", nil
	}
	entries, _, err := s.all(ctx)
	if err != nil {
		return "", err
	}
	projects, err := s.places.Projects(ctx)
	if err != nil {
		return "", err
	}
	o := &offer{dir: in.Dir, project: in.Project, folders: projectFolders(projects), files: map[domain.RecordID]string{}, bases: map[domain.RecordID]string{}}
	name := ""
	if in.Project != "" {
		i := slices.IndexFunc(projects, func(p Project) bool { return p.ID == in.Project })
		if i < 0 {
			return "", nil
		}
		name = projects[i].Name
	}
	files := map[string][]byte{}
	var section []domain.KnowledgeOffered
	elsewhere := map[domain.ProjectID]int{}
	for _, e := range entries {
		file, ok := o.fileOf(e)
		if e.Retired || !ok {
			continue
		}
		item := s.offered(ctx, e, file)
		o.files[e.ID], o.bases[e.ID], files[file] = file, e.Hash, []byte(domain.KnowledgeCopyText(item, s.zone))
		if in.Project == "" && e.Place.Level != domain.KnowledgeGlobal {
			elsewhere[e.Place.Project]++
			continue
		}
		section = append(section, item)
	}
	if err := s.copies.Place(ctx, in.Dir, files); err != nil {
		return "", err
	}
	s.offersMu.Lock()
	s.offers[in.Run] = o
	s.offersMu.Unlock()
	if !in.Section {
		return "", nil
	}
	folder := filepath.Join(in.Dir, domain.KnowledgeCopiesFolder)
	offer := domain.KnowledgeOffer{Run: in.Run, Project: name, Folder: folder, Zone: s.zone, Entries: section}
	for _, p := range projects {
		if n := elsewhere[p.ID]; n > 0 {
			offer.Elsewhere = append(offer.Elsewhere, domain.KnowledgeElsewhere{Name: p.Name, Count: n, Folder: filepath.Join(folder, "projects", o.folders[p.ID])})
		}
	}
	return domain.KnowledgeSection(offer), nil
}

func projectFolders(projects []Project) map[domain.ProjectID]string {
	folders := map[domain.ProjectID]string{}
	taken := map[string]bool{}
	for _, p := range projects {
		slug := domain.KnowledgeSlugOf(p.Name)
		name := slug
		for n := 2; taken[name]; n++ {
			name = slug + "-" + strconv.Itoa(n)
		}
		taken[name], folders[p.ID] = true, name
	}
	return folders
}

func (o *offer) fileOf(e Entry) (string, bool) {
	name := e.ID.Slug() + ".md"
	if e.Place.Level == domain.KnowledgeGlobal {
		return path.Join("global", name), true
	}
	within := path.Join("project", name)
	if e.Place.Level == domain.KnowledgeRoot {
		within = path.Join("roots", e.Place.Root.String(), name)
	}
	switch {
	case o.project != "" && e.Place.Project == o.project:
		return within, true
	case o.project == "" && o.folders[e.Place.Project] != "":
		return path.Join("projects", o.folders[e.Place.Project], within), true
	}
	return "", false
}

func (s *Service) offered(ctx context.Context, e Entry, file string) domain.KnowledgeOffered {
	return domain.KnowledgeOffered{
		ID: e.ID, Place: e.Place, Title: e.Title, When: e.When, Text: e.Text, By: s.nameOf(ctx, e.UpdatedBy), Updated: e.Updated, File: file,
		Research: e.Item != "" && s.places.Researched(ctx, e.Item),
	}
}

func (s *Service) Describe(ctx context.Context, e Entry) string {
	return domain.KnowledgeCopyText(s.offered(ctx, e, ""), s.zone)
}

func (s *Service) offerOf(run domain.RunID) *offer {
	if run == "" {
		return nil
	}
	s.offersMu.Lock()
	defer s.offersMu.Unlock()
	return s.offers[run]
}

func (s *Service) baseOf(run domain.RunID, id domain.RecordID) string {
	o := s.offerOf(run)
	if o == nil {
		return ""
	}
	s.offersMu.Lock()
	defer s.offersMu.Unlock()
	return o.bases[id]
}

func (s *Service) kept(ctx context.Context, run domain.RunID, e Entry, from domain.RecordID) {
	o := s.offerOf(run)
	if o == nil {
		return
	}
	file, ok := o.fileOf(e)
	s.offersMu.Lock()
	old := o.files[from]
	if from != "" {
		delete(o.files, from)
		delete(o.bases, from)
	}
	if ok {
		o.files[e.ID], o.bases[e.ID] = file, e.Hash
	}
	s.offersMu.Unlock()
	if old != "" && old != file {
		_ = s.copies.Drop(ctx, o.dir, old)
	}
	switch {
	case !ok:
	case e.Retired:
		_ = s.copies.Drop(ctx, o.dir, file)
	default:
		_ = s.copies.Put(ctx, o.dir, file, []byte(domain.KnowledgeCopyText(s.offered(ctx, e, file), s.zone)))
	}
}

func (s *Service) Release(ctx context.Context, run domain.RunID) error {
	s.offersMu.Lock()
	o := s.offers[run]
	delete(s.offers, run)
	s.offersMu.Unlock()
	if o == nil || s.copies == nil {
		return nil
	}
	return s.copies.Discard(ctx, o.dir)
}
