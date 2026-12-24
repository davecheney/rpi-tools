#!/usr/bin/env python3
"""Reset the board as uboot-flash.py does, wait for the U-Boot prompt, then run
commands.

Usage: uboot-cmd.py /dev/ttyACM0 'setenv bootdelay -1' saveenv
"""

import sys
import time

import serial

PROMPT = b"U-Boot> "


def reset(port):
    port.rts = False
    time.sleep(0.1)
    port.rts = True
    try:
        port.send_break(0.1)
    except OSError:
        pass  # The adapter does not support a break.


def read_prompt(port, timeout, stop_autoboot=False):
    buf = b""
    end = time.monotonic() + timeout
    while time.monotonic() < end:
        buf += port.read(4096)
        if buf.endswith(PROMPT):
            return buf
        # Stops autoboot on a card with bootdelay=0.
        if stop_autoboot and b"U-Boot 20" in buf:
            port.write(b"\r")
    sys.exit(f"uboot-cmd: no U-Boot prompt, last output {buf[-200:]!r}")


def main():
    if len(sys.argv) < 2:
        sys.exit(__doc__)
    port = serial.Serial(sys.argv[1], 115200, timeout=0.05)
    port.reset_input_buffer()
    reset(port)
    print("uboot-cmd: waiting for U-Boot, power-cycle the board if it has no reset wire", flush=True)
    read_prompt(port, 60, stop_autoboot=True)
    for cmd in sys.argv[2:]:
        port.write(cmd.encode() + b"\r")
        print(read_prompt(port, 30).decode("latin-1").replace("\r", ""), end="")
    print()


if __name__ == "__main__":
    main()
