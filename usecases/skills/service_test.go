package skills_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/skills"
)

var at = time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)

func md(name, description, body string) string {
	return "---\nname: " + name + "\ndescription: " + description + "\n---\n" + body
}

func pkgOf(t *testing.T, name, description, body string) domain.SkillPackage {
	t.Helper()
	pkg, err := domain.ParseSkillIn("", []domain.SkillFileData{{Path: "SKILL.md", Data: []byte(md(name, description, body))}})
	require.NoError(t, err)
	return pkg
}

type fakeLibrary struct {
	packages map[domain.SkillID]domain.SkillPackage
	sources  map[domain.SkillID]domain.SkillSource
	origins  map[domain.SkillID]domain.SkillOrigin
	modified map[domain.SkillID]bool
	order    []domain.SkillID
	folder   skills.Folder
	folderAt string
	placed   map[string][]domain.SkillID
	removed  []string
	swept    []string
	damaged  []skills.Entry
}

func newLibrary() *fakeLibrary {
	return &fakeLibrary{packages: map[domain.SkillID]domain.SkillPackage{}, sources: map[domain.SkillID]domain.SkillSource{}, origins: map[domain.SkillID]domain.SkillOrigin{}, modified: map[domain.SkillID]bool{}, placed: map[string][]domain.SkillID{}}
}

func (l *fakeLibrary) add(pkg domain.SkillPackage, source domain.SkillSource) {
	l.packages[pkg.ID()] = pkg
	l.sources[pkg.ID()] = source
	l.order = append(l.order, pkg.ID())
}

func (l *fakeLibrary) Sync(context.Context) error { return nil }

func (l *fakeLibrary) Entries(context.Context) ([]skills.Entry, error) {
	var out []skills.Entry
	for _, id := range l.order {
		if pkg, ok := l.packages[id]; ok {
			out = append(out, skills.Entry{Skill: pkg.Skill, Source: l.sources[id], Origin: l.origins[id], Modified: l.modified[id]})
		}
	}
	return append(out, l.damaged...), nil
}

func (l *fakeLibrary) Package(_ context.Context, id domain.SkillID) (domain.SkillPackage, error) {
	pkg, ok := l.packages[id]
	if !ok {
		return domain.SkillPackage{}, domain.NotFound("skill", id)
	}
	if l.modified[id] {
		return domain.SkillPackage{}, skills.Refused("%s was changed outside the app since it was installed", id)
	}
	return pkg, nil
}

func (l *fakeLibrary) Install(_ context.Context, pkg domain.SkillPackage, origin domain.SkillOrigin) error {
	l.add(pkg, domain.SkillInstalled)
	origin.Reader = domain.SkillReaderGeneration
	l.origins[pkg.ID()] = origin
	return nil
}

func (l *fakeLibrary) Replace(_ context.Context, pkg domain.SkillPackage, origin domain.SkillOrigin) error {
	l.packages[pkg.ID()] = pkg
	origin.Reader = domain.SkillReaderGeneration
	l.origins[pkg.ID()] = origin
	return nil
}

func (l *fakeLibrary) Remove(_ context.Context, id domain.SkillID) error {
	delete(l.packages, id)
	l.removed = append(l.removed, id.String())
	return nil
}

func (l *fakeLibrary) ReadFolder(_ context.Context, path string) (skills.Folder, error) {
	l.folderAt = path
	return l.folder, nil
}

func (l *fakeLibrary) Place(_ context.Context, dir string, packages []domain.SkillPackage) error {
	for _, p := range packages {
		l.placed[dir] = append(l.placed[dir], p.ID())
	}
	return nil
}

func (l *fakeLibrary) Discard(_ context.Context, dir string) error {
	delete(l.placed, dir)
	return nil
}

func (l *fakeLibrary) DiscardAll(_ context.Context, runsDir string) error {
	l.swept = append(l.swept, runsDir)
	return nil
}

type fakeChoices struct {
	value domain.SkillChoices
	saves int
	fail  error
}

func (c *fakeChoices) Load(context.Context) (domain.SkillChoices, error) { return c.value, nil }

