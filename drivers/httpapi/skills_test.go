package httpapi_test

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/skillfs"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
	"github.com/bionis-labs/silly-cone-valley/usecases/skills"
)

type skillFetcher struct {
	page  domain.WebPage
	calls atomic.Int32
}

func (f *skillFetcher) Fetch(context.Context, domain.WebAddress) (domain.WebPage, error) {
	f.calls.Add(1)
	return f.page, nil
}

type skillDownloads struct {
	mu     sync.Mutex
	answer domain.WebDownload
	asked  []domain.WebAddress
}

func (d *skillDownloads) Download(_ context.Context, a domain.WebAddress, _ int, _ []string) (domain.WebDownload, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.asked = append(d.asked, a)
	return d.answer, nil
}

type rosterPeople struct{ roster *roster.Service }

func (p rosterPeople) person(view roster.PersonaView) skills.Person {
	role, _ := domain.ParseRole(view.Role)
	return skills.Person{ID: domain.PersonaID(view.ID), Name: view.Name, Role: role}
}

func (p rosterPeople) Floor(ctx context.Context) ([]skills.Person, error) {
	view, err := p.roster.List(ctx)
	var out []skills.Person
	for _, persona := range view.Personas {
		out = append(out, p.person(persona))
	}
	return out, err
}

func (p rosterPeople) Known(ctx context.Context, id domain.PersonaID) (skills.Person, error) {
	view, err := p.roster.Get(ctx, id.String())
	return p.person(view), err
}

type skillRig struct {
	svc     *skills.Service
	fetcher *skillFetcher
	loader  *skillDownloads
	home    string
	dir     string
}

func newSkillRig(t *testing.T, people *roster.Service) *skillRig {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "skills")
	now := func() time.Time { return time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC) }
	log := slog.New(slog.DiscardHandler)
	fetcher := &skillFetcher{}
	loader := &skillDownloads{}
	home := t.TempDir()
	catalogue, err := skillfs.Catalogue()
	require.NoError(t, err)
	svc := skills.New(skillfs.New(dir, skillfs.Shipped(), now, log), skillfs.NewChoices(dir, now, log), rosterPeople{roster: people}, now).WithFetcher(fetcher).WithDownloader(loader).WithGlobal(skillfs.NewGlobal(home)).WithCatalogue(catalogue)
	require.NoError(t, svc.Start(t.Context()))
	return &skillRig{svc: svc, fetcher: fetcher, loader: loader, home: home, dir: dir}
}

type skillShape struct {
	ID           string   `json:"id"`
	Description  string   `json:"description"`
	Source       string   `json:"source"`
	Hash         string   `json:"hash"`
	Size         int      `json:"size"`
	Ignored      []string `json:"ignored"`
	Modified     bool     `json:"modified"`
	Damaged      string   `json:"damaged"`
	DefaultRoles []string `json:"default_roles"`
	EnabledFor   []string `json:"enabled_for"`
	Origin       struct {
		Kind   string `json:"kind"`
		Detail string `json:"detail"`
		Source string `json:"source"`
		Path   string `json:"path"`
		Commit string `json:"commit"`
	} `json:"origin"`
	Files []struct {
		Path   string `json:"path"`
		Script bool   `json:"script"`
	} `json:"files"`
}

type skillsShape struct {
	Skills   []skillShape `json:"skills"`
	Personas []struct {
		ID      string   `json:"id"`
		Role    string   `json:"role"`
		Enabled []string `json:"enabled"`
	} `json:"personas"`
	Catalogue []struct {
		Name        string `json:"name"`
		Source      string `json:"source"`
		Path        string `json:"path"`
		Commit      string `json:"commit"`
		UserRun     bool   `json:"user_run"`
		Description string `json:"description"`
		Roles       []struct {
			Role string `json:"role"`
			Tier string `json:"tier"`
		} `json:"roles"`
		Installed bool `json:"installed"`
	} `json:"catalogue"`
	Limits map[string]int `json:"limits"`
}

type reviewShape struct {
	Skill struct {
		skillShape
		Contents []struct {
			Path string `json:"path"`
			Text string `json:"text"`
		} `json:"contents"`
	} `json:"skill"`
	Skipped []string `json:"skipped"`
	Asked   string   `json:"asked"`
}

