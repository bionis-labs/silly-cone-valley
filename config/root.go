package config

import (
	"os"
	"path/filepath"
)

func withLinksResolved(path string) string {
	for existing := path; ; existing = filepath.Dir(existing) {
		if real, err := filepath.EvalSymlinks(existing); err == nil {
			rest, relErr := filepath.Rel(existing, path)
			if relErr != nil {
				return path
			}
			return filepath.Join(real, rest)
		}
		if parent := filepath.Dir(existing); parent == existing || !isMissing(existing) {
			return path
		}
	}
}

func isMissing(path string) bool {
	_, err := os.Lstat(path)
	return os.IsNotExist(err)
}
