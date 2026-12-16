package bridges

import (
	"cmp"
	"context"
	"errors"
	"strings"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/mcpgateway"
	"github.com/bionis-labs/silly-cone-valley/usecases/knowledge"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
	"github.com/bionis-labs/silly-cone-valley/usecases/standup"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

type knowledgeTasks interface {
	Board(ctx context.Context) (task.Snapshot, error)
	GetTask(ctx context.Context, id domain.TaskID) (domain.Task, error)
}

type knowledgePlaces struct {
	tasks  knowledgeTasks
	roster *roster.Service
}

func (p knowledgePlaces) Projects(ctx context.Context) ([]knowledge.Project, error) {
	board, err := p.tasks.Board(ctx)
	if err != nil {
		return nil, err
	}
	projects := make([]knowledge.Project, 0, len(board.Projects))
	for _, project := range board.Projects {
		var roots []domain.RootID
		for _, r := range project.Roots() {
			roots = append(roots, r.ID())
		}
		projects = append(projects, knowledge.Project{ID: project.ID(), Name: project.Name().String(), Roots: roots})
	}
	return projects, nil
}

func (p knowledgePlaces) Name(ctx context.Context, persona domain.PersonaID) string {
	view, err := p.roster.Get(ctx, persona.String())
	if err != nil {
		return ""
	}
	return view.Name
}

func (p knowledgePlaces) Researched(ctx context.Context, item string) bool {
	id, err := domain.ParseTaskID(item)
	if err != nil {
		return false
	}
	t, err := p.tasks.GetTask(ctx, id)
	return err == nil && t.Kind() == domain.KindResearch
}

type knowledgeKeeper struct {
	origins   askPlaces
	store     Store
	places    knowledgePlaces
	knowledge *knowledge.Service
}

func (k knowledgeKeeper) writerOf(ctx context.Context, run domain.RunID) (knowledge.Writer, domain.ProjectID, error) {
	origin, err := k.origins.OriginOf(ctx, run)
	if err != nil {
		return knowledge.Writer{}, "", err
	}
	w := knowledge.Writer{Author: domain.RecordAuthor(origin.Persona), Run: run}
	switch origin.In {
	case domain.AskedInTask, domain.AskedInResearch, domain.AskedInReview:
		w.Item = origin.Task.String()
		t, err := k.store.GetTask(ctx, origin.Task)
		return w, t.ProjectID(), err
	case domain.AskedInRoom:
		r, err := k.store.GetRoom(ctx, origin.Room)
		w.Item = r.Trigger().TaskID.String()
		return w, r.Trigger().ProjectID, err
	case domain.AskedInPlanning:
		g, err := k.store.GetGoal(ctx, origin.Goal)
		return w, g.ProjectID(), err
	}
	return w, "", nil
}

func (k knowledgeKeeper) Save(ctx context.Context, run domain.RunID, in mcpgateway.KnowledgeSave) (string, error) {
	w, home, err := k.writerOf(ctx, run)
	if err != nil {
		return "", err
	}
	projects, err := k.places.Projects(ctx)
	if err != nil {
		return "", err
	}
	save := knowledge.SaveInput{ID: in.ID, Level: in.Level, Root: in.Root, Title: in.Title, When: in.When, Text: in.Text}
	project, err := projectNamed(projects, in.Project)
	if err != nil {
		return "", err
	}
	if in.ID != "" {
		current, err := k.knowledge.Get(ctx, in.ID)
		if err != nil {
			return "", err
		}
		e := current.Entry
		if save.Level == "" {
			save.Level, save.Root = e.Place.Level.String(), cmp.Or(save.Root, e.Place.Root.String())
			if project.ID == "" {
				project, _ = projectNamed(projects, e.Place.Project.String())
			}
		}
		save.Title, save.When, save.Text = cmp.Or(save.Title, e.Title), cmp.Or(save.When, e.When), cmp.Or(save.Text, e.Text)
	}
	if project.ID == "" {
		project, _ = projectNamed(projects, home.String())
	}
	switch save.Level {
	case domain.KnowledgeGlobal.String():
		project, save.Root = knowledge.Project{}, ""
	case domain.KnowledgeProject.String():
		save.Root = ""
	case domain.KnowledgeRoot.String():
		if save.Root == "" && len(project.Roots) == 1 {
			save.Root = project.Roots[0].String()
		}
		if save.Root == "" && project.ID != "" {
			return "", &domain.ValidationError{Field: "root", Reason: "name the root: the roots of " + project.Name + " are " + rootNames(project.Roots)}
		}
	}
	if save.Level != domain.KnowledgeGlobal.String() && project.ID == "" {
		return "", &domain.ValidationError{Field: "project", Reason: "name the project, by its name or its id: " + projectNames(projects)}
	}
	save.Project = project.ID.String()
	saved, err := k.knowledge.Save(ctx, w, save)
	if refused, ok := errors.AsType[*knowledge.RefusedError](err); ok && refused.Current != nil {
		return "", &domain.ConflictError{Reason: refused.Reason + "\n\n" + k.knowledge.Describe(ctx, *refused.Current)}
	}
	if err != nil {
		return "", err
	}
	verb := "Kept for "
	if saved.Change == knowledge.Moved {
		verb = "Moved to "
	}
	return verb + placeWords(saved.Entry.Place, project.Name) + ": " + saved.Entry.Title + " (" + saved.Entry.ID.String() + ").", nil
}

func (k knowledgeKeeper) Retire(ctx context.Context, run domain.RunID, id, reason string) (string, error) {
	w, _, err := k.writerOf(ctx, run)
	if err != nil {
		return "", err
	}
	saved, err := k.knowledge.Retire(ctx, w, id, reason)
	if err != nil {
		return "", err
	}
	return "Retired " + saved.Entry.Title + " (" + saved.Entry.ID.String() + "). No run starts with it any more; the owner can still read it.", nil
}

func (k knowledgeKeeper) OfferKnowledge(ctx context.Context, run domain.RunID, dir string, section bool) (string, error) {
	_, project, err := k.writerOf(ctx, run)
	if err != nil {
		return "", err
	}
	return k.knowledge.Offer(ctx, knowledge.OfferInput{Run: run, Dir: dir, Project: project, Section: section})
}

func (k knowledgeKeeper) ReleaseKnowledge(ctx context.Context, run domain.RunID) error {
	return k.knowledge.Release(ctx, run)
}

type knowledgeTally struct{ knowledge *knowledge.Service }

func (k knowledgeTally) Tally(ctx context.Context, since, until time.Time) (standup.KnowledgeTally, error) {
	t, err := k.knowledge.Tally(ctx, since, until)
	return standup.KnowledgeTally{Kept: t.Kept, Changed: t.Changed, Retired: t.Retired, Stale: t.Stale}, err
}

func projectNamed(projects []knowledge.Project, name string) (knowledge.Project, error) {
	if name == "" {
		return knowledge.Project{}, nil
	}
	for _, p := range projects {
		if p.ID.String() == name || strings.EqualFold(p.Name, name) {
			return p, nil
		}
	}
	return knowledge.Project{}, &domain.ValidationError{Field: "project", Reason: "no project is named " + name + ": " + projectNames(projects)}
}

func projectNames(projects []knowledge.Project) string {
	if len(projects) == 0 {
		return "there is no project yet"
	}
	names := make([]string, len(projects))
	for i, p := range projects {
		names[i] = p.Name
	}
	return "the projects are " + strings.Join(names, ", ")
}

func rootNames(roots []domain.RootID) string {
	names := make([]string, len(roots))
	for i, r := range roots {
		names[i] = r.String()
	}
	return strings.Join(names, ", ")
}

func placeWords(place domain.KnowledgePlace, project string) string {
	switch place.Level {
	case domain.KnowledgeRoot:
		return "the root " + place.Root.String() + " of " + project
	case domain.KnowledgeProject:
		return "the whole project " + project
	}
	return "all projects"
}
