package skills

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type RefusedError struct{ Reason string }

func (e *RefusedError) Error() string { return e.Reason }

func (e *RefusedError) Is(target error) bool { return target == domain.ErrConflict }

func Refused(format string, args ...any) error {
	return &RefusedError{Reason: fmt.Sprintf(format, args...)}
}

type Entry struct {
	Skill     domain.Skill
	Source    domain.SkillSource
	Origin    domain.SkillOrigin
	Modified  bool
	Damaged   string
	DamagedID domain.SkillID
}

func (e Entry) ID() domain.SkillID {
	if e.Damaged != "" {
		return e.DamagedID
	}
	return e.Skill.ID()
}

func (e Entry) usable() bool { return !e.Modified && e.Damaged == "" }

func (e Entry) problem() string {
	switch {
	case e.Damaged != "":
		return e.ID().String() + " is damaged (" + e.Damaged + "), so it is not offered to anyone. Remove it and install it again"
	case e.Modified:
		return e.ID().String() + " was changed outside the app since it was installed, so it is not offered to anyone. Remove it and install it again"
	}
	return ""
}

func candidatesOf(entries []Entry) []domain.SkillCandidate {
	var out []domain.SkillCandidate
	for _, e := range entries {
		if e.usable() {
			out = append(out, domain.SkillCandidate{ID: e.ID(), Shipped: e.Source == domain.SkillShipped})
		}
	}
	return out
}

func (s *Service) loadChoices(ctx context.Context) (domain.SkillChoices, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	choices, err := s.choices.Load(ctx)
	if err != nil {
		return domain.SkillChoices{}, fmt.Errorf("skills: read the choices: %w", err)
	}
	return choices, nil
}

type Folder struct {
	Files   []domain.SkillFileData
	Skipped []string
}

type Library interface {
	Sync(ctx context.Context) error
	Entries(ctx context.Context) ([]Entry, error)
	Package(ctx context.Context, id domain.SkillID) (domain.SkillPackage, error)
	Install(ctx context.Context, pkg domain.SkillPackage, origin domain.SkillOrigin) error
	Replace(ctx context.Context, pkg domain.SkillPackage, origin domain.SkillOrigin) error
	Remove(ctx context.Context, id domain.SkillID) error
	ReadFolder(ctx context.Context, path string) (Folder, error)
	Place(ctx context.Context, dir string, packages []domain.SkillPackage) error
	Discard(ctx context.Context, dir string) error
	DiscardAll(ctx context.Context, runsDir string) error
}

type Choices interface {
	Load(ctx context.Context) (domain.SkillChoices, error)
	Save(ctx context.Context, choices domain.SkillChoices) error
}

type Fetcher interface {
	Fetch(ctx context.Context, address domain.WebAddress) (domain.WebPage, error)
}

type Downloader interface {
	Download(ctx context.Context, address domain.WebAddress, limit int, hosts []string) (domain.WebDownload, error)
}

type GlobalName struct {
	Name    string
	Damaged string
}

type Global interface {
	Names(ctx context.Context) ([]GlobalName, error)
	ReadSkill(ctx context.Context, name string) (Folder, error)
}

type Person struct {
	ID   domain.PersonaID
	Name string
	Role domain.Role
}

type People interface {
	Floor(ctx context.Context) ([]Person, error)
	Known(ctx context.Context, id domain.PersonaID) (Person, error)
}

type Service struct {
	mu      sync.Mutex
	bulkMu  sync.Mutex
	bulk    bulkRun
	library Library
	choices Choices
	fetcher Fetcher
	loader  Downloader
	global  Global
	people  People
	owner   OwnerSkills
	runs    string
	catalog []domain.CatalogueSkill
	stale   []BulkFailure
	now     func() time.Time
	log     *slog.Logger
}

func New(library Library, choices Choices, people People, now func() time.Time) *Service {
	return &Service{library: library, choices: choices, people: people, now: now, log: slog.New(slog.DiscardHandler)}
}

func (s *Service) WithFetcher(fetcher Fetcher) *Service {
	s.fetcher = fetcher
	return s
}

func (s *Service) WithDownloader(loader Downloader) *Service {
	s.loader = loader
	return s
}

func (s *Service) WithGlobal(global Global) *Service {
	s.global = global
	return s
}

