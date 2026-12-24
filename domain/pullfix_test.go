package domain_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestPullFixes_TrimKeepsWhatIsStillListed(t *testing.T) {
	t.Parallel()
	fixes := domain.PullFixes{}
	for i := range 100 {
		fixes.Tried(fmt.Sprint(i))
	}
	fixes.Trim(map[string]bool{"7": true})
	require.Len(t, fixes, 80)
	require.Contains(t, fixes, "7")
}
