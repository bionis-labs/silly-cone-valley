package task_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

const (
	commitA = "a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1"
	commitB = "c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3"
	treeB   = "d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4"
)

type fakeRepositories struct {
	mu        sync.Mutex
	base      domain.GitHash
	baseErr   error
	folderErr error
	diff      task.Diff
	diffs     []string
	blob      []byte
	blobCut   bool
	blobReads []string
}

func (f *fakeRepositories) Blob(_ context.Context, root string, commit domain.GitHash, path string, limit int) ([]byte, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.blobReads = append(f.blobReads, fmt.Sprintf("%s %s:%s limit %d", root, commit, path, limit))
	return f.blob, f.blobCut, nil
}

func (f *fakeRepositories) ResolveFolder(_ context.Context, folder domain.Repository) (domain.Repository, error) {
	return folder, f.folderErr
}

func (f *fakeRepositories) BaseCommit(context.Context, domain.Repository, domain.Branch) (domain.GitHash, error) {
	return f.base, f.baseErr
}

func (f *fakeRepositories) Head(context.Context, string, domain.Branch) (domain.Subject, error) {
	return domain.Subject{}, errors.New("not used by the planning service")
}

func (f *fakeRepositories) Changes(context.Context, string, domain.GitHash, domain.Subject) ([]domain.FileChange, error) {
	return nil, errors.New("not used by the planning service")
}

func (f *fakeRepositories) Diff(_ context.Context, root string, base domain.GitHash, head domain.Subject) (task.Diff, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.diffs = append(f.diffs, root+" "+base.String()+".."+head.Commit().String())
	return f.diff, nil
}

func (f *fakeRepositories) FolderDiff(_ context.Context, folder, backup string, changes domain.FolderChanges) (task.Diff, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.diffs = append(f.diffs, "folder "+folder+" backup "+backup)
	return task.Diff{Files: []task.FileStat{{Path: changes.FileChanges()[0].Path, Kind: changes.FileChanges()[0].Kind}}, Text: "diff --git a/" + changes.FileChanges()[0].Path + " b/" + changes.FileChanges()[0].Path + "\n"}, nil
}

type counterEnv struct {
	mu  sync.Mutex
	n   int
	now time.Time
}

func (e *counterEnv) Now() time.Time { return e.now }

func (e *counterEnv) NewID() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.n++
	return fmt.Sprintf("00000000-0000-4000-8000-%012x", e.n)
}

type rig struct {
	svc   *task.Service
	store *memory.Store
	git   *fakeRepositories
	env   *counterEnv
	added *task.ProjectView
}

func newRig(t *testing.T) *rig {
	t.Helper()
	base, err := domain.ParseGitHash(commitA)
	require.NoError(t, err)
	store := memory.NewStore()
	git := &fakeRepositories{base: base}
	env := &counterEnv{now: time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)}
	return &rig{svc: task.New(store, git, env), store: store, git: git, env: env}
}

func (r *rig) project(t *testing.T) task.ProjectView {
	t.Helper()
	if r.added == nil {
		view, err := r.svc.AddProject(t.Context(), task.AddProjectInput{Name: "Silly-Cone Valley", Repository: "/home/me/repo", BaseBranch: "main"})
		require.NoError(t, err)
		r.added = &view
	}
	return *r.added
}

func goodContract() task.ContractInput {
	return task.ContractInput{
		Title: "Add rate limiting", Objective: "Requests over 100 per minute get HTTP 429.",
		Criteria: []string{"Above the limit returns 429.", "Limits are configurable."}, Constraints: []string{"Keep endpoint signatures."}, Scope: []string{"internal/api/**"},
	}
}

func (r *rig) draft(t *testing.T) task.TaskView {
	t.Helper()
	view, err := r.svc.CreateTask(t.Context(), task.CreateTaskInput{ProjectID: r.project(t).ID, Contract: goodContract()})
	require.NoError(t, err)
	return view
}

