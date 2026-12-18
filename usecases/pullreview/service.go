package pullreview

import (
	"context"
	"errors"
	"fmt"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	readRefused   = "The owner has not let the host act on their pull requests yet. Tell the owner what you found and ask them instead; they can allow it in the pull request watch settings."
	reviewRefused = "The owner has not let personas post on pull requests without asking. Put the review to the owner with owner_ask, with the review text in your question, and let them decide; they can allow it in the pull request watch settings."
)

type Policy interface {
	HostActs(ctx context.Context) bool
	PersonasAct(ctx context.Context) bool
}

type Host interface {
	ReadPullRequest(ctx context.Context, address string) (domain.PullReading, error)
	ReviewPullRequest(ctx context.Context, address string, verdict domain.PullReviewVerdict, body string) error
}

type Service struct {
	policy Policy
	host   Host
}

func New(policy Policy, host Host) *Service {
	return &Service{policy: policy, host: host}
}

func (s *Service) Read(ctx context.Context, address string) (domain.PullReading, error) {
	if !s.policy.HostActs(ctx) {
		return domain.PullReading{}, fmt.Errorf("%w: %s", domain.ErrConflict, readRefused)
	}
	reading, err := s.host.ReadPullRequest(ctx, address)
	if err != nil {
		return domain.PullReading{}, refused(err)
	}
	return reading, nil
}

func (s *Service) Review(ctx context.Context, address string, verdict domain.PullReviewVerdict, body string) error {
	if !s.policy.HostActs(ctx) {
		return fmt.Errorf("%w: %s", domain.ErrConflict, readRefused)
	}
	if !s.policy.PersonasAct(ctx) {
		return fmt.Errorf("%w: %s", domain.ErrConflict, reviewRefused)
	}
	return refused(s.host.ReviewPullRequest(ctx, address, verdict, body))
}

func refused(err error) error {
	if err == nil || errors.Is(err, domain.ErrInvalid) {
		return err
	}
	return fmt.Errorf("%w: %s", domain.ErrConflict, err)
}
