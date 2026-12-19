package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/skills"
)

type githubSkillPayload struct {
	Source string `json:"source"`
	Path   string `json:"path"`
	Ref    string `json:"ref"`
}

type skillSourcePayload struct {
	Source    string              `json:"source"`
	Value     string              `json:"value"`
	Catalogue string              `json:"catalogue"`
	Github    *githubSkillPayload `json:"github"`
}

type skillInstallPayload struct {
	skillSourcePayload
	Hash string `json:"hash"`
}

type skillCopyPayload struct {
	Name string `json:"name"`
	Hash string `json:"hash"`
}

func (p skillSourcePayload) input() (skills.SourceInput, error) {
	set := 0
	for _, given := range []bool{p.Source != "", p.Catalogue != "", p.Github != nil} {
		if given {
			set++
		}
	}
	switch {
	case set != 1:
		return skills.SourceInput{}, fmt.Errorf("%w: give one of source and value, catalogue or github", domain.ErrInvalid)
	case p.Catalogue != "":
		return skills.SourceInput{Kind: domain.OriginCatalogue, Value: p.Catalogue}, nil
	case p.Github != nil:
		return skills.SourceInput{Kind: domain.OriginGithub, Source: p.Github.Source, Path: p.Github.Path, Ref: p.Github.Ref}, nil
	}
	return skills.SourceInput{Kind: p.Source, Value: p.Value}, nil
}

type skillRecommendedPayload struct {
	Scope  string            `json:"scope"`
	Role   string            `json:"role"`
	Hashes map[string]string `json:"hashes"`
}

type bulkItemDTO struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Source      string   `json:"source"`
	Path        string   `json:"path"`
	Commit      string   `json:"commit"`
	Hash        string   `json:"hash"`
	Size        int      `json:"size"`
	Skipped     []string `json:"skipped"`
	Roles       []string `json:"roles"`
}

type bulkFailureDTO struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

type bulkReviewDTO struct {
	Items  []bulkItemDTO    `json:"items"`
	Failed []bulkFailureDTO `json:"failed"`
	Left   []bulkFailureDTO `json:"left"`
	Size   int              `json:"size"`
}

type bulkResultDTO struct {
	Installed []string         `json:"installed"`
	Already   []string         `json:"already"`
	Failed    []bulkFailureDTO `json:"failed"`
}

type bulkProgressDTO struct {
	Phase string `json:"phase"`
	Done  int    `json:"done"`
	Total int    `json:"total"`
}

type skillRemovePayload struct {
	SkillID string `json:"skill_id"`
}

type personaSkillPayload struct {
	PersonaID string `json:"persona_id"`
	SkillID   string `json:"skill_id"`
	Enabled   bool   `json:"enabled"`
}

type skillOriginDTO struct {
	Kind   string     `json:"kind"`
	Detail string     `json:"detail"`
	At     *time.Time `json:"at"`
	Source string     `json:"source"`
	Path   string     `json:"path"`
	Commit string     `json:"commit"`
}

type globalSkillDTO struct {
	Name        string `json:"name"`
	Damaged     string `json:"damaged"`
	InLibrary   bool   `json:"in_library"`
	InCatalogue bool   `json:"in_catalogue"`
}

type globalSkillsDTO struct {
	Skills []globalSkillDTO `json:"skills"`
}

type skillFileDTO struct {
	Path    string `json:"path"`
	Size    int    `json:"size"`
	Script  bool   `json:"script"`
	Unshown string `json:"unshown"`
}

type skillDTO struct {
	ID           string         `json:"id"`
	Description  string         `json:"description"`
	Source       string         `json:"source"`
	Hash         string         `json:"hash"`
	Size         int            `json:"size"`
	Files        []skillFileDTO `json:"files"`
	Ignored      []string       `json:"ignored"`
	Origin       skillOriginDTO `json:"origin"`
	Modified     bool           `json:"modified"`
	Damaged      string         `json:"damaged"`
	DefaultRoles []string       `json:"default_roles"`
	EnabledFor   []string       `json:"enabled_for"`
}

type skillPersonaDTO struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Role    string   `json:"role"`
	Enabled []string `json:"enabled"`
}

type skillLimitsDTO struct {
	MaxBytes       int `json:"max_bytes"`
	MaxFiles       int `json:"max_files"`
	MaxFileBytes   int `json:"max_file_bytes"`
	MaxDescription int `json:"max_description"`
}

