package domain

import "fmt"

type RoleLoad struct {
	Role    Role
	People  int
	Busy    int
	Waiting int
}

func (l RoleLoad) Line() string {
	people, tasks := "people", "tasks"
	if l.People == 1 {
		people = "person"
	}
	if l.Waiting == 1 {
		tasks = "task"
	}
	return fmt.Sprintf("%s: %d %s, %d busy, %d %s waiting for one", l.Role, l.People, people, l.Busy, l.Waiting, tasks)
}
