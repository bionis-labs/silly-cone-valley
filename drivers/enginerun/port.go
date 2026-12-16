package enginerun

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"strconv"
	"strings"
)

const (
	minPort     = 1024
	maxPort     = 65535
	maxPortFile = 16
)

type PortChoice struct {
	Number   int
	Remember bool
}

func (d Dir) Listen(ctx context.Context, choice PortChoice, logger *slog.Logger) (net.Listener, error) {
	if choice.Number != 0 {
		return listenOn(ctx, choice.Number)
	}
	if choice.Remember {
		if remembered, ok := d.rememberedPort(); ok {
			ln, err := listenOn(ctx, remembered)
			if err == nil {
				return ln, nil
			}
			logger.WarnContext(ctx, "the remembered port is not free, using another", "port", remembered, "error", err)
		}
	}
	ln, err := listenOn(ctx, 0)
	if err != nil {
		return nil, err
	}
	if choice.Remember {
		if err := d.writePort(ln.Addr().(*net.TCPAddr).Port); err != nil {
			logger.WarnContext(ctx, "the port could not be remembered", "error", err)
		}
	}
	return ln, nil
}

func listenOn(ctx context.Context, port int) (net.Listener, error) {
	ln, err := new(net.ListenConfig).Listen(ctx, "tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return nil, fmt.Errorf("listen on loopback: %w", err)
	}
	return ln, nil
}

func (d Dir) rememberedPort() (int, bool) {
	f, err := os.Open(d.file("port"))
	if err != nil {
		return 0, false
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxPortFile))
	if err != nil {
		return 0, false
	}
	port, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || port < minPort || port > maxPort {
		return 0, false
	}
	return port, true
}

func (d Dir) writePort(port int) error {
	return d.writeAtomic("port", []byte(strconv.Itoa(port)))
}
