//go:build tinygo

// Rpi-serial-bridge is a USB serial adapter for a Raspberry Pi that can also reset it.
// RUN is held low while the host has DTR on and RTS off.
//
// With a Pico, wire:
//
//	GP0 (pin 1) to GPIO15, RXD (pin 10)
//	GP1 (pin 2) to GPIO14, TXD (pin 8)
//	GND (pin 3) to GND (pin 6)
//	GP2 (pin 4) to RUN, optional
//
// Flash it with: tinygo flash -target=pico ./cmd/rpi-serial-bridge
package main

import (
	"machine"
	"time"
)

// Hosts can change DTR and RTS one at a time when they open or close the port.
const debounce = 20 * time.Millisecond

func main() {
	run.Configure(machine.PinConfig{Mode: machine.PinInput})
	uart.Configure(machine.UARTConfig{BaudRate: 115200, TX: tx, RX: rx})

	var buf [64]byte
	var since time.Time
	requested, held := false, false
	for {
		// One byte at a time, so that the UART receive buffer cannot overflow.
		if b, err := machine.Serial.ReadByte(); err == nil {
			uart.WriteByte(b)
		}

		if n := uart.Buffered(); n > 0 {
			n, _ = uart.Read(buf[:min(n, len(buf))])
			machine.Serial.Write(buf[:n])
		}

		if r := machine.Serial.DTR() && !machine.Serial.RTS(); r != requested {
			requested = r
			since = time.Now()
		}
		if requested != held && time.Since(since) >= debounce {
			held = requested
			setReset(held)
		}
	}
}

// setReset pulls RUN low or lets it float. The Pi has its own pull-up on RUN.
func setReset(on bool) {
	if on {
		run.Low()
		run.Configure(machine.PinConfig{Mode: machine.PinOutput})
	} else {
		run.Configure(machine.PinConfig{Mode: machine.PinInput})
	}
}
