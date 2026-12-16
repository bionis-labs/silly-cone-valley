package httpapi_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
)

const recordsGoal = "5a1c3e7b-2d4f-4a60-9b8c-1e2f3a4b5c6d"

type recordsVault struct {
	mu       sync.Mutex
	files    map[string]records.Found
	reads    []string
	replaces int
}

func newRecordsVault(t *testing.T) *recordsVault {
	t.Helper()
	v := &recordsVault{files: map[string]records.Found{}}
	at := time.Date(2026, 11, 27, 9, 30, 0, 0, time.UTC)
	stamp := func(d time.Duration) string { return at.Add(d).Format(time.RFC3339) }
	for _, in := range []domain.RecordInput{
		{ID: "personas/dinesh/notes/20261127-093000-rate-limit", Type: "note", Title: "Rate limit", Status: "accepted", Author: "dinesh", Item: "none", Run: "7d0b1a52-6c1f-4f5e-9d0e-3b1c2a4f8e61", Created: stamp(0), Updated: stamp(0), Body: "The API allows 100 requests a minute. See [[decisions/2026-11-27-add-a-rate-limit]]."},
		{ID: "decisions/2026-11-27-add-a-rate-limit", Type: "decision", Title: "Plan approved: Add a rate limit", Status: "accepted", Author: "erlich", DecidedBy: "owner", Item: recordsGoal, Project: "0f3b2f2e-0a4d-4b7e-8d1a-5c9e7b6a1d22", Run: "none", Created: stamp(time.Hour), Updated: stamp(time.Hour), Body: "Ship it."},
		{ID: "research/2026-11-26-compare-libraries", Type: "research", Title: "Compare libraries", Status: "accepted", Author: "laurie", Item: "11111111-1111-4111-8111-111111111111", Run: "7d0b1a52-6c1f-4f5e-9d0e-3b1c2a4f8e61", Untrusted: "true", Created: stamp(-24 * time.Hour), Updated: stamp(-24 * time.Hour), Body: comparisonReport(t)},
		{ID: "standups/2026-11-27", Type: "standup", Title: "Standup 27 Nov", Status: "accepted", Author: "engine", Item: "none", Run: "none", Created: stamp(2 * time.Hour), Updated: stamp(2 * time.Hour), Body: "Decided: [[decisions/2026-11-27-add-a-rate-limit]] and [[Elsewhere]]."},
	} {
		record, err := domain.ParseRecord(in)
		require.NoError(t, err)
		v.files[record.ID().Path()] = records.Found{ID: record.ID(), Path: record.ID().Path(), Record: record, Hash: fakeHash(record)}
	}
	v.files["decisions/2026-11-27-broken.md"] = records.Found{ID: "decisions/2026-11-27-broken", Path: "decisions/2026-11-27-broken.md", Problem: "title: must be 1 to 200 characters on one line", Raw: "---\ntitle:\n---\nraw words"}
	v.files["research/2026-11-26-typo.md"] = records.Found{ID: "research/2026-11-26-typo", Path: "research/2026-11-26-typo.md", Problem: "untrusted: must be \"true\" or \"false\" when it is there", Raw: "---\nuntrusted: \"yes\"\n---\nwords from a page"}
	v.files["README.md"] = records.Found{Path: "README.md", NotRecord: true}
	return v
}

func fakeHash(r domain.Record) string {
	sum := sha256.Sum256([]byte(r.Front().Title + "\x00" + r.Body() + "\x00" + r.Front().Updated.String()))
	return hex.EncodeToString(sum[:])
}

func (v *recordsVault) Replace(_ context.Context, id domain.RecordID, baseHash string, edit records.Replacement) (records.Replaced, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	found, ok := v.files[id.Path()]
	if !ok {
		return records.Replaced{}, fs.ErrNotExist
	}
	if found.Hash != baseHash {
		return records.Replaced{}, &records.EditConflict{Hash: found.Hash, Record: found.Record, Readable: found.Readable()}
	}
	next, err := found.Record.WithEdit(edit.Title, edit.Body, edit.Updated)
	if err != nil {
		return records.Replaced{}, err
	}
	v.files[id.Path()] = records.Found{ID: id, Path: id.Path(), Record: next, Hash: fakeHash(next)}
	v.replaces++
	return records.Replaced{Record: next, Hash: fakeHash(next)}, nil
}

