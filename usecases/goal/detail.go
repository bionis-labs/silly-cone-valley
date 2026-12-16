package goal

import (
	"context"
	"slices"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/schedule"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

const maxDiffFiles = 200

type ReviewSummary struct {
	Verdict  string
	Findings int
	Dropped  int
}

type TaskDetail struct {
	TaskProgress
	Deps     []string
	Size     string
	Role     string
	Waiting  string
	NeedsYou bool
	Merge    string
	Stalled  string
	Review   *ReviewSummary
}

type DiffFile struct {
	Path    string
	Kind    string
	Added   int
	Removed int
}

type DiffStats struct {
	Files     []DiffFile
	Total     int
	Added     int
	Removed   int
	Truncated bool
}

type ShipTask struct {
	Task   string
	Title  string
	Commit string
	Record string
	Own    []task.ReceiptView
}

type ShipCard struct {
	Roots       []string
	FolderRoots []string
	Tasks       []ShipTask
	Diff        *DiffStats
	DiffProblem string
}

type Detail struct {
	Goal  GoalView
	Tasks []TaskDetail
	Ship  *ShipCard
}

func (s *Service) Detail(ctx context.Context, id string) (Detail, error) {
	goalID, err := domain.ParseGoalID(id)
	if err != nil {
		return Detail{}, err
	}
	g, err := s.store.GetGoal(ctx, goalID)
	if err != nil {
		return Detail{}, err
	}
	tasks, err := s.loadTasks(ctx, g)
	if err != nil {
		return Detail{}, err
	}
	detail := Detail{Goal: s.viewWithWait(g, tasks), Tasks: []TaskDetail{}}
	var waiting map[domain.TaskID]schedule.Reason
	if s.reasons != nil {
		waiting = s.reasons.Reasons(ctx)
	}
	receipts := map[domain.TaskID][]task.ReceiptView{}
	for i, progress := range detail.Goal.Tasks {
		t := tasks[domain.TaskID(progress.Task)]
		got, err := task.ViewsOfReceipts(ctx, s.store, t)
		if err != nil {
			return Detail{}, err
		}
		receipts[t.ID()] = got
		view := task.ViewOfTask(t)
		detail.Tasks = append(detail.Tasks, TaskDetail{
			TaskProgress: detail.Goal.Tasks[i], Deps: view.Deps, Size: view.Size, Role: view.Role, Waiting: waiting[t.ID()].Text, NeedsYou: waiting[t.ID()].NeedsYou, Merge: view.Merge,
			Stalled: view.Stalled, Review: reviewOf(got, view.Commit),
		})
	}
	if g.State() == domain.GoalStateReadyToShip || g.State() == domain.GoalStateShipped {
		detail.Ship = s.shipCard(ctx, g, tasks, receipts)
	}
	return detail, nil
}

func reviewOf(receipts []task.ReceiptView, commit string) *ReviewSummary {
	var latest *task.ReceiptView
	for i := range receipts {
		if r := &receipts[i]; r.Review != nil && r.Commit == commit {
			latest = r
		}
	}
	if latest == nil {
		return nil
	}
	return &ReviewSummary{Verdict: latest.Review.Verdict, Findings: len(latest.Review.Findings), Dropped: latest.Review.Dropped}
}

func (s *Service) shipCard(ctx context.Context, g domain.Goal, tasks map[domain.TaskID]domain.Task, receipts map[domain.TaskID][]task.ReceiptView) *ShipCard {
	card := &ShipCard{Roots: shipRoots(g, tasks), FolderRoots: folderRoots(g, tasks), Tasks: []ShipTask{}}
	for _, id := range g.Tasks() {
		t, found := tasks[id]
		if !found || t.State() != domain.TaskStateDone {
			continue
		}
		entry := ShipTask{Task: id.String(), Title: t.Contract().Title().String(), Commit: t.Submitted().Commit().String(), Record: t.Record().String()}
		for _, r := range latestPerGate(receipts[id]) {
			if r.Commit == t.Delivery().Of(domain.RootID(r.Root)).Commit().String() {
				entry.Own = append(entry.Own, r)
			}
		}
		card.Tasks = append(card.Tasks, entry)
	}
	if g.State() == domain.GoalStateReadyToShip && s.changes != nil {
		files, err := s.changes.GoalChanges(ctx, g)
		if err != nil {
			card.DiffProblem = err.Error()
		} else {
			card.Diff = diffStats(files)
		}
	}
	return card
}

func latestPerGate(receipts []task.ReceiptView) []task.ReceiptView {
	var out []task.ReceiptView
	for _, r := range receipts {
		i := slices.IndexFunc(out, func(o task.ReceiptView) bool {
			return o.Root == r.Root && o.Gate == r.Gate
		})
		if i < 0 {
			out = append(out, r)
		} else if !r.EndedAt.Before(out[i].EndedAt) {
			out[i] = r
		}
	}
	return out
}

func diffStats(files []domain.FileChange) *DiffStats {
	stats := &DiffStats{Files: []DiffFile{}, Total: len(files)}
	for i, f := range files {
		stats.Added += f.LinesAdded
		stats.Removed += f.LinesGone
		if i < maxDiffFiles {
			stats.Files = append(stats.Files, DiffFile{Path: f.Path, Kind: string(f.Kind), Added: f.LinesAdded, Removed: f.LinesGone})
		}
	}
	stats.Truncated = len(files) > maxDiffFiles
	return stats
}
