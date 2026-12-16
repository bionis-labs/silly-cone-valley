package domain

import (
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	WorkFolder        = ".scv"
	worktreesFolder   = "worktrees"
	sharedFolder      = "shared"
	backupFolder      = "backup"
	goalWorktreeLabel = "goal-"
	KeptRefPrefix     = "refs/scv/kept/"
	ReportRefPrefix   = "refs/scv/reports/"
	KeptFor           = 30 * 24 * time.Hour
)

func (r Repository) Work() string { return filepath.Join(r.path, WorkFolder) }

func (r Repository) Worktrees() string { return filepath.Join(r.Work(), worktreesFolder) }

func (r Repository) TaskWorktree(id TaskID) string { return filepath.Join(r.Worktrees(), id.String()) }

func (r Repository) GoalWorktree(id GoalID) string {
	return filepath.Join(r.Worktrees(), goalWorktreeLabel+id.String())
}

func (r Repository) Look(name string) string { return filepath.Join(r.Worktrees(), name) }

func (r Repository) Shared() string { return filepath.Join(r.Work(), sharedFolder) }

func (r Repository) Backup(id TaskID) string {
	return filepath.Join(r.Work(), backupFolder, id.String())
}

func (r Repository) RootBackup(id TaskID, root RootID) string {
	return filepath.Join(r.Backup(id), root.String())
}

func KeptRef(id TaskID) string { return KeptRefPrefix + id.String() }

func ReportRef(id TaskID) string { return ReportRefPrefix + id.String() }

func KeptTaskOf(ref string) (TaskID, bool) {
	name, ok := strings.CutPrefix(ref, KeptRefPrefix)
	if !ok {
		return "", false
	}
	if id, err := ParseTaskID(name); err == nil {
		return id, true
	}
	before, n, ok := strings.CutLast(name, "-")
	if _, err := strconv.Atoi(n); !ok || err != nil {
		return "", false
	}
	id, err := ParseTaskID(before)
	return id, err == nil
}

func IsEngineWorktree(dir string) bool {
	parent := filepath.Dir(dir)
	return filepath.IsAbs(dir) && filepath.Clean(dir) == dir && filepath.Base(parent) == worktreesFolder && filepath.Base(filepath.Dir(parent)) == WorkFolder && filepath.Base(dir) != "." && !strings.HasPrefix(filepath.Base(dir), ".")
}

type WorktreeOwner struct {
	Task TaskID
	Goal GoalID
}

func WorktreeOwnerOf(name string) WorktreeOwner {
	if rest, ok := strings.CutPrefix(name, goalWorktreeLabel); ok {
		if id, err := ParseGoalID(rest); err == nil {
			return WorktreeOwner{Goal: id}
		}
		return WorktreeOwner{}
	}
	if id, err := ParseTaskID(name); err == nil {
		return WorktreeOwner{Task: id}
	}
	return WorktreeOwner{}
}
