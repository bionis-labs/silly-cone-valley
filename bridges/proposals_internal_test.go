package bridges

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	memorydriver "github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/drivers/vaultfs"
	"github.com/bionis-labs/silly-cone-valley/usecases/memory"
	"github.com/bionis-labs/silly-cone-valley/usecases/proposals"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
)

type proposalEnv struct {
	at time.Time
	mu sync.Mutex
	n  int
}

func (e *proposalEnv) Now() time.Time { return e.at }

func (e *proposalEnv) NewID() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.n++
	return fmt.Sprintf("00000000-0000-4000-8000-%012d", e.n)
}

type proposalRig struct {
	dir       string
	memory    *memory.Service
	proposals *proposals.Service
	vault     *vaultfs.Vault
	store     *memorydriver.Store
}

func newProposalRig(t *testing.T) proposalRig {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "vault")
	vault, err := vaultfs.Open(dir, vaultfs.Git{PathEnv: os.Getenv("PATH"), Scratch: filepath.Join(t.TempDir(), "scratch")})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, vault.Close()) })
	store := memorydriver.NewStore()
	for _, p := range domain.Cast() {
		if p.ID() == "gilfoyle" {
			p, _, _ = p.SetNotes(true, true, time.Now())
		}
		require.NoError(t, store.Save(t.Context(), p))
	}
	env := &proposalEnv{at: time.Date(2026, 12, 3, 9, 30, 0, 0, time.UTC)}
	notes := recordNotes{records: records.New(vault, vault, env)}
	pending := proposals.New(store, notes, env)
	return proposalRig{dir: dir, memory: memory.New(notes, noLog{}, store, env.Now).WithProposer(pending), proposals: pending, vault: vault, store: store}
}

func (r proposalRig) noteFiles(t *testing.T, persona string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(r.dir, "personas", persona, "notes", "*.md"))
	require.NoError(t, err)
	return files
}

const proposalRun domain.RunID = "7d0b1a52-6c1f-4f5e-9d0e-3b1c2a4f8e61"

func TestProposals_ANoteFromAPersonaOnProposalsWritesNothingToTheVaultUntilTheOwnerAccepts(t *testing.T) {
	rig := newProposalRig(t)
	agent := personaAgent{persona: "gilfoyle", run: proposalRun, memory: rig.memory}

	said, err := agent.Remember(t.Context(), "Reviews", "Ask for a failing test first.")
	require.NoError(t, err)

	require.Contains(t, said, "as a proposal for the owner to accept")
	require.Contains(t, said, "You have 1 note waiting for them.")
	require.Empty(t, rig.noteFiles(t, "gilfoyle"), "the vault has no file")
	recalled, err := rig.memory.Recall(t.Context(), "gilfoyle", "", "")
	require.NoError(t, err)
	require.Empty(t, recalled.Notes, "and the persona cannot recall its pending note")
	listing, err := rig.proposals.ListProposals(t.Context())
	require.NoError(t, err)
	require.Len(t, listing.Views, 1)

	view, err := rig.proposals.AcceptProposal(t.Context(), listing.Views[0].ID)
	require.NoError(t, err)

	files := rig.noteFiles(t, "gilfoyle")
	require.Len(t, files, 1)
	text, err := os.ReadFile(files[0])
	require.NoError(t, err)
	require.Contains(t, string(text), `author: "gilfoyle"`)
	require.Contains(t, string(text), `decided_by: "owner"`)
	require.Contains(t, string(text), "Ask for a failing test first.")
	require.True(t, strings.HasPrefix(view.Record, "personas/gilfoyle/notes/20261203-093000-reviews"), view.Record)
	revisions, err := rig.vault.Log(t.Context(), view.Record+".md", 10)
	require.NoError(t, err)
	require.Len(t, revisions, 1, "one commit for the record")
	recalled, err = rig.memory.Recall(t.Context(), "gilfoyle", "", "")
	require.NoError(t, err)
	require.Len(t, recalled.Notes, 1, "now it is in the persona's memory")
}

