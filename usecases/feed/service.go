package feed

import (
	"context"
	"errors"
	"fmt"
)

const replayBatch = 500

var ErrResync = errors.New("feed: subscriber fell behind, fetch a new snapshot")

type Service struct {
	log Log
}

func New(log Log) *Service {
	return &Service{log: log}
}

func (s *Service) Stream(ctx context.Context, after uint64, send func(Entry) error) error {
	live, err := s.log.Subscribe(ctx)
	if err != nil {
		return fmt.Errorf("feed: subscribe: %w", err)
	}
	last := after
	for {
		batch, err := s.log.After(ctx, last, replayBatch)
		if err != nil {
			return fmt.Errorf("feed: replay: %w", err)
		}
		for _, e := range batch {
			if err := send(e); err != nil {
				return err
			}
			last = e.Seq
		}
		if len(batch) < replayBatch {
			break
		}
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case e, ok := <-live:
			if !ok {
				if ctx.Err() != nil {
					return nil
				}
				return ErrResync
			}
			if e.Seq <= last {
				continue
			}
			if err := send(e); err != nil {
				return err
			}
			last = e.Seq
		}
	}
}