func (c *fakeChoices) Save(_ context.Context, v domain.SkillChoices) error {
	if c.fail != nil {
		return c.fail
	}
	c.value = v
	c.saves++
	return nil
}

type fakePeople struct{ floor []skills.Person }

func (p fakePeople) Floor(context.Context) ([]skills.Person, error) { return p.floor, nil }

func (p fakePeople) Known(_ context.Context, id domain.PersonaID) (skills.Person, error) {
	for _, person := range p.floor {
		if person.ID == id {
			return person, nil
		}
	}
	return skills.Person{}, domain.NotFound("persona", id)
}

type fakeFetcher struct {
	page domain.WebPage
	err  error
	got  domain.WebAddress
}

func (f *fakeFetcher) Fetch(_ context.Context, a domain.WebAddress) (domain.WebPage, error) {
	f.got = a
	return f.page, f.err
}

type rig struct {
	svc     *skills.Service
	lib     *fakeLibrary
	choices *fakeChoices
	fetcher *fakeFetcher
}

func newRig(t *testing.T) rig {
	t.Helper()
	lib := newLibrary()
	lib.add(pkgOf(t, "review-with-the-verdict", "Use when you review.", "SHIPPED BODY"), domain.SkillShipped)
	lib.add(pkgOf(t, "change-safely", "Use when you edit.", "SHIPPED BODY"), domain.SkillShipped)
	lib.add(pkgOf(t, "find-the-edge-cases", "Use when you test.", "SHIPPED BODY"), domain.SkillShipped)
	people := fakePeople{floor: []skills.Person{
		{ID: "gilfoyle", Name: "Gilfoyle", Role: domain.RoleReviewer},
		{ID: "dinesh", Name: "Dinesh", Role: domain.RoleBuilder},
		{ID: "erlich", Name: "Erlich", Role: domain.RoleHost},
	}}
	choices := &fakeChoices{}
	fetcher := &fakeFetcher{}
	return rig{svc: skills.New(lib, choices, people, func() time.Time { return at }).WithFetcher(fetcher), lib: lib, choices: choices, fetcher: fetcher}
}

func TestSnapshot_ListsEverySkillWithWhoHasItOnAndEachPersonasOwnSet(t *testing.T) {
	r := newRig(t)

	snap, err := r.svc.Snapshot(t.Context())
	require.NoError(t, err)

	byID := map[string]skills.SkillView{}
	for _, s := range snap.Skills {
		byID[s.Skill.ID().String()] = s
	}
	require.Equal(t, []domain.PersonaID{"gilfoyle"}, byID["review-with-the-verdict"].EnabledFor)
	require.Equal(t, []domain.PersonaID{"dinesh"}, byID["change-safely"].EnabledFor)
	require.Equal(t, []domain.Role{domain.RoleReviewer}, byID["review-with-the-verdict"].DefaultRoles)
	enabled := map[domain.PersonaID][]domain.SkillID{}
	for _, p := range snap.Personas {
		enabled[p.ID] = p.Enabled
	}
	require.Equal(t, []domain.SkillID{"change-safely", "find-the-edge-cases"}, enabled["dinesh"])
	require.Empty(t, enabled["erlich"], "the host has none of these on by default")
}

func TestSetSkillEnabled_OverridesTheRoleDefaultBothWaysAndAnExplicitOffSurvivesARoleChange(t *testing.T) {
	r := newRig(t)

	off, err := r.svc.SetSkillEnabled(t.Context(), "dinesh", "find-the-edge-cases", false)
	require.NoError(t, err)
	require.Equal(t, []domain.SkillID{"change-safely"}, off.Enabled)

	on, err := r.svc.SetSkillEnabled(t.Context(), "erlich", "review-with-the-verdict", true)
	require.NoError(t, err)
	require.Equal(t, []domain.SkillID{"review-with-the-verdict"}, on.Enabled)
	require.Equal(t, 2, r.choices.saves)
}