func (v *recordsVault) replaceCount() int {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.replaces
}

func (v *recordsVault) Dir() string { return "/data/vault" }

func (v *recordsVault) Create(context.Context, domain.Record) (domain.RecordID, error) {
	return "", fs.ErrPermission
}

func (v *recordsVault) Scan(_ context.Context, _ string, each func(records.Found) error) error {
	v.mu.Lock()
	var found []records.Found
	for _, p := range slices.Sorted(func(yield func(string) bool) {
		for p := range v.files {
			if !yield(p) {
				return
			}
		}
	}) {
		found = append(found, v.files[p])
	}
	v.mu.Unlock()
	for _, f := range found {
		if err := each(f); err != nil {
			return err
		}
	}
	return nil
}

func (v *recordsVault) Read(_ context.Context, path string) (records.Found, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.reads = append(v.reads, path)
	found, ok := v.files[path]
	if !ok {
		return records.Found{}, fs.ErrNotExist
	}
	return found, nil
}

func (v *recordsVault) ReadMany(ctx context.Context, paths []string) []records.Read {
	reads := make([]records.Read, len(paths))
	for i, p := range paths {
		reads[i].Found, reads[i].Err = v.Read(ctx, p)
	}
	return reads
}

func (v *recordsVault) readPaths() []string {
	v.mu.Lock()
	defer v.mu.Unlock()
	return slices.Clone(v.reads)
}

type recordsHistory struct{}

func (recordsHistory) Commit(context.Context, records.Commit) error { return nil }

func (recordsHistory) Sync(context.Context, string) (records.Changes, error) {
	return records.Changes{Head: "a"}, nil
}

func (recordsHistory) Log(_ context.Context, path string, _ int) ([]records.Revision, error) {
	return []records.Revision{{Commit: "3fa9c1e5d7b24c8a9e0f1a2b3c4d5e6f7a8b9c0d", At: time.Date(2026, 11, 27, 9, 30, 0, 0, time.UTC), Author: "dinesh", Subject: "note: " + path}}, nil
}

const recordsCommit = "3fa9c1e5d7b24c8a9e0f1a2b3c4d5e6f7a8b9c0d"

func (recordsHistory) Diff(_ context.Context, path, commit string) (records.RevisionDiff, error) {
	if commit != recordsCommit {
		return records.RevisionDiff{}, domain.NotFound("revision", domain.GitHash{})
	}
	return records.RevisionDiff{Commit: commit, Text: "diff --git a/" + path + " b/" + path + "\n", Truncated: strings.HasPrefix(path, "research/")}, nil
}

func (recordsHistory) DecidedItems(context.Context) ([]string, error) { return nil, nil }

func (recordsHistory) DecidedAt(context.Context) ([]records.DecidedAt, error) { return nil, nil }

func (recordsHistory) State() records.State {
	return records.State{Problem: "git is busy", Detail: "git -C /Users/someone/vault status: exit status 128: index.lock", Waiting: 1}
}

func (h *harness) listRecords(t *testing.T, query string) *http.Response {
	t.Helper()
	return h.do(t, http.MethodGet, "/api/v1/snapshot/records"+query, "", nil)
}

type errorShape struct {
	Error struct {
		Code  string `json:"code"`
		Field string `json:"field"`
	} `json:"error"`
}

