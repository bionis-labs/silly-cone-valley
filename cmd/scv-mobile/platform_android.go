//go:build android

package main

import (
	"context"
	"time"

	"github.com/bionis-labs/silly-cone-valley/drivers/mobile"
)

const javaReadyWait = 15 * time.Second

func newPlatform() (platform, error) {
	ctx, cancel := context.WithTimeout(context.Background(), javaReadyWait)
	defer cancel()
	dir, err := mobile.AndroidFilesDir(ctx)
	if err != nil {
		return platform{}, err
	}
	return platform{dir: dir, vault: mobile.NewAndroidVault(), nav: mobile.AndroidNavigator{}}, nil
}
