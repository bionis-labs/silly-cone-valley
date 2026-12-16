package domain

import "slices"

type RootSubject struct {
	Root    RootID
	Subject Subject
	Changes FolderChanges
}

func (r RootSubject) Changed() bool { return r.Subject != Subject{} }

func (r RootSubject) InFolder() bool { return !r.Changes.IsZero() }

type Delivery struct{ roots []RootSubject }

func NewDelivery(roots []RootSubject) (Delivery, error) {
	if !slices.ContainsFunc(roots, RootSubject.Changed) {
		return Delivery{}, invalid("delivery", "changes no root")
	}
	for i, r := range roots {
		switch {
		case r.Root == "":
			return Delivery{}, invalid("delivery", "names a root with no id")
		case slices.ContainsFunc(roots[:i], func(o RootSubject) bool { return o.Root == r.Root }):
			return Delivery{}, invalid("delivery", "names the root "+r.Root.String()+" twice")
		case (r.Subject.commit == GitHash{}) != (r.Subject.tree == GitHash{}):
			return Delivery{}, invalid("delivery", "has a commit without its tree for the root "+r.Root.String())
		case r.InFolder() && !r.Changed():
			return Delivery{}, invalid("delivery", "lists changes in the folder of the root "+r.Root.String()+" without its digest")
		}
		if err := r.Changes.check(r.Root); err != nil {
			return Delivery{}, err
		}
	}
	return Delivery{roots: slices.Clone(roots)}, nil
}

func (d Delivery) Roots() []RootSubject { return slices.Clone(d.roots) }

func (d Delivery) IsZero() bool { return len(d.roots) == 0 }

func (d Delivery) OnBranch() bool {
	return slices.ContainsFunc(d.roots, func(r RootSubject) bool { return r.Changed() && !r.InFolder() })
}

func (d Delivery) InFolders() bool { return !d.IsZero() && !d.OnBranch() }

func (d Delivery) Of(root RootID) Subject {
	if root == "" {
		return d.Subject()
	}
	for _, r := range d.roots {
		if r.Root == root {
			return r.Subject
		}
	}
	return Subject{}
}

func (d Delivery) ChangesOf(root RootID) FolderChanges {
	for _, r := range d.roots {
		if r.Root == root || root == "" && len(d.roots) == 1 {
			return r.Changes
		}
	}
	return FolderChanges{}
}

func (d Delivery) Subject() Subject {
	switch len(d.roots) {
	case 0:
		return Subject{}
	case 1:
		return d.roots[0].Subject
	}
	commits, trees := make([]string, 0, 2*len(d.roots)), make([]string, 0, 2*len(d.roots))
	for _, r := range d.roots {
		commits = append(commits, r.Root.String(), r.Subject.commit.hex)
		trees = append(trees, r.Root.String(), r.Subject.tree.hex)
	}
	return Subject{commit: GitHash{hex: digest(commits)}, tree: GitHash{hex: digest(trees)}}
}

func (d Delivery) covers(pin Pin) bool {
	return slices.EqualFunc(d.roots, pin.bases, func(r RootSubject, b RootCommit) bool { return r.Root == b.Root })
}
