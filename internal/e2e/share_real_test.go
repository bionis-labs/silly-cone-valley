package e2e_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
)

func TestRealClaude_AConversationRunSharesAFileItWroteWithOwnerShare(t *testing.T) {
	t.Parallel()
	b := realAskBridges(t, "scv-e2e-real-share")
	_, err := b.Thread.Send(t.Context(), "dinesh", "Write a file named hello.md in your current folder that holds the one line \"# Hello\". "+
		"Then call the owner_share tool once with title \"Hello\", a one-line note and files [\"hello.md\"]. Use no other tool, then reply with the word done.")
	require.NoError(t, err)

	eventually.Until(t, func() bool {
		listing, err := b.Shares.List(t.Context(), "dinesh", "")
		require.NoError(t, err)
		return len(listing.Shares) == 1
	}, 3*time.Minute, 200*time.Millisecond, "no share reached the owner; is claude logged in?")

	listing, err := b.Shares.List(t.Context(), "dinesh", "")
	require.NoError(t, err)
	share := listing.Shares[0].Share
	require.Equal(t, "Hello", share.Title())
	require.Len(t, share.Files(), 1)
	require.Equal(t, "hello.md", share.Files()[0].Name)
	require.Equal(t, "markdown", string(share.Files()[0].Kind))
}
