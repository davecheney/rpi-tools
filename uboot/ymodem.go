package uboot

import (
	"errors"
	"fmt"
	"time"
)

// Control bytes, from the XMODEM/YMODEM Protocol Reference by Chuck Forsberg.
const (
	soh = 0x01
	stx = 0x02
	eot = 0x04
	ack = 0x06
	can = 0x18
	sub = 0x1a
)

const ymodemTimeout = 10 * time.Second

func crc16(data []byte) uint16 {
	var crc uint16
	for _, b := range data {
		crc ^= uint16(b) << 8
		for range 8 {
			if crc&0x8000 != 0 {
				crc = crc<<1 ^ 0x1021
			} else {
				crc <<= 1
			}
		}
	}
	return crc
}

// sendYMODEM sends one file to the loady command.
func (c *console) sendYMODEM(name string, data []byte) error {
	header := make([]byte, 128)
	info := fmt.Sprintf("%s\x00%d", name, len(data))
	if len(info) >= len(header) {
		return fmt.Errorf("file name too long: %s", name)
	}
	copy(header, info)
	if err := c.waitForC(); err != nil {
		return err
	}
	if err := c.sendBlock(0, header); err != nil {
		return err
	}
	if err := c.waitForC(); err != nil {
		return err
	}
	for seq := 1; len(data) > 0; seq++ {
		block := make([]byte, 1024)
		n := copy(block, data)
		for i := n; i < len(block); i++ {
			block[i] = sub
		}
		data = data[n:]
		if err := c.sendBlock(byte(seq), block); err != nil {
			return err
		}
	}
	if err := c.sendAcked([]byte{eot}); err != nil {
		return err
	}
	// An empty header ends the batch.
	if err := c.waitForC(); err != nil {
		return err
	}
	return c.sendBlock(0, make([]byte, 128))
}

func (c *console) sendBlock(seq byte, payload []byte) error {
	block := []byte{stx, seq, ^seq}
	if len(payload) == 128 {
		block[0] = soh
	}
	block = append(block, payload...)
	crc := crc16(payload)
	return c.sendAcked(append(block, byte(crc>>8), byte(crc)))
}

// sendAcked sends b again until U-Boot acknowledges it.
func (c *console) sendAcked(b []byte) error {
	for range 10 {
		if _, err := c.port.Write(b); err != nil {
			return err
		}
		reply, err := c.readByte(ymodemTimeout)
		if err != nil {
			return err
		}
		switch reply {
		case ack:
			return nil
		case can:
			return errors.New("U-Boot cancelled the transfer")
		}
	}
	return errors.New("U-Boot did not acknowledge a block")
}

// waitForC waits until the receiver asks for data.
func (c *console) waitForC() error {
	for {
		b, err := c.readByte(ymodemTimeout)
		if err != nil {
			return err
		}
		if b == 'C' {
			return nil
		}
	}
}
