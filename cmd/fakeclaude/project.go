package main

import "cmp"

func (f *fake) projectTurn() {
	f.init()
	reply, err := f.hookedCall("project_add", f.command)
	if err != nil {
		reply.text = "project_add failed: " + err.Error()
	}
	f.text(cmp.Or(reply.text, "project_add answered nothing"))
	f.result("added", false, "completed")
}