func TestSetSkillEnabled_RefusesUnknownPersonaUnknownSkillAModifiedSkillAndAThirteenth(t *testing.T) {
	r := newRig(t)
	_, err := r.svc.SetSkillEnabled(t.Context(), "nobody", "find-the-edge-cases", true)
	require.ErrorIs(t, err, domain.ErrNotFound)
	_, err = r.svc.SetSkillEnabled(t.Context(), "dinesh", "no-such-skill", true)
	require.ErrorIs(t, err, domain.ErrNotFound)
	_, err = r.svc.SetSkillEnabled(t.Context(), "dinesh", "Bad Id", true)
	require.ErrorIs(t, err, domain.ErrInvalid)

	r.lib.add(pkgOf(t, "tampered", "x", "x"), domain.SkillInstalled)
	r.lib.modified["tampered"] = true
	_, err = r.svc.SetSkillEnabled(t.Context(), "dinesh", "tampered", true)
	require.ErrorIs(t, err, domain.ErrConflict)
	require.ErrorContains(t, err, "changed outside the app")
	off, err := r.svc.SetSkillEnabled(t.Context(), "dinesh", "tampered", false)
	require.NoError(t, err, "switching a modified skill off is always allowed")
	require.NotContains(t, off.Enabled, domain.SkillID("tampered"))

	for i := range 30 {
		r.lib.add(pkgOf(t, fmt.Sprintf("extra-%02d", i), "x", "x"), domain.SkillInstalled)
		_, err := r.svc.SetSkillEnabled(t.Context(), "dinesh", fmt.Sprintf("extra-%02d", i), true)
		require.NoError(t, err, "there is no cap on how many skills a persona has on")
	}
}

func TestPreviewSkill_ShowsEveryFileAndChangesNothing(t *testing.T) {
	r := newRig(t)

	review, err := r.svc.PreviewSkill(t.Context(), skills.SourceInput{Kind: domain.OriginText, Value: md("my-skill", "Use it.", "the whole body\r\nsecond line")})

	require.NoError(t, err)
	require.Equal(t, domain.SkillID("my-skill"), review.Package.ID())
	require.Equal(t, "the whole body\nsecond line", strings.TrimPrefix(string(review.Package.Contents()[0].Data), md("my-skill", "Use it.", "")))
	require.Equal(t, domain.SkillOrigin{Kind: "text", At: at}, review.Origin)
	snap, err := r.svc.Snapshot(t.Context())
	require.NoError(t, err)
	require.Len(t, snap.Skills, 3, "nothing was written")
}

func TestInstallSkill_NeedsTheHashOfWhatWasReviewedAndRefusesAChangedSource(t *testing.T) {
	r := newRig(t)
	text := md("my-skill", "Use it.", "body")
	review, err := r.svc.PreviewSkill(t.Context(), skills.SourceInput{Kind: domain.OriginText, Value: text})
	require.NoError(t, err)

	_, err = r.svc.InstallSkill(t.Context(), skills.InstallInput{SourceInput: skills.SourceInput{Kind: domain.OriginText, Value: text}})
	require.ErrorIs(t, err, domain.ErrInvalid)
	_, err = r.svc.InstallSkill(t.Context(), skills.InstallInput{SourceInput: skills.SourceInput{Kind: domain.OriginText, Value: text + "\nsneaked in"}, Hash: review.Package.Hash()})
	require.ErrorIs(t, err, domain.ErrConflict)
	require.ErrorContains(t, err, "not what you reviewed")
	_, listed := r.lib.packages["my-skill"]
	require.False(t, listed)

	entry, err := r.svc.InstallSkill(t.Context(), skills.InstallInput{SourceInput: skills.SourceInput{Kind: domain.OriginText, Value: text}, Hash: strings.ToUpper(review.Package.Hash())})
	require.NoError(t, err)
	require.Equal(t, domain.SkillInstalled, entry.Source)
	require.Equal(t, review.Package.Hash(), entry.Skill.Hash())
}

