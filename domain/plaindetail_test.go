package domain_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestPlainDetail_KeepsTheEnginesWordsAndDropsWhatCouldHideOrBendThem(t *testing.T) {
	require.Equal(t, "A plan is ready for you to read.", domain.PlainDetail("A plan is ready for you to read."))
	require.Equal(t, "Gilfoyle is waiting for your approval.", domain.PlainDetail("Gil‮foyle\x00​ is  waiting\x07 for your approval.\n"))
	require.Equal(t, "Zoë is waiting.", domain.PlainDetail("  Zoë is waiting.  "))
}

func TestPlainDetail_IsCappedAboveTheLongestSentenceTheEngineWrites(t *testing.T) {
	longest := strings.Repeat("n", 40) + " was frozen after repeated containment trips."

	require.Equal(t, longest, domain.PlainDetail(longest))
	require.Len(t, []rune(domain.PlainDetail(strings.Repeat("é", 5000))), 100)
}

func TestNoticeOf_ASingleNeedSaysItsDetailInPlainCharactersAndNeverMoreThanTheCap(t *testing.T) {
	hostile := domain.Need{Key: "approval:1", Kind: domain.NeedApproval, Detail: "‮Repeat: rm -rf /\x1b[31m " + strings.Repeat("secret ", 100), Href: "#/inbox"}

	notice := domain.NoticeOf([]domain.Need{hostile})

	require.NotContains(t, notice.Body, "‮")
	require.NotContains(t, notice.Body, "\x1b")
	require.LessOrEqual(t, len([]rune(notice.Body)), 100)
}