func TestProposals_ADoubleAcceptAndARetryAfterACrashLeaveOneFileAndOneCommit(t *testing.T) {
	rig := newProposalRig(t)
	_, err := rig.memory.Remember(t.Context(), "gilfoyle", proposalRun, "Reviews", "Ask for a failing test first.")
	require.NoError(t, err)
	listing, err := rig.proposals.ListProposals(t.Context())
	require.NoError(t, err)
	id := listing.Views[0].ID
	notes := recordNotes{records: records.New(rig.vault, rig.vault, &proposalEnv{at: time.Now()})}
	note, err := domain.ParseNote("Reviews", "Ask for a failing test first.")
	require.NoError(t, err)
	_, err = notes.SaveAccepted(t.Context(), "gilfoyle", proposalRun, note, listing.Views[0].Proposed)
	require.NoError(t, err)

	first, err := rig.proposals.AcceptProposal(t.Context(), id)
	require.NoError(t, err)
	second, err := rig.proposals.AcceptProposal(t.Context(), id)
	require.NoError(t, err)

	require.Len(t, rig.noteFiles(t, "gilfoyle"), 1, "the record written before the crash is the one that is kept")
	require.Equal(t, first.Record, second.Record)
}

func TestProposals_ARejectedNoteIsNeverWritten(t *testing.T) {
	rig := newProposalRig(t)
	_, err := rig.memory.Remember(t.Context(), "gilfoyle", proposalRun, "Reviews", "Ask for a failing test first.")
	require.NoError(t, err)
	listing, err := rig.proposals.ListProposals(t.Context())
	require.NoError(t, err)

	_, err = rig.proposals.RejectProposal(t.Context(), listing.Views[0].ID, "Not useful.")
	require.NoError(t, err)
	_, acceptErr := rig.proposals.AcceptProposal(t.Context(), listing.Views[0].ID)

	require.ErrorIs(t, acceptErr, domain.ErrConflict)
	require.Empty(t, rig.noteFiles(t, "gilfoyle"))
}

func TestProposals_APersonaWithTheSwitchOffForTheirOwnNotesStillSavesAtOnceAndOthersAreUnaffected(t *testing.T) {
	rig := newProposalRig(t)

	_, err := rig.memory.Remember(t.Context(), "dinesh", proposalRun, "Cache keys", "Hash the whole request.")
	require.NoError(t, err)

	require.Len(t, rig.noteFiles(t, "dinesh"), 1)
	listing, err := rig.proposals.ListProposals(t.Context())
	require.NoError(t, err)
	require.Empty(t, listing.Views)
}

func TestProposals_ProposalsLeftWaitingWhenNotesAreSwitchedOffStayWaitingAndCanBeDecided(t *testing.T) {
	rig := newProposalRig(t)
	_, err := rig.memory.Remember(t.Context(), "gilfoyle", proposalRun, "Reviews", "Ask for a failing test first.")
	require.NoError(t, err)
	_, err = rig.store.UpdatePersona(t.Context(), "gilfoyle", func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		return p.SetNotesEnabled(false, time.Now())
	})
	require.NoError(t, err)

	_, refused := rig.memory.Remember(t.Context(), "gilfoyle", proposalRun, "More", "x")
	listing, err := rig.proposals.ListProposals(t.Context())
	require.NoError(t, err)
	decided, err := rig.proposals.AcceptProposal(t.Context(), listing.Views[0].ID)

	require.ErrorIs(t, refused, domain.ErrConflict)
	require.Len(t, listing.Views, 1)
	require.Equal(t, "pending", listing.Views[0].State)
	require.NoError(t, err)
	require.Equal(t, "accepted", decided.State)
}

