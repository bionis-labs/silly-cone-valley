package claudecli

import (
	"encoding/json/v2"
	"fmt"
	"io"
	"os/exec"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

const (
	waitDelay     = 3 * time.Second
	stderrTailMax = 8192
)

type tail struct {
	mu  sync.Mutex
	buf []byte
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if extra := len(t.buf) - stderrTailMax; extra > 0 {
		t.buf = t.buf[extra:]
	}
	return len(p), nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(t.buf)
}

type process struct {
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	stdout  io.Reader
	writeMu sync.Mutex
	done    chan struct{}
	exit    run.ExitInfo
	stderr  tail
}

func startProcess(binary string, args, env []string, dir string) (*process, error) {
	p := &process{done: make(chan struct{})}
	p.cmd = exec.Command(binary, args...)
	p.cmd.Dir = dir
	p.cmd.Env = env
	p.cmd.SysProcAttr = groupAttrs()
	p.cmd.WaitDelay = waitDelay
	p.cmd.Stderr = &p.stderr
	stdin, err := p.cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := p.cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	p.stdin, p.stdout = stdin, stdout
	if err := p.cmd.Start(); err != nil {
		return nil, fmt.Errorf("start %s: %w", binary, err)
	}
	return p, nil
}

func (p *process) pump(limit int, onLine func([]byte), onOversize func(), onExit func(run.ExitInfo)) {
	go func() {
		readLines(p.stdout, limit, onLine, onOversize)
		_ = p.cmd.Wait()
		p.exit = run.ExitInfo{Code: p.cmd.ProcessState.ExitCode(), Signal: exitSignal(p.cmd.ProcessState)}
		close(p.done)
		onExit(p.exit)
	}()
}

func (p *process) writeLine(v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	p.writeMu.Lock()
	defer p.writeMu.Unlock()
	_, err = p.stdin.Write(append(raw, '\n'))
	return err
}

func (p *process) closeStdin() { _ = p.stdin.Close() }

func (p *process) kill() { killGroup(p.cmd.Process) }

func (p *process) exited() bool {
	select {
	case <-p.done:
		return true
	default:
		return false
	}
}