func (s *Service) WithCatalogue(catalogue []domain.CatalogueSkill) *Service {
	s.catalog = catalogue
	return s
}

func (s *Service) WithRunFolders(dir string) *Service {
	s.runs = dir
	return s
}

func (s *Service) WithLogger(log *slog.Logger) *Service {
	s.log = log
	return s
}

func (s *Service) Start(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.library.Sync(ctx); err != nil {
		return fmt.Errorf("skills: write the shipped skills: %w", err)
	}
	if s.runs != "" {
		if err := s.library.DiscardAll(ctx, s.runs); err != nil {
			return fmt.Errorf("skills: remove the copies a stopped engine left: %w", err)
		}
	}
	return nil
}

type SkillView struct {
	Entry
	DefaultRoles []domain.Role
	EnabledFor   []domain.PersonaID
}

type PersonaSkills struct {
	Person
	Enabled []domain.SkillID
}

type CatalogueView struct {
	domain.CatalogueSkill
	Installed bool
}

type Snapshot struct {
	NotRefreshed []BulkFailure
	Skills       []SkillView
	Personas     []PersonaSkills
	Catalogue    []CatalogueView
}

func (s *Service) Snapshot(ctx context.Context) (Snapshot, error) {
	entries, err := s.library.Entries(ctx)
	if err != nil {
		return Snapshot{}, fmt.Errorf("skills: read the library: %w", err)
	}
	choices, err := s.loadChoices(ctx)
	if err != nil {
		return Snapshot{}, err
	}
	floor, err := s.people.Floor(ctx)
	if err != nil {
		return Snapshot{}, fmt.Errorf("skills: read the roster: %w", err)
	}
	usable := candidatesOf(entries)
	snap := Snapshot{Skills: make([]SkillView, 0, len(entries)), Personas: make([]PersonaSkills, 0, len(floor))}
	for _, p := range floor {
		snap.Personas = append(snap.Personas, PersonaSkills{Person: p, Enabled: choices.Enabled(p.ID, p.Role, usable)})
	}
	for _, e := range entries {
		view := SkillView{Entry: e}
		view.DefaultRoles = domain.DefaultSkillRoles(e.ID(), e.Source == domain.SkillShipped)
		for _, p := range snap.Personas {
			if slices.Contains(p.Enabled, e.ID()) {
				view.EnabledFor = append(view.EnabledFor, p.ID)
			}
		}
		snap.Skills = append(snap.Skills, view)
	}
	s.mu.Lock()
	snap.NotRefreshed = slices.Clone(s.stale)
	s.mu.Unlock()
	snap.Catalogue = make([]CatalogueView, 0, len(s.catalog))
	for _, c := range s.catalog {
		installed := slices.ContainsFunc(entries, func(e Entry) bool { return e.Source == domain.SkillInstalled && e.ID() == c.Ref.Name() })
		snap.Catalogue = append(snap.Catalogue, CatalogueView{CatalogueSkill: c, Installed: installed})
	}
	return snap, nil
}

type Detail struct {
	Entry
	Package domain.SkillPackage
}

func (s *Service) Detail(ctx context.Context, id string) (Detail, error) {
	skillID, err := domain.ParseSkillID(id)
	if err != nil {
		return Detail{}, err
	}
	entry, err := s.entry(ctx, skillID)
	if err != nil {
		return Detail{}, err
	}
	if entry.Damaged != "" {
		return Detail{}, Refused("%s", entry.problem())
	}
	pkg, err := s.library.Package(ctx, skillID)
	if err != nil {
		return Detail{}, fmt.Errorf("skills: read %s: %w", id, err)
	}
	return Detail{Entry: entry, Package: pkg}, nil
}

func (s *Service) entry(ctx context.Context, id domain.SkillID) (Entry, error) {
	entries, err := s.library.Entries(ctx)
	if err != nil {
		return Entry{}, fmt.Errorf("skills: read the library: %w", err)
	}
	i := slices.IndexFunc(entries, func(e Entry) bool { return e.ID() == id })
	if i < 0 {
		return Entry{}, domain.NotFound("skill", id)
	}
	return entries[i], nil
}

type SourceInput struct {
	Kind   string
	Value  string
	Source string
	Path   string
	Ref    string
}

type Review struct {
	Package domain.SkillPackage
	Origin  domain.SkillOrigin
	Skipped []string
	Asked   string
	Choose  []string
}

