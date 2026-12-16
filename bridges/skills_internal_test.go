//go:build !windows

package bridges

import (
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
)

func skilledBridges(t *testing.T) (*Bridges, string) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "root")
	env := map[string]string{"USERPROFILE": t.TempDir(), "SCV_ROOT": root, "SCV_CLAUDE_BIN": FakeClaude, "SCV_TEAM": "full"}
	cfg, err := config.Load(func(name string) string { return env[name] })
	require.NoError(t, err)
	b, err := New(t.Context(), cfg, slog.New(slog.DiscardHandler), WithStore(memory.NewStore()), WithStartGap(time.Millisecond))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	return b, root
}

func TestSkills_TheLibraryIsWrittenAtStartAndThePeopleAreTheRostersFloor(t *testing.T) {
	b, root := skilledBridges(t)

	snap, err := b.Skills.Snapshot(t.Context())

	require.NoError(t, err)
	require.Len(t, snap.Skills, len(domain.ShippedSkillIDs()))
	enabled := map[domain.PersonaID][]domain.SkillID{}
	for _, p := range snap.Personas {
		enabled[p.ID] = p.Enabled
	}
	require.Contains(t, enabled["gilfoyle"], domain.SkillID("review-with-the-verdict"), "a reviewer has the reviewer skills on by default")
	require.NotContains(t, enabled["dinesh"], domain.SkillID("review-with-the-verdict"))
	for _, id := range domain.ShippedSkillIDs() {
		_, err := os.Stat(filepath.Join(root, "skills", "shipped", id.String(), "SKILL.md"))
		require.NoError(t, err, id)
	}
}

func TestSkills_ARunFolderGetsReadOnlyCopiesOfThePersonasSkillsThroughTheWiredService(t *testing.T) {
	b, _ := skilledBridges(t)
	runDir := t.TempDir()

	offer, err := b.Skills.OfferSkills(t.Context(), "dinesh", domain.RoleBuilder, "run-1", runDir)

	require.NoError(t, err)
	require.NotEmpty(t, offer.Refs)
	skills := filepath.Join(runDir, filepath.FromSlash(domain.RunSkillsFolderName))
	info, err := os.Stat(filepath.Join(skills, "hand-in-your-work", "SKILL.md"))
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o444), info.Mode().Perm())
	require.NoError(t, b.Skills.DiscardSkills(t.Context(), runDir))
	_, err = os.Stat(skills)
	require.ErrorIs(t, err, os.ErrNotExist)
}
