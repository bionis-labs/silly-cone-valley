package desktop

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/wailsapp/wails/v3/pkg/application"
)

func TestSummonActionFor_HidesOnlyAWindowTheOwnerIsLookingAt(t *testing.T) {
	require.Equal(t, summonHide, summonActionFor(true, true, false))
	require.Equal(t, summonShow, summonActionFor(true, false, false), "visible behind another app: bring it forward")
	require.Equal(t, summonShow, summonActionFor(false, false, false))
	require.Equal(t, summonShow, summonActionFor(false, true, false))
}

func TestSummonActionFor_APressWhileTheWindowFadesOutBringsItBack(t *testing.T) {
	require.Equal(t, summonShow, summonActionFor(true, true, true))
}

func TestCenteredBounds_CentresInTheWorkAreaAndNeverOverflowsASmallScreen(t *testing.T) {
	work := application.Rect{X: 0, Y: 25, Width: 1920, Height: 1055}
	require.Equal(t, application.Rect{X: 410, Y: 192, Width: 1100, Height: 720}, centeredBounds(work, 1100, 720))
	small := application.Rect{X: 100, Y: 0, Width: 800, Height: 600}
	require.Equal(t, small, centeredBounds(small, 1100, 720))
}
