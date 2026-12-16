package skills_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/skills"
)

type fakeDownloader struct {
	got    []domain.WebAddress
	hosts  []string
	limit  int
	answer domain.WebDownload
	err    error
}

func (d *fakeDownloader) Download(_ context.Context, a domain.WebAddress, limit int, hosts []string) (domain.WebDownload, error) {
	d.got = append(d.got, a)
	d.hosts, d.limit = hosts, limit
	return d.answer, d.err
}

type fakeGlobal struct {
	names []skills.GlobalName
	read  skills.Folder
	asked string
	err   error
}

func (g *fakeGlobal) Names(context.Context) ([]skills.GlobalName, error) { return g.names, nil }

func (g *fakeGlobal) ReadSkill(_ context.Context, name string) (skills.Folder, error) {
	g.asked = name
	return g.read, g.err
}

func catalogueEntry(t *testing.T, name, source, path string) domain.CatalogueSkill {
	t.Helper()
	ref, err := domain.ParseSkillRef(name, source, path, commitA)
	require.NoError(t, err)
	entry, err := domain.NewCatalogueSkill(ref, false, "Does a thing.")
	require.NoError(t, err)
	return entry
}

func installRig(t *testing.T, data []byte) (rig, *fakeDownloader) {
	t.Helper()
	r := newRig(t)
	loader := &fakeDownloader{answer: domain.WebDownload{Status: 200, Data: data}}
	r.svc.WithDownloader(loader).WithCatalogue([]domain.CatalogueSkill{catalogueEntry(t, "grilling", "mattpocock/skills", "skills/grilling")})
	return r, loader
}

func grillingArchive(t *testing.T, body string) []byte {
	t.Helper()
	return archiveOf(t, commitA, file("skills-"+commitA+"/skills/grilling/SKILL.md", md("grilling", "Use when asked to grill.", body)), file("skills-"+commitA+"/other/SKILL.md", md("other", "d", "x")))
}

func TestPreviewSkill_ACatalogueNameFetchesTheArchiveAtItsPinnedCommitAndShowsTheTextHashAndCommit(t *testing.T) {
	r, loader := installRig(t, grillingArchive(t, "Ask one question at a time."))

	review, err := r.svc.PreviewSkill(t.Context(), skills.SourceInput{Kind: domain.OriginCatalogue, Value: "grilling"})

	require.NoError(t, err)
	require.Equal(t, "https://codeload.github.com/mattpocock/skills/tar.gz/"+commitA, loader.got[0].String())
	require.Equal(t, []string{"codeload.github.com", "github.com", "raw.githubusercontent.com"}, loader.hosts)
	require.Equal(t, skills.MaxArchiveBytes, loader.limit)
	require.Equal(t, domain.SkillID("grilling"), review.Package.ID())
	require.Equal(t, domain.SkillOrigin{Kind: "catalogue", Detail: "mattpocock/skills/skills/grilling@" + commitA, At: at, Source: "mattpocock/skills", Path: "skills/grilling", Commit: commitA}, review.Origin)
}

func TestInstallSkill_ACatalogueSkillInstallsOnlyWithTheReviewedHashAndKeepsItsSource(t *testing.T) {
	r, _ := installRig(t, grillingArchive(t, "Ask one question at a time."))
	review, err := r.svc.PreviewSkill(t.Context(), skills.SourceInput{Kind: domain.OriginCatalogue, Value: "grilling"})
	require.NoError(t, err)

	_, err = r.svc.InstallSkill(t.Context(), skills.InstallInput{SourceInput: skills.SourceInput{Kind: domain.OriginCatalogue, Value: "grilling"}, Hash: "deadbeef"})
	require.ErrorIs(t, err, domain.ErrConflict)
	require.ErrorContains(t, err, "not what you reviewed")

	entry, err := r.svc.InstallSkill(t.Context(), skills.InstallInput{SourceInput: skills.SourceInput{Kind: domain.OriginCatalogue, Value: "grilling"}, Hash: review.Package.Hash()})
	require.NoError(t, err)
	require.Equal(t, "mattpocock/skills", entry.Origin.Source)
	require.Equal(t, "skills/grilling", entry.Origin.Path)
	require.Equal(t, commitA, entry.Origin.Commit)
	snap, err := r.svc.Snapshot(t.Context())
	require.NoError(t, err)
	require.True(t, snap.Catalogue[0].Installed)
}

