package skills_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/skills"
)

const (
	commitC  = "fedcba9876543210fedcba9876543210fedcba98"
	refsAt   = "https://github.com/a/one.git/info/refs?service=git-upload-pack"
	archiveB = "https://codeload.github.com/a/one/tar.gz/" + commitB
	archiveC = "https://codeload.github.com/a/one/tar.gz/" + commitC
)

func refsList(refs ...string) domain.WebDownload {
	var b strings.Builder
	b.WriteString("001e# service=git-upload-pack\n0000")
	for i, ref := range refs {
		b.WriteString("0155" + ref)
		if i == 0 {
			b.WriteString("\x00multi_ack symref=HEAD:refs/heads/main agent=git/github")
		}
		b.WriteString("\n")
	}
	b.WriteString("0000")
	return domain.WebDownload{Status: 200, Data: []byte(b.String())}
}

func skillAt(t *testing.T, commit, name, body string) domain.WebDownload {
	t.Helper()
	return domain.WebDownload{Status: 200, Data: archiveOf(t, commit, file("one-"+commit+"/"+name+"/SKILL.md", md(name, "Use when "+name+".", body)))}
}

func updateRig(t *testing.T) (rig, *repoDownloader) {
	t.Helper()
	r, d := refreshRig(t)
	d.answers[refsAt] = refsList(commitB+" HEAD", commitB+" refs/heads/main", commitC+" refs/heads/next", commitA+" refs/tags/v1", commitC+" refs/tags/v1^{}")
	d.answers[archiveB] = skillAt(t, commitB, "ponytail", "newest")
	d.answers[archiveC] = skillAt(t, commitC, "ponytail", "next")
	return r, d
}

func follow(r rig, name, ref string) {
	origin := r.lib.origins[domain.SkillID(name)]
	origin.Ref = ref
	r.lib.origins[domain.SkillID(name)] = origin
}

func TestUpdate_ASkillMovesToTheNewestCommitOfWhatItFollows(t *testing.T) {
	for name, c := range map[string]struct{ kind, ref, commit, follows string }{
		"a catalogue skill follows the newest":            {domain.OriginCatalogue, "", commitB, "HEAD"},
		"a GitHub skill without a record of what it asks": {domain.OriginGithub, "", commitB, "HEAD"},
		"a GitHub skill on the default branch":            {domain.OriginGithub, "HEAD", commitB, "HEAD"},
		"a GitHub skill on a branch":                      {domain.OriginGithub, "next", commitC, "next"},
		"a GitHub skill on an annotated tag":              {domain.OriginGithub, "v1", commitC, "v1"},
	} {
		t.Run(name, func(t *testing.T) {
			r, _ := updateRig(t)
			installedFrom(t, r, "ponytail", "old", c.kind, domain.SkillReaderGeneration)
			follow(r, "ponytail", c.ref)

			got, err := r.svc.Update(t.Context())

			require.NoError(t, err)
			require.Equal(t, []domain.SkillID{"ponytail"}, got.Updated)
			require.Empty(t, got.Failed)
			origin := r.lib.origins["ponytail"]
			require.Equal(t, c.commit, origin.Commit)
			require.Equal(t, c.follows, origin.Ref)
			require.Equal(t, c.kind, origin.Kind)
			require.Zero(t, r.choices.saves)
		})
	}
}

func TestUpdate_ASourceThatHasNotMovedIsAskedOnceAndNothingIsDownloaded(t *testing.T) {
	r, d := updateRig(t)
	installedFrom(t, r, "ponytail", "whole", domain.OriginCatalogue, domain.SkillReaderGeneration)
	installedFrom(t, r, "tdd", "whole", domain.OriginGithub, domain.SkillReaderGeneration)
	d.answers[refsAt] = refsList(commitA + " HEAD")

	got, err := r.svc.Update(t.Context())

	require.NoError(t, err)
	require.Empty(t, got.Updated)
	require.Equal(t, []string{refsAt}, d.asked)
}

func TestUpdate_ASkillInstalledAtACommitStaysThereAndItsSourceIsNotAsked(t *testing.T) {
	r, d := updateRig(t)
	installedFrom(t, r, "ponytail", "whole", domain.OriginGithub, domain.SkillReaderGeneration)
	follow(r, "ponytail", commitA)

	got, err := r.svc.Update(t.Context())

	require.NoError(t, err)
	require.Empty(t, got.Updated)
	require.Empty(t, d.asked)
}