type recordsShape struct {
	Indexing bool   `json:"indexing"`
	Vault    string `json:"vault"`
	State    struct {
		Problem string `json:"problem"`
		Waiting int    `json:"waiting"`
	} `json:"state"`
	Counts struct {
		Note     int `json:"note"`
		Decision int `json:"decision"`
		Standup  int `json:"standup"`
		Research int `json:"research"`
	} `json:"counts"`
	NotRecords int  `json:"not_records"`
	Partial    bool `json:"partial"`
	Records    []struct {
		ID       string `json:"id"`
		Type     string `json:"type"`
		Title    string `json:"title"`
		Author   string `json:"author"`
		Item     string `json:"item"`
		Project  string `json:"project"`
		Status   string `json:"status"`
		Created  string `json:"created"`
		Updated  string `json:"updated"`
		Readable bool   `json:"readable"`
		Problem  string `json:"problem"`
		Snippet  string `json:"snippet"`
		Start    int    `json:"snippet_start"`
		End      int    `json:"snippet_end"`
	} `json:"records"`
}

type recordShape struct {
	Record struct {
		ID        string `json:"id"`
		Type      string `json:"type"`
		Title     string `json:"title"`
		Author    string `json:"author"`
		DecidedBy string `json:"decided_by"`
		Item      string `json:"item"`
		Run       string `json:"run"`
		Project   string `json:"project"`
		Status    string `json:"status"`
		Created   string `json:"created"`
		Updated   string `json:"updated"`
		Readable  bool   `json:"readable"`
		Problem   string `json:"problem"`
		Untrusted bool   `json:"untrusted"`
	} `json:"record"`
	Body  string `json:"body"`
	Links []struct {
		Target string `json:"target"`
		ID     string `json:"id"`
		Title  string `json:"title"`
	} `json:"links"`
	Backlinks []struct {
		ID    string `json:"id"`
		Type  string `json:"type"`
		Title string `json:"title"`
	} `json:"backlinks"`
	History []struct {
		Commit  string `json:"commit"`
		At      string `json:"at"`
		Author  string `json:"author"`
		Subject string `json:"subject"`
	} `json:"history"`
	HistoryProblem string `json:"history_problem"`
}

func TestRecords_TheListIsMountedAndAnswersWithCountsStateAndTheNewestFirst(t *testing.T) {
	h := start(t)
	h.login(t)

	resp := h.listRecords(t, "")

	require.Equal(t, http.StatusOK, resp.StatusCode)
	got := decode[recordsShape](t, resp)
	require.False(t, got.Indexing)
	require.Equal(t, "/data/vault", got.Vault)
	require.Equal(t, 1, got.Counts.Note)
	require.Equal(t, 2, got.Counts.Decision, "the unreadable one counts under its folder")
	require.Equal(t, 1, got.Counts.Standup)
	require.Equal(t, 2, got.Counts.Research, "the unreadable one counts under its folder")
	require.Equal(t, 1, got.NotRecords)
	require.Equal(t, "git is busy", got.State.Problem)
	require.Equal(t, 1, got.State.Waiting)
	var titles []string
	for _, r := range got.Records {
		titles = append(titles, r.Title)
	}
	require.Equal(t, []string{"Standup 27 Nov", "Plan approved: Add a rate limit", "Rate limit", "Compare libraries", "", ""}, titles)
	require.Equal(t, "2026-11-27T11:30:00Z", got.Records[0].Created)
	broken := got.Records[5]
	require.False(t, broken.Readable)
	require.Equal(t, "decision", broken.Type)
	require.Empty(t, broken.Created, "an unreadable record has no date")
}

func TestRecords_TheWireCarriesTheShortReasonOfAGitProblemAndNeverItsFullText(t *testing.T) {
	h := start(t)
	h.login(t)

	resp := h.listRecords(t, "")
	raw, err := io.ReadAll(resp.Body)

	require.NoError(t, err)
	require.Contains(t, string(raw), `"problem":"git is busy"`)
	require.NotContains(t, string(raw), "someone")
	require.NotContains(t, string(raw), "index.lock")
}

