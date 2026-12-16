package bridges

import (
	"fmt"
	"os"
	"testing"

	"github.com/bionis-labs/silly-cone-valley/internal/fakebin"
)

var FakeClaude string

func TestMain(m *testing.M) {
	os.Exit(execute(m))
}

func execute(m *testing.M) int {
	path, cleanup, err := fakebin.Build()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer cleanup()
	FakeClaude = path
	return m.Run()
}