func TestUpdate_LeavesAnEditedSkillAndOnesThatCameFromNowhereOnline(t *testing.T) {
	r, d := updateRig(t)
	installedFrom(t, r, "ponytail", "my edit", domain.OriginCatalogue, domain.SkillReaderGeneration)
	r.lib.modified["ponytail"] = true
	installedFrom(t, r, "tdd", "pasted", domain.OriginText, domain.SkillReaderGeneration)

	got, err := r.svc.Update(t.Context())

	require.NoError(t, err)
	require.Empty(t, got.Updated)
	require.Empty(t, d.asked)
}

type editsWhileDownloading struct {
	*repoDownloader
	edit func()
}

func (e editsWhileDownloading) Download(ctx context.Context, a domain.WebAddress, limit int, hosts []string) (domain.WebDownload, error) {
	if a.String() == archiveB {
		e.edit()
	}
	return e.repoDownloader.Download(ctx, a, limit, hosts)
}

func TestUpdate_ASkillEditedWhileItsNewestVersionDownloadsIsLeftAlone(t *testing.T) {
	r, d := updateRig(t)
	installedFrom(t, r, "ponytail", "whole", domain.OriginCatalogue, domain.SkillReaderGeneration)
	r.svc.WithDownloader(editsWhileDownloading{d, func() { r.lib.modified["ponytail"] = true }})

	got, err := r.svc.Update(t.Context())

	require.NoError(t, err)
	require.Empty(t, got.Updated)
	require.Equal(t, commitA, r.lib.origins["ponytail"].Commit)
}

func TestUpdate_AVersionThatFailsTheChecksKeepsTheOldOneAndIsNotDownloadedAgainUntilTheSourceMoves(t *testing.T) {
	r, d := updateRig(t)
	installedFrom(t, r, "ponytail", "whole", domain.OriginCatalogue, domain.SkillReaderGeneration)
	d.answers[archiveB] = domain.WebDownload{Status: 200, Data: archiveOf(t, commitB, file("one-"+commitB+"/ponytail/SKILL.md", "\xff\xfe\x00"))}

	for range 2 {
		got, err := r.svc.Update(t.Context())
		require.NoError(t, err)
		require.Empty(t, got.Updated)
		require.Len(t, got.Failed, 1)
		snap, err := r.svc.Snapshot(t.Context())
		require.NoError(t, err)
		require.Len(t, snap.NotRefreshed, 1)
	}
	require.Equal(t, []string{refsAt, archiveB, refsAt}, d.asked)
	require.Equal(t, commitA, r.lib.origins["ponytail"].Commit)

	d.answers[refsAt] = refsList(commitC + " HEAD")
	got, err := r.svc.Update(t.Context())
	require.NoError(t, err)
	require.Equal(t, []domain.SkillID{"ponytail"}, got.Updated)
	require.Empty(t, got.Failed)
}

func TestUpdate_ADownloadThatFailsIsTriedAgainOnTheNextPass(t *testing.T) {
	r, d := updateRig(t)
	installedFrom(t, r, "ponytail", "whole", domain.OriginCatalogue, domain.SkillReaderGeneration)
	good := d.answers[archiveB]
	d.answers[archiveB] = domain.WebDownload{Status: 503}
	got, err := r.svc.Update(t.Context())
	require.NoError(t, err)
	require.Len(t, got.Failed, 1)
	d.answers[archiveB] = good

	got, err = r.svc.Update(t.Context())

	require.NoError(t, err)
	require.Equal(t, []domain.SkillID{"ponytail"}, got.Updated)
}

func TestUpdate_ASkillWhoseFolderIsGoneFromTheNewestVersionStaysAndIsNotAFailure(t *testing.T) {
	r, d := updateRig(t)
	installedFrom(t, r, "ponytail", "whole", domain.OriginCatalogue, domain.SkillReaderGeneration)
	d.answers[archiveB] = skillAt(t, commitB, "renamed", "elsewhere")

	for range 2 {
		got, err := r.svc.Update(t.Context())
		require.NoError(t, err)
		require.Empty(t, got.Updated)
		require.Empty(t, got.Failed)
	}

	require.Equal(t, []string{refsAt, archiveB, refsAt}, d.asked)
	require.Equal(t, commitA, r.lib.origins["ponytail"].Commit)
}

func TestUpdate_ABranchOrRepositoryThatIsGoneIsAFailureAndTheSkillStays(t *testing.T) {
	for name, answer := range map[string]domain.WebDownload{
		"the branch is gone":     refsList(commitB + " HEAD"),
		"the repository is gone": {Status: 404},
	} {
		t.Run(name, func(t *testing.T) {
			r, d := updateRig(t)
			installedFrom(t, r, "ponytail", "whole", domain.OriginGithub, domain.SkillReaderGeneration)
			follow(r, "ponytail", "gone")
			d.answers[refsAt] = answer

			got, err := r.svc.Update(t.Context())

			require.NoError(t, err)
			require.Len(t, got.Failed, 1)
			require.Equal(t, commitA, r.lib.origins["ponytail"].Commit)
		})
	}
}