func TestRecords_TheListFiltersSearchesAndRefusesWhatIsNotAFilter(t *testing.T) {
	h := start(t)
	h.login(t)

	byType := decode[recordsShape](t, h.listRecords(t, "?type=note"))
	byAuthor := decode[recordsShape](t, h.listRecords(t, "?author=erlich"))
	byItem := decode[recordsShape](t, h.listRecords(t, "?item="+recordsGoal))
	found := decode[recordsShape](t, h.listRecords(t, "?q=REQUESTS+a+minute"))
	limited := decode[recordsShape](t, h.listRecords(t, "?limit=1"))

	require.Len(t, byType.Records, 1)
	require.Equal(t, "Rate limit", byType.Records[0].Title)
	require.Equal(t, "erlich", byAuthor.Records[0].Author)
	require.Len(t, byAuthor.Records, 1)
	require.Equal(t, "Plan approved: Add a rate limit", byItem.Records[0].Title)
	require.Len(t, found.Records, 1)
	require.Equal(t, "The API allows 100 requests a minute. See [[decisions/2026-11-27-add-a-rate-limit]].", found.Records[0].Snippet)
	require.Equal(t, "requests a minute", string([]rune(found.Records[0].Snippet)[found.Records[0].Start:found.Records[0].End]), "the wire says which part of the snippet matched")
	require.Len(t, limited.Records, 1)
	for name, query := range map[string]string{"an unknown type": "?type=memo", "an author that climbs out": "?author=..%2Fx", "a limit that is not a number": "?limit=many", "an unknown status": "?status=final"} {
		require.Equal(t, "invalid", h.code(t, h.listRecords(t, query), http.StatusBadRequest), name)
	}
}

func TestRecords_OneRecordComesWithItsLinksBacklinksAndHistory(t *testing.T) {
	h := start(t)
	h.login(t)

	resp := h.do(t, http.MethodGet, "/api/v1/snapshot/record/decisions/2026-11-27-add-a-rate-limit", "", nil)

	require.Equal(t, http.StatusOK, resp.StatusCode)
	got := decode[recordShape](t, resp)
	require.Equal(t, "decisions/2026-11-27-add-a-rate-limit", got.Record.ID)
	require.Equal(t, "owner", got.Record.DecidedBy)
	require.Equal(t, recordsGoal, got.Record.Item)
	require.Equal(t, "Ship it.", got.Body)
	require.Empty(t, got.Links)
	require.Len(t, got.Backlinks, 2)
	require.Equal(t, "personas/dinesh/notes/20261127-093000-rate-limit", got.Backlinks[0].ID)
	require.Equal(t, "standups/2026-11-27", got.Backlinks[1].ID)
	require.Len(t, got.History, 1)
	require.Equal(t, "dinesh", got.History[0].Author)
	require.Equal(t, "2026-11-27T09:30:00Z", got.History[0].At)
	standup := decode[recordShape](t, h.do(t, http.MethodGet, "/api/v1/snapshot/record/standups/2026-11-27", "", nil))
	require.Equal(t, "decisions/2026-11-27-add-a-rate-limit", standup.Links[0].ID)
	require.Empty(t, standup.Links[1].ID, "an unresolved link has an empty id")
	require.Equal(t, "Elsewhere", standup.Links[1].Target)
}

func TestRecords_AnUnreadableRecordShowsItsProblemAndItsRawText(t *testing.T) {
	h := start(t)
	h.login(t)

	got := decode[recordShape](t, h.do(t, http.MethodGet, "/api/v1/snapshot/record/decisions/2026-11-27-broken", "", nil))

	require.False(t, got.Record.Readable)
	require.Equal(t, "title: must be 1 to 200 characters on one line", got.Record.Problem)
	require.Equal(t, "---\ntitle:\n---\nraw words", got.Body)
}