func (r *rig) events(t *testing.T) []string {
	t.Helper()
	entries, err := r.store.After(t.Context(), 0, 1000)
	require.NoError(t, err)
	var names []string
	for _, e := range entries {
		names = append(names, e.Event.EventName())
	}
	return names
}

func TestAddProject_RecordsTheRepositoryAndBranchAfterCheckingTheBranchExists(t *testing.T) {
	r := newRig(t)

	view := r.project(t)

	require.Equal(t, task.ProjectView{
		ID: view.ID, Name: "Silly-Cone Valley",
		AutoApproval: domain.DefaultAutoApproval().Input(),
		Roots:        []task.RootView{{ID: "repo", Kind: "repository", Path: "/home/me/repo", Branch: "main"}},
	}, view)
	require.Equal(t, []string{"project.added"}, r.events(t))
	board, err := r.svc.Board(t.Context())
	require.NoError(t, err)
	require.Equal(t, []task.ProjectView{view}, board.Projects)
}

func TestAddProject_RefusesWhatIsNotARepositoryWithThatBranch(t *testing.T) {
	cases := map[string]struct {
		in    task.AddProjectInput
		clone error
	}{
		"empty name":      {in: task.AddProjectInput{Name: " ", Repository: "/r", BaseBranch: "main"}},
		"relative path":   {in: task.AddProjectInput{Name: "P", Repository: "repo", BaseBranch: "main"}},
		"bad branch":      {in: task.AddProjectInput{Name: "P", Repository: "/r", BaseBranch: "a..b"}},
		"missing branch":  {in: task.AddProjectInput{Name: "P", Repository: "/r", BaseBranch: "nope"}, clone: errors.New("unknown revision")},
		"not a git repo":  {in: task.AddProjectInput{Name: "P", Repository: "/tmp", BaseBranch: "main"}, clone: errors.New("not a git repository")},
		"branch with dot": {in: task.AddProjectInput{Name: "P", Repository: "/r", BaseBranch: ".hidden"}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			r.git.baseErr = c.clone

			_, err := r.svc.AddProject(t.Context(), c.in)

			require.ErrorIs(t, err, domain.ErrInvalid)
			require.Empty(t, r.events(t))
		})
	}
}

func TestAddProject_AFolderThatCannotBeUsedGetsAPlainSentenceAndTheRawErrorGoesToTheLog(t *testing.T) {
	raw := "git: fatal: chdir /secret/where: no such file"
	cases := map[string]struct {
		cause      error
		repository string
		branch     string
		want       string
	}{
		"no folder":      {task.ErrNoFolder, "/no/such/folder", "main", "invalid: There is no folder at /no/such/folder. Check the path and try again."},
		"not a git repo": {task.ErrNotRepository, "/home/me/docs", "main", "invalid: /home/me/docs is not a git repository. Choose the folder that contains .git, or add it as a folder."},
		"no branch":      {task.ErrNoBranch, "/home/me/repo", "release", "invalid: /home/me/repo has no branch named release. Enter a branch that exists."},
		"a bare repo":    {task.ErrBareRepository, "/home/me/repo.git", "main", "invalid: /home/me/repo.git is a bare repository. Pick a repository with a working folder, not a bare one."},
		"anything else":  {errors.New("exec: git: not found"), "/home/me/repo", "main", "invalid: /home/me/repo could not be read. The engine log has the reason."},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			logs := &strings.Builder{}
			r.svc.WithLogger(slog.New(slog.NewTextHandler(logs, nil)))
			r.git.baseErr = fmt.Errorf("%w: %s", c.cause, raw)

			_, err := r.svc.AddProject(t.Context(), task.AddProjectInput{Name: "P", Repository: c.repository, BaseBranch: c.branch})

			require.ErrorIs(t, err, domain.ErrInvalid)
			require.Equal(t, c.want, err.Error())
			require.NotContains(t, err.Error(), "fatal")
			require.NotContains(t, err.Error(), "/secret")
			require.Contains(t, logs.String(), "chdir /secret/where")
			require.Empty(t, r.events(t))
		})
	}
}

