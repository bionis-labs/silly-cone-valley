package room

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func (s *Service) checkoutFor(ctx context.Context, r domain.Room, turn domain.RoomTurn, name string) turnFiles {
	taskID := r.Trigger().TaskID
	if s.files == nil || s.board == nil || taskID == "" || turn.Part != domain.RoomPartStatement {
		return turnFiles{}
	}
	t, err := s.board.GetTask(ctx, taskID)
	delivered := filesRootOf(r, t)
	if err != nil || !delivered.Changed() {
		s.settings.Logger.Warn("room: a turn has no files because its task has no submitted commit", "room", r.ID().String(), "error", err)
		return turnFiles{}
	}
	project, err := s.board.GetProject(ctx, t.ProjectID())
	if err != nil {
		s.settings.Logger.Warn("room: a turn has no files because its project could not be read", "room", r.ID().String(), "error", err)
		return turnFiles{}
	}
	root, ok := project.Root(delivered.Root)
	if !ok {
		s.settings.Logger.Warn("room: a turn has no files because the root of its task is no longer in the project", "room", r.ID().String(), "root", delivered.Root.String())
		return turnFiles{}
	}
	commit := delivered.Subject.Commit()
	dir, err := s.files.Look(ctx, root.Repository(), name, commit)
	if err != nil {
		s.settings.Logger.Warn("room: the files of a task could not be checked out for a turn", "room", r.ID().String(), "error", err)
		return turnFiles{}
	}
	return turnFiles{repository: root.Repository(), dir: dir, commit: commit}
}

func filesRootOf(r domain.Room, t domain.Task) domain.RootSubject {
	var want domain.RootID
	if r.Trigger().Kind == domain.RoomTriggerMergeConflict {
		_, want, _ = conflictSource(r.Facts().String())
	}
	for _, d := range t.Delivery().Roots() {
		if d.Changed() && !d.InFolder() && (want == "" || d.Root == want) {
			return d
		}
	}
	return domain.RootSubject{}
}

const maxCopiedFiles = 5

func (s *Service) copyOther(ctx context.Context, r domain.Room, files turnFiles) (turnFiles, bool) {
	if files.dir == "" || s.files == nil || r.Trigger().Kind != domain.RoomTriggerMergeConflict {
		return files, false
	}
	tip, _, paths := conflictSource(r.Facts().String())
	if tip == (domain.GitHash{}) || len(paths) == 0 {
		return files, false
	}
	copied, err := s.files.CopyFromGoal(ctx, files.repository.String(), tip, paths[:min(len(paths), maxCopiedFiles)], files.dir)
	if err != nil {
		s.settings.Logger.Warn("room: the other task's files could not be copied for a turn", "room", r.ID().String(), "error", err)
		return files, errors.Is(err, ErrOtherFolderTaken)
	}
	files.tip, files.copies = tip, copied
	return files, false
}

func (s *Service) discardDir(sess *session) {
	files := sess.filesOf()
	if files.dir == "" || s.files == nil {
		return
	}
	if err := s.files.Unlook(context.Background(), files.repository, files.dir); err != nil {
		s.settings.Logger.Warn("room: the worktree of a turn could not be removed", "dir", files.dir, "error", err)
	}
}

func (s *Service) checkRefs(ctx context.Context, sess *session, refs []string) error {
	if len(refs) == 0 {
		return nil
	}
	files := sess.files
	if files.dir == "" {
		return fmt.Errorf("%w: this turn has no files, so there is nothing to cite: leave refs empty", domain.ErrInvalid)
	}
	for _, ref := range refs {
		path, line, ok := splitRef(ref)
		if !ok {
			return fmt.Errorf("%w: the ref %q is not of the form path:line", domain.ErrInvalid, ref)
		}
		if err := citesACopy(path, files.copies); err != nil {
			return fmt.Errorf("%w: the ref %q %v", domain.ErrInvalid, ref, err)
		}
		commit, named := files.commit, path
		if copied, underOther := strings.CutPrefix(path, otherFolder+"/"); underOther && len(files.copies) > 0 {
			commit, named = files.tip, copied
		}
		count, err := s.files.LineCount(ctx, files.repository.String(), commit, named)
		switch {
		case err != nil:
			return fmt.Errorf("%w: the ref %q names %s, which is not a regular file of the task: %v", domain.ErrInvalid, ref, path, err)
		case line > count:
			return fmt.Errorf("%w: the ref %q names line %d, and %s has %d lines", domain.ErrInvalid, ref, line, path, count)
		}
	}
	return nil
}

func citesACopy(path string, copies []string) error {
	name, underOther := strings.CutPrefix(path, otherFolder+"/")
	if !underOther || len(copies) == 0 || slices.Contains(copies, name) {
		return nil
	}
	return fmt.Errorf("names %s, which is not one of the copies under %s/ (they are: %s)", path, otherFolder, strings.Join(copies, ", "))
}

func splitRef(ref string) (path string, line int, ok bool) {
	i := strings.LastIndex(ref, ":")
	if i < 1 {
		return "", 0, false
	}
	line, err := strconv.Atoi(ref[i+1:])
	path = ref[:i]
	if err != nil || line < 1 || !filepath.IsLocal(path) {
		return "", 0, false
	}
	return path, line, true
}