func TestInstallSkill_AChangedArchiveSinceTheReviewIsRefused(t *testing.T) {
	r, loader := installRig(t, grillingArchive(t, "first"))
	review, err := r.svc.PreviewSkill(t.Context(), skills.SourceInput{Kind: domain.OriginCatalogue, Value: "grilling"})
	require.NoError(t, err)
	loader.answer.Data = grillingArchive(t, "second")

	_, err = r.svc.InstallSkill(t.Context(), skills.InstallInput{SourceInput: skills.SourceInput{Kind: domain.OriginCatalogue, Value: "grilling"}, Hash: review.Package.Hash()})

	require.ErrorContains(t, err, "not what you reviewed")
	_, found := r.lib.packages["grilling"]
	require.False(t, found)
}

func TestPreviewSkill_TheCatalogueFailuresArePlainSentences(t *testing.T) {
	cases := map[string]struct {
		prep func(*fakeDownloader)
		want string
	}{
		"not found":   {func(d *fakeDownloader) { d.answer = domain.WebDownload{Status: 404} }, "GitHub has no mattpocock/skills at " + commitA},
		"server":      {func(d *fakeDownloader) { d.answer = domain.WebDownload{Status: 503} }, "status 503"},
		"unreachable": {func(d *fakeDownloader) { d.err = errors.New("the site did not answer") }, "GitHub was not reached"},
		"too large":   {func(d *fakeDownloader) { d.err = errors.New("the download is larger than 33554432 bytes") }, "larger than"},
		"wrong commit": {func(d *fakeDownloader) {
			d.answer = domain.WebDownload{Status: 200, Data: archiveOf(t, "ffffffffffffffffffffffffffffffffffffffff", file("r/skills/grilling/SKILL.md", md("grilling", "d", "b")))}
		}, "GitHub sent commit"},
		"path missing": {func(d *fakeDownloader) {
			d.answer = domain.WebDownload{Status: 200, Data: archiveOf(t, commitA, file("r/elsewhere/SKILL.md", "x"))}
		}, "is not in the archive"},
		"renamed": {func(d *fakeDownloader) {
			d.answer = domain.WebDownload{Status: 200, Data: archiveOf(t, commitA, file("r/skills/grilling/SKILL.md", md("something-else", "d", "b")))}
		}, "calls itself something-else"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			r, loader := installRig(t, nil)
			c.prep(loader)

			_, err := r.svc.PreviewSkill(t.Context(), skills.SourceInput{Kind: domain.OriginCatalogue, Value: "grilling"})

			require.ErrorContains(t, err, c.want)
		})
	}
	r, _ := installRig(t, nil)
	_, err := r.svc.PreviewSkill(t.Context(), skills.SourceInput{Kind: domain.OriginCatalogue, Value: "nothing-here"})
	require.ErrorIs(t, err, domain.ErrNotFound)
}

func TestPreviewSkill_AGithubAddressWithAPathResolvesTheRefToTheCommitOfTheArchive(t *testing.T) {
	r, loader := installRig(t, grillingArchive(t, "text"))

	review, err := r.svc.PreviewSkill(t.Context(), skills.SourceInput{Kind: domain.OriginGithub, Source: "mattpocock/skills", Path: "skills/grilling"})

	require.NoError(t, err)
	require.Equal(t, "https://codeload.github.com/mattpocock/skills/tar.gz/HEAD", loader.got[0].String())
	require.Equal(t, commitA, review.Origin.Commit)
	require.Equal(t, "github", review.Origin.Kind)
	require.Equal(t, "skills/grilling", review.Origin.Path)
	require.Equal(t, domain.SkillID("grilling"), review.Package.ID())
}

func TestPreviewSkill_ARepositoryOfSeveralSkillsAndNoPathListsThemWithNoText(t *testing.T) {
	r, _ := installRig(t, grillingArchive(t, "text"))

	review, err := r.svc.PreviewSkill(t.Context(), skills.SourceInput{Kind: domain.OriginGithub, Source: "mattpocock/skills"})

	require.NoError(t, err)
	require.Equal(t, []string{"other", "skills/grilling"}, review.Choose)
	require.Empty(t, review.Package.Files())

	_, err = r.svc.InstallSkill(t.Context(), skills.InstallInput{SourceInput: skills.SourceInput{Kind: domain.OriginGithub, Source: "mattpocock/skills"}, Hash: "abc"})
	require.ErrorContains(t, err, "holds 2 skills")
}