func (h *harness) skillList(t *testing.T) skillsShape {
	t.Helper()
	resp := h.do(t, http.MethodGet, "/api/v1/snapshot/skills", "", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, "no-store", resp.Header.Get("Cache-Control"))
	return decode[skillsShape](t, resp)
}

func skillCommand(kind string, payload map[string]any) string {
	body, err := json.Marshal(map[string]any{"type": kind, "payload": payload})
	if err != nil {
		panic(err)
	}
	return string(body)
}

func skillText(name, description, body string) string {
	return "---\nname: " + name + "\ndescription: " + description + "\n---\n" + body
}

func (h *harness) previewText(t *testing.T, key, text string) reviewShape {
	t.Helper()
	resp := h.command(t, key, skillCommand("skill.preview", map[string]any{"source": "text", "value": text}))
	require.Equal(t, http.StatusOK, resp.StatusCode)
	return decode[struct {
		Result reviewShape `json:"result"`
	}](t, resp).Result
}

func TestSkills_TheSnapshotListsTheCatalogueAndMarksWhatTheLibraryHasInstalled(t *testing.T) {
	h := start(t)
	h.login(t)

	before := h.skillList(t)
	require.NotEmpty(t, before.Catalogue)
	index := func(snap skillsShape, name string) int {
		for i, c := range snap.Catalogue {
			if c.Name == name {
				return i
			}
		}
		t.Fatalf("%s is not in the catalogue", name)
		return -1
	}
	ponytail := before.Catalogue[index(before, "ponytail")]
	require.Equal(t, "DietrichGebert/ponytail", ponytail.Source)
	require.Len(t, ponytail.Commit, 40)
	require.NotEmpty(t, ponytail.Path)
	require.Contains(t, ponytail.Roles, struct {
		Role string `json:"role"`
		Tier string `json:"tier"`
	}{Role: "builder", Tier: "core"})
	for _, c := range before.Catalogue {
		require.False(t, c.Installed, c.Name)
	}

	text := skillText("ponytail", "installed by hand", "body")
	review := h.previewText(t, "c1", text)
	require.Equal(t, http.StatusOK, h.command(t, "c2", skillCommand("skill.install", map[string]any{"source": "text", "value": text, "hash": review.Skill.Hash})).StatusCode)

	after := h.skillList(t)
	require.True(t, after.Catalogue[index(after, "ponytail")].Installed)
	require.False(t, after.Catalogue[index(after, "tdd")].Installed)
	for _, p := range after.Personas {
		require.Equal(t, p.Role == "builder", slices.Contains(p.Enabled, "ponytail"), "%s: a core skill is on by default for the role once it is installed", p.ID)
	}
}

func TestSkills_TheLibraryListsTheShippedSetWithRoleDefaultsAndWhoHasEachOn(t *testing.T) {
	h := start(t)
	h.login(t)

	got := h.skillList(t)

	require.Len(t, got.Skills, len(domain.ShippedSkillIDs()))
	byID := map[string]skillShape{}
	for _, s := range got.Skills {
		byID[s.ID] = s
		require.Equal(t, "shipped", s.Source)
		require.Len(t, s.Hash, 64)
		require.Equal(t, "shipped", s.Origin.Kind)
	}
	require.Equal(t, []string{"reviewer"}, byID["review-with-the-verdict"].DefaultRoles)
	require.Contains(t, byID["review-with-the-verdict"].EnabledFor, "gilfoyle")
	require.NotContains(t, byID["review-with-the-verdict"].EnabledFor, "dinesh")
	require.Contains(t, byID["hand-in-your-work"].EnabledFor, "dinesh")
	require.Equal(t, map[string]int{"max_bytes": 256 << 20, "max_files": 10000, "max_file_bytes": 256 << 10, "max_description": 1536}, got.Limits)
	require.NotEmpty(t, got.Personas)
}

