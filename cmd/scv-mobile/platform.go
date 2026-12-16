package main

import "github.com/bionis-labs/silly-cone-valley/drivers/mobile"

type platform struct {
	dir   string
	vault mobile.Vault
	nav   mobile.Navigator
}