func TestRecords_ABadIDIsInvalidAndAnIDTheCatalogueDoesNotHoldIsNotFoundAndNeverReachesTheVault(t *testing.T) {
	h := start(t)
	h.login(t)
	reads := len(h.vault.readPaths())

	for name, id := range map[string]string{
		"a capital": "Decisions/x", "dots": "personas/../x", "too deep": "decisions/a/b/c/d", "the file name": "decisions/2026-11-27-broken.md",
		"a backslash": `decisions\x`, "an encoded dot": "personas/%2e%2e/x", "an encoded slash climb": "personas%2F..%2F..%2Fetc%2Fpasswd",
	} {
		resp := h.do(t, http.MethodGet, "/api/v1/snapshot/record/"+id, "", nil)

		require.Equal(t, http.StatusBadRequest, resp.StatusCode, name)
		require.Equal(t, "invalid", decode[errorShape](t, resp).Error.Code, name)
	}
	bad := h.do(t, http.MethodGet, "/api/v1/snapshot/record/Decisions/x", "", nil)
	require.Equal(t, "id", decode[errorShape](t, bad).Error.Field)
	for _, id := range []string{"decisions/2026-11-27-nope", "personas/dinesh/notes/20261127-093000-rate-limit-2", "standups/2099-01-01"} {
		missing := h.do(t, http.MethodGet, "/api/v1/snapshot/record/"+id, "", nil)

		require.Equal(t, "not_found", h.code(t, missing, http.StatusNotFound), id)
	}
	require.Len(t, h.vault.readPaths(), reads, "no read reached the vault for any of them")
}

func TestRecords_BothRoutesNeedTheSession(t *testing.T) {
	h := start(t)

	for _, path := range []string{"/api/v1/snapshot/records", "/api/v1/snapshot/record/standups/2026-11-27"} {
		require.Equal(t, http.StatusUnauthorized, h.do(t, http.MethodGet, path, "", nil).StatusCode, path)
	}
}

func TestRecords_TheHelloNamesBothSnapshotsAndTheStandupCommand(t *testing.T) {
	h := start(t)

	got := decode[struct {
		Capabilities []string `json:"capabilities"`
	}](t, h.do(t, http.MethodGet, "/api/v1/hello", "", nil)).Capabilities

	require.True(t, slices.Contains(got, "snapshot.records"))
	require.True(t, slices.Contains(got, "snapshot.record"))
	require.True(t, slices.Contains(got, "standup.write"))
	require.False(t, strings.Contains(strings.Join(got, ","), "records.write"))
}

func TestRecords_ATypeFilterOfResearchListsOnlyTheResearchRecordWithItsTaskAsItem(t *testing.T) {
	h := start(t)
	h.login(t)

	got := decode[recordsShape](t, h.listRecords(t, "?type=research"))

	require.Len(t, got.Records, 2)
	require.Equal(t, "research", got.Records[0].Type)
	require.Equal(t, "research/2026-11-26-compare-libraries", got.Records[0].ID)
	require.Equal(t, "research/2026-11-26-typo", got.Records[1].ID, "an unreadable one has no date and sorts last")
	require.Equal(t, "laurie", got.Records[0].Author)
	require.Equal(t, "11111111-1111-4111-8111-111111111111", got.Records[0].Item)
	require.Equal(t, 2, got.Counts.Research, "the counts do not follow the filter")
	require.Equal(t, 1, got.Counts.Note)
}

func TestRecords_TheHeaderOfAResearchRecordSaysItIsUntrustedAndTheHeaderOfANoteDoesNot(t *testing.T) {
	h := start(t)
	h.login(t)

	research := decode[recordShape](t, h.do(t, http.MethodGet, "/api/v1/snapshot/record/research/2026-11-26-compare-libraries", "", nil))
	note := decode[recordShape](t, h.do(t, http.MethodGet, "/api/v1/snapshot/record/personas/dinesh/notes/20261127-093000-rate-limit", "", nil))

	require.True(t, research.Record.Untrusted)
	require.Equal(t, "research", research.Record.Type)
	require.Equal(t, comparisonReport(t), research.Body)
	require.False(t, note.Record.Untrusted)
}

func TestRecords_AResearchFileWhoseUntrustedLineIsATypoIsUnreadableAndStillSaysItIsUntrusted(t *testing.T) {
	h := start(t)
	h.login(t)

	typo := decode[recordShape](t, h.do(t, http.MethodGet, "/api/v1/snapshot/record/research/2026-11-26-typo", "", nil))

	require.False(t, typo.Record.Readable)
	require.Contains(t, typo.Record.Problem, "untrusted")
	require.True(t, typo.Record.Untrusted, "a record that cannot be read fails closed")
	require.Equal(t, "research", typo.Record.Type)
	require.Contains(t, typo.Body, "words from a page")
}
