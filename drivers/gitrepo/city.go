package gitrepo

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/bionis-labs/silly-cone-valley/usecases/city"
)

const maxCityBytes = 8 << 20

func (g *Git) Tracked(ctx context.Context, root string, since time.Duration, limit int) (city.Scan, error) {
	names, namesCut, err := g.run(ctx, invocation{dir: root, limit: maxCityBytes}, "ls-files", "-z")
	if err != nil {
		return city.Scan{}, err
	}
	scan := city.Scan{Truncated: namesCut, Files: []city.File{}}
	index := map[string]int{}
	for raw := range bytes.SplitSeq(names, []byte{0}) {
		name := cleanPath(raw)
		if name == "" || city.Skipped(name) {
			continue
		}
		info, err := os.Lstat(filepath.Join(root, name))
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		if len(scan.Files) == limit {
			scan.Truncated = true
			break
		}
		index[name] = len(scan.Files)
		scan.Files = append(scan.Files, city.File{Path: name, Size: info.Size()})
	}
	log, logCut, err := g.run(ctx, invocation{dir: root, limit: maxCityBytes}, "log", "--since="+strconv.Itoa(int(since.Hours()/24))+".days.ago", "--no-renames", "--numstat", "-z", "--format=")
	if err != nil {
		return scan, nil
	}
	scan.Truncated = scan.Truncated || logCut
	for entry := range bytes.SplitSeq(log, []byte{0}) {
		fields := strings.SplitN(strings.TrimLeft(string(entry), "\n"), "\t", 3)
		if len(fields) != 3 {
			continue
		}
		at, ok := index[cleanPath([]byte(fields[2]))]
		if !ok {
			continue
		}
		added, _ := strconv.Atoi(fields[0])
		removed, _ := strconv.Atoi(fields[1])
		scan.Files[at].Churn += max(added+removed, 1)
	}
	return scan, nil
}