func TestPreviewSkill_ARepositoryWithOneSkillAndNoPathPreviewsIt(t *testing.T) {
	r, _ := installRig(t, archiveOf(t, commitA, file("one-"+commitA+"/tools/only/SKILL.md", md("only", "d", "b"))))

	review, err := r.svc.PreviewSkill(t.Context(), skills.SourceInput{Kind: domain.OriginGithub, Source: "o/one"})

	require.NoError(t, err)
	require.Empty(t, review.Choose)
	require.Equal(t, domain.SkillID("only"), review.Package.ID())
	require.Equal(t, "tools/only", review.Origin.Path)
}

func TestPreviewSkill_AGithubAddressIsValidatedBeforeAnythingIsFetched(t *testing.T) {
	for name, in := range map[string]skills.SourceInput{
		"no slash":      {Kind: domain.OriginGithub, Source: "justone"},
		"extra segment": {Kind: domain.OriginGithub, Source: "a/b/c"},
		"odd character": {Kind: domain.OriginGithub, Source: "a/b c"},
		"parent path":   {Kind: domain.OriginGithub, Source: "a/b", Path: "../x"},
		"absolute path": {Kind: domain.OriginGithub, Source: "a/b", Path: "/x"},
		"parent ref":    {Kind: domain.OriginGithub, Source: "a/b", Ref: "main/../x"},
		"dash ref":      {Kind: domain.OriginGithub, Source: "a/b", Ref: "-x"},
		"query ref":     {Kind: domain.OriginGithub, Source: "a/b", Ref: "main?x=1"},
	} {
		t.Run(name, func(t *testing.T) {
			r, loader := installRig(t, nil)

			_, err := r.svc.PreviewSkill(t.Context(), in)

			require.ErrorIs(t, err, domain.ErrInvalid)
			require.Empty(t, loader.got)
		})
	}
}

func TestPreviewSkill_ARefThatIsNotACommitNeedsTheCommitInTheArchive(t *testing.T) {
	r, _ := installRig(t, archiveOf(t, "", file("r/s/SKILL.md", md("s", "d", "b"))))

	_, err := r.svc.PreviewSkill(t.Context(), skills.SourceInput{Kind: domain.OriginGithub, Source: "o/r", Path: "s", Ref: "main"})
	require.ErrorContains(t, err, "did not say which commit")

	review, err := r.svc.PreviewSkill(t.Context(), skills.SourceInput{Kind: domain.OriginGithub, Source: "o/r", Path: "s", Ref: commitA})
	require.NoError(t, err)
	require.Equal(t, commitA, review.Origin.Commit)
}

func TestGlobalSkills_NamesTheFoldersAndWhetherEachIsInTheLibraryOrTheCatalogue(t *testing.T) {
	r, _ := installRig(t, nil)
	r.svc.WithGlobal(&fakeGlobal{names: []skills.GlobalName{{Name: "grilling"}, {Name: "change-safely"}, {Name: "mine"}, {Name: "gone", Damaged: "is a link to a folder that is gone"}}})

	got, err := r.svc.GlobalSkills(t.Context())

	require.NoError(t, err)
	require.Equal(t, []skills.GlobalSkill{
		{GlobalName: skills.GlobalName{Name: "grilling"}, InCatalogue: true},
		{GlobalName: skills.GlobalName{Name: "change-safely"}, InLibrary: true},
		{GlobalName: skills.GlobalName{Name: "mine"}},
		{GlobalName: skills.GlobalName{Name: "gone", Damaged: "is a link to a folder that is gone"}},
	}, got)
}

func TestInstallSkill_AGlobalSkillIsReviewedThenCopiedWithItsOriginNamingTheFolder(t *testing.T) {
	r, _ := installRig(t, nil)
	global := &fakeGlobal{read: skills.Folder{Files: []domain.SkillFileData{{Path: "SKILL.md", Data: []byte(md("mine", "Use it.", "body"))}, {Path: "refs/a.md", Data: []byte("a")}}}}
	r.svc.WithGlobal(global)
	in := skills.SourceInput{Kind: domain.OriginGlobal, Value: "mine"}

	review, err := r.svc.PreviewSkill(t.Context(), in)
	require.NoError(t, err)
	entry, err := r.svc.InstallSkill(t.Context(), skills.InstallInput{SourceInput: in, Hash: review.Package.Hash()})

	require.NoError(t, err)
	require.Equal(t, "mine", global.asked)
	require.Equal(t, "global", entry.Origin.Kind)
	require.Equal(t, "~/.claude/skills/mine", entry.Origin.Detail)
}