func TestInstallSkill_RefusesTheNameOfAShippedOrAnInstalledSkill(t *testing.T) {
	r := newRig(t)
	for _, name := range []string{"change-safely", "my-skill"} {
		text := md(name, "d", "b")
		if name == "my-skill" {
			review, err := r.svc.PreviewSkill(t.Context(), skills.SourceInput{Kind: domain.OriginText, Value: text})
			require.NoError(t, err)
			_, err = r.svc.InstallSkill(t.Context(), skills.InstallInput{SourceInput: skills.SourceInput{Kind: domain.OriginText, Value: text}, Hash: review.Package.Hash()})
			require.NoError(t, err)
		}
		_, err := r.svc.PreviewSkill(t.Context(), skills.SourceInput{Kind: domain.OriginText, Value: text})
		require.ErrorIs(t, err, domain.ErrConflict, name)
	}
}

func TestPreviewSkill_AnInvalidSkillIsRefusedWithThePlainReason(t *testing.T) {
	r := newRig(t)
	for name, tc := range map[string]struct {
		in     skills.SourceInput
		reason string
	}{
		"pasted text with no name":       {skills.SourceInput{Kind: "text", Value: "# just text"}, "needs a name"},
		"an unknown kind":                {skills.SourceInput{Kind: "ftp", Value: "x"}, "folder, text, address, catalogue, github or global"},
		"a relative folder":              {skills.SourceInput{Kind: "folder", Value: "skills/x"}, "full path"},
		"a folder with dots":             {skills.SourceInput{Kind: "folder", Value: "/a/../b"}, "full path"},
		"a text with a hidden character": {skills.SourceInput{Kind: "text", Value: md("my-skill", "d", "a\u200bb")}, "invisible character"},
	} {
		_, err := r.svc.PreviewSkill(t.Context(), tc.in)
		require.ErrorIs(t, err, domain.ErrInvalid, name)
		require.ErrorContains(t, err, tc.reason, name)
	}
}

func TestPreviewSkill_AFolderIsReadByTheLibraryAndItsSkippedNamesAreShown(t *testing.T) {
	r := newRig(t)
	r.lib.folder = skills.Folder{Files: []domain.SkillFileData{{Path: "SKILL.md", Data: []byte(md("from-folder", "d", "b"))}, {Path: "logo.png", Data: []byte{0x89, 'P', 0xff}}, {Path: "scripts/a.sh", Data: []byte("echo")}}, Skipped: []string{".git"}}

	review, err := r.svc.PreviewSkill(t.Context(), skills.SourceInput{Kind: domain.OriginFolder, Value: "/Users/me/skills/from-folder"})

	require.NoError(t, err)
	require.Equal(t, "/Users/me/skills/from-folder", r.lib.folderAt)
	require.Equal(t, []string{".git: is hidden (a name that starts with a dot)"}, review.Skipped)
	require.Contains(t, review.Package.Files()[0].Path, "SKILL.md")
	require.Equal(t, "logo.png", review.Package.Files()[1].Path)
	require.Contains(t, review.Package.Files()[1].Unshown, "not valid UTF-8")
	require.Equal(t, "/Users/me/skills/from-folder", review.Origin.Detail)
	require.True(t, review.Package.Files()[2].Script)
}

func TestPreviewSkill_ASkillWithNoFrontMatterIsNamedAfterItsFolderOrItsAddress(t *testing.T) {
	r := newRig(t)
	r.lib.folder = skills.Folder{Files: []domain.SkillFileData{{Path: "SKILL.md", Data: []byte("# Write release notes\nKeep them short.\n")}}}

	review, err := r.svc.PreviewSkill(t.Context(), skills.SourceInput{Kind: domain.OriginFolder, Value: "/Users/me/skills/Release Notes"})

	require.NoError(t, err)
	require.Equal(t, domain.SkillID("release-notes"), review.Package.ID())
	require.Equal(t, "Write release notes", review.Package.Description())

	r.fetcher.page = domain.WebPage{Final: "https://raw.example.com/me/tidy-imports/SKILL.md", Status: 200, Text: "Tidy the imports.", Bytes: 17}
	fetched, err := r.svc.PreviewSkill(t.Context(), skills.SourceInput{Kind: domain.OriginAddress, Value: "https://raw.example.com/me/tidy-imports/SKILL.md"})

	require.NoError(t, err)
	require.Equal(t, domain.SkillID("tidy-imports"), fetched.Package.ID())
}