func TestSkills_OnlyTheSignedInOwnerReachesTheCommandsAndTheSnapshots(t *testing.T) {
	h := start(t)

	for path := range map[string]bool{"/api/v1/snapshot/skills": true, "/api/v1/snapshot/skill/hand-in-your-work": true} {
		require.Equal(t, http.StatusUnauthorized, h.do(t, http.MethodGet, path, "", nil).StatusCode, path)
	}
	for _, kind := range []string{"skill.preview", "skill.install", "skill.remove", "persona.set_skill"} {
		require.Equal(t, http.StatusUnauthorized, h.command(t, "anon-"+kind, skillCommand(kind, map[string]any{})).StatusCode, kind)
	}
}

func TestSkills_TheCommandsNeedTheOriginTheClientHeaderAndAKey(t *testing.T) {
	h := start(t)
	h.login(t)
	body := skillCommand("skill.preview", map[string]any{"source": "text", "value": skillText("a-b", "d", "b")})

	foreign := h.do(t, http.MethodPost, "/api/v1/commands", body, map[string]string{"Origin": "http://evil.example", "X-SCV-Client": "1", "Idempotency-Key": "k1", "Content-Type": "application/json"})
	noOrigin := h.do(t, http.MethodPost, "/api/v1/commands", body, map[string]string{"X-SCV-Client": "1", "Idempotency-Key": "k2", "Content-Type": "application/json"})
	noClient := h.do(t, http.MethodPost, "/api/v1/commands", body, map[string]string{"Origin": h.origin, "Idempotency-Key": "k3", "Content-Type": "application/json"})
	noKey := h.do(t, http.MethodPost, "/api/v1/commands", body, map[string]string{"Origin": h.origin, "X-SCV-Client": "1", "Content-Type": "application/json"})

	require.Equal(t, http.StatusForbidden, foreign.StatusCode)
	require.Equal(t, http.StatusForbidden, noOrigin.StatusCode)
	require.GreaterOrEqual(t, noClient.StatusCode, 400)
	require.GreaterOrEqual(t, noKey.StatusCode, 400)
}

func TestSkills_APreviewReturnsEveryFileInFullAndWritesNothing(t *testing.T) {
	h := start(t)
	h.login(t)
	before := h.skillList(t)

	review := h.previewText(t, "p1", skillText("my-skill", "Use it when asked.", "line one\nline two\n"))

	require.Equal(t, "my-skill", review.Skill.ID)
	require.Equal(t, "installed", review.Skill.Source)
	require.Equal(t, "text", review.Skill.Origin.Kind)
	require.Len(t, review.Skill.Hash, 64)
	require.Len(t, review.Skill.Contents, 1)
	require.Equal(t, skillText("my-skill", "Use it when asked.", "line one\nline two\n"), review.Skill.Contents[0].Text)
	require.Empty(t, review.Skipped)
	require.Equal(t, len(before.Skills), len(h.skillList(t).Skills))
}

func TestSkills_InstallNeedsTheReviewedHashAndTheInstalledSkillShowsItsSourceAndHash(t *testing.T) {
	h := start(t)
	h.login(t)
	text := skillText("my-skill", "Use it when asked.", "the body")
	review := h.previewText(t, "p1", text)
	payload := func(hash string) string {
		return skillCommand("skill.install", map[string]any{"source": "text", "value": text, "hash": hash})
	}

	require.Equal(t, "invalid", h.code(t, h.command(t, "i0", skillCommand("skill.install", map[string]any{"source": "text", "value": text})), http.StatusBadRequest))
	wrong := h.command(t, "i1", payload(strings.Repeat("0", 64)))
	require.Equal(t, "conflict", h.code(t, wrong, http.StatusConflict))
	require.Len(t, h.skillList(t).Skills, len(domain.ShippedSkillIDs()))

	ok := h.command(t, "i2", payload(review.Skill.Hash))
	require.Equal(t, http.StatusOK, ok.StatusCode)

	var mine skillShape
	for _, s := range h.skillList(t).Skills {
		if s.ID == "my-skill" {
			mine = s
		}
	}
	require.Equal(t, "installed", mine.Source)
	require.Equal(t, review.Skill.Hash, mine.Hash)
	require.Equal(t, "text", mine.Origin.Kind)
	require.Empty(t, mine.EnabledFor, "a skill the owner installs is on for nobody until they switch it on")
	data, err := os.ReadFile(filepath.Join(h.skills.dir, "installed", "my-skill", "SKILL.md"))
	require.NoError(t, err)
	require.Equal(t, text, string(data))
}

