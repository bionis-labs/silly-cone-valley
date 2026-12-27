package domain

import "slices"

type RootCommit struct {
	Root   RootID
	Commit GitHash
}

type Pin struct{ bases []RootCommit }

func NewPin(bases []RootCommit) Pin { return Pin{bases: slices.Clone(bases)} }

func (p Pin) Bases() []RootCommit { return slices.Clone(p.bases) }

func (p Pin) Base(root RootID) GitHash {
	if i := p.baseIndex(root); i >= 0 {
		return p.bases[i].Commit
	}
	return GitHash{}
}

func (p Pin) baseIndex(root RootID) int {
	if root == "" && len(p.bases) > 0 {
		return 0
	}
	return slices.IndexFunc(p.bases, func(b RootCommit) bool { return b.Root == root })
}

func (p Pin) IsZero() bool { return len(p.bases) == 0 }

func (p Pin) Equal(o Pin) bool { return slices.Equal(p.bases, o.bases) }

func (p Pin) sameRoots(o Pin) bool {
	return slices.EqualFunc(p.bases, o.bases, func(a, b RootCommit) bool { return a.Root == b.Root })
}

func (p Pin) WithBase(root RootID, commit GitHash) Pin {
	p.bases = slices.Clone(p.bases)
	if i := p.baseIndex(root); i >= 0 {
		p.bases[i].Commit = commit
	}
	return p
}
