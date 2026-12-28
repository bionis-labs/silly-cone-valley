package main

import "cmp"

func (f *fake) hostToolTurn(tool string) {
	f.init()
	reply, err := f.hookedCall(tool, f.command)
	if err != nil {
		reply.text = tool + " failed: " + err.Error()
	}
	f.text(cmp.Or(reply.text, tool+" answered nothing"))
	f.result("done", false, "completed")
}
