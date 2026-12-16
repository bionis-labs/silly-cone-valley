package claudecli

import (
	"context"
	"encoding/json/v2"
	"errors"
	"io/fs"
	"os/exec"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	defaultInspectTimeout = 5 * time.Second
	inspectWaitDelay      = time.Second
)

type authStatus struct {
	LoggedIn *bool `json:"loggedIn"`
}

func (r *Runtime) Inspect(ctx context.Context) domain.RuntimeProbe {
	ctx, cancel := context.WithTimeout(ctx, r.inspectTimeout)
	defer cancel()
	probe := domain.RuntimeProbe{Kind: domain.RuntimeClaude, Binary: r.binary}
	version, err := r.output(ctx, "--version")
	if errors.Is(err, exec.ErrNotFound) || errors.Is(err, fs.ErrNotExist) {
		probe.Missing = true
		return probe
	}
	if err != nil {
		r.warnOnce("--version failed", err)
		return probe
	}
	probe.VersionOutput, probe.SignIn = string(version), r.signIn(ctx)
	return probe
}

func (r *Runtime) signIn(ctx context.Context) domain.RuntimeSignIn {
	out, err := r.output(ctx, "auth", "status", "--json")
	var status authStatus
	if json.Unmarshal(out, &status) != nil || status.LoggedIn == nil {
		r.warnOnce("auth status gave no answer, assuming it is signed in", err)
		return domain.SignInUnknown
	}
	r.calm()
	if *status.LoggedIn {
		return domain.SignedIn
	}
	return domain.SignedOut
}

func (r *Runtime) output(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, r.binary, args...)
	cmd.Dir, cmd.Env = r.probeDir, r.environment(nil)
	cmd.SysProcAttr = groupAttrs()
	cmd.Cancel = func() error { killGroup(cmd.Process); return nil }
	cmd.WaitDelay = inspectWaitDelay
	return cmd.Output()
}

func (r *Runtime) warnOnce(what string, err error) {
	r.warnMu.Lock()
	repeated := r.lastWarning == what
	r.lastWarning = what
	r.warnMu.Unlock()
	if !repeated {
		r.log.Warn("claude: "+what, "error", err)
	}
}

func (r *Runtime) calm() {
	r.warnMu.Lock()
	r.lastWarning = ""
	r.warnMu.Unlock()
}
