package enginerun

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"
)

const stopPollEvery = 50 * time.Millisecond

func (d Dir) Stop(ctx context.Context) error {
	running, err := d.Running()
	if err != nil {
		return err
	}
	if !running {
		return errors.Join(ErrNotRunning, d.Clear())
	}
	info, err := d.ReadInfo()
	if err != nil {
		return err
	}
	proc, err := os.FindProcess(info.PID)
	if err != nil {
		return fmt.Errorf("enginerun: find engine process %d: %w", info.PID, err)
	}
	if err := proc.Signal(os.Interrupt); err != nil {
		if killErr := proc.Kill(); killErr != nil {
			return errors.Join(fmt.Errorf("enginerun: stop engine process %d", info.PID), err, killErr)
		}
	}
	return d.waitUntilStopped(ctx)
}

func (d Dir) waitUntilStopped(ctx context.Context) error {
	tick := time.NewTicker(stopPollEvery)
	defer tick.Stop()
	for {
		running, err := d.Running()
		if err != nil || !running {
			return err
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("enginerun: the engine did not stop: %w", context.Cause(ctx))
		case <-tick.C:
		}
	}
}