type catalogueRoleDTO struct {
	Role string `json:"role"`
	Tier string `json:"tier"`
}

type catalogueSkillDTO struct {
	Name        string             `json:"name"`
	Source      string             `json:"source"`
	Path        string             `json:"path"`
	Commit      string             `json:"commit"`
	UserRun     bool               `json:"user_run"`
	Description string             `json:"description"`
	Roles       []catalogueRoleDTO `json:"roles"`
	Installed   bool               `json:"installed"`
}

type skillsSnapshotDTO struct {
	Skills    []skillDTO          `json:"skills"`
	Personas  []skillPersonaDTO   `json:"personas"`
	Catalogue []catalogueSkillDTO `json:"catalogue"`
	Limits    skillLimitsDTO      `json:"limits"`

	NotRefreshed []bulkFailureDTO `json:"not_refreshed"`
}

type skillTextFileDTO struct {
	skillFileDTO
	Text string `json:"text"`
}

type skillDetailDTO struct {
	skillDTO
	Contents []skillTextFileDTO `json:"contents"`
}

type skillReviewDTO struct {
	Skill   *skillDetailDTO `json:"skill"`
	Skipped []string        `json:"skipped"`
	Asked   string          `json:"asked"`
	Commit  string          `json:"commit"`
	Choose  []string        `json:"choose"`
}

type skillRemovedDTO struct {
	Removed string `json:"removed"`
}

var skillCommands = map[string]commandSpec{
	"skill.preview":             spec(`{"source": "folder|text|address", "value": "a full folder path, the SKILL.md text, or an https address", "catalogue": "a catalogue skill name", "github": {"source": "owner/repo", "path": "optional folder", "ref": "optional branch, tag or commit"}}`, bound((*Server).previewSkill)),
	"skill.install":             spec(`{"source": "folder|text|address", "value": "...", "catalogue": "...", "github": {"source": "owner/repo", "path": "...", "ref": "..."}, "hash": "the hash the review showed"}`, bound((*Server).installSkill)),
	"skill.copy_global":         spec(`{"name": "a skill folder in ~/.claude/skills", "hash": "omit to review, give the reviewed hash to install"}`, bound((*Server).copyGlobalSkill)),
	"skill.preview_recommended": spec(`{"scope": "floor|all|role|catalogue", "role": "only with scope role"}`, bound((*Server).previewRecommended)),
	"skill.install_recommended": spec(`{"scope": "floor|all|role|catalogue", "role": "only with scope role", "hashes": {"skill name": "the hash the review showed"}}`, bound((*Server).installRecommended)),
	"skill.remove":              spec(`{"skill_id": "..."}`, bound((*Server).removeSkill)),
	"persona.set_skill":         spec(`{"persona_id": "...", "skill_id": "...", "enabled": true|false}`, bound((*Server).setPersonaSkill)),
}

func (s *Server) previewSkill(ctx context.Context, p skillSourcePayload) (any, error) {
	in, err := p.input()
	if err != nil {
		return nil, err
	}
	review, err := s.opts.Skills.PreviewSkill(ctx, in)
	if err != nil {
		return nil, err
	}
	return reviewOf(review), nil
}

func (s *Server) installSkill(ctx context.Context, p skillInstallPayload) (any, error) {
	in, err := p.input()
	if err != nil {
		return nil, err
	}
	entry, err := s.opts.Skills.InstallSkill(ctx, skills.InstallInput{SourceInput: in, Hash: p.Hash})
	if err != nil {
		return nil, err
	}
	return skillOf(skills.SkillView{Entry: entry}), nil
}

func (s *Server) copyGlobalSkill(ctx context.Context, p skillCopyPayload) (any, error) {
	in := skills.SourceInput{Kind: domain.OriginGlobal, Value: p.Name}
	if p.Hash == "" {
		review, err := s.opts.Skills.PreviewSkill(ctx, in)
		if err != nil {
			return nil, err
		}
		return reviewOf(review), nil
	}
	entry, err := s.opts.Skills.InstallSkill(ctx, skills.InstallInput{SourceInput: in, Hash: p.Hash})
	if err != nil {
		return nil, err
	}
	return skillOf(skills.SkillView{Entry: entry}), nil
}

