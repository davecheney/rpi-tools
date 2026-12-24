package uboot

import (
	"bytes"
	"fmt"
	"time"
)

// port is the part of serial.Port that this package uses. Read returns no
// data and no error after a timeout.
type port interface {
	Read(p []byte) (int, error)
	Write(p []byte) (int, error)
	ResetInputBuffer() error
	SetRTS(on bool) error
	Break(d time.Duration) error
}

const prompt = "U-Boot> "

// console is the serial console of U-Boot.
type console struct {
	port port
	buf  []byte
}

// fill reads the data that is available, or waits for the port timeout.
func (c *console) fill() error {
	var b [4096]byte
	n, err := c.port.Read(b[:])
	c.buf = append(c.buf, b[:n]...)
	return err
}

// readUntil returns the input up to and including token.
func (c *console) readUntil(token string, timeout time.Duration) (string, error) {
	end := time.Now().Add(timeout)
	for {
		if i := bytes.Index(c.buf, []byte(token)); i >= 0 {
			out := string(c.buf[:i+len(token)])
			c.buf = c.buf[i+len(token):]
			return out, nil
		}
		if time.Now().After(end) {
			return "", fmt.Errorf("no %q after %v, last output %q", token, timeout, c.buf[max(0, len(c.buf)-200):])
		}
		if err := c.fill(); err != nil {
			return "", err
		}
	}
}

func (c *console) readByte(timeout time.Duration) (byte, error) {
	end := time.Now().Add(timeout)
	for len(c.buf) == 0 {
		if time.Now().After(end) {
			return 0, fmt.Errorf("no reply from U-Boot after %v", timeout)
		}
		if err := c.fill(); err != nil {
			return 0, err
		}
	}
	b := c.buf[0]
	c.buf = c.buf[1:]
	return b, nil
}

// collect returns all the input that arrives during d.
func (c *console) collect(d time.Duration) (string, error) {
	for end := time.Now().Add(d); time.Now().Before(end); {
		if err := c.fill(); err != nil {
			return "", err
		}
	}
	out := string(c.buf)
	c.buf = nil
	return out, nil
}

func (c *console) send(cmd string) error {
	_, err := c.port.Write([]byte(cmd + "\r"))
	return err
}

// command runs cmd and returns its output.
func (c *console) command(cmd string) (string, error) {
	if err := c.send(cmd); err != nil {
		return "", err
	}
	return c.readUntil(prompt, 10*time.Second)
}

// reset asks the serial adapter to reset the board. The Pico bridge does it
// while RTS is off, other adapters on a break.
func (c *console) reset() error {
	if err := c.port.SetRTS(false); err != nil {
		return err
	}
	time.Sleep(100 * time.Millisecond)
	if err := c.port.SetRTS(true); err != nil {
		return err
	}
	// Some adapters do not support a break.
	_ = c.port.Break(100 * time.Millisecond)
	return nil
}