func TestAddProject_TheDuplicateCheckComesBeforeAnythingIsWritten(t *testing.T) {
	r := newRig(t)
	r.project(t)

	_, err := r.svc.AddProject(t.Context(), task.AddProjectInput{Name: "Again", Repository: "/home/me/repo", BaseBranch: "main"})

	require.ErrorIs(t, err, domain.ErrConflict)
	require.Equal(t, []string{"project.added"}, r.events(t))
}

func TestAddProject_ThePathInTheSentenceIsPlainAsciiAndCutToALengthTheOwnerCanRead(t *testing.T) {
	r := newRig(t)
	r.git.baseErr = task.ErrNoFolder
	long := "/" + strings.Repeat("a", 300)

	_, err := r.svc.AddProject(t.Context(), task.AddProjectInput{Name: "P", Repository: long, BaseBranch: "main"})
	require.Equal(t, "invalid: There is no folder at /"+strings.Repeat("a", 119)+".... Check the path and try again.", err.Error())

	_, err = r.svc.AddProject(t.Context(), task.AddProjectInput{Name: "P", Repository: "/café/‮evil\n", BaseBranch: "main"})
	require.Equal(t, "invalid: There is no folder at /caf?/?evil?. Check the path and try again.", err.Error())
}

func TestAddProject_TheSameRepositoryAndBranchTwiceIsAConflictButAnotherBranchIsFine(t *testing.T) {
	r := newRig(t)
	r.project(t)

	_, err := r.svc.AddProject(t.Context(), task.AddProjectInput{Name: "Again", Repository: "/home/me/repo", BaseBranch: "main"})
	require.ErrorIs(t, err, domain.ErrConflict)
	_, err = r.svc.AddProject(t.Context(), task.AddProjectInput{Name: "Release", Repository: "/home/me/repo", BaseBranch: "release"})
	require.NoError(t, err)
}

func TestCreateTask_MakesADraftWithNumberedCriteriaAndNeverNilLists(t *testing.T) {
	r := newRig(t)
	project := r.project(t)

	view, err := r.svc.CreateTask(t.Context(), task.CreateTaskInput{ProjectID: project.ID, Contract: task.ContractInput{Title: "Just an idea"}})

	require.NoError(t, err)
	require.Equal(t, "draft", view.State)
	require.Equal(t, project.ID, view.ProjectID)
	require.Equal(t, "scv/"+view.ID, view.Branch)
	require.NotNil(t, view.Criteria)
	require.NotNil(t, view.Constraints)
	require.NotNil(t, view.Scope)
	require.NotNil(t, view.Checklist)
	full, err := r.svc.CreateTask(t.Context(), task.CreateTaskInput{ProjectID: project.ID, Contract: goodContract()})
	require.NoError(t, err)
	require.Equal(t, []task.CriterionView{{ID: "a1", Text: "Above the limit returns 429."}, {ID: "a2", Text: "Limits are configurable."}}, full.Criteria)
	require.Equal(t, []string{"internal/api/**"}, full.Scope)
}

func TestCreateTask_RefusesAnUnknownProjectAndABadContract(t *testing.T) {
	r := newRig(t)
	project := r.project(t)

	_, err := r.svc.CreateTask(t.Context(), task.CreateTaskInput{ProjectID: "00000000-0000-4000-8000-0000000000ff", Contract: goodContract()})
	require.ErrorIs(t, err, domain.ErrNotFound)
	_, err = r.svc.CreateTask(t.Context(), task.CreateTaskInput{ProjectID: "nope", Contract: goodContract()})
	require.ErrorIs(t, err, domain.ErrInvalid)
	_, err = r.svc.CreateTask(t.Context(), task.CreateTaskInput{ProjectID: project.ID, Contract: task.ContractInput{}})
	require.ErrorIs(t, err, domain.ErrInvalid)
	require.Equal(t, []string{"project.added"}, r.events(t))
}