func TestSkills_ARepeatedInstallKeyAnswersTheSameAndANewKeyIsRefusedAsATakenName(t *testing.T) {
	h := start(t)
	h.login(t)
	text := skillText("my-skill", "Use it when asked.", "the body")
	hash := h.previewText(t, "p1", text).Skill.Hash
	body := skillCommand("skill.install", map[string]any{"source": "text", "value": text, "hash": hash})

	first := h.command(t, "same-key", body)
	again := h.command(t, "same-key", body)
	other := h.command(t, "new-key", body)

	require.Equal(t, http.StatusOK, first.StatusCode)
	require.Equal(t, http.StatusOK, again.StatusCode)
	require.Equal(t, "true", again.Header.Get("Idempotent-Replayed"))
	_, message, _ := h.refusal(t, "skill.install", `{"source":"text","value":`+quote(text)+`,"hash":"`+hash+`"}`, http.StatusConflict)
	require.Contains(t, message, "already installed")
	require.Equal(t, http.StatusConflict, other.StatusCode)
}

func quote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func TestSkills_ANameOfAShippedSkillIsRefusedAtThePreviewWithAPlainSentence(t *testing.T) {
	h := start(t)
	h.login(t)

	code, message, _ := h.refusal(t, "skill.preview", `{"source":"text","value":`+quote(skillText("hand-in-your-work", "d", "b"))+`}`, http.StatusConflict)

	require.Equal(t, "conflict", code)
	require.Contains(t, message, "already called hand-in-your-work")
}

func TestSkills_AnInvalidSkillIsRefusedWithTheReasonAndNothingIsWritten(t *testing.T) {
	h := start(t)
	h.login(t)

	for name, value := range map[string]string{
		"pasted with no name":    "# a title\nbody",
		"a hidden char":          skillText("my-skill", "d", "a\u200bb"),
		"a name with no letters": skillText("../..", "d", "b"),
	} {
		resp := h.command(t, "bad-"+strings.ReplaceAll(name, " ", "-"), skillCommand("skill.preview", map[string]any{"source": "text", "value": value}))
		require.Equal(t, "invalid", h.code(t, resp, http.StatusBadRequest), name)
	}
	require.Len(t, h.skillList(t).Skills, len(domain.ShippedSkillIDs()))
}

func TestSkills_AFolderIsReviewedAndInstalledWithItsScriptsListedAsScripts(t *testing.T) {
	h := start(t)
	h.login(t)
	dir := filepath.Join(t.TempDir(), "my-folder-skill")
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "scripts"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(skillText("folder-skill", "From a folder.", "body")), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "scripts", "go.sh"), []byte("echo hi\n"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(dir, ".git"), 0o755))

	resp := h.command(t, "f1", skillCommand("skill.preview", map[string]any{"source": "folder", "value": dir}))
	require.Equal(t, http.StatusOK, resp.StatusCode)
	review := decode[struct {
		Result reviewShape `json:"result"`
	}](t, resp).Result

	require.Equal(t, []string{".git: is hidden (a name that starts with a dot)"}, review.Skipped)
	require.Equal(t, "folder", review.Skill.Origin.Kind)
	require.Equal(t, dir, review.Skill.Origin.Detail)
	scripts := 0
	for _, f := range review.Skill.Files {
		if f.Script {
			scripts++
			require.Equal(t, "scripts/go.sh", f.Path)
		}
	}
	require.Equal(t, 1, scripts)
	install := h.command(t, "f2", skillCommand("skill.install", map[string]any{"source": "folder", "value": dir, "hash": review.Skill.Hash}))
	require.Equal(t, http.StatusOK, install.StatusCode)
}

func TestSkills_AFolderWithALinkOrARelativePathIsRefused(t *testing.T) {
	h := start(t)
	h.login(t)
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(skillText("folder-skill", "d", "b")), 0o644))
	require.NoError(t, os.Symlink("/etc/hosts", filepath.Join(dir, "hosts.md")))

	linked := h.command(t, "l1", skillCommand("skill.preview", map[string]any{"source": "folder", "value": dir}))
	relative := h.command(t, "l2", skillCommand("skill.preview", map[string]any{"source": "folder", "value": "skills/x"}))

	require.Equal(t, "invalid", h.code(t, linked, http.StatusBadRequest))
	require.Equal(t, "invalid", h.code(t, relative, http.StatusBadRequest))
}

