#!/usr/bin/env python3
"""Flash a program with uboot-flash.py, then print its output until U-Boot
shows its prompt again or the timeout ends.

Usage: flash-and-read.py PORT program.elf [timeout seconds]
"""

import os
import subprocess
import sys
import time

import serial


def main():
    if len(sys.argv) not in (3, 4):
        sys.exit(__doc__)
    port_path, elf = sys.argv[1], sys.argv[2]
    timeout = float(sys.argv[3]) if len(sys.argv) == 4 else 20
    flash = os.path.join(os.path.dirname(os.path.abspath(__file__)), "uboot-flash.py")
    if subprocess.run([sys.executable, flash, elf, port_path]).returncode != 0:
        sys.exit(1)
    port = serial.Serial(port_path, 115200, timeout=0.05)
    buf = b""
    end = time.monotonic() + timeout
    while time.monotonic() < end and not buf.endswith(b"U-Boot> "):
        buf += port.read(4096)
    print(buf.decode("latin-1").replace("\r", ""))


if __name__ == "__main__":
    main()