func TestRefresh_ASkillThatMovedPastTheCataloguePinIsNeverTakenBack(t *testing.T) {
	r, d := updateRig(t)
	installedFrom(t, r, "ponytail", "old", domain.OriginCatalogue, domain.SkillReaderGeneration)
	_, err := r.svc.Update(t.Context())
	require.NoError(t, err)
	d.asked = nil

	got, err := r.svc.Refresh(t.Context())

	require.NoError(t, err)
	require.Empty(t, got.Updated)
	require.Empty(t, d.asked)
	require.Equal(t, commitB, r.lib.origins["ponytail"].Commit)
}

func TestInstallSkill_AGithubSkillRemembersWhatItWasAskedAt(t *testing.T) {
	for asked, want := range map[string]string{"": "HEAD", "next": "next", commitA: commitA} {
		r, d := updateRig(t)
		ref := want
		d.answers["https://codeload.github.com/a/one/tar.gz/"+ref] = skillAt(t, commitA, "ponytail", "v1")
		in := skills.SourceInput{Kind: domain.OriginGithub, Source: "a/one", Path: "ponytail", Ref: asked}
		review, err := r.svc.PreviewSkill(t.Context(), in)
		require.NoError(t, err)

		_, err = r.svc.InstallSkill(t.Context(), skills.InstallInput{SourceInput: in, Hash: review.Package.Hash()})

		require.NoError(t, err)
		require.Equal(t, want, r.lib.origins["ponytail"].Ref)
	}
}

type offline struct {
	mu    sync.Mutex
	asked int
	inner skills.Downloader
	down  bool
}

func (o *offline) Download(ctx context.Context, a domain.WebAddress, limit int, hosts []string) (domain.WebDownload, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.asked++
	if o.down {
		return domain.WebDownload{}, errors.New("no network")
	}
	return o.inner.Download(ctx, a, limit, hosts)
}

func (o *offline) set(down bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.down = down
}

func (o *offline) count() int {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.asked
}

type bubbleTime struct{}

func (bubbleTime) Now() time.Time                         { return time.Now() }
func (bubbleTime) After(d time.Duration) <-chan time.Time { return time.After(d) }

type switched struct {
	mu sync.Mutex
	on bool
}

func (s *switched) get() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.on
}

func (s *switched) set(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.on = on
}

func keepUpdated(t *testing.T, on, down bool) (rig, *offline, *switched) {
	t.Helper()
	r, d := updateRig(t)
	installedFrom(t, r, "ponytail", "whole", domain.OriginGithub, domain.SkillReaderGeneration)
	d.answers[refsAt] = refsList(commitA + " HEAD")
	web, toggle := &offline{inner: d, down: down}, &switched{on: on}
	r.svc.WithDownloader(web)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		r.svc.KeepUpdated(ctx, bubbleTime{}, toggle.get)
	}()
	t.Cleanup(func() { cancel(); <-done })
	synctest.Wait()
	return r, web, toggle
}

func wait(d time.Duration) {
	time.Sleep(d)
	synctest.Wait()
}

func TestKeepUpdated_LooksAtTheStartAndThenOnceAnHour(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, web, _ := keepUpdated(t, true, false)
		require.Equal(t, 1, web.count())
		wait(59*time.Minute + time.Second)
		require.Equal(t, 1, web.count())
		wait(time.Minute)
		require.Equal(t, 2, web.count())
	})
}

func TestKeepUpdated_SwitchedOffAsksNothingAndSwitchingOnLooksWithinAMinute(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, web, toggle := keepUpdated(t, false, false)
		wait(3 * time.Hour)
		require.Zero(t, web.count())
		toggle.set(true)
		wait(time.Minute)
		require.Equal(t, 1, web.count())
	})
}

func TestKeepUpdated_WithNoNetworkItTriesAgainEachMinuteAndShowsNoFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r, web, _ := keepUpdated(t, true, true)
		wait(2*time.Minute + time.Second)
		require.Equal(t, 3, web.count())
		snap, err := r.svc.Snapshot(t.Context())
		require.NoError(t, err)
		require.Empty(t, snap.NotRefreshed)
		web.set(false)
		wait(time.Minute)
		require.Equal(t, 4, web.count())
		wait(30 * time.Minute)
		require.Equal(t, 4, web.count())
	})
}