func TestPreviewSkill_AnAddressIsFetchedByTheSafeFetch(t *testing.T) {
	good := domain.WebPage{Final: "https://raw.example.com/me/SKILL.md", Status: 200, Text: md("fetched", "d", "b"), Bytes: 40}
	cases := map[string]struct {
		page    domain.WebPage
		err     error
		reason  string
		address string
	}{
		"a plain page":           {page: good, address: "https://raw.example.com/me/SKILL.md"},
		"a not found":            {page: domain.WebPage{Final: "https://raw.example.com/x", Status: 404}, reason: "status 404", address: "https://raw.example.com/x"},
		"a refusal of the fetch": {err: errors.New("the site did not answer"), reason: "was not opened", address: "https://raw.example.com/x"},
		"a page over the cap":    {page: domain.WebPage{Final: "https://raw.example.com/x", Status: 200, Text: good.Text, Bytes: domain.MaxSkillFileBytes + 1}, reason: "at most 256 KB", address: "https://raw.example.com/x"},
		"not an https address":   {reason: "https", address: "http://raw.example.com/x"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			r.fetcher.page, r.fetcher.err = tc.page, tc.err

			review, err := r.svc.PreviewSkill(t.Context(), skills.SourceInput{Kind: domain.OriginAddress, Value: tc.address})

			if tc.reason != "" {
				require.Error(t, err)
				require.ErrorContains(t, err, tc.reason)
				return
			}
			require.NoError(t, err)
			require.Equal(t, domain.SkillID("fetched"), review.Package.ID())
			require.Equal(t, domain.SkillOrigin{Kind: "address", Detail: "https://raw.example.com/me/SKILL.md", At: at}, review.Origin)
		})
	}
}

func TestPreviewSkill_AnAddressThatRedirectedToAnotherHostIsReviewedFromTheFinalAddressAndNamesBoth(t *testing.T) {
	r := newRig(t)
	r.fetcher.page = domain.WebPage{Final: "https://raw.example.net/me/SKILL.md", Status: 200, Text: md("moved", "d", "b"), Bytes: 40}

	review, err := r.svc.PreviewSkill(t.Context(), skills.SourceInput{Kind: domain.OriginAddress, Value: "https://github.example.com/me/raw/SKILL.md"})

	require.NoError(t, err)
	require.Equal(t, domain.SkillOrigin{Kind: "address", Detail: "https://raw.example.net/me/SKILL.md", At: at}, review.Origin)
	require.Equal(t, "https://github.example.com/me/raw/SKILL.md", review.Asked)
	require.Equal(t, domain.WebAddress("https://github.example.com/me/raw/SKILL.md"), r.fetcher.got)
}

func TestInstallSkill_AnAddressThatRedirectsInstallsWhatWasReviewedAndRefusesADifferentBody(t *testing.T) {
	r := newRig(t)
	input := skills.SourceInput{Kind: domain.OriginAddress, Value: "https://github.example.com/me/raw/SKILL.md"}
	r.fetcher.page = domain.WebPage{Final: "https://raw.example.net/me/SKILL.md", Status: 200, Text: md("moved", "d", "b"), Bytes: 40}
	review, err := r.svc.PreviewSkill(t.Context(), input)
	require.NoError(t, err)

	r.fetcher.page = domain.WebPage{Final: "https://raw.example.net/me/SKILL.md", Status: 200, Text: md("moved", "d", "b changed since the review"), Bytes: 40}
	_, err = r.svc.InstallSkill(t.Context(), skills.InstallInput{SourceInput: input, Hash: review.Package.Hash()})
	require.ErrorContains(t, err, "not what you reviewed")
	_, listed := r.lib.packages["moved"]
	require.False(t, listed)

	r.fetcher.page = domain.WebPage{Final: "https://elsewhere.example.org/me/SKILL.md", Status: 200, Text: md("moved", "d", "b"), Bytes: 40}
	entry, err := r.svc.InstallSkill(t.Context(), skills.InstallInput{SourceInput: input, Hash: review.Package.Hash()})
	require.NoError(t, err)
	require.Equal(t, review.Package.Hash(), entry.Skill.Hash(), "the same content installs even when the redirect now ends elsewhere, and the origin records where it came from")
	require.Equal(t, "https://elsewhere.example.org/me/SKILL.md", entry.Origin.Detail)
}

