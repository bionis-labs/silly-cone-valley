package antigravitycli

import (
	"bufio"
	"bytes"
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
	maxLineBytes  = 16 << 20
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

func (p *process) pump(onLine func([]byte), onExit func(run.ExitInfo)) {
	go func() {
		readLines(p.stdout, onLine)
		_ = p.cmd.Wait()
		p.exit = run.ExitInfo{Code: p.cmd.ProcessState.ExitCode(), Signal: exitSignal(p.cmd.ProcessState)}
		close(p.done)
		onExit(p.exit)
	}()
}

func (p *process) writeLine(raw []byte) error {
	p.writeMu.Lock()
	defer p.writeMu.Unlock()
	_, err := p.stdin.Write(append(raw, '\n'))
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

func readLines(r io.Reader, onLine func([]byte)) {
	br := bufio.NewReaderSize(r, 64<<10)
	var buf []byte
	skipping := false
	for {
		chunk, err := br.ReadSlice('\n')
		if !skipping {
			buf = append(buf, chunk...)
			if len(buf) > maxLineBytes {
				skipping, buf = true, nil
			}
		}
		if err == bufio.ErrBufferFull {
			continue
		}
		if !skipping && len(bytes.TrimSpace(buf)) > 0 {
			onLine(bytes.Clone(bytes.TrimRight(buf, "\r\n")))
		}
		buf, skipping = buf[:0], false
		if err != nil {
			return
		}
	}
}
