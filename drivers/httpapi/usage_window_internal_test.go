package httpapi

import (
	"encoding/json/v2"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

func TestToWindowDTO_AWindowTheCLIGaveNoNumberForIsNullAndNotZero(t *testing.T) {
	seen := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)

	unknown, err := json.Marshal(toWindowDTO(run.WindowView{Kind: "five_hour", Status: "window", NoUtilization: true, SeenAt: seen}))
	require.NoError(t, err)
	zero, err := json.Marshal(toWindowDTO(run.WindowView{Kind: "five_hour", Status: "window", Utilization: 0, SeenAt: seen}))
	require.NoError(t, err)
	half, err := json.Marshal(toWindowDTO(run.WindowView{Kind: "five_hour", Status: "window", Utilization: 0.5, SeenAt: seen}))
	require.NoError(t, err)

	require.Contains(t, string(unknown), `"utilization":null`)
	require.Contains(t, string(zero), `"utilization":0`)
	require.Contains(t, string(half), `"utilization":0.5`)
}
