package bridges

import (
	"log/slog"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
)

func TestTheHostsChatHasTheHistoryTools(t *testing.T) {
	b, err := New(t.Context(), teamConfig(t, t.TempDir()), slog.New(slog.DiscardHandler), WithStore(memory.NewStore()))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	chat := chatRuns{memory: b.Memory, suggest: b.Suggestion}

	access, err := b.Toolbox.OpenPersona(t.Context(), "run-chat", chat.agent("erlich", "run-chat"))

	require.NoError(t, err)
	require.Subset(t, access.Tools, []string{domain.GatewayToolPrefix + "history_search", domain.GatewayToolPrefix + "history_read"})
}
