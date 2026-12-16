package domain_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const maxGrowthForFourTimesTheInput = 8.0

const growthRounds = 7

const growthAttempts = 3

func requireLinearTime(t *testing.T, prepare func(size int) func(), small, large int) {
	t.Helper()
	runSmall, runLarge := prepare(small), prepare(large)
	limit := maxGrowthForFourTimesTheInput * float64(large) / float64(small) / 4
	var growth float64
	for range growthAttempts {
		growth = measuredGrowth(runSmall, runLarge)
		t.Logf("%dx the input took %.1fx as long", large/small, growth)
		if growth < limit {
			return
		}
	}
	require.Less(t, growth, limit, "%dx the input took %.1fx as long in each of %d attempts (linear is about %dx, quadratic about %dx)", large/small, growth, growthAttempts, large/small, large*large/small/small)
}

func measuredGrowth(runSmall, runLarge func()) float64 {
	timed := func(run func()) time.Duration {
		started := time.Now()
		run()
		return time.Since(started)
	}
	leastSmall, leastLarge := time.Duration(1<<63-1), time.Duration(1<<63-1)
	for range growthRounds {
		leastSmall = min(leastSmall, timed(runSmall))
		leastLarge = min(leastLarge, timed(runLarge))
	}
	return float64(max(leastLarge, time.Microsecond)) / float64(max(leastSmall, time.Microsecond))
}
