// Package uboot loads programs into a board through the serial console of
// U-Boot, and runs them.
package uboot

import (
	"bytes"
	"debug/elf"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.bug.st/serial"
)

// Options change how Flash works. The zero value is ready to use.
type Options struct {
	// Save is a file name. If it is set, the program is also written to the
	// first FAT partition of the SD card. Start it with bootelf -p.
	Save string

	// Log receives progress messages and the first output of the program.
	Log io.Writer
}

// Flash sends the ELF file to the RAM of the board on the serial port and runs
// it. It resets the board first if U-Boot is not at its prompt.
func Flash(elfFile, portName string, opts Options) error {
	data, err := os.ReadFile(elfFile)
	if err != nil {
		return err
	}
	image, err := loadable(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("%s: %w", elfFile, err)
	}

	p, err := serial.Open(portName, &serial.Mode{BaudRate: 115200})
	if err != nil {
		return fmt.Errorf("%s: %w", portName, err)
	}
	defer p.Close()
	if err := p.SetReadTimeout(50 * time.Millisecond); err != nil {
		return err
	}
	if opts.Log == nil {
		opts.Log = io.Discard
	}
	return flash(p, filepath.Base(elfFile), image, opts)
}

func flash(p port, name string, image []byte, opts Options) error {
	c := &console{port: p}
	if err := c.waitForPrompt(opts.Log); err != nil {
		return err
	}

	if err := c.checkWordSize(image); err != nil {
		return err
	}

	if err := c.send("loady ${loadaddr}"); err != nil {
		return err
	}
	if err := c.sendYMODEM(name, image); err != nil {
		return fmt.Errorf("loady: %w", err)
	}
	out, err := c.readUntil(prompt, 10*time.Second)
	if err != nil {
		return fmt.Errorf("loady: %w", err)
	}
	if !strings.Contains(out, fmt.Sprintf("= %d Bytes", len(image))) {
		return fmt.Errorf("loady failed: %q", out)
	}

	if opts.Save != "" {
		if err := c.save(opts.Save, len(image)); err != nil {
			return err
		}
	}

	if err := c.send("setenv autostart yes && bootelf -p ${loadaddr}"); err != nil {
		return err
	}
	if _, err := c.readUntil("\n", 5*time.Second); err != nil {
		return err
	}
	fmt.Fprintf(opts.Log, "uboot-flash: started %d bytes\n", len(image))
	out, err = c.collect(time.Second)
	if err != nil {
		return err
	}
	// bootelf prints only errors, for example "## No elf image".
	if strings.HasPrefix(out, "## ") || strings.HasPrefix(out, "Invalid ELF image") {
		return fmt.Errorf("bootelf failed: %q", out)
	}
	io.WriteString(opts.Log, out)
	return nil
}

// waitForPrompt resets the board only if U-Boot does not answer. A program that
// returned leaves U-Boot at its prompt.
func (c *console) waitForPrompt(log io.Writer) error {
	if err := c.port.ResetInputBuffer(); err != nil {
		return err
	}
	if err := c.send(""); err != nil {
		return err
	}
	if _, err := c.readUntil(prompt, 500*time.Millisecond); err != nil {
		c.buf = nil
		if err := c.reset(); err != nil {
			return err
		}
		fmt.Fprintln(log, "uboot-flash: waiting for U-Boot, power-cycle the board if it has no reset wire")
		if _, err := c.readUntil(prompt, time.Minute); err != nil {
			return err
		}
	}
	_, err := c.collect(200 * time.Millisecond)
	return err
}

// checkWordSize returns an error if U-Boot cannot run the program. U-Boot starts
// programs in its own mode, so a 32-bit U-Boot cannot run a 64-bit program.
func (c *console) checkWordSize(image []byte) error {
	program, other := "32-bit", "64-bit"
	if elf.Class(image[elf.EI_CLASS]) == elf.ELFCLASS64 {
		program, other = other, program
	}
	out, err := c.command("bdinfo")
	if err != nil {
		return err
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "Build ") && strings.Contains(line, other) {
			return fmt.Errorf("the program is %s, but U-Boot on the SD card is %s", program, other)
		}
	}
	return nil
}

// save writes the image in RAM to the SD card, then reads it back to check it.
func (c *console) save(name string, size int) error {
	out, err := c.command(fmt.Sprintf("fatwrite mmc 0:1 ${loadaddr} %s ${filesize}", name))
	if err != nil {
		return err
	}
	if !strings.Contains(out, "bytes written") {
		return fmt.Errorf("fatwrite failed: %q", out)
	}
	out, err = c.command(fmt.Sprintf("fatload mmc 0:1 0x2000000 %s && cmp.b ${loadaddr} 0x2000000 ${filesize}", name))
	if err != nil {
		return err
	}
	if !strings.Contains(out, fmt.Sprintf("Total of %d byte(s) were the same", size)) {
		return fmt.Errorf("verify failed: %q", out)
	}
	return nil
}
