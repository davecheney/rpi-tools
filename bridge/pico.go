//go:build pico

package main

import "machine"

const (
	tx  = machine.GP0
	rx  = machine.GP1
	run = machine.GP2
)

var uart = machine.UART0
