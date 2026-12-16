package loginshell

import (
	"bytes"
	"context"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
)

const (
	beginMarker = "__SCV_PATH_BEGIN__"
	endMarker   = "__SCV_PATH_END__"
	maxPathSize = 16 << 10
	killWait    = 500 * time.Millisecond
)

type Options struct {
	Shell     string
	Current   string
	Home      string
	Timeout   time.Duration
	MaxOutput int
}

type Resolver struct {
	path func() string
}

func New(opts Options) *Resolver {
	return &Resolver{path: sync.OnceValue(func() string { return resolve(opts) })}
}

func (r *Resolver) Path() string { return r.path() }

func resolve(opts Options) string {
	if runtime.GOOS == "windows" {
		return opts.Current
	}
	if found, ok := fromShell(opts); ok {
		return found
	}
	return withStandardFolders(opts.Current, opts.Home)
}

func fromShell(opts Options) (string, bool) {
	if opts.Shell == "" || !filepath.IsAbs(opts.Shell) {
		return "", false
	}
	ctx, cancel := context.WithTimeout(context.Background(), opts.Timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, opts.Shell, "-l", "-i", "-c", printPath(opts.Shell))
	var out capped
	out.limit = opts.MaxOutput
	cmd.Stdout = &out
	cmd.WaitDelay = killWait
	if err := cmd.Run(); err != nil && ctx.Err() != nil {
		return "", false
	}
	return parse(out.buf.String())
}

func printPath(shell string) string {
	if filepath.Base(shell) == "fish" {
		return "printf '\\n" + beginMarker + "%s" + endMarker + "\\n' (string join : $PATH)"
	}
	return "printf '\\n" + beginMarker + "%s" + endMarker + "\\n' \"$PATH\""
}

type capped struct {
	buf   bytes.Buffer
	limit int
}

func (c *capped) Write(p []byte) (int, error) {
	if room := c.limit - c.buf.Len(); room > 0 {
		c.buf.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}

func parse(output string) (string, bool) {
	_, rest, found := strings.Cut(output, beginMarker)
	if !found {
		return "", false
	}
	value, _, found := strings.Cut(rest, endMarker)
	if !found || value == "" || len(value) > maxPathSize || strings.ContainsFunc(value, unicode.IsControl) {
		return "", false
	}
	folders := slices.DeleteFunc(filepath.SplitList(value), func(folder string) bool { return !filepath.IsAbs(folder) })
	if len(folders) == 0 {
		return "", false
	}
	return strings.Join(slices.Compact(folders), string(filepath.ListSeparator)), true
}

func withStandardFolders(current, home string) string {
	folders := slices.DeleteFunc(filepath.SplitList(current), func(folder string) bool { return folder == "" })
	standard := []string{"/opt/homebrew/bin", "/usr/local/bin"}
	if home != "" {
		standard = append(standard, filepath.Join(home, ".local", "bin"))
	}
	for _, folder := range standard {
		if !slices.Contains(folders, folder) {
			folders = append(folders, folder)
		}
	}
	return strings.Join(folders, string(filepath.ListSeparator))
}