func TestTheTaskLifeThroughTheServiceFollowsTheDomainRules(t *testing.T) {
	r := newRig(t)
	view := r.draft(t)

	edited, err := r.svc.EditTask(t.Context(), task.EditTaskInput{TaskID: view.ID, Contract: task.ContractInput{Title: "Renamed", Objective: "o", Criteria: []string{"c"}}})
	require.NoError(t, err)
	require.Equal(t, "Renamed", edited.Title)
	ready, err := r.svc.MakeReady(t.Context(), view.ID)
	require.NoError(t, err)
	require.Equal(t, "ready", ready.State)
	deferred, err := r.svc.Defer(t.Context(), view.ID)
	require.NoError(t, err)
	require.Equal(t, "deferred", deferred.State)
	again, err := r.svc.Undefer(t.Context(), view.ID)
	require.NoError(t, err)
	require.Equal(t, "ready", again.State)
	cancelled, err := r.svc.Cancel(t.Context(), view.ID)
	require.NoError(t, err)
	require.Equal(t, "cancelled", cancelled.State)

	require.Equal(t, []string{"project.added", "task.created", "task.edited", "task.ready", "task.deferred", "task.undeferred", "task.cancelled"}, r.events(t))
}

func TestEditTask_MovesATaskToAnotherRoleOfItsKindAndSaysWhyWhenItCannot(t *testing.T) {
	r := newRig(t)
	view := r.draft(t)
	contract := task.ContractInput{Title: "Renamed", Objective: "o", Criteria: []string{"c"}}

	moved, err := r.svc.EditTask(t.Context(), task.EditTaskInput{TaskID: view.ID, Contract: contract, Role: "qa"})
	require.NoError(t, err)
	require.Equal(t, "qa", moved.Role)
	_, err = r.svc.EditTask(t.Context(), task.EditTaskInput{TaskID: view.ID, Contract: contract, Role: "researcher"})
	require.ErrorIs(t, err, domain.ErrInvalid)
	require.ErrorContains(t, err, "a code task is built by")
	_, err = r.svc.EditTask(t.Context(), task.EditTaskInput{TaskID: view.ID, Contract: contract, Role: "wizard"})
	require.ErrorIs(t, err, domain.ErrInvalid)
	kept, err := r.svc.EditTask(t.Context(), task.EditTaskInput{TaskID: view.ID, Contract: contract})
	require.NoError(t, err)
	require.Equal(t, "qa", kept.Role, "no role in the edit leaves the role as it is")
	got, err := r.svc.Get(t.Context(), view.ID)
	require.NoError(t, err)
	require.Equal(t, "qa", got.Role)
}

func TestTheServiceRefusesWhatTheStateForbidsAndWhatDoesNotExist(t *testing.T) {
	r := newRig(t)
	view := r.draft(t)

	_, err := r.svc.Undefer(t.Context(), view.ID)
	require.ErrorIs(t, err, domain.ErrConflict)
	_, err = r.svc.Unfreeze(t.Context(), view.ID)
	require.ErrorIs(t, err, domain.ErrConflict)
	_, err = r.svc.EditTask(t.Context(), task.EditTaskInput{TaskID: view.ID, Contract: task.ContractInput{}})
	require.ErrorIs(t, err, domain.ErrInvalid)
	_, err = r.svc.MakeReady(t.Context(), "00000000-0000-4000-8000-0000000000ff")
	require.ErrorIs(t, err, domain.ErrNotFound)
	_, err = r.svc.Cancel(t.Context(), "nope")
	require.ErrorIs(t, err, domain.ErrInvalid)
	got, err := r.svc.Get(t.Context(), view.ID)
	require.NoError(t, err)
	require.Equal(t, "draft", got.State)
}

func TestBoard_ListsEveryProjectAndTaskInTheOrderTheyWereMade(t *testing.T) {
	r := newRig(t)
	first := r.draft(t)
	second, err := r.svc.CreateTask(t.Context(), task.CreateTaskInput{ProjectID: first.ProjectID, Contract: task.ContractInput{Title: "Second"}})
	require.NoError(t, err)

	board, err := r.svc.Board(t.Context())

	require.NoError(t, err)
	require.EqualValues(t, 3, board.AsOf)
	require.Len(t, board.Projects, 1)
	require.Equal(t, []string{first.ID, second.ID}, []string{board.Tasks[0].ID, board.Tasks[1].ID})
}

