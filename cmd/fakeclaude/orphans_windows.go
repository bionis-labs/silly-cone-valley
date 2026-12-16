//go:build windows

package main

func (f *fake) orphanTurn() {
	f.init()
	f.result("spawned", false, "completed")
}

func (f *fake) politeOrphanTurn() { f.orphanTurn() }

func (f *fake) stubbornOrphanTurn() { f.orphanTurn() }
