package domain

import (
	"slices"
	"strconv"
	"strings"
)

func PickProject(projects []Project, given string) (ProjectID, error) {
	given = strings.TrimSpace(given)
	if given == "" {
		return "", nil
	}
	var names, matches []string
	for _, p := range projects {
		if p.ID().String() == given {
			return p.ID(), nil
		}
		if strings.EqualFold(p.Name().String(), given) {
			matches = append(matches, p.ID().String())
		}
		names = append(names, p.Name().String())
	}
	switch {
	case len(matches) == 1:
		return ProjectID(matches[0]), nil
	case len(matches) > 1:
		slices.Sort(matches)
		return "", invalid("project", "several projects are named "+strconv.Quote(given)+": give one of the ids "+strings.Join(matches, ", "))
	case len(names) == 0:
		return "", invalid("project", "no project is named "+strconv.Quote(given)+": there is no project yet")
	}
	return "", invalid("project", "no project is named "+strconv.Quote(given)+": the projects are "+strings.Join(names, ", "))
}
