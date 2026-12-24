package main

import (
	"cmp"
	"strings"
)

const weeklySchedule = `{"name":"Weekly summary","days":["fri"],"time":"16:00","action":"tell","instructions":"Give the owner a summary of this week's work."}`

func (f *fake) scheduleTurn() {
	f.init()
	arguments := weeklySchedule
	if strings.HasPrefix(f.command, "{") {
		arguments = f.command
	}
	reply, err := f.hookedCall("schedule_save", arguments)
	if err != nil {
		reply.text = "schedule_save failed: " + err.Error()
	}
	f.text(cmp.Or(reply.text, "schedule_save answered nothing"))
	f.result("scheduled", false, "completed")
}
