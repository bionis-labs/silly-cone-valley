package skills_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const commitB = "89abcdef0123456789abcdef0123456789abcdef"

func installedFrom(t *testing.T, r rig, name, body, kind string, reader int) {
	t.Helper()
	r.lib.add(pkgOf(t, name, "Use when "+name+".", body), domain.SkillInstalled)
	r.lib.origins[domain.SkillID(name)] = domain.SkillOrigin{Kind: kind, Source: "a/one", Path: name, Commit: commitA, Reader: reader}
}

func refreshRig(t *testing.T) (rig, *repoDownloader) {
	t.Helper()
	r := newRig(t)
	d := &repoDownloader{answers: map[string]domain.WebDownload{
		repoAddress("a/one"): {Status: 200, Data: archiveOf(t, commitA,
			file("one-"+commitA+"/ponytail/SKILL.md", md("ponytail", "Use when ponytail.", "whole")),
			file("one-"+commitA+"/ponytail/assets/logo.png", "png bytes"),
			file("one-"+commitA+"/tdd/SKILL.md", md("tdd", "Use when tdd.", "whole")))},
	}}
	r.svc.WithDownloader(d).WithCatalogue([]domain.CatalogueSkill{entryAt(t, "ponytail", "a/one", "ponytail"), entryAt(t, "tdd", "a/one", "tdd")})
	return r, d
}

func TestRefresh_ASkillReadBeforeTheReaderFixIsReadAgainAtItsCommitAndKeepsEveryChoice(t *testing.T) {
	r, d := refreshRig(t)
	installedFrom(t, r, "ponytail", "cut short", domain.OriginCatalogue, 0)

	got, err := r.svc.Refresh(t.Context())

	require.NoError(t, err)
	require.Equal(t, []domain.SkillID{"ponytail"}, got.Updated)
	require.Empty(t, got.Failed)
	require.Len(t, d.asked, 1)
	require.Len(t, r.lib.packages["ponytail"].Contents(), 2)
	require.Equal(t, domain.SkillReaderGeneration, r.lib.origins["ponytail"].Reader)
	require.Equal(t, commitA, r.lib.origins["ponytail"].Commit)
	require.Zero(t, r.choices.saves)
}

func TestRefresh_ASkillAlreadyReadByTheCurrentReaderAtTheCataloguePinTouchesNothing(t *testing.T) {
	r, d := refreshRig(t)
	installedFrom(t, r, "ponytail", "whole", domain.OriginCatalogue, domain.SkillReaderGeneration)

	got, err := r.svc.Refresh(t.Context())

	require.NoError(t, err)
	require.Empty(t, got.Updated)
	require.Empty(t, d.asked)
}

func TestRefresh_ACatalogueThatMovedItsPinUpdatesTheInstalledSkillToTheNewCommit(t *testing.T) {
	r, d := refreshRig(t)
	installedFrom(t, r, "ponytail", "old", domain.OriginCatalogue, domain.SkillReaderGeneration)
	ref, err := domain.ParseSkillRef("ponytail", "a/one", "ponytail", commitB)
	require.NoError(t, err)
	moved, err := domain.NewCatalogueSkill(ref, false, "Does a thing.")
	require.NoError(t, err)
	r.svc.WithCatalogue([]domain.CatalogueSkill{moved})
	d.answers["https://codeload.github.com/a/one/tar.gz/"+commitB] = domain.WebDownload{Status: 200, Data: archiveOf(t, commitB, file("one-"+commitB+"/ponytail/SKILL.md", md("ponytail", "Use when ponytail.", "newer")))}

	got, err := r.svc.Refresh(t.Context())

	require.NoError(t, err)
	require.Equal(t, []domain.SkillID{"ponytail"}, got.Updated)
	require.Equal(t, commitB, r.lib.origins["ponytail"].Commit)
}

func TestRefresh_AGithubSkillIsRepairedAtItsOwnCommitAndNeverMovedForward(t *testing.T) {
	r, d := refreshRig(t)
	installedFrom(t, r, "tdd", "cut short", domain.OriginGithub, 1)

	got, err := r.svc.Refresh(t.Context())

	require.NoError(t, err)
	require.Equal(t, []domain.SkillID{"tdd"}, got.Updated)
	require.Equal(t, []string{repoAddress("a/one")}, d.asked)
	require.Equal(t, commitA, r.lib.origins["tdd"].Commit)
}

func TestRefresh_LeavesAnEditedSkillAndOnesThatCameFromNowhereOnline(t *testing.T) {
	r, d := refreshRig(t)
	installedFrom(t, r, "ponytail", "my edit", domain.OriginCatalogue, 0)
	r.lib.modified["ponytail"] = true
	installedFrom(t, r, "tdd", "pasted", domain.OriginText, 0)

	got, err := r.svc.Refresh(t.Context())

	require.NoError(t, err)
	require.Empty(t, got.Updated)
	require.Empty(t, d.asked)
}

func TestRefresh_AReadThatFailsIsReportedAndLeavesTheSkillAsItWas(t *testing.T) {
	r, d := refreshRig(t)
	installedFrom(t, r, "ponytail", "cut short", domain.OriginCatalogue, 0)
	d.answers[repoAddress("a/one")] = domain.WebDownload{Status: 503}

	got, err := r.svc.Refresh(t.Context())

	require.NoError(t, err)
	require.Empty(t, got.Updated)
	require.Len(t, got.Failed, 1)
	require.Equal(t, domain.SkillID("ponytail"), got.Failed[0].Name)
	require.Equal(t, 0, r.lib.origins["ponytail"].Reader)
}

func TestRefresh_ASkillThatCouldNotBeUpdatedIsOnTheSnapshotUntilALaterPassFixesIt(t *testing.T) {
	r, d := refreshRig(t)
	installedFrom(t, r, "ponytail", "cut short", domain.OriginCatalogue, 0)
	good := d.answers[repoAddress("a/one")]
	d.answers[repoAddress("a/one")] = domain.WebDownload{Status: 503}
	_, err := r.svc.Refresh(t.Context())
	require.NoError(t, err)

	snap, err := r.svc.Snapshot(t.Context())
	require.NoError(t, err)
	require.Len(t, snap.NotRefreshed, 1)
	require.Equal(t, domain.SkillID("ponytail"), snap.NotRefreshed[0].Name)

	d.answers[repoAddress("a/one")] = good
	_, err = r.svc.Refresh(t.Context())
	require.NoError(t, err)
	snap, err = r.svc.Snapshot(t.Context())
	require.NoError(t, err)
	require.Empty(t, snap.NotRefreshed)
}