func TestPreviewSkill_AnAddressWithoutAFetcherIsRefusedPlainly(t *testing.T) {
	lib := newLibrary()
	svc := skills.New(lib, &fakeChoices{}, fakePeople{}, func() time.Time { return at })

	_, err := svc.PreviewSkill(t.Context(), skills.SourceInput{Kind: domain.OriginAddress, Value: "https://example.com/SKILL.md"})

	require.ErrorIs(t, err, domain.ErrConflict)
}

func TestRemoveSkill_RemovesOnlyAnInstalledSkillAndClearsEveryonesChoiceOfIt(t *testing.T) {
	r := newRig(t)
	r.lib.add(pkgOf(t, "my-skill", "d", "b"), domain.SkillInstalled)
	_, err := r.svc.SetSkillEnabled(t.Context(), "dinesh", "my-skill", true)
	require.NoError(t, err)

	require.ErrorIs(t, r.svc.RemoveSkill(t.Context(), "change-safely"), domain.ErrConflict)
	require.ErrorIs(t, r.svc.RemoveSkill(t.Context(), "nope"), domain.ErrNotFound)
	require.Empty(t, r.lib.removed)

	require.NoError(t, r.svc.RemoveSkill(t.Context(), "my-skill"))
	require.Equal(t, []string{"my-skill"}, r.lib.removed)
	_, chosen := r.choices.value.Choice("dinesh", "my-skill")
	require.False(t, chosen)
}

func TestOfferSkills_CopiesTheEnabledSkillsAndTheSectionNamesThemOnly(t *testing.T) {
	r := newRig(t)

	offer, err := r.svc.OfferSkills(t.Context(), "dinesh", domain.RoleBuilder, "run-7", "/sandbox/runs/run-7")

	require.NoError(t, err)
	require.Equal(t, []domain.SkillID{"change-safely", "find-the-edge-cases"}, r.lib.placed["/sandbox/runs/run-7"])
	require.Len(t, offer.Refs, 2)
	require.Equal(t, domain.SkillID("change-safely"), offer.Refs[0].ID)
	require.Equal(t, r.lib.packages["change-safely"].Hash(), offer.Refs[0].Hash)
	require.Equal(t, "===== SKILLS run-7 BEGIN =====\nSkills recommended for you:\n- change-safely\n- find-the-edge-cases\nA skill listed with a path is read by that path and followed; a skill without a path is called with the Skill tool. Use the one that matches your task. Open your first reply with \"Loaded: ...\" naming the skills you loaded, or \"Loaded: none.\"\n===== SKILLS run-7 END =====", offer.Section)
	require.NotContains(t, offer.Section, "SHIPPED BODY")
	require.NotContains(t, offer.Section, "Use when you edit.")
	require.NotContains(t, offer.Section, "review-with-the-verdict")
}

func TestOfferSkills_NothingEnabledMeansNoCopyAndNoSection(t *testing.T) {
	r := newRig(t)

	offer, err := r.svc.OfferSkills(t.Context(), "erlich", domain.RoleHost, "run-8", "/sandbox/runs/run-8")

	require.NoError(t, err)
	require.Empty(t, offer.Section)
	require.Empty(t, offer.Refs)
	require.Empty(t, r.lib.placed)
}

func TestOfferSkills_AModifiedInstalledSkillIsNeverOfferedEvenWhenSwitchedOn(t *testing.T) {
	r := newRig(t)
	r.lib.add(pkgOf(t, "my-skill", "d", "b"), domain.SkillInstalled)
	_, err := r.svc.SetSkillEnabled(t.Context(), "erlich", "my-skill", true)
	require.NoError(t, err)
	r.lib.modified["my-skill"] = true

	offer, err := r.svc.OfferSkills(t.Context(), "erlich", domain.RoleHost, "run-9", "/d")

	require.NoError(t, err)
	require.Empty(t, offer.Refs)
}

