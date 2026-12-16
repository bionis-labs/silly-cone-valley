package task

import (
	"sync"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type claimsCache struct {
	mu     sync.Mutex
	filled bool
	asOf   uint64
	key    domain.ClaimsKey
	report domain.ClaimsReport
}

func (c *claimsCache) reportFor(asOf uint64, tasks []domain.Task, stop func() bool, compare func([]domain.Task, func() bool) domain.ClaimsReport) domain.ClaimsReport {
	key := domain.ClaimsKeyOf(tasks)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.filled && c.key == key {
		return c.report
	}
	report := compare(tasks, stop)
	if report.Stopped || c.filled && asOf < c.asOf {
		return report
	}
	c.asOf, c.key, c.report, c.filled = asOf, key, report, true
	return report
}
