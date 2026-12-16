package claudecli

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

var (
	foldersUnderHome = []string{filepath.Join(".local", "bin"), filepath.Join(".claude", "local")}
	systemFolders    = []string{"/opt/homebrew/bin", "/usr/local/bin"}
)

func Locate(binary string, explicit bool, env []string, home string) string {
	return locate(binary, explicit, env, home, systemFolders)
}

func locate(binary string, explicit bool, env []string, home string, system []string) string {
	if explicit || strings.ContainsRune(binary, filepath.Separator) {
		return binary
	}
	for _, folder := range slices.Concat(pathOf(env), usualFolders(home, system)) {
		if found := executableIn(folder, binary); found != "" {
			return found
		}
	}
	return binary
}

func usualFolders(home string, system []string) []string {
	var folders []string
	if home != "" {
		for _, folder := range foldersUnderHome {
			folders = append(folders, filepath.Join(home, folder))
		}
	}
	return slices.Concat(folders, system)
}

func pathOf(env []string) []string {
	for _, entry := range env {
		if value, ok := strings.CutPrefix(entry, "PATH="); ok {
			return slices.DeleteFunc(filepath.SplitList(value), func(folder string) bool { return !filepath.IsAbs(folder) })
		}
	}
	return nil
}

func executableIn(folder, name string) string {
	candidates := []string{name}
	if runtime.GOOS == "windows" {
		candidates = append(candidates, name+".exe")
	}
	for _, candidate := range candidates {
		path := filepath.Join(folder, candidate)
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() && (runtime.GOOS == "windows" || info.Mode().Perm()&0o111 != 0) {
			return path
		}
	}
	return ""
}
