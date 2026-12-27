# rpi-tools

Tools to run [TinyGo](https://tinygo.org) programs on a Raspberry Pi without an operating system.

U-Boot runs from the SD card. Your program goes to the Pi over a serial cable and runs from RAM, so you do not have to move the card for each test.

| Board | TinyGo target |
|---|---|
| Raspberry Pi Zero W | `raspberrypi-zero-w` |
| Raspberry Pi 1 Model B | `raspberrypi-1b` |
| Raspberry Pi 2 Model B | `raspberrypi-2b` |
| Raspberry Pi 3 Model B | `raspberrypi-3b` |
| Raspberry Pi 4 Model B | `raspberrypi-4b` |

You need:

- a Raspberry Pi from the table, with a power supply and an SD card
- a Raspberry Pi Pico and jumper wires
- TinyGo, built from its `dev` branch
- Go, to install `uboot-flash`
- Python 3 with [pyserial](https://pypi.org/project/pyserial/), for the test script

## 1. Make the SD card

1. Download [`rpi-sdcard.zip`](https://github.com/davecheney/rpi-tools/releases/latest/download/rpi-sdcard.zip) from the latest release.
2. Format the SD card with an MBR partition table and one FAT32 partition.
3. Extract the zip file and copy all the files to the top directory of the card.

The same card works in all the boards. TinyGo makes 32-bit programs for all of them, and the card starts a 32-bit U-Boot. For 64-bit programs from other tools on the 4B, change the last lines of `config.txt` as the comment there says. U-Boot can run only programs of its own word size.

If the card has a `uboot.env` file from an older setup, it is ignored.

Each push also builds these files. To try a build that is not released, download the `rpi-sdcard` artifact from a run of the [SD card workflow](https://github.com/davecheney/rpi-tools/actions/workflows/sdcard.yml). You must be signed in to GitHub.

## 2. Make the serial adapter

The program in [`cmd/rpi-serial-bridge`](cmd/rpi-serial-bridge) makes a Pico into a USB serial adapter that can also reset the Pi.

1. Download [`pico-bridge.uf2`](https://github.com/davecheney/rpi-tools/releases/latest/download/pico-bridge.uf2) from the latest release.
2. Hold BOOTSEL while you connect the Pico to your computer. It appears as a drive with the name `RPI-RP2`.
3. Copy the file to that drive.

To build it from source instead, run `tinygo flash -target=pico ./cmd/rpi-serial-bridge`.

Disconnect the Pico and turn off the Pi before you connect the wires. Use the Pico pins next to its USB connector:

```
                USB
             ┌──[ ]──┐
  Pi RXD   1 │●      │ 40
  Pi TXD   2 │●      │ 39
  Pi GND   3 │●      │ 38
  Pi RUN   4 │●      │ 37
             │       │
```

| Pico | Pi |
|---|---|
| pin 1, GP0 | header pin 10, GPIO15, RXD |
| pin 2, GP1 | header pin 8, GPIO14, TXD |
| pin 3, GND | header pin 6, GND |
| pin 4, GP2 | RUN, optional |

Power each board from its own USB cable. Do not connect the 5 V or 3.3 V pins of the two boards.

The RUN wire lets the tools reset the Pi. Many boards have only holes for RUN, so you must solder a pin there. RUN is next to a GND pin. To find out which is which, turn the Pi off and test each one for continuity to header pin 6. The one that is connected is GND, and the other one is RUN.

If you do not connect RUN, the tools ask you to turn the Pi off and on. The Pi can also reset when you connect or flash the Pico.

You can use another serial adapter if its signals are 3.3 V. **Do not use a 5 V adapter, it can damage the Pi.**

## 3. Test the connection

```
scripts/console-check.py /dev/ttyACM0
```

This resets the Pi two times. Each time, you must see the `U-Boot>` prompt.

If there is no output:

- Check that the wires are at the USB end of the Pico.
- Check that RXD and TXD are not swapped.
- Check that the RUN wire is not on the GND pin next to RUN. The Pi starts, but the tools cannot reset it.

## 4. Run a program

Install the loader:

```
go install github.com/davecheney/rpi-tools/cmd/uboot-flash@latest
```

Then build a program and load it:

```
tinygo build -o blinky.elf -target=raspberrypi-2b examples/blinky1
uboot-flash blinky.elf /dev/ttyACM0
```

When `main` returns, the Pi goes back to the U-Boot prompt.

## Scripts

| Script | Purpose |
|---|---|
| `scripts/uboot-flash.py` | the Python version of `uboot-flash`, `flash-and-read.py` and `pane-flash.sh` use it, needs `llvm-objcopy` in your `PATH` |
| `scripts/flash-and-read.py` | load a program, then print its output |
| `scripts/uboot-cmd.py` | reset the Pi and run U-Boot commands |
| `scripts/console-check.py` | test the serial connection and the reset |
| `scripts/pane-flash.sh` | load a program and open its console in a tmux pane |

## Build the SD card files yourself

```
sdcard/build.sh
```

The files go to `build/sdcard`. On Ubuntu, the [workflow](.github/workflows/sdcard.yml) lists the packages that you need. On Arch Linux, install `aarch64-linux-gnu-gcc arm-none-eabi-gcc arm-none-eabi-binutils bc dtc swig python-pyelftools python-setuptools`.

The script pins the versions of U-Boot and the Raspberry Pi firmware. To try others, set `UBOOT_REF` or `FIRMWARE_REF` to a commit or tag.

## Licence

The tools have a BSD 3-Clause licence, see [LICENSE](LICENSE). The SD card files have their own licences: U-Boot is GPL-2.0, and the Raspberry Pi firmware is under `LICENCE.broadcom`. Both licences are in the zip file, and `VERSIONS.txt` gives the source of each part. The boot logo is the TinyGo logo, based on the Go gopher by Renée French, under [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/).