func TestSkills_AnAddressIsFetchedByTheEngineAndAnAnswerFromAnotherSiteIsReviewedFromTheFinalAddress(t *testing.T) {
	h := start(t)
	h.login(t)
	text := skillText("fetched-skill", "From an address.", "body")
	h.skills.fetcher.page = domain.WebPage{Final: "https://raw.example.com/SKILL.md", Status: 200, Text: text, Bytes: len(text)}

	ok := h.command(t, "a1", skillCommand("skill.preview", map[string]any{"source": "address", "value": "https://raw.example.com/SKILL.md"}))
	require.Equal(t, http.StatusOK, ok.StatusCode)
	review := decode[struct {
		Result reviewShape `json:"result"`
	}](t, ok).Result
	require.Equal(t, "address", review.Skill.Origin.Kind)
	require.Equal(t, "https://raw.example.com/SKILL.md", review.Skill.Origin.Detail)

	h.skills.fetcher.page.Final = "https://other.example.net/SKILL.md"
	moved := h.command(t, "a2", skillCommand("skill.preview", map[string]any{"source": "address", "value": "https://raw.example.com/SKILL.md"}))
	require.Equal(t, http.StatusOK, moved.StatusCode)
	redirected := decode[struct {
		Result reviewShape `json:"result"`
	}](t, moved).Result
	require.Equal(t, "https://other.example.net/SKILL.md", redirected.Skill.Origin.Detail)
	require.Equal(t, "https://raw.example.com/SKILL.md", redirected.Asked)
	notHTTPS := h.command(t, "a3", skillCommand("skill.preview", map[string]any{"source": "address", "value": "http://raw.example.com/SKILL.md"}))
	require.Equal(t, "invalid", h.code(t, notHTTPS, http.StatusBadRequest))
}