func (r *rig) submitted(t *testing.T, view task.TaskView) domain.Task {
	t.Helper()
	id, err := domain.ParseTaskID(view.ID)
	require.NoError(t, err)
	base, _ := domain.ParseGitHash(commitA)
	subject, err := domain.ParseSubject(commitB, treeB)
	require.NoError(t, err)
	next, err := r.store.UpdateTask(t.Context(), id, func(current domain.Task) (domain.Task, []domain.Event, error) {
		ready, _, err := current.MakeReady(r.env.now)
		if err != nil {
			return current, nil, err
		}
		started, _, err := ready.Start("erlich", "11111111-1111-4111-8111-111111111111", domain.NewPin([]domain.RootCommit{{Root: "repo", Commit: base}}), r.env.now)
		if err != nil {
			return current, nil, err
		}
		return started.Submit("11111111-1111-4111-8111-111111111111", subject, []domain.ChecklistEntry{
			{Criterion: "a1", Met: true, Evidence: "TestLimit"}, {Criterion: "a2", Met: false, Evidence: "later"},
		}, r.env.now)
	})
	require.NoError(t, err)
	return next
}

func TestGet_ShowsTheSubmissionTheChecklistAndWhatNeedsTheOwner(t *testing.T) {
	r := newRig(t)
	view := r.draft(t)
	r.submitted(t, view)

	got, err := r.svc.Get(t.Context(), view.ID)

	require.NoError(t, err)
	require.Equal(t, "verifying", got.State)
	require.Equal(t, commitB, got.Commit)
	require.Equal(t, commitA, got.Bases[0].Commit)
	require.Equal(t, []task.ChecklistView{{Criterion: "a1", Met: true, Evidence: "TestLimit"}, {Criterion: "a2", Met: false, Evidence: "later"}}, got.Checklist)
	require.Empty(t, got.Attention)
}

func TestReview_ReadsTheDiffFromTheTasksBaseToItsSubmittedCommitFromTheProjectsRepository(t *testing.T) {
	r := newRig(t)
	view := r.draft(t)
	r.git.diff = task.Diff{Text: "+new line\n", Files: []task.FileStat{{Path: "a.go", Kind: domain.ChangeAdded, Added: 1}}, Truncated: true}
	r.submitted(t, view)

	review, err := r.svc.Review(t.Context(), view.ID)

	require.NoError(t, err)
	require.Equal(t, task.ReviewView{Commit: commitB, Files: r.git.diff.Files, Text: "+new line\n", Truncated: true}, review)
	require.Equal(t, []string{"/home/me/repo " + commitA + ".." + commitB}, r.git.diffs)
}

const pngBytes = "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"

func TestImage_ServesAnImageFromTheSubmittedCommitWithItsType(t *testing.T) {
	r := newRig(t)
	view := r.draft(t)
	r.submitted(t, view)
	r.git.blob = []byte(pngBytes)

	got, err := r.svc.Image(t.Context(), view.ID, "assets/logo.png")

	require.NoError(t, err)
	require.Equal(t, task.ImageView{Type: "image/png", Bytes: []byte(pngBytes)}, got)
	require.Equal(t, []string{"/home/me/repo " + commitB + ":assets/logo.png limit 67108864"}, r.git.blobReads)
}

func TestImage_RefusesWhatIsNotAnImageBeforeAskingGitOrAfterReadingIt(t *testing.T) {
	for name, tc := range map[string]struct{ path, bytes string }{
		"a text file":                  {"notes.txt", "hello"},
		"an svg, which can carry code": {"logo.svg", "<svg onload=alert(1)>"},
		"a png name over other bytes":  {"logo.png", "<html><script>alert(1)</script>"},
		"a path that climbs out":       {"../secret.png", pngBytes},
		"an absolute path":             {"/etc/logo.png", pngBytes},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			view := r.draft(t)
			r.submitted(t, view)
			r.git.blob = []byte(tc.bytes)

			_, err := r.svc.Image(t.Context(), view.ID, tc.path)

			require.ErrorIs(t, err, domain.ErrInvalid)
		})
	}
}