func TestOfferSkills_OffersEverySkillThePersonaHasOn(t *testing.T) {
	r := newRig(t)
	choices := domain.SkillChoices{}
	for i := range 30 {
		pkg := pkgOf(t, fmt.Sprintf("extra-%02d", i), "d", "b")
		r.lib.add(pkg, domain.SkillInstalled)
		choices = choices.With("erlich", pkg.ID(), true)
	}
	r.choices.value = choices

	offer, err := r.svc.OfferSkills(t.Context(), "erlich", domain.RoleHost, "run-10", "/d")

	require.NoError(t, err)
	require.Len(t, offer.Refs, 30)
	require.Equal(t, 30, strings.Count(offer.Section, "extra-"))
}

func TestDiscardSkills_RemovesTheCopiesOfARun(t *testing.T) {
	r := newRig(t)
	_, err := r.svc.OfferSkills(t.Context(), "dinesh", domain.RoleBuilder, "run-7", "/d")
	require.NoError(t, err)

	require.NoError(t, r.svc.DiscardSkills(t.Context(), "/d"))

	require.Empty(t, r.lib.placed)
}

func TestDetail_ReturnsTheWholeTextOfAnySkill(t *testing.T) {
	r := newRig(t)

	detail, err := r.svc.Detail(t.Context(), "find-the-edge-cases")

	require.NoError(t, err)
	require.Contains(t, string(detail.Package.Contents()[0].Data), "SHIPPED BODY")
	_, err = r.svc.Detail(t.Context(), "nope")
	require.ErrorIs(t, err, domain.ErrNotFound)
}

func TestRestoreSkills_PutsBackTheSkillsARunWasOfferedThatAreStillUsableAndSkipsTheRest(t *testing.T) {
	r := newRig(t)
	r.lib.add(pkgOf(t, "tampered", "d", "b"), domain.SkillInstalled)
	r.lib.modified["tampered"] = true

	refs := []domain.OfferedSkill{r.lib.packages["change-safely"].Ref(), {ID: "tampered", Hash: r.lib.packages["tampered"].Hash()}, {ID: "gone-for-good", Hash: "x"}, r.lib.packages["find-the-edge-cases"].Ref()}

	err := r.svc.RestoreSkills(t.Context(), refs, "/d")

	require.NoError(t, err)
	require.Equal(t, []domain.SkillID{"change-safely", "find-the-edge-cases"}, r.lib.placed["/d"])
}

func TestRestoreSkills_NothingUsableMeansNothingIsCopied(t *testing.T) {
	r := newRig(t)

	require.NoError(t, r.svc.RestoreSkills(t.Context(), []domain.OfferedSkill{{ID: "gone-for-good"}}, "/d"))

	require.Empty(t, r.lib.placed)
}

func TestStart_RemovesTheCopiesAStoppedEngineLeftOnlyWhenItKnowsWhereRunsLive(t *testing.T) {
	r := newRig(t)
	require.NoError(t, r.svc.Start(t.Context()))
	require.Empty(t, r.lib.swept)

	require.NoError(t, r.svc.WithRunFolders("/data/sandbox/runs").Start(t.Context()))

	require.Equal(t, []string{"/data/sandbox/runs"}, r.lib.swept)
}

func TestInstallSkill_NeverStoresASkillWhoseNameIsTakenEvenWhenNoReviewCameFirst(t *testing.T) {
	r := newRig(t)
	text := md("change-safely", "mine", "mine")
	review, err := domain.ParseSkillIn("", []domain.SkillFileData{{Path: "SKILL.md", Data: []byte(text)}})
	require.NoError(t, err)

	_, err = r.svc.InstallSkill(t.Context(), skills.InstallInput{SourceInput: skills.SourceInput{Kind: domain.OriginText, Value: text}, Hash: review.Hash()})

	require.ErrorIs(t, err, domain.ErrConflict)
	require.ErrorContains(t, err, "ships with the app")
	require.Equal(t, domain.SkillShipped, r.lib.sources["change-safely"])
	require.Empty(t, r.lib.origins)
}