func (s *Service) PreviewSkill(ctx context.Context, in SourceInput) (Review, error) {
	review, err := s.read(ctx, in)
	if err != nil {
		return Review{}, err
	}
	if len(review.Choose) > 0 {
		return review, nil
	}
	if err := s.requireFree(ctx, review.Package.ID()); err != nil {
		return Review{}, err
	}
	return review, nil
}

type InstallInput struct {
	SourceInput
	Hash string
}

func (s *Service) InstallSkill(ctx context.Context, in InstallInput) (Entry, error) {
	if in.Hash == "" {
		return Entry{}, fmt.Errorf("%w: install what you reviewed: give the hash the review showed", domain.ErrInvalid)
	}
	review, err := s.read(ctx, in.SourceInput)
	if err != nil {
		return Entry{}, err
	}
	if len(review.Choose) > 0 {
		return Entry{}, Refused("that repository holds %d skills. Review it, pick one folder and install that", len(review.Choose))
	}
	return s.installReviewed(ctx, review, in.Hash)
}

func (s *Service) installReviewed(ctx context.Context, review Review, hash string) (Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !strings.EqualFold(hash, review.Package.Hash()) {
		return Entry{}, Refused("what is at that source is not what you reviewed, so nothing was installed. Review it again")
	}
	if err := s.requireFree(ctx, review.Package.ID()); err != nil {
		return Entry{}, err
	}
	stale, err := s.choices.Load(ctx)
	if err != nil {
		return Entry{}, fmt.Errorf("skills: read the choices: %w", err)
	}
	if err := s.choices.Save(ctx, stale.Without(review.Package.ID())); err != nil {
		return Entry{}, fmt.Errorf("skills: save the choices: %w", err)
	}
	if err := s.library.Install(ctx, review.Package, review.Origin); err != nil {
		return Entry{}, fmt.Errorf("skills: install %s: %w", review.Package.ID(), err)
	}
	return s.entry(ctx, review.Package.ID())
}

func (s *Service) requireFree(ctx context.Context, id domain.SkillID) error {
	entry, err := s.entry(ctx, id)
	switch {
	case err == nil && entry.Source == domain.SkillShipped:
		return Refused("a skill that ships with the app is already called %s. Rename this one in its SKILL.md", id)
	case err == nil:
		return Refused("a skill called %s is already installed. Remove it first, or rename this one in its SKILL.md", id)
	case errors.Is(err, domain.ErrNotFound):
		return nil
	}
	return err
}

func (s *Service) read(ctx context.Context, in SourceInput) (Review, error) {
	got, err := s.readSource(ctx, in)
	if err != nil || len(got.choose) > 0 {
		return Review{Origin: got.origin, Choose: got.choose}, err
	}
	return s.finish(got)
}

func (s *Service) finish(got sourced) (Review, error) {
	got.origin.At = s.now()
	pkg, err := domain.ParseSkillIn(got.folder, got.files)
	if err != nil {
		return Review{}, err
	}
	if got.named != "" && pkg.ID() != got.named {
		return Review{}, Refused("the catalogue lists this skill as %s, but the folder calls itself %s, so nothing was read", got.named, pkg.ID())
	}
	skipped := got.notes
	for _, skip := range pkg.Skipped() {
		skipped = append(skipped, skip.Path+": "+skip.Reason)
	}
	return Review{Package: pkg, Origin: got.origin, Skipped: skipped, Asked: got.asked}, nil
}

func folderOfAddress(address string) string {
	parsed, err := url.Parse(address)
	if err != nil {
		return ""
	}
	segments := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	last := segments[len(segments)-1]
	if strings.EqualFold(last, domain.SkillFileName) && len(segments) > 1 {
		return segments[len(segments)-2]
	}
	return strings.TrimSuffix(last, path.Ext(last))
}

func (s *Service) fetch(ctx context.Context, raw string) (text, final string, err error) {
	asked, err := domain.ParseWebAddress(raw)
	if err != nil {
		return "", "", err
	}
	if s.fetcher == nil {
		return "", "", Refused("this engine has no web fetcher")
	}
	page, err := s.fetcher.Fetch(ctx, asked)
	switch {
	case err != nil:
		return "", "", Refused("%s was not opened: %v", asked, err)
	case !domain.OpensPage(page.Status):
		return "", "", Refused("%s answered with the status %d, so nothing was read", page.Final, page.Status)
	case page.Bytes > domain.MaxSkillFileBytes:
		return "", "", fmt.Errorf("%w: %s is %d KB and a skill file is at most %d KB", domain.ErrTooLarge, asked, (page.Bytes+1023)>>10, domain.MaxSkillFileBytes>>10)
	}
	return page.Text, page.Final.String(), nil
}

