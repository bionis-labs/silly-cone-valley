//go:build !darwin && !linux

package claudecli

func processesWithin(string) []int { return nil }