func (s *Server) previewRecommended(ctx context.Context, p skillRecommendedPayload) (any, error) {
	scope, err := skills.ParseRecommendScope(p.Scope, p.Role)
	if err != nil {
		return nil, err
	}
	review, err := s.opts.Skills.PreviewRecommended(ctx, scope)
	if err != nil {
		return nil, err
	}
	dto := bulkReviewDTO{Items: make([]bulkItemDTO, 0, len(review.Items)), Failed: failuresOf(review.Failed), Left: make([]bulkFailureDTO, 0, len(review.Left)), Size: review.Size}
	for _, item := range review.Items {
		roles := make([]string, 0, len(item.Roles))
		for _, r := range item.Roles {
			roles = append(roles, r.String())
		}
		skipped := item.Skipped
		if skipped == nil {
			skipped = []string{}
		}
		dto.Items = append(dto.Items, bulkItemDTO{Name: item.Name.String(), Description: item.Description, Source: item.Source, Path: item.Path, Commit: item.Commit, Hash: item.Hash, Size: item.Size, Skipped: skipped, Roles: roles})
	}
	for _, l := range review.Left {
		dto.Left = append(dto.Left, bulkFailureDTO{Name: l.Name.String(), Reason: l.Reason})
	}
	return dto, nil
}

func failuresOf(failed []skills.BulkFailure) []bulkFailureDTO {
	out := make([]bulkFailureDTO, 0, len(failed))
	for _, f := range failed {
		out = append(out, bulkFailureDTO{Name: f.Name.String(), Reason: f.Reason})
	}
	return out
}

func (s *Server) installRecommended(ctx context.Context, p skillRecommendedPayload) (any, error) {
	scope, err := skills.ParseRecommendScope(p.Scope, p.Role)
	if err != nil {
		return nil, err
	}
	hashes := make(map[domain.SkillID]string, len(p.Hashes))
	for name, hash := range p.Hashes {
		id, err := domain.ParseSkillID(name)
		if err != nil {
			return nil, err
		}
		hashes[id] = hash
	}
	result, err := s.opts.Skills.InstallRecommended(ctx, scope, hashes)
	if err != nil {
		return nil, err
	}
	dto := bulkResultDTO{Installed: make([]string, 0, len(result.Installed)), Already: make([]string, 0, len(result.Already)), Failed: failuresOf(result.Failed)}
	for _, id := range result.Installed {
		dto.Installed = append(dto.Installed, id.String())
	}
	for _, id := range result.Already {
		dto.Already = append(dto.Already, id.String())
	}
	return dto, nil
}

func (s *Server) bulkSkillsSnapshot(w http.ResponseWriter, r *http.Request) {
	progress := s.opts.Skills.Progress()
	writeJSON(w, http.StatusOK, bulkProgressDTO{Phase: progress.Phase, Done: progress.Done, Total: progress.Total})
}