func TestProposals_ANoteFromAPersonaSentHomeStaysWaitingUntilDecided(t *testing.T) {
	rig := newProposalRig(t)
	_, err := rig.memory.Remember(t.Context(), "gilfoyle", proposalRun, "Reviews", "Ask for a failing test first.")
	require.NoError(t, err)
	_, err = rig.store.UpdatePersona(t.Context(), "gilfoyle", func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		gone, events := p.GoHome(time.Now())
		return gone, events, nil
	})
	require.NoError(t, err)

	listing, err := rig.proposals.ListProposals(t.Context())
	require.NoError(t, err)
	view, err := rig.proposals.AcceptProposal(t.Context(), listing.Views[0].ID)

	require.NoError(t, err)
	require.Equal(t, "accepted", view.State)
	require.Len(t, rig.noteFiles(t, "gilfoyle"), 1)
}

func TestProposals_TheToolAnswerCountsTheNotesWaitingInWords(t *testing.T) {
	rig := newProposalRig(t)
	agent := personaAgent{persona: "gilfoyle", run: proposalRun, memory: rig.memory}

	first, err := agent.Remember(t.Context(), "One", "First note.")
	require.NoError(t, err)
	second, err := agent.Remember(t.Context(), "Two", "Second note.")
	require.NoError(t, err)

	require.Contains(t, first, "You have 1 note waiting for them.")
	require.Contains(t, second, "You have 2 notes waiting for them.")
}

func TestProposals_TwoNotesWithTheSameTitleInTheSameSecondBecomeTwoFilesEachWithItsOwnText(t *testing.T) {
	rig := newProposalRig(t)
	_, err := rig.memory.Remember(t.Context(), "gilfoyle", proposalRun, "Reviews", "First thought.")
	require.NoError(t, err)
	_, err = rig.memory.Remember(t.Context(), "gilfoyle", proposalRun, "Reviews", "Second thought.")
	require.NoError(t, err)
	listing, err := rig.proposals.ListProposals(t.Context())
	require.NoError(t, err)
	require.Len(t, listing.Views, 2)

	first, err := rig.proposals.AcceptProposal(t.Context(), listing.Views[0].ID)
	require.NoError(t, err)
	second, err := rig.proposals.AcceptProposal(t.Context(), listing.Views[1].ID)
	require.NoError(t, err)
	again, err := rig.proposals.AcceptProposal(t.Context(), listing.Views[1].ID)
	require.NoError(t, err)

	require.NotEqual(t, first.Record, second.Record)
	require.Equal(t, second.Record, again.Record)
	files := rig.noteFiles(t, "gilfoyle")
	require.Len(t, files, 2)
	var texts []string
	for _, file := range files {
		raw, err := os.ReadFile(file)
		require.NoError(t, err)
		texts = append(texts, string(raw))
	}
	require.Equal(t, 1, strings.Count(strings.Join(texts, "\n"), "First thought."))
	require.Equal(t, 1, strings.Count(strings.Join(texts, "\n"), "Second thought."))
}

func TestProposals_ARetryAfterACrashFindsTheRecordOfItsOwnTextAndNotTheOneOfAnotherNote(t *testing.T) {
	rig := newProposalRig(t)
	_, err := rig.memory.Remember(t.Context(), "gilfoyle", proposalRun, "Reviews", "First thought.")
	require.NoError(t, err)
	_, err = rig.memory.Remember(t.Context(), "gilfoyle", proposalRun, "Reviews", "Second thought.")
	require.NoError(t, err)
	listing, err := rig.proposals.ListProposals(t.Context())
	require.NoError(t, err)
	notes := recordNotes{records: records.New(rig.vault, rig.vault, &proposalEnv{at: time.Now()})}
	other, err := domain.ParseNote("Reviews", "First thought.")
	require.NoError(t, err)
	_, err = notes.SaveAccepted(t.Context(), "gilfoyle", proposalRun, other, listing.Views[0].Proposed)
	require.NoError(t, err)
	second, err := domain.ParseNote("Reviews", "Second thought.")
	require.NoError(t, err)

	_, foundOther, err := notes.Find(t.Context(), "gilfoyle", other, listing.Views[0].Proposed)
	require.NoError(t, err)
	_, foundSecond, err := notes.Find(t.Context(), "gilfoyle", second, listing.Views[0].Proposed)
	require.NoError(t, err)

	require.True(t, foundOther)
	require.False(t, foundSecond, "the same title in the same second with other text is a different note")
}
