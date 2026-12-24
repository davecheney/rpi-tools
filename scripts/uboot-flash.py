#!/usr/bin/env python3
"""Load an ELF file into a board that runs U-Boot with YMODEM, then run it.

If U-Boot does not answer at its prompt, the uploader asks the USB serial
adapter to reset the board. It turns RTS off for a moment, for a Pico that runs
the bridge program, and sends a break, for adapters that reset on a break. With
other adapters, power-cycle the board when asked. U-Boot must stop at its
prompt after a reset, as it does with the SD card from this repository.

With --save NAME, or UBOOT_SAVE=NAME in the environment, the ELF file is also
written to the first FAT partition of the SD card as NAME.

Usage: uboot-flash.py [--save NAME] program.elf /dev/ttyACM0
"""

import argparse
import os
import subprocess
import sys
import tempfile
import time

import serial

SOH, STX, EOT, ACK, NAK, CAN = 0x01, 0x02, 0x04, 0x06, 0x15, 0x18
PROMPT = b"U-Boot> "


def crc16(data):
    crc = 0
    for b in data:
        crc ^= b << 8
        for _ in range(8):
            crc = (crc << 1 ^ 0x1021) if crc & 0x8000 else crc << 1
            crc &= 0xFFFF
    return crc


def read_until(port, token, timeout):
    buf = b""
    end = time.monotonic() + timeout
    while time.monotonic() < end:
        buf += port.read(4096)
        if token in buf:
            return buf
    raise TimeoutError(f"no {token!r} after {timeout}s, last output {buf[-200:]!r}")


def read_byte(port, timeout):
    end = time.monotonic() + timeout
    while time.monotonic() < end:
        b = port.read(1)
        if b:
            return b[0]
    raise TimeoutError("YMODEM: no reply from U-Boot")


def send_block(port, seq, payload):
    head = SOH if len(payload) == 128 else STX
    block = bytes([head, seq & 0xFF, 0xFF - (seq & 0xFF)]) + payload
    block += crc16(payload).to_bytes(2, "big")
    for _ in range(10):
        port.write(block)
        reply = read_byte(port, 10)
        if reply == ACK:
            return
        if reply == CAN:
            raise RuntimeError("YMODEM: U-Boot cancelled the transfer")
    raise RuntimeError(f"YMODEM: block {seq} not acknowledged")


def wait_for_c(port):
    while read_byte(port, 10) != ord("C"):
        pass


def ymodem_send(port, name, data):
    wait_for_c(port)
    header = name.encode() + b"\0" + str(len(data)).encode() + b"\0"
    send_block(port, 0, header.ljust(128, b"\0"))
    wait_for_c(port)
    for seq, off in enumerate(range(0, len(data), 1024), start=1):
        send_block(port, seq, data[off:off + 1024].ljust(1024, b"\x1a"))
    for _ in range(10):
        port.write(bytes([EOT]))
        if read_byte(port, 10) == ACK:
            break
    else:
        raise RuntimeError("YMODEM: EOT not acknowledged")
    # An empty header ends the batch.
    wait_for_c(port)
    send_block(port, 0, bytes(128))


def command(port, cmd, timeout=10):
    port.write(cmd.encode() + b"\r")
    out = read_until(port, PROMPT, timeout).decode("latin-1")
    return out.replace("\r", "")


def reset(port):
    port.rts = False
    time.sleep(0.1)
    port.rts = True
    try:
        port.send_break(0.1)
    except OSError:
        pass  # The adapter does not support a break.


def strip(elf):
    fd, path = tempfile.mkstemp(suffix=".elf")
    os.close(fd)
    subprocess.run(["llvm-objcopy", "--strip-all", elf, path], check=True)
    with open(path, "rb") as f:
        data = f.read()
    os.remove(path)
    return data


def main():
    ap = argparse.ArgumentParser(usage=__doc__)
    ap.add_argument("--save", default=os.environ.get("UBOOT_SAVE"))
    ap.add_argument("elf")
    ap.add_argument("device")
    args = ap.parse_args()
    data = strip(args.elf)

    port = serial.Serial(args.device, 115200, timeout=0.05)
    port.reset_input_buffer()
    # A program that returned leaves U-Boot at its prompt, so reset only if
    # nothing answers.
    port.write(b"\r")
    try:
        read_until(port, PROMPT, 0.5)
    except TimeoutError:
        reset(port)
        print("uboot-flash: waiting for U-Boot, power-cycle the board if it has no reset wire", flush=True)
        try:
            read_until(port, PROMPT, 60)
        except TimeoutError as e:
            sys.exit(f"uboot-flash: no U-Boot prompt: {e}")
    time.sleep(0.2)
    port.reset_input_buffer()

    port.write(b"loady ${loadaddr}\r")
    ymodem_send(port, os.path.basename(args.elf), data)
    out = read_until(port, PROMPT, 10).decode("latin-1")
    if f"= {len(data)} Bytes" not in out:
        sys.exit(f"uboot-flash: loady failed: {out!r}")

    if args.save:
        out = command(port, f"fatwrite mmc 0:1 ${{loadaddr}} {args.save} ${{filesize}}")
        if "bytes written" not in out:
            sys.exit(f"uboot-flash: fatwrite failed: {out}")
        command(port, "setenv verifyaddr 0x2000000")
        out = command(port, f"fatload mmc 0:1 ${{verifyaddr}} {args.save} && cmp.b ${{loadaddr}} ${{verifyaddr}} ${{filesize}}")
        if f"Total of {len(data)} byte(s) were the same" not in out:
            sys.exit(f"uboot-flash: verify failed: {out}")
        command(port, "setenv verifyaddr")

    port.write(b"setenv autostart yes && bootelf -s ${loadaddr}\r")
    # bootelf prints only on errors, for example "## No elf image".
    out = read_until(port, b"\n", 5).split(b"\n", 1)[1]
    time.sleep(1)
    out += port.read(4096)
    port.close()
    if b"## " in out:
        sys.exit(f"uboot-flash: bootelf failed: {out!r}")
    saved = f", saved as {args.save}" if args.save else ""
    print(f"uboot-flash: loaded and started {len(data)} bytes{saved}")
    sys.stdout.write(out.decode("latin-1"))

if __name__ == "__main__":
    main()
