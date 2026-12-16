package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestStartupText_AddsTheEnginesOwnLastErrorAndTheLogPath(t *testing.T) {
	log := filepath.Join(t.TempDir(), "engine.log")
	body := "time=1 level=INFO msg=ready\ntime=2 level=ERROR msg=\"scvd stopped\" error=\"git needs Apple's command line developer tools. Install them\"\n"
	require.NoError(t, os.WriteFile(log, []byte(body), 0o600))

	got := startupText(errors.New("the engine exited before it was ready"), log)

	require.Equal(t, "the engine exited before it was ready\n\ngit needs Apple's command line developer tools. Install them\n\nThe engine log is at "+log+".", got)
}

func TestStartupText_WithNoLogStillNamesWhereToLook(t *testing.T) {
	require.Equal(t, "boom\n\nThe engine log is at /none/engine.log.", startupText(errors.New("boom"), "/none/engine.log"))
}