func TestSkills_ARemoveTakesAnInstalledSkillAndRefusesAShippedOne(t *testing.T) {
	h := start(t)
	h.login(t)
	text := skillText("my-skill", "d", "b")
	hash := h.previewText(t, "p1", text).Skill.Hash
	require.Equal(t, http.StatusOK, h.command(t, "i1", skillCommand("skill.install", map[string]any{"source": "text", "value": text, "hash": hash})).StatusCode)
	require.Equal(t, http.StatusOK, h.command(t, "s1", skillCommand("persona.set_skill", map[string]any{"persona_id": "dinesh", "skill_id": "my-skill", "enabled": true})).StatusCode)

	shipped := h.command(t, "r1", skillCommand("skill.remove", map[string]any{"skill_id": "hand-in-your-work"}))
	require.Equal(t, http.StatusConflict, shipped.StatusCode)
	require.Equal(t, http.StatusOK, h.command(t, "r2", skillCommand("skill.remove", map[string]any{"skill_id": "my-skill"})).StatusCode)
	require.Equal(t, http.StatusNotFound, h.command(t, "r3", skillCommand("skill.remove", map[string]any{"skill_id": "my-skill"})).StatusCode)

	for _, s := range h.skillList(t).Skills {
		require.NotEqual(t, "my-skill", s.ID)
	}
	_, err := os.Stat(filepath.Join(h.skills.dir, "installed", "my-skill"))
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestSkills_ASwitchOverridesTheRoleDefaultAndTheSnapshotAndTheAnswerAgree(t *testing.T) {
	h := start(t)
	h.login(t)

	off := h.command(t, "s1", skillCommand("persona.set_skill", map[string]any{"persona_id": "dinesh", "skill_id": "find-the-edge-cases", "enabled": false}))
	require.Equal(t, http.StatusOK, off.StatusCode)
	answer := decode[struct {
		Result struct {
			ID      string   `json:"id"`
			Enabled []string `json:"enabled"`
		} `json:"result"`
	}](t, off).Result
	require.Equal(t, "dinesh", answer.ID)
	require.NotContains(t, answer.Enabled, "find-the-edge-cases")
	require.Contains(t, answer.Enabled, "hand-in-your-work")

	on := h.command(t, "s2", skillCommand("persona.set_skill", map[string]any{"persona_id": "erlich", "skill_id": "review-with-the-verdict", "enabled": true}))
	require.Equal(t, http.StatusOK, on.StatusCode)

	got := h.skillList(t)
	enabled := map[string][]string{}
	for _, p := range got.Personas {
		enabled[p.ID] = p.Enabled
	}
	require.NotContains(t, enabled["dinesh"], "find-the-edge-cases")
	require.Contains(t, enabled["erlich"], "review-with-the-verdict")
}

func TestSkills_ASwitchIsRefusedForAnUnknownPersonaSkillOrAThirteenth(t *testing.T) {
	h := start(t)
	h.login(t)
	set := func(key, persona, skill string) *http.Response {
		return h.command(t, key, skillCommand("persona.set_skill", map[string]any{"persona_id": persona, "skill_id": skill, "enabled": true}))
	}

	require.Equal(t, http.StatusNotFound, set("u1", "nobody", "find-the-edge-cases").StatusCode)
	require.Equal(t, http.StatusNotFound, set("u2", "dinesh", "no-such-skill").StatusCode)
	require.Equal(t, http.StatusBadRequest, set("u3", "dinesh", "Not A Slug").StatusCode)
	extra := h.command(t, "u4", `{"type":"persona.set_skill","payload":{"persona_id":"dinesh","skill_id":"find-the-edge-cases","enabled":true,"all":true}}`)
	require.Equal(t, http.StatusBadRequest, extra.StatusCode)

	for i, id := range domain.ShippedSkillIDs() {
		require.Equal(t, http.StatusOK, set(fmt.Sprintf("all-%d", i), "erlich", id.String()).StatusCode, "every shipped skill can be on for one persona")
	}
}

func TestSkills_TheDetailOfAShippedSkillHoldsItsWholeText(t *testing.T) {
	h := start(t)
	h.login(t)

	detail := decode[struct {
		ID       string `json:"id"`
		Contents []struct {
			Path string `json:"path"`
			Text string `json:"text"`
		} `json:"contents"`
	}](t, h.do(t, http.MethodGet, "/api/v1/snapshot/skill/hand-in-your-work", "", nil))
	require.Equal(t, "hand-in-your-work", detail.ID)
	require.Equal(t, "SKILL.md", detail.Contents[0].Path)
	require.Contains(t, detail.Contents[0].Text, "The engine runs no command of the project")
	require.Equal(t, http.StatusNotFound, h.do(t, http.MethodGet, "/api/v1/snapshot/skill/no-such-skill", "", nil).StatusCode)
	require.Equal(t, http.StatusBadRequest, h.do(t, http.MethodGet, "/api/v1/snapshot/skill/Not%20A%20Slug", "", nil).StatusCode)
}

func TestSkills_TheHelloNamesTheCommandsAndTheSnapshot(t *testing.T) {
	h := start(t)

	got := decode[struct {
		Capabilities []string `json:"capabilities"`
	}](t, h.do(t, http.MethodGet, "/api/v1/hello", "", nil)).Capabilities

	require.Subset(t, got, []string{"skill.preview", "skill.install", "skill.remove", "persona.set_skill", "snapshot.skills"})
}

func TestSkills_ASkillOfFiftyKilobytesOfLinesPassesTheCommandBodyCapThatOtherCommandsKeep(t *testing.T) {
	h := start(t)
	h.login(t)
	text := skillText("big-skill", "d", strings.Repeat("a\n", 24000))
	require.Greater(t, len(quote(text)), 64<<10, "the escaped text is over the 64 KB a command may carry")

	review := h.previewText(t, "big-1", text)
	require.Equal(t, "big-skill", review.Skill.ID)
	hash := review.Skill.Hash
	require.Equal(t, http.StatusOK, h.command(t, "big-2", skillCommand("skill.install", map[string]any{"source": "text", "value": text, "hash": hash})).StatusCode)

	tooBig := h.command(t, "big-3", skillCommand("skill.remove", map[string]any{"skill_id": strings.Repeat("x", 70<<10)}))
	require.Equal(t, "invalid", h.code(t, tooBig, http.StatusBadRequest))
}