func TestImage_ReadsTheTypeFromTheBytesForEveryKindItShows(t *testing.T) {
	for path, bytes := range map[string]string{
		"a.png":  pngBytes,
		"a.jpg":  "\xff\xd8\xff\xe0\x00\x10JFIF",
		"a.jpeg": "\xff\xd8\xff\xdb",
		"a.gif":  "GIF89a\x01\x00\x01\x00",
		"b.gif":  "GIF87a\x01\x00\x01\x00",
		"a.webp": "RIFF\x24\x00\x00\x00WEBPVP8 ",
		"a.bmp":  "BM\x1e\x00\x00\x00\x00\x00",
		"a.ico":  "\x00\x00\x01\x00\x01\x00\x10\x10",
	} {
		t.Run(path, func(t *testing.T) {
			r := newRig(t)
			view := r.draft(t)
			r.submitted(t, view)
			r.git.blob = []byte(bytes)

			got, err := r.svc.Image(t.Context(), view.ID, path)

			require.NoError(t, err)
			require.Equal(t, []byte(bytes), got.Bytes)
		})
	}
}

func TestImage_RefusesAnImageOverTheSizeLimit(t *testing.T) {
	r := newRig(t)
	view := r.draft(t)
	r.submitted(t, view)
	r.git.blob, r.git.blobCut = []byte(pngBytes), true

	_, err := r.svc.Image(t.Context(), view.ID, "big.png")

	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestImage_ATaskThatSubmittedNothingHasNoImages(t *testing.T) {
	r := newRig(t)
	view := r.draft(t)

	_, err := r.svc.Image(t.Context(), view.ID, "logo.png")

	require.ErrorIs(t, err, task.ErrNothingSubmitted)
	require.Empty(t, r.git.blobReads)
}

func TestReview_ATaskThatSubmittedNothingHasNothingToReview(t *testing.T) {
	r := newRig(t)
	view := r.draft(t)

	_, err := r.svc.Review(t.Context(), view.ID)

	require.ErrorIs(t, err, domain.ErrConflict)
	require.ErrorIs(t, err, task.ErrNothingSubmitted)
	require.Empty(t, r.git.diffs)
}

func TestReceipts_AreListedWithTheirEvidenceOldestFirst(t *testing.T) {
	r := newRig(t)
	view := r.draft(t)
	submitted := r.submitted(t, view)
	guard, _ := domain.ParseGateID("guard")
	receipt, err := domain.NewReceipt(submitted.ID(), guard, submitted.Submitted(), domain.VerdictFail,
		[]domain.Evidence{{Kind: domain.EvidenceDiff, Ref: "sha256:" + strings.Repeat("a", 64), Summary: "a file outside the scope"}}, r.env.now, r.env.now.Add(time.Second))
	require.NoError(t, err)
	require.NoError(t, r.store.SaveReceipt(t.Context(), receipt))

	got, err := r.svc.Receipts(t.Context(), view.ID)

	require.NoError(t, err)
	require.Equal(t, []task.ReceiptView{{
		ID: receipt.ID(), Gate: "guard", Verdict: "fail", Commit: commitB, StartedAt: r.env.now, EndedAt: r.env.now.Add(time.Second),
		Evidence: []task.EvidenceView{{Kind: "diff", Ref: "sha256:" + strings.Repeat("a", 64), Summary: "a file outside the scope"}},
	}}, got)
	_, err = r.svc.Receipts(t.Context(), "00000000-0000-4000-8000-0000000000ff")
	require.ErrorIs(t, err, domain.ErrNotFound)
}

func TestTheAttentionFlagMarksFrozenAndBlockedTasks(t *testing.T) {
	r := newRig(t)
	submitted := r.submitted(t, r.draft(t))
	require.Empty(t, task.ViewOfTask(submitted).Attention)

	frozen, _, err := submitted.Freeze("breaker", r.env.now)
	require.NoError(t, err)
	require.Equal(t, task.AttentionFrozen, task.ViewOfTask(frozen).Attention)
	require.Equal(t, "breaker", task.ViewOfTask(frozen).Frozen)

	active := r.active(t, r.draft(t))
	blocked, _, err := active.Block(active.Run(), "need the API key", r.env.now)
	require.NoError(t, err)
	view := task.ViewOfTask(blocked)
	require.Equal(t, task.AttentionBlocked, view.Attention)
	require.Equal(t, "need the API key", view.Blocker)
}

func (r *rig) active(t *testing.T, view task.TaskView) domain.Task {
	t.Helper()
	id, err := domain.ParseTaskID(view.ID)
	require.NoError(t, err)
	base, _ := domain.ParseGitHash(commitA)
	next, err := r.store.UpdateTask(t.Context(), id, func(current domain.Task) (domain.Task, []domain.Event, error) {
		ready, _, err := current.MakeReady(r.env.now)
		if err != nil {
			return current, nil, err
		}
		return ready.Start("erlich", "11111111-1111-4111-8111-111111111111", domain.NewPin([]domain.RootCommit{{Root: "repo", Commit: base}}), r.env.now)
	})
	require.NoError(t, err)
	return next
}

type recordingOpener struct {
	opened []string
	err    error
}

func (o *recordingOpener) Open(_ context.Context, url string) error {
	o.opened = append(o.opened, url)
	return o.err
}

func (r *rig) landed(t *testing.T, pullRequest, compare string) domain.Task {
	t.Helper()
	view := r.draft(t)
	submitted := r.submitted(t, view)
	profile := codeProfile(t)
	subject, _ := domain.ParseSubject(commitB, treeB)
	var receipts []domain.Receipt
	for _, g := range profile.Gates() {
		receipt, err := domain.NewReceipt(submitted.ID(), g.ID(), subject, domain.VerdictPass, nil, r.env.now, r.env.now)
		require.NoError(t, err)
		receipts = append(receipts, receipt)
	}
	next, err := r.store.UpdateTask(t.Context(), submitted.ID(), func(current domain.Task) (domain.Task, []domain.Event, error) {
		_ = current
		verified, _, err := current.Settle(profile, receipts, r.env.now)
		if err != nil {
			return current, nil, err
		}
		landing, err := domain.ParseLanding(verified.Branch(), true, pullRequest, compare)
		if err != nil {
			return current, nil, err
		}
		return verified.Land([]domain.RootLanding{{Root: verified.Pin().Bases()[0].Root, Landing: landing}}, r.env.now)
	})
	require.NoError(t, err)
	return next
}

func TestOpenLink_OpensTheAddressTheEngineRecordedAndNeverOneTheCallerGives(t *testing.T) {
	r := newRig(t)
	opener := &recordingOpener{}
	r.svc.WithOpener(opener)
	done := r.landed(t, "https://github.com/o/r/pull/1", "https://github.com/o/r/compare/main...b")
	root := done.Landings()[0].Root.String()

	require.NoError(t, r.svc.OpenLink(t.Context(), done.ID().String(), root, "pull_request"))
	require.NoError(t, r.svc.OpenLink(t.Context(), done.ID().String(), root, "compare"))

	require.Equal(t, []string{"https://github.com/o/r/pull/1", "https://github.com/o/r/compare/main...b"}, opener.opened)
	require.ErrorIs(t, r.svc.OpenLink(t.Context(), done.ID().String(), root, "https://evil.example"), domain.ErrInvalid)
	require.ErrorIs(t, r.svc.OpenLink(t.Context(), done.ID().String(), "other", "pull_request"), domain.ErrConflict, "a root the task did not push has no address")
	require.Len(t, opener.opened, 2)
}

func TestOpenLink_ATaskWithoutThatAddressOrAnEngineWithoutABrowserIsRefused(t *testing.T) {
	r := newRig(t)
	done := r.landed(t, "", "https://github.com/o/r/compare/main...b")
	root := done.Landings()[0].Root.String()

	require.ErrorIs(t, r.svc.OpenLink(t.Context(), done.ID().String(), root, "compare"), domain.ErrConflict, "no opener configured")
	opener := &recordingOpener{err: errors.New("no browser")}
	r.svc.WithOpener(opener)
	require.ErrorIs(t, r.svc.OpenLink(t.Context(), done.ID().String(), root, "pull_request"), domain.ErrConflict, "no pull request was opened")
	require.ErrorContains(t, r.svc.OpenLink(t.Context(), done.ID().String(), root, "compare"), "no browser")
}

func TestCancel_TellsTheObserverAboutTheCancelledTaskOnlyWhenTheCancelWentThrough(t *testing.T) {
	r := newRig(t)
	view := r.draft(t)
	var seen []domain.Task
	r.svc.AfterCancel(func(_ context.Context, t domain.Task) { seen = append(seen, t) })

	_, err := r.svc.Cancel(t.Context(), "00000000-0000-4000-8000-0000000000ff")
	require.ErrorIs(t, err, domain.ErrNotFound)
	require.Empty(t, seen)
	_, err = r.svc.Cancel(t.Context(), view.ID)

	require.NoError(t, err)
	require.Len(t, seen, 1)
	require.Equal(t, view.ID, seen[0].ID().String())
	require.Equal(t, domain.TaskStateCancelled, seen[0].State())
	_, err = r.svc.Cancel(t.Context(), view.ID)
	require.ErrorIs(t, err, domain.ErrConflict)
	require.Len(t, seen, 1, "a refused cancel is not announced")
}

func TestAfterChange_IsToldAboutEveryAcceptedMoveOfTheOwnerAndNothingElse(t *testing.T) {
	r := newRig(t)
	view := r.draft(t)
	changes := 0
	r.svc.AfterChange(func() { changes++ })

	_, err := r.svc.Undefer(t.Context(), view.ID)
	require.ErrorIs(t, err, domain.ErrConflict)
	require.Zero(t, changes, "a refused move is not announced")
	_, err = r.svc.MakeReady(t.Context(), view.ID)
	require.NoError(t, err)
	_, err = r.svc.Defer(t.Context(), view.ID)
	require.NoError(t, err)
	_, err = r.svc.Undefer(t.Context(), view.ID)
	require.NoError(t, err)
	_, err = r.svc.Cancel(t.Context(), view.ID)
	require.NoError(t, err)

	require.Equal(t, 4, changes)
}

func TestAfterMove_IsToldAboutEveryAcceptedMoveThatIsNotACancelWithTheTaskAsItIsNow(t *testing.T) {
	r := newRig(t)
	view := r.draft(t)
	var seen []domain.TaskState
	r.svc.AfterMove(func(_ context.Context, t domain.Task) { seen = append(seen, t.State()) })

	_, err := r.svc.Undefer(t.Context(), view.ID)
	require.ErrorIs(t, err, domain.ErrConflict)
	require.Empty(t, seen, "a refused move is not announced")
	_, err = r.svc.MakeReady(t.Context(), view.ID)
	require.NoError(t, err)
	_, err = r.svc.Defer(t.Context(), view.ID)
	require.NoError(t, err)
	_, err = r.svc.Undefer(t.Context(), view.ID)
	require.NoError(t, err)

	require.Equal(t, []domain.TaskState{domain.TaskStateReady, domain.TaskStateDeferred, domain.TaskStateReady}, seen)
}

func codeProfile(t *testing.T) domain.GateProfile {
	t.Helper()
	repository, err := domain.ParseRepository("/home/me/repo")
	require.NoError(t, err)
	branch, err := domain.ParseBranch("main")
	require.NoError(t, err)
	return domain.ProfileFor(domain.KindCode, []domain.Root{domain.NewRepositoryRoot(domain.RootIDOf(repository), repository, branch)}, domain.ReviewChoice{})
}
