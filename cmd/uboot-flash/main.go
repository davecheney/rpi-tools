// Uboot-flash loads a program into a board that runs U-Boot, then runs it.
//
// Usage:
//
//	uboot-flash [-save name] program.elf port
//
// If U-Boot does not answer at its prompt, uboot-flash asks the USB serial
// adapter to reset the board. If the adapter cannot do that, power-cycle the
// board. U-Boot must stop at its prompt after a reset.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/davecheney/rpi-tools/uboot"
)

func main() {
	save := flag.String("save", os.Getenv("UBOOT_SAVE"), "also write the program to the SD card as `name`, the default is $UBOOT_SAVE")
	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(), "usage: uboot-flash [-save name] program.elf port")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() != 2 {
		flag.Usage()
		os.Exit(2)
	}
	if err := uboot.Flash(flag.Arg(0), flag.Arg(1), uboot.Options{Save: *save, Log: os.Stdout}); err != nil {
		fmt.Fprintln(os.Stderr, "uboot-flash:", err)
		os.Exit(1)
	}
}