func (s *Server) globalSkillsSnapshot(w http.ResponseWriter, r *http.Request) {
	found, err := s.opts.Skills.GlobalSkills(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	dto := globalSkillsDTO{Skills: make([]globalSkillDTO, 0, len(found))}
	for _, g := range found {
		dto.Skills = append(dto.Skills, globalSkillDTO{Name: g.Name, Damaged: g.Damaged, InLibrary: g.InLibrary, InCatalogue: g.InCatalogue})
	}
	writeJSON(w, http.StatusOK, dto)
}

func (s *Server) removeSkill(ctx context.Context, p skillRemovePayload) (any, error) {
	if err := s.opts.Skills.RemoveSkill(ctx, p.SkillID); err != nil {
		return nil, err
	}
	return skillRemovedDTO{Removed: p.SkillID}, nil
}

func (s *Server) setPersonaSkill(ctx context.Context, p personaSkillPayload) (any, error) {
	set, err := s.opts.Skills.SetSkillEnabled(ctx, p.PersonaID, p.SkillID, p.Enabled)
	if err != nil {
		return nil, err
	}
	return personaSkillsOf(set), nil
}

func (s *Server) skillsSnapshot(w http.ResponseWriter, r *http.Request) {
	snap, err := s.opts.Skills.Snapshot(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	dto := skillsSnapshotDTO{
		Skills: make([]skillDTO, 0, len(snap.Skills)), Personas: make([]skillPersonaDTO, 0, len(snap.Personas)), Catalogue: make([]catalogueSkillDTO, 0, len(snap.Catalogue)),
		Limits: skillLimitsDTO{MaxBytes: domain.MaxSkillBytes, MaxFiles: domain.MaxSkillFiles, MaxFileBytes: domain.MaxSkillFileBytes, MaxDescription: domain.MaxSkillDescription},
	}
	dto.NotRefreshed = failuresOf(snap.NotRefreshed)
	for _, view := range snap.Skills {
		dto.Skills = append(dto.Skills, skillOf(view))
	}
	for _, p := range snap.Personas {
		dto.Personas = append(dto.Personas, personaSkillsOf(p))
	}
	for _, c := range snap.Catalogue {
		dto.Catalogue = append(dto.Catalogue, catalogueOf(c))
	}
	writeJSON(w, http.StatusOK, dto)
}

func catalogueOf(view skills.CatalogueView) catalogueSkillDTO {
	ref := view.Ref
	dto := catalogueSkillDTO{
		Name: ref.Name().String(), Source: ref.Source(), Path: ref.Path(), Commit: ref.Commit(), UserRun: view.UserRun,
		Description: view.Description, Roles: make([]catalogueRoleDTO, 0, len(view.Roles)), Installed: view.Installed,
	}
	for _, r := range view.Roles {
		dto.Roles = append(dto.Roles, catalogueRoleDTO{Role: r.Role.String(), Tier: string(r.Tier)})
	}
	return dto
}

func (s *Server) skillSnapshot(w http.ResponseWriter, r *http.Request) {
	detail, err := s.opts.Skills.Detail(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, detailOf(detail.Entry, detail.Package))
}

func skillOf(view skills.SkillView) skillDTO {
	skill := view.Skill
	dto := skillDTO{
		ID: view.ID().String(), Description: skill.Description(), Source: string(view.Source), Hash: skill.Hash(), Size: skill.Size(),
		Files: []skillFileDTO{}, Ignored: skill.Ignored(), Origin: originOf(view.Origin), Modified: view.Modified, Damaged: view.Damaged, DefaultRoles: []string{}, EnabledFor: []string{},
	}
	if dto.Ignored == nil {
		dto.Ignored = []string{}
	}
	for _, f := range skill.Files() {
		dto.Files = append(dto.Files, skillFileDTO{Path: f.Path, Size: f.Size, Script: f.Script, Unshown: f.Unshown})
	}
	for _, role := range view.DefaultRoles {
		dto.DefaultRoles = append(dto.DefaultRoles, role.String())
	}
	for _, id := range view.EnabledFor {
		dto.EnabledFor = append(dto.EnabledFor, id.String())
	}
	return dto
}

func originOf(origin domain.SkillOrigin) skillOriginDTO {
	dto := skillOriginDTO{Kind: origin.Kind, Detail: origin.Detail, Source: origin.Source, Path: origin.Path, Commit: origin.Commit}
	if !origin.At.IsZero() {
		at := origin.At
		dto.At = &at
	}
	return dto
}

func detailOf(entry skills.Entry, pkg domain.SkillPackage) skillDetailDTO {
	dto := skillDetailDTO{skillDTO: skillOf(skills.SkillView{Entry: entry}), Contents: []skillTextFileDTO{}}
	for i, f := range pkg.Contents() {
		listed := pkg.Files()[i]
		text := ""
		if listed.Unshown == "" {
			text = string(f.Data)
		}
		dto.Contents = append(dto.Contents, skillTextFileDTO{skillFileDTO: skillFileDTO{Path: f.Path, Size: listed.Size, Script: listed.Script, Unshown: listed.Unshown}, Text: text})
	}
	return dto
}

func reviewOf(review skills.Review) skillReviewDTO {
	skipped, choose := review.Skipped, review.Choose
	if skipped == nil {
		skipped = []string{}
	}
	if choose == nil {
		choose = []string{}
	}
	dto := skillReviewDTO{Skipped: skipped, Asked: review.Asked, Commit: review.Origin.Commit, Choose: choose}
	if len(review.Choose) == 0 {
		entry := skills.Entry{Skill: review.Package.Skill, Source: domain.SkillInstalled, Origin: review.Origin}
		detail := detailOf(entry, review.Package)
		dto.Skill = &detail
	}
	return dto
}

func personaSkillsOf(p skills.PersonaSkills) skillPersonaDTO {
	dto := skillPersonaDTO{ID: p.ID.String(), Name: p.Name, Role: p.Role.String(), Enabled: []string{}}
	for _, id := range p.Enabled {
		dto.Enabled = append(dto.Enabled, id.String())
	}
	return dto
}