func (s *Service) RemoveSkill(ctx context.Context, id string) error {
	skillID, err := domain.ParseSkillID(id)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, err := s.entry(ctx, skillID)
	if err != nil {
		return err
	}
	if entry.Source == domain.SkillShipped {
		return Refused("a skill that ships with the app cannot be removed. Switch it off for the personas that should not have it")
	}
	if err := s.library.Remove(ctx, skillID); err != nil {
		return fmt.Errorf("skills: remove %s: %w", id, err)
	}
	choices, err := s.choices.Load(ctx)
	if err != nil {
		return fmt.Errorf("skills: read the choices: %w", err)
	}
	if err := s.choices.Save(ctx, choices.Without(skillID)); err != nil {
		return fmt.Errorf("skills: save the choices: %w", err)
	}
	return nil
}

func (s *Service) SetSkillEnabled(ctx context.Context, personaID, skillID string, enabled bool) (PersonaSkills, error) {
	pid, err := domain.ParsePersonaID(personaID)
	if err != nil {
		return PersonaSkills{}, err
	}
	sid, err := domain.ParseSkillID(skillID)
	if err != nil {
		return PersonaSkills{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	person, err := s.people.Known(ctx, pid)
	if err != nil {
		return PersonaSkills{}, err
	}
	entries, err := s.library.Entries(ctx)
	if err != nil {
		return PersonaSkills{}, fmt.Errorf("skills: read the library: %w", err)
	}
	i := slices.IndexFunc(entries, func(e Entry) bool { return e.ID() == sid })
	if i < 0 {
		return PersonaSkills{}, domain.NotFound("skill", sid)
	}
	choices, err := s.choices.Load(ctx)
	if err != nil {
		return PersonaSkills{}, fmt.Errorf("skills: read the choices: %w", err)
	}
	usable := candidatesOf(entries)
	now := choices.Enabled(pid, person.Role, usable)
	if enabled && !slices.Contains(now, sid) {
		if !entries[i].usable() {
			return PersonaSkills{}, Refused("%s", entries[i].problem())
		}
	}
	choices = choices.With(pid, sid, enabled)
	if err := s.choices.Save(ctx, choices); err != nil {
		return PersonaSkills{}, fmt.Errorf("skills: save the choices: %w", err)
	}
	return PersonaSkills{Person: person, Enabled: choices.Enabled(pid, person.Role, usable)}, nil
}

func (s *Service) OfferSkills(ctx context.Context, persona domain.PersonaID, role domain.Role, run domain.RunID, dir string, modes ...domain.SkillOfferMode) (domain.SkillOffer, error) {
	launch, entries, err := s.launchOf(ctx, persona, role)
	if err != nil {
		return domain.SkillOffer{}, err
	}
	packages := make([]domain.SkillPackage, 0, len(launch.Copy))
	readable := make([]domain.SkillID, 0, len(launch.Copy))
	for _, id := range launch.Copy {
		pkg, err := s.library.Package(ctx, id)
		if err != nil {
			s.log.WarnContext(ctx, "skills: a skill could not be read and is left out of the run", "skill", id.String(), "error", err)
			continue
		}
		packages = append(packages, pkg)
		readable = append(readable, id)
	}
	launch.Copy = readable
	offer := domain.SkillOffer{Hidden: launch.Hidden}
	if len(packages) > 0 {
		if err := s.library.Place(ctx, dir, packages); err != nil {
			return domain.SkillOffer{}, fmt.Errorf("skills: copy the skills for the run: %w", err)
		}
		for _, pkg := range packages {
			offer.Refs = append(offer.Refs, pkg.Ref())
		}
	}
	offer.Section = domain.SkillsSection(run, s.recommendedIn(launch, entries, dir, slices.Contains(modes, domain.SkillsByPath)))
	return offer, nil
}

func (s *Service) RestoreSkills(ctx context.Context, refs []domain.OfferedSkill, dir string) error {
	entries, err := s.library.Entries(ctx)
	if err != nil {
		return fmt.Errorf("skills: read the library: %w", err)
	}
	usable := candidatesOf(entries)
	var packages []domain.SkillPackage
	for _, ref := range refs {
		if !slices.ContainsFunc(usable, func(c domain.SkillCandidate) bool { return c.ID == ref.ID }) {
			s.log.WarnContext(ctx, "skills: a skill a run was offered is gone or changed outside the app, it is not put back", "skill", ref.ID.String())
			continue
		}
		pkg, err := s.library.Package(ctx, ref.ID)
		switch {
		case err != nil:
			s.log.WarnContext(ctx, "skills: a skill a run was offered could not be read, it is not put back", "skill", ref.ID.String(), "error", err)
		case pkg.Hash() != ref.Hash:
			s.log.WarnContext(ctx, "skills: a skill a run was offered has changed since, it is not put back", "skill", ref.ID.String())
		default:
			packages = append(packages, pkg)
		}
	}
	if len(packages) == 0 {
		return nil
	}
	if err := s.library.Place(ctx, dir, packages); err != nil {
		return fmt.Errorf("skills: copy the skills for the run: %w", err)
	}
	return nil
}

func (s *Service) DiscardSkills(ctx context.Context, dir string) error {
	return s.library.Discard(ctx, dir)
}

const statusNotFound = 404

type sourced struct {
	files  []domain.SkillFileData
	folder string
	notes  []string
	named  domain.SkillID
	asked  string
	origin domain.SkillOrigin
	choose []string
}

func (f Folder) hiddenNotes() []string {
	notes := make([]string, 0, len(f.Skipped))
	for _, name := range f.Skipped {
		notes = append(notes, name+": is hidden (a name that starts with a dot)")
	}
	return notes
}

func (s *Service) readSource(ctx context.Context, in SourceInput) (sourced, error) {
	origin := domain.SkillOrigin{Kind: in.Kind}
	switch in.Kind {
	case domain.OriginFolder:
		if !filepath.IsAbs(in.Value) || filepath.Clean(in.Value) != in.Value {
			return sourced{}, fmt.Errorf("%w: name the folder by its full path, like /Users/you/skills/small-changes", domain.ErrInvalid)
		}
		read, err := s.library.ReadFolder(ctx, in.Value)
		if err != nil {
			return sourced{}, err
		}
		origin.Detail = in.Value
		return sourced{files: read.Files, folder: filepath.Base(in.Value), notes: read.hiddenNotes(), origin: origin}, nil
	case domain.OriginText:
		return sourced{files: []domain.SkillFileData{{Path: domain.SkillFileName, Data: []byte(strings.ReplaceAll(in.Value, "\r\n", "\n"))}}, origin: origin}, nil
	case domain.OriginAddress:
		text, final, err := s.fetch(ctx, in.Value)
		if err != nil {
			return sourced{}, err
		}
		origin.Detail = final
		return sourced{files: []domain.SkillFileData{{Path: domain.SkillFileName, Data: []byte(text)}}, folder: folderOfAddress(final), asked: in.Value, origin: origin}, nil
	case domain.OriginCatalogue:
		ref, err := s.catalogued(in.Value)
		if err != nil {
			return sourced{}, err
		}
		gh, err := domain.ParseGithubSkill(ref.Source(), ref.Path(), ref.Commit())
		if err != nil {
			return sourced{}, err
		}
		got, err := s.github(ctx, in.Kind, gh)
		got.folder, got.named = ref.Name().String(), ref.Name()
		return got, err
	case domain.OriginGithub:
		gh, err := domain.ParseGithubSkill(in.Source, in.Path, in.Ref)
		if err != nil {
			return sourced{}, err
		}
		return s.github(ctx, in.Kind, gh)
	case domain.OriginGlobal:
		if s.global == nil {
			return sourced{}, Refused("this engine does not read the skills of this computer")
		}
		read, err := s.global.ReadSkill(ctx, in.Value)
		if err != nil {
			return sourced{}, err
		}
		origin.Detail = "~/.claude/skills/" + in.Value
		return sourced{files: read.Files, folder: in.Value, notes: read.hiddenNotes(), origin: origin}, nil
	}
	return sourced{}, fmt.Errorf("%w: choose folder, text, address, catalogue, github or global", domain.ErrInvalid)
}

func (s *Service) catalogued(name string) (domain.SkillRef, error) {
	id, err := domain.ParseSkillID(name)
	if err != nil {
		return domain.SkillRef{}, err
	}
	i := slices.IndexFunc(s.catalog, func(c domain.CatalogueSkill) bool { return c.Ref.Name() == id })
	if i < 0 {
		return domain.SkillRef{}, domain.NotFound("catalogue skill", id)
	}
	return s.catalog[i].Ref, nil
}

func (s *Service) github(ctx context.Context, kind string, gh domain.GithubSkill) (sourced, error) {
	data, err := s.download(ctx, gh)
	if err != nil {
		return sourced{}, err
	}
	return s.githubIn(kind, gh, data)
}

func (s *Service) githubIn(kind string, gh domain.GithubSkill, data []byte) (sourced, error) {
	skillPath := gh.Path()
	if skillPath == "" {
		folders, _, err := SkillFolders(data)
		switch {
		case err != nil:
			return sourced{}, err
		case len(folders) == 0:
			return sourced{}, fmt.Errorf("%w: %s holds no folder with a %s in it", domain.ErrNotFound, gh.Source(), domain.SkillFileName)
		case len(folders) > 1:
			return sourced{choose: folders, origin: domain.SkillOrigin{Kind: kind}}, nil
		}
		skillPath = folders[0]
	}
	extracted, err := ExtractSkill(data, skillPath)
	if err != nil {
		return sourced{}, err
	}
	commit := extracted.Commit
	switch {
	case gh.PinnedCommit() && (commit == "" || commit == gh.Ref()):
		commit = gh.Ref()
	case gh.PinnedCommit():
		return sourced{}, Refused("GitHub sent commit %s for the commit %s, so nothing was read", commit, gh.Ref())
	case !domain.ValidCommit(commit):
		return sourced{}, Refused("GitHub did not say which commit %s is, so nothing was read", gh.Ref())
	}
	origin := domain.SkillOrigin{Kind: kind, Detail: gh.Source() + "/" + skillPath + "@" + commit, Source: gh.Source(), Path: skillPath, Commit: commit}
	return sourced{files: extracted.Files, folder: folderOfPath(skillPath, gh.Source()), notes: extracted.Notes, origin: origin}, nil
}

func (s *Service) download(ctx context.Context, gh domain.GithubSkill) ([]byte, error) {
	if s.loader == nil {
		return nil, Refused("this engine has no web fetcher")
	}
	address, err := gh.ArchiveAddress()
	if err != nil {
		return nil, err
	}
	got, err := s.loader.Download(ctx, address, MaxArchiveBytes, domain.SkillArchiveHosts)
	switch {
	case err != nil:
		return nil, Refused("GitHub was not reached for %s: %v", gh.Source(), err)
	case got.Status == statusNotFound:
		return nil, Refused("GitHub has no %s at %s. The commit, branch or repository does not exist, or the repository is private", gh.Source(), gh.Ref())
	case !domain.OpensPage(got.Status):
		return nil, Refused("GitHub answered with the status %d for %s, so nothing was read", got.Status, gh.Source())
	}
	return got.Data, nil
}

func folderOfPath(skillPath, source string) string {
	if skillPath != "." {
		return path.Base(skillPath)
	}
	_, repo, _ := strings.Cut(source, "/")
	return repo
}

type GlobalSkill struct {
	GlobalName
	InLibrary   bool
	InCatalogue bool
}

func (s *Service) GlobalSkills(ctx context.Context) ([]GlobalSkill, error) {
	if s.global == nil {
		return []GlobalSkill{}, nil
	}
	names, err := s.global.Names(ctx)
	if err != nil {
		return nil, fmt.Errorf("skills: list the skills of this computer: %w", err)
	}
	entries, err := s.library.Entries(ctx)
	if err != nil {
		return nil, fmt.Errorf("skills: read the library: %w", err)
	}
	out := make([]GlobalSkill, 0, len(names))
	for _, n := range names {
		out = append(out, GlobalSkill{
			GlobalName:  n,
			InLibrary:   slices.ContainsFunc(entries, func(e Entry) bool { return e.ID().String() == n.Name }),
			InCatalogue: slices.ContainsFunc(s.catalog, func(c domain.CatalogueSkill) bool { return c.Ref.Name().String() == n.Name }),
		})
	}
	return out, nil
}
