package vaultfs

import (
	"cmp"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	folderNotDirectoryFormat = "the folder %s is a link or a file, so no record can be kept there. Replace it with a folder"
	folderCaseFormat         = "the folder %s is named %s, so its records are not listed. Rename it to %s"
	folderNotMadeFormat      = "the folder %s could not be made"
	foldersManyFormat        = "the folders %s cannot hold records. Replace them with plain folders named in lower case"
)

func ReasonPatterns() []string {
	return []string{
		fmt.Sprintf(folderNotDirectoryFormat, "*"),
		fmt.Sprintf(folderCaseFormat, "*", "*", "*"),
		fmt.Sprintf(folderNotMadeFormat, "*"),
		fmt.Sprintf(foldersManyFormat, "*"),
	}
}

type blockedFolder struct {
	problem string
	detail  string
}

func makeRecordFolders(root *os.Root) map[string]blockedFolder {
	blocked := map[string]blockedFolder{}
	names := domain.RecordRootFolders()
	made := map[string]error{}
	for _, name := range names {
		made[name] = root.MkdirAll(name, 0o700)
	}
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return blocked
	}
	present := make([]string, 0, len(entries))
	for _, entry := range entries {
		present = append(present, entry.Name())
	}
	for _, name := range names {
		if problem, found := blockOf(root, name, present, made[name]); found {
			blocked[name] = problem
		}
	}
	return blocked
}

func blockOf(root *os.Root, name string, present []string, made error) (blockedFolder, bool) {
	if slices.Contains(present, name) {
		info, err := root.Lstat(name)
		if err == nil && info.IsDir() {
			return blockedFolder{}, false
		}
		return blockedFolder{problem: fmt.Sprintf(folderNotDirectoryFormat, name)}, true
	}
	if i := slices.IndexFunc(present, func(p string) bool { return strings.EqualFold(p, name) }); i >= 0 {
		return blockedFolder{problem: fmt.Sprintf(folderCaseFormat, name, present[i], name)}, true
	}
	problem := blockedFolder{problem: fmt.Sprintf(folderNotMadeFormat, name)}
	if made != nil {
		problem.detail = made.Error()
	}
	return problem, true
}

func (v *Vault) logBlocked() {
	if v.git.log == nil {
		return
	}
	for _, name := range domain.RecordRootFolders() {
		if b, blocked := v.blocked[name]; blocked {
			v.git.log.Warn("vaultfs: a record folder cannot be used, records for it are refused", "folder", name, "reason", b.problem, "error", b.detail)
		}
	}
}

func (v *Vault) blockedState() (problem, detail string) {
	var names, details []string
	for _, name := range domain.RecordRootFolders() {
		if b, blocked := v.blocked[name]; blocked {
			names = append(names, name)
			details = append(details, cmp.Or(b.detail, b.problem))
		}
	}
	switch len(names) {
	case 0:
		return "", ""
	case 1:
		return v.blocked[names[0]].problem, details[0]
	}
	return fmt.Sprintf(foldersManyFormat, strings.Join(names[:len(names)-1], ", ")+" and "+names[len(names)-1]), strings.Join(details, "; ")
}
